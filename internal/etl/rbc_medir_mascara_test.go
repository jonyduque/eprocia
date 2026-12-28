package etl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"eprocia/internal/ocr"
)

// Etapa 2 da RBc (chaves mascara.*): antes do tesseract, pinta de branco na
// imagem da página as caixas das linhas nativas visíveis, e a saída da página
// é o nativo inteiro intercalado, pela posição vertical, com o OCR do que
// sobrou. Só o medidor usa (EPROCIA_RBC_MASCARA=1); nada aqui é produção. Fica
// sem tag, como rbc_medir_aux_test.go, para o gate rodar os testes sintéticos.

// configMascara liga a etapa 2 no medidor; nil a deixa desligada.
type configMascara struct {
	// folgaPx: pixels a mais em cada lado da caixa pintada.
	folgaPx int
}

// folgaMascaraPadrao: 2 px a 150 dpi (cerca de 1 pt). O pdftoppm suaviza a
// borda do glifo em 1 px, e as pontas da caixa saem de um arredondamento para
// pixel inteiro; 2 px cobrem os dois sem comer mais que uma fresta da imagem
// em volta.
const folgaMascaraPadrao = 2

// Altura da caixa pintada, em tamanhos de fonte a partir da linha de base. A
// Helvetica e a Times têm ascendente perto de 0,72 e descendente perto de
// 0,21; a maiúscula acentuada vai a cerca de 0,9. 0,95 e 0,25 cobrem os dois
// com uma sobra pequena.
const (
	mascaraAcima  = 0.95
	mascaraAbaixo = 0.25
	// mascaraCentro: o meio da altura de x, que dá a posição vertical da linha
	// nativa na intercalação.
	mascaraCentro = 0.35
)

// lerConfigMascara: EPROCIA_RBC_MASCARA=1 liga; EPROCIA_RBC_MASCARA_FOLGA_PX,
// inteiro de 0 a 50, troca a folga. Outro valor de folga fica no padrão.
func lerConfigMascara() *configMascara {
	if os.Getenv("EPROCIA_RBC_MASCARA") != "1" {
		return nil
	}
	c := &configMascara{folgaPx: folgaMascaraPadrao}
	if v, err := strconv.Atoi(os.Getenv("EPROCIA_RBC_MASCARA_FOLGA_PX")); err == nil && v >= 0 && v <= 50 {
		c.folgaPx = v
	}
	return c
}

// Razões de página sem máscara: a saída dela é a da RBc.
var razoesSemMascara = []string{"sem_geo", "user_unit", "rotacao", "caixa_nao_reconhecida", "nativas_desalinhadas"}

// chavesMedidorMascara: as chaves da etapa 2, gravadas com 0 quando ligada.
var chavesMedidorMascara = func() []string {
	ks := []string{
		"mascara.paginas",                 // páginas da junção medidas na etapa 2
		"mascara.palavras_repetidas",      // repetidas(nativo, OCR cheio do .txt, saída)
		"mascara.bytes",                   // tamanho da saída
		"mascara.fichas_nativas_perdidas", // perdidos(fichas do nativo, fichas da saída)
		// Teto: fichas do OCR cheio fora da saída e do nativo, em toda página
		// (inclui nativo mal lido pelo OCR cheio e as perdas da RBc nas
		// páginas com a saída dela). O detalhe está nas chaves abaixo.
		"mascara.ocr_cheio_perdidas",
		"mascara.ocr_cheio_perdidas_digito",
		"mascara.ocr_cheio_paginas_afetadas",
		"mascara.linhas_nativas_pintadas", // caixas pintadas
		// Linha com algum trecho de modo 3 ou 7, inclusive a mista (um trecho
		// visível e outro invisível): não é pintada.
		"mascara.linhas_nao_pintadas_invisiveis",
		"mascara.linhas_nao_pintadas_outras", // girada, sem tamanho, fora da imagem ou sem a informação
		"mascara.paginas_sem_mascara",        // saída = RBc
		"mascara.paginas_sem_info_linhas",    // sem infoLinhaNativa: invisível conta como outra
		"mascara.paginas_ocr_sem_posicao",    // tsv ausente ou desalinhado: OCR depois do nativo
		"mascara.ocr_cheio_paginas_sem_tsv",  // página pintada sem o tsv do OCR cheio: perdas em fora_mascara
		"mascara.blocos_erro",                // bloco sem OCR mascarado
		"mascara.paginas_erro",               // páginas desses blocos: entram nas chaves com a saída da RBc
		"mascara_com_sobra.palavras_repetidas",
		"mascara_com_sobra.bytes",
		"mascara_com_sobra.fichas_nativas_perdidas",
		"mascara_com_sobra.linhas_trocadas",
		"info.mascara.ocr_ms_total",        // OCR mascarado (render, pintura, tesseract), uma medição
		"info.mascara.ocr_normal_ms_total", // RunOCRPaginasComCaixas das mesmas páginas, uma medição
		"info.mascara.ocr_normal_falhou",   // páginas cujo OCR normal falhou: fora dos dois tempos
		// Páginas pintadas com /Rotate diferente de 0: sem dono, nenhuma perda
		// foi descontada.
		"mascara.ocr_cheio_paginas_sem_desconto_rotacao",
	}
	// Perdas do OCR cheio separadas (ver separarPerdasOCRCheio), cada uma com
	// as fichas com dígito e as páginas afetadas.
	for _, k := range chavesPerdas {
		ks = append(ks, "mascara.ocr_cheio_"+k, "mascara.ocr_cheio_"+k+"_digito", "mascara.ocr_cheio_"+k+"_paginas")
	}
	for _, r := range razoesSemMascara {
		ks = append(ks, "mascara.sem_mascara."+r)
	}
	return ks
}()

// chavesPerdas: perdidas_sob_mascara (a palavra do OCR cheio tem o centro
// dentro de uma caixa pintada) e perdidas_fora_mascara (o resto, nas páginas
// pintadas); descontadas_par_sob_mascara e descontadas_par_fora_mascara
// (perdida, mas com par num pedaço nativo da mesma faixa ainda não gasto: é o
// nativo mal lido pelo OCR cheio); perdidas_sem_mascara (páginas sem máscara,
// com a saída da RBc) e perdidas_erro_bloco (páginas de bloco com erro, também
// com a saída da RBc). As seis somam mascara.ocr_cheio_perdidas.
var chavesPerdas = []string{"perdidas_sob_mascara", "perdidas_fora_mascara", "descontadas_par_sob_mascara",
	"descontadas_par_fora_mascara", "perdidas_sem_mascara", "perdidas_erro_bloco"}

// iniciarChavesMascara grava as chaves da etapa 2 com 0 e a folga usada.
func iniciarChavesMascara(r *relatorioMedicao, c *configMascara) {
	for _, k := range chavesMedidorMascara {
		r.somar(k, 0)
	}
	r.somar("info.mascara.folga_px", float64(c.folgaPx))
}

// --- PGM ---

// imagemPGM: um PGM binário (P5) de 8 bits; pix aponta para dentro de dados.
type imagemPGM struct {
	larg, alt, maxval int
	dados             []byte
	pix               []byte
}

// lerPGM lê o cabeçalho P5 (com comentários) e confere o tamanho dos pixels.
func lerPGM(b []byte) (imagemPGM, error) {
	pos := 0
	campo := func() (string, error) {
		for pos < len(b) {
			if b[pos] == '#' {
				for pos < len(b) && b[pos] != '\n' {
					pos++
				}
				continue
			}
			if unicode.IsSpace(rune(b[pos])) {
				pos++
				continue
			}
			break
		}
		ini := pos
		for pos < len(b) && !unicode.IsSpace(rune(b[pos])) {
			pos++
		}
		if ini == pos {
			return "", errors.New("PGM truncado")
		}
		return string(b[ini:pos]), nil
	}
	m, err := campo()
	if err != nil || m != "P5" {
		return imagemPGM{}, errors.New("não é PGM P5")
	}
	var n [3]int
	for i := range n {
		s, err := campo()
		if err != nil {
			return imagemPGM{}, err
		}
		if n[i], err = strconv.Atoi(s); err != nil || n[i] <= 0 {
			return imagemPGM{}, errors.New("PGM com cabeçalho inválido")
		}
	}
	if n[2] > 255 {
		return imagemPGM{}, errors.New("PGM de 16 bits")
	}
	pos++ // um espaço depois de maxval
	if pos > len(b) || len(b)-pos != n[0]*n[1] {
		return imagemPGM{}, errors.New("PGM com tamanho de pixels errado")
	}
	return imagemPGM{larg: n[0], alt: n[1], maxval: n[2], dados: b, pix: b[pos:]}, nil
}

// retPx: retângulo de pixels [x0, x1) × [y0, y1).
type retPx struct{ x0, y0, x1, y1 int }

// pintar enche r de branco (maxval), cortado na borda da imagem.
func (im imagemPGM) pintar(r retPx) {
	x0, y0 := max(r.x0, 0), max(r.y0, 0)
	x1, y1 := min(r.x1, im.larg), min(r.y1, im.alt)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			im.pix[y*im.larg+x] = byte(im.maxval)
		}
	}
}

// --- coordenadas ---

// pontoPx leva o ponto (x, y) do espaço da página (caixa b renderizada) ao
// pixel da imagem de larg × alt, com o /Rotate rot (horário, em 0, 90, 180 ou
// 270). (0, 0) é o canto de cima à esquerda da imagem.
func pontoPx(x, y float64, b caixa, rot, larg, alt int) (float64, float64) {
	w0, h0 := b.x1-b.x0, b.y1-b.y0
	u, v := x-b.x0, b.y1-y
	var px, py, wr, hr float64
	switch rot {
	case 90:
		px, py, wr, hr = h0-v, u, h0, w0
	case 180:
		px, py, wr, hr = w0-u, h0-v, w0, h0
	case 270:
		px, py, wr, hr = v, w0-u, h0, w0
	default:
		px, py, wr, hr = u, v, w0, h0
	}
	return px * float64(larg) / wr, py * float64(alt) / hr
}

// caixaRenderizadaGirada é caixaRenderizada com a imagem de lado em 90 e 270.
func caixaRenderizadaGirada(g *geometriaNativa, rot, larg, alt int) (caixa, bool) {
	if rot == 90 || rot == 270 {
		return caixaRenderizada(g, alt, larg)
	}
	return caixaRenderizada(g, larg, alt)
}

// retanguloDaLinha: a caixa da linha nativa em pixels, de x0 a x1 e de
// mascaraAbaixo a mascaraAcima tamanhos em volta da linha de base, mais a folga,
// cortada na imagem. false: sem tamanho, não finita ou fora da imagem.
func retanguloDaLinha(l linhaNativaPos, b caixa, rot, larg, alt, folga int) (retPx, bool) {
	if !finito(l.x0, l.x1, l.y, l.tam) || l.tam <= 0 || l.x1 < l.x0 {
		return retPx{}, false
	}
	ax, ay := pontoPx(l.x0, l.y+mascaraAcima*l.tam, b, rot, larg, alt)
	bx, by := pontoPx(l.x1, l.y-mascaraAbaixo*l.tam, b, rot, larg, alt)
	r := retPx{
		x0: int(math.Floor(min(ax, bx))) - folga, y0: int(math.Floor(min(ay, by))) - folga,
		x1: int(math.Ceil(max(ax, bx))) + folga, y1: int(math.Ceil(max(ay, by))) + folga,
	}
	r.x0, r.y0, r.x1, r.y1 = max(r.x0, 0), max(r.y0, 0), min(r.x1, larg), min(r.y1, alt)
	if r.x0 >= r.x1 || r.y0 >= r.y1 {
		return retPx{}, false
	}
	return r, true
}

// planoMascara: o que pintar numa página e as contagens das linhas.
type planoMascara struct {
	semMascara                   string // razão; "" = a página é pintada
	b                            caixa
	rets                         []retPx
	pintadas, invisiveis, outras int
	semInfo                      bool
}

// planejarMascara decide as caixas de uma página renderizada em larg × alt. A
// linha pintada é a elegível da RBc (todos os trechos horizontais e visíveis)
// com tamanho e dentro da imagem. A não pintada é invisível quando info diz
// que tem trecho de modo 3 ou 7; senão é outra (girada, sem tamanho, fora da
// imagem ou sem info). Sem as pré-condições da geometria (as da RBc, menos a
// rotação múltipla de 90, que aqui se converte), a página fica sem máscara.
func planejarMascara(tarefa ocrTask, info []infoLinhaNativa, larg, alt, folga int) planoMascara {
	g := tarefa.geo
	switch {
	case g == nil:
		return planoMascara{semMascara: "sem_geo"}
	case g.userUnit != 1:
		return planoMascara{semMascara: "user_unit"}
	case g.rotacao < 0:
		return planoMascara{semMascara: "rotacao"}
	}
	b, ok := caixaRenderizadaGirada(g, g.rotacao, larg, alt)
	if !ok {
		return planoMascara{semMascara: "caixa_nao_reconhecida"}
	}
	nat := linhasNativas(tarefa.fallback)
	if len(g.linhas) != len(nat) {
		return planoMascara{semMascara: "nativas_desalinhadas"}
	}
	for i, l := range g.linhas {
		if strings.TrimSpace(l.texto) != nat[i] {
			return planoMascara{semMascara: "nativas_desalinhadas"}
		}
	}
	p := planoMascara{b: b, semInfo: info == nil && len(g.linhas) > 0}
	for i, l := range g.linhas {
		if l.elegivel {
			if r, ok := retanguloDaLinha(l, b, g.rotacao, larg, alt, folga); ok {
				p.rets = append(p.rets, r)
				p.pintadas++
				continue
			}
		}
		if i < len(info) && info[i].invisivel {
			p.invisiveis++
		} else {
			p.outras++
		}
	}
	return p
}

// --- intercalação ---

// chavesNativas: a posição vertical, em pixels, de cada linha da geometria (o
// meio da altura de x, no meio da linha). Linha sem posição herda a da
// anterior (a primeira, -Inf), para ficar junto das vizinhas.
func chavesNativas(g *geometriaNativa, b caixa, larg, alt int) []float64 {
	ks := make([]float64, len(g.linhas))
	ant := math.Inf(-1)
	for i, l := range g.linhas {
		if finito(l.x0, l.x1, l.y, l.tam) && l.tam > 0 {
			_, ant = pontoPx((l.x0+l.x1)/2, l.y+mascaraCentro*l.tam, b, g.rotacao, larg, alt)
		}
		ks[i] = ant
	}
	return ks
}

// intercalarMascara junta as linhas nativas (inteiras, na ordem delas) com as
// linhas do OCR mascarado (na ordem do OCR), pela posição vertical: uma fusão
// de duas listas ordenadas, que não reordena nenhuma das duas por dentro. A
// ordem de cada fonte é a melhor que ela tem (o nativo sai de cima para baixo
// e em colunas como o PDF o monta; o OCR, na ordem de leitura do tesseract);
// entre as duas só a altura é comum. No empate vai o nativo. A posição da
// linha do OCR é o meio vertical das caixas das palavras dela no tsv; as
// linhas vazias do OCR vão com a linha seguinte. Sem tsv alinhado ao texto, o
// OCR inteiro vai depois do nativo e comPosicao é false.
func intercalarMascara(nat []string, chavesNat []float64, txt string, cx *ocr.CaixasPagina) (saida string, comPosicao bool) {
	linhas := linhasDoOCR(txt)
	if strings.TrimSpace(txt) == "" {
		return strings.Join(nat, "\n"), true
	}
	var tsv []linhaTSV
	ok := false
	if cx != nil {
		tsv, ok = alinharTSV(linhas, cx.Palavras)
	}
	if !ok {
		partes := append(slices.Clone(nat), strings.TrimSpace(txt))
		return strings.Join(partes, "\n"), false
	}
	chave := make(map[int]float64, len(tsv))
	for _, t := range tsv {
		topo, base := math.Inf(1), math.Inf(-1)
		for _, p := range cx.Palavras[t.inicio:t.fim] {
			topo, base = min(topo, float64(p.Topo)), max(base, float64(p.Topo+p.Alt))
		}
		chave[t.ocr] = (topo + base) / 2
	}
	type item struct {
		texto string
		chave float64
	}
	var itens []item
	var vazias []string
	for k, l := range linhas {
		if strings.TrimSpace(l) == "" {
			vazias = append(vazias, l)
			continue
		}
		itens = append(itens, item{strings.Join(append(vazias, l), "\n"), chave[k]})
		vazias = nil
	}
	out := make([]string, 0, len(nat)+len(itens))
	i, j := 0, 0
	for i < len(nat) || j < len(itens) {
		if j >= len(itens) || (i < len(nat) && chavesNat[i] <= itens[j].chave) {
			out = append(out, nat[i])
			i++
			continue
		}
		out = append(out, itens[j].texto)
		j++
	}
	return strings.Join(out, "\n"), true
}

// ocrCheioPerdidas conta, por ficha da página, max(0, ocorrências no OCR cheio
// - max(ocorrências na saída, no nativo)): o que o OCR da página inteira lia e
// não ficou nem na saída nem no nativo. digito: dessas, as com dígito.
func ocrCheioPerdidas(ocrCheio, nativo, saida string) (total, digito int) {
	noNat, naSaida := contarFichas(fichasDoTexto(emNFC(nativo))), contarFichas(fichasDoTexto(emNFC(saida)))
	for f, n := range contarFichas(fichasDoTexto(emNFC(ocrCheio))) {
		if d := max(0, n-max(naSaida[f], noNat[f])); d > 0 {
			total += d
			if temDigito(f) {
				digito += d
			}
		}
	}
	return total, digito
}

// perdasOCRCheio: as perdas do OCR cheio de uma página pintada, separadas.
type perdasOCRCheio struct {
	sob, sobDig, fora, foraDig                 int
	descSob, descSobDig, descFora, descForaDig int
	semTSV, semDescontoRotacao                 bool
}

// separarPerdasOCRCheio reparte as fichas perdidas de ocrCheioPerdidas (o
// multiconjunto do texto) pelas palavras do tsv do OCR cheio. Cada ficha de
// cada palavra é uma ocorrência; a palavra está sob a máscara quando o centro
// da caixa dela cai dentro de um retângulo pintado. As perdidas de uma ficha
// vão primeiro às ocorrências sob a máscara (conservador para o risco que a
// etapa mede) e depois às outras, na ordem do tsv. Uma ocorrência perdida
// cujo dono (atribuirPalavras, a faixa de uma linha nativa) tem um pedaço
// ainda não gasto que casa com ela pelo pareamento da RBc (igual, dobrado ou
// dígito mal lido) é descontada: é o nativo mal lido pelo OCR cheio, e o
// nativo está na saída. Os pedaços de cada faixa são um multiconjunto: cada
// um desconta uma ocorrência só, e as ocorrências não perdidas da faixa gastam
// o seu primeiro (um 2025 lido certo gasta o 2025 nativo, e um 2024 da imagem
// na mesma faixa não é descontado). A ordem de gasto: as não perdidas, depois
// as perdidas sob a máscara, depois as de fora; cada uma pega o primeiro
// pedaço livre por igual, depois dobra, depois dígito. Com /Rotate diferente
// de 0 não há dono (a atribuição da RBc não gira), nada é descontado e
// semDescontoRotacao é true. Sem tsv, ou com tsv de
// outro tamanho de imagem, todas as perdidas vão para fora e semTSV é true.
// Perdidas que sobram sem ocorrência no tsv também vão para fora.
func separarPerdasOCRCheio(ocrCheio string, cx *ocr.CaixasPagina, nativo, saida string, plano planoMascara, geo *geometriaNativa, larg, alt int) perdasOCRCheio {
	noNat, naSaida := contarFichas(fichasDoTexto(emNFC(nativo))), contarFichas(fichasDoTexto(emNFC(saida)))
	resto := map[string]int{}
	for f, n := range contarFichas(fichasDoTexto(emNFC(ocrCheio))) {
		if d := max(0, n-max(naSaida[f], noNat[f])); d > 0 {
			resto[f] = d
		}
	}
	var p perdasOCRCheio
	soma := func(sob bool, f string, desc bool) {
		dig := 0
		if temDigito(f) {
			dig = 1
		}
		switch {
		case desc && sob:
			p.descSob, p.descSobDig = p.descSob+1, p.descSobDig+dig
		case desc:
			p.descFora, p.descForaDig = p.descFora+1, p.descForaDig+dig
		case sob:
			p.sob, p.sobDig = p.sob+1, p.sobDig+dig
		default:
			p.fora, p.foraDig = p.fora+1, p.foraDig+dig
		}
	}
	p.semDescontoRotacao = geo != nil && geo.rotacao != 0
	if cx == nil || cx.Largura != larg || cx.Altura != alt {
		p.semTSV = true
	} else {
		dono := make([]int, len(cx.Palavras))
		for i := range dono {
			dono[i] = -1
		}
		if geo != nil && geo.rotacao == 0 {
			dono = atribuirPalavras(cx, plano.b, geo.linhas)
		}
		type ocorrencia struct {
			f    string
			sob  bool
			dono int
		}
		var sob, fora []ocorrencia
		for w, pal := range cx.Palavras {
			xc, yc := pal.Esq+pal.Larg/2, pal.Topo+pal.Alt/2
			dentro := false
			for _, r := range plano.rets {
				if xc >= r.x0 && xc < r.x1 && yc >= r.y0 && yc < r.y1 {
					dentro = true
					break
				}
			}
			for _, f := range fichasDoTexto(emNFC(pal.Texto)) {
				if dentro {
					sob = append(sob, ocorrencia{f, true, dono[w]})
				} else {
					fora = append(fora, ocorrencia{f, false, dono[w]})
				}
			}
		}
		// Quais ocorrências são as perdidas (sob a máscara primeiro).
		todas := append(sob, fora...)
		perdida := make([]bool, len(todas))
		for i, o := range todas {
			if resto[o.f] > 0 {
				resto[o.f]--
				perdida[i] = true
			}
		}
		// Os pedaços nativos de cada faixa, gastos primeiro pelas não perdidas.
		pecas := map[int]*pecasFaixa{}
		gastar := func(o ocorrencia) bool {
			if o.dono < 0 || o.dono >= len(geo.linhas) {
				return false
			}
			pf, ok := pecas[o.dono]
			if !ok {
				pf = novaPecasFaixa(pedacosRBc(geo.linhas[o.dono].texto))
				pecas[o.dono] = pf
			}
			return pf.gastar(o.f)
		}
		for i, o := range todas {
			if !perdida[i] {
				gastar(o)
			}
		}
		for i, o := range todas {
			if perdida[i] {
				soma(o.sob, o.f, gastar(o))
			}
		}
	}
	for f, n := range resto {
		for range n {
			soma(false, f, false)
		}
	}
	return p
}

// pecasFaixa: os pedaços nativos de uma faixa, cada um gasto uma vez.
type pecasFaixa struct {
	pecas []string
	usado []bool
}

func novaPecasFaixa(pecas []string) *pecasFaixa {
	return &pecasFaixa{pecas: pecas, usado: make([]bool, len(pecas))}
}

// gastar procura, pelos tipos de par da RBc em ordem (igual, dobra, dígito),
// o primeiro pedaço livre que casa com a ficha f (normalizada) e o gasta.
func (pf *pecasFaixa) gastar(f string) bool {
	for _, tipo := range []tipoPar{parIgual, parDobra, parDigito} {
		for j, n := range pf.pecas {
			if pf.usado[j] {
				continue
			}
			if ok, _ := casaPedaco(f, n, tipo); ok {
				pf.usado[j] = true
				return true
			}
		}
	}
	return false
}

// somarPerda soma uma chave de perda com o dígito e a página afetada.
func somarPerda(r *relatorioMedicao, chave string, n, dig int) {
	r.somar("mascara.ocr_cheio_"+chave, float64(n))
	r.somar("mascara.ocr_cheio_"+chave+"_digito", float64(dig))
	if n > 0 {
		r.somar("mascara.ocr_cheio_"+chave+"_paginas", 1)
	}
}

// --- cache próprio ---

// versaoCacheMascara: a versão das entradas de <saída>/cache-mascara; o cache
// do OCR cheio (<saída>/cache) não é gravado por esta etapa. Versão 2: com o
// hash do plano.
const versaoCacheMascara = 2

// entradaMascara: o resultado de uma página na etapa 2.
type entradaMascara struct {
	Versao       int
	SemMascara   string // razão; "" = OCR mascarado feito
	Larg, Alt    int    // da imagem renderizada
	Plano        string // hashPlano das caixas pintadas; vazio = entrada inválida
	Texto        string // .txt do tesseract sobre a imagem pintada
	TSV          *ocr.CaixasPagina
	MsMascara    float64 // parte da página no tempo do bloco mascarado
	MsNormal     float64 // parte da página no tempo do OCR normal do bloco
	NormalFalhou bool    // o OCR normal cronometrado falhou: nenhum dos dois tempos conta
}

// razaoErroBloco: a página de um bloco sem OCR mascarado. Sai com a saída da
// RBc, como a sem máscara, mas conta só em paginas_erro.
const razaoErroBloco = "erro_bloco"

// hashPlano resume o que foi pintado: a razão de sem máscara, o tamanho da
// imagem, a folga, as constantes da caixa e os retângulos. Uma entrada do
// cache com outro hash é refeita.
func hashPlano(p planoMascara, larg, alt, folga int) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%d|%d|%d|%g|%g|%v", p.semMascara, larg, alt, folga, mascaraAcima, mascaraAbaixo, p.rets)
	return hex.EncodeToString(h.Sum(nil))
}

// entradaValida: a entrada do cache é desta versão e foi feita com as mesmas
// caixas que a página pede hoje.
func entradaValida(e entradaMascara, ok bool, p paginaParaMascara, folga int) bool {
	if !ok || e.Versao != versaoCacheMascara || e.Plano == "" {
		return false
	}
	return e.Plano == hashPlano(planejarMascara(p.p.tarefa, p.p.linhasInfo, e.Larg, e.Alt, folga), e.Larg, e.Alt, folga)
}

func caminhoCacheMascara(saida, hash string, folga int) string {
	return filepath.Join(saida, "cache-mascara", fmt.Sprintf("%s-f%d.json", hash, folga))
}

func lerCacheMascara(saida, hash string, folga int) map[int]entradaMascara {
	c := make(map[int]entradaMascara)
	b, err := os.ReadFile(caminhoCacheMascara(saida, hash, folga))
	if err != nil || json.Unmarshal(b, &c) != nil {
		return make(map[int]entradaMascara)
	}
	return c
}

func gravarCacheMascara(saida, hash string, folga int, c map[int]entradaMascara) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(saida, "cache-mascara"), 0o755); err != nil {
		return err
	}
	return os.WriteFile(caminhoCacheMascara(saida, hash, folga), b, 0o644)
}

// --- execução ---

// ferramentasMascara: os binários embutidos (os mesmos do pipeline) e um
// tessdata normal extraído na pasta de saída do medidor.
type ferramentasMascara struct {
	pdftoppm, tess, popplerDir, tessDir, tessdata string
}

// prepararFerramentasMascara usa a extração da produção (ocr.InitBinaries)
// para os executáveis e extrai o tessdata normal (por e eng, como a produção)
// de ocr.EmbeddedFiles em <saída>/mascara-tessdata/normal, só se faltar ou
// tiver outro tamanho. O tessdata da produção fica onde está.
func prepararFerramentasMascara(saida string) (ferramentasMascara, error) {
	bin, err := ocr.InitBinaries()
	if err != nil {
		return ferramentasMascara{}, err
	}
	f := ferramentasMascara{popplerDir: filepath.Join(bin, "poppler"), tessDir: filepath.Join(bin, "tesseract")}
	f.pdftoppm = filepath.Join(f.popplerDir, "pdftoppm.exe")
	f.tess = filepath.Join(f.tessDir, "tesseract.exe")
	f.tessdata = filepath.Join(saida, "mascara-tessdata", "normal")
	if err := os.MkdirAll(f.tessdata, 0o755); err != nil {
		return ferramentasMascara{}, err
	}
	for _, src := range []string{"embed/tessdata/normal/por.traineddata", "embed/tessdata/eng.traineddata"} {
		info, err := fs.Stat(ocr.EmbeddedFiles, src)
		if err != nil {
			return ferramentasMascara{}, err
		}
		dst := filepath.Join(f.tessdata, filepath.Base(src))
		if st, err := os.Stat(dst); err == nil && st.Size() == info.Size() {
			continue
		}
		b, err := fs.ReadFile(ocr.EmbeddedFiles, src)
		if err != nil {
			return ferramentasMascara{}, err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return ferramentasMascara{}, err
		}
	}
	return f, nil
}

// renderizarMascara roda o pdftoppm com os argumentos do pipeline (-gray, -r
// 150, PGM) por trecho contíguo e devolve o nome do PGM de cada página.
func (f ferramentasMascara) renderizar(ctx context.Context, pdf, dir string, nums []int) (map[int]string, error) {
	ord := slices.Sorted(slices.Values(nums))
	for i := 0; i < len(ord); {
		j := i
		for j+1 < len(ord) && ord[j+1] == ord[j]+1 {
			j++
		}
		c, cancelar := context.WithTimeout(ctx, 30*time.Second+10*time.Second*time.Duration(j-i+1))
		cmd := exec.CommandContext(c, f.pdftoppm, "-f", strconv.Itoa(ord[i]), "-l", strconv.Itoa(ord[j]),
			"-gray", "-r", "150", pdf, filepath.Join(dir, "p"))
		cmd.Env = append(os.Environ(), "PATH="+f.popplerDir+";"+os.Getenv("PATH"))
		err := cmd.Run()
		cancelar()
		if err != nil {
			return nil, fmt.Errorf("pdftoppm: %w", err)
		}
		i = j + 1
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	nomes := map[int]string{}
	for _, e := range ents {
		s, ok := strings.CutPrefix(e.Name(), "p-")
		if s, ok2 := strings.CutSuffix(s, ".pgm"); ok && ok2 {
			if n, err := strconv.Atoi(s); err == nil {
				nomes[n] = e.Name()
			}
		}
	}
	for _, n := range nums {
		if _, ok := nomes[n]; !ok {
			return nil, fmt.Errorf("imagem da página %d não saiu", n)
		}
	}
	return nomes, nil
}

// reconhecer roda o tesseract com os argumentos de RunOCRPaginasComCaixas
// (--dpi 150 -l por, texto e tsv em arquivo; sem -l por se falhar, salvo por
// prazo) sobre as imagens, na ordem, e devolve texto e caixas por imagem.
func (f ferramentasMascara) reconhecer(ctx context.Context, dir string, imagens []string) ([]ocr.PaginaOCR, error) {
	entrada := imagens[0]
	if len(imagens) > 1 {
		entrada = "lista.txt"
		if err := os.WriteFile(filepath.Join(dir, entrada), []byte(strings.Join(imagens, "\n")+"\n"), 0o644); err != nil {
			return nil, err
		}
	}
	env := append(os.Environ(), "PATH="+f.tessDir+";"+os.Getenv("PATH"), "TESSDATA_PREFIX="+f.tessdata,
		"OMP_NUM_THREADS=1", "OMP_THREAD_LIMIT=1")
	rodar := func(args ...string) error {
		c, cancelar := context.WithTimeout(ctx, 60*time.Second+60*time.Second*time.Duration(len(imagens)))
		defer cancelar()
		args = append(append([]string{entrada, "saida"}, args...), "-c", "tessedit_create_txt=1", "-c", "tessedit_create_tsv=1")
		cmd := exec.CommandContext(c, f.tess, args...)
		cmd.Dir, cmd.Env = dir, env
		if err := cmd.Run(); err != nil {
			if c.Err() != nil {
				return fmt.Errorf("tesseract: prazo: %w", err)
			}
			return fmt.Errorf("tesseract: %w", err)
		}
		return nil
	}
	if err := rodar("--dpi", "150", "-l", "por"); err != nil {
		if strings.Contains(err.Error(), "prazo") || ctx.Err() != nil {
			return nil, err
		}
		if velhos, e := filepath.Glob(filepath.Join(dir, "saida.*")); e == nil {
			for _, v := range velhos {
				os.Remove(v)
			}
		}
		if err := rodar("--dpi", "150"); err != nil {
			return nil, err
		}
	}
	bruto, err := os.ReadFile(filepath.Join(dir, "saida.txt"))
	if err != nil {
		return nil, err
	}
	texto := strings.ReplaceAll(string(bruto), "\r\n", "\n")
	partes := []string{texto}
	if len(imagens) > 1 {
		partes = strings.Split(texto, "\f")
	}
	if len(partes) != len(imagens) {
		return nil, fmt.Errorf("o tesseract devolveu %d páginas para %d imagens", len(partes), len(imagens))
	}
	res := make([]ocr.PaginaOCR, len(imagens))
	for i, p := range partes {
		res[i].Texto = p
	}
	if tsv, err := os.ReadFile(filepath.Join(dir, "saida.tsv")); err == nil {
		if cx, err := lerTSVMascara(string(tsv), len(imagens)); err == nil {
			for i, c := range cx {
				res[i].Caixas = c
			}
		}
	}
	return res, nil
}

// lerTSVMascara lê o tsv como ocr.lerTSV (nível 1: tamanho; nível 5 com
// texto: palavra), sem os limites de tamanho. Página com nível 1 repetido ou
// palavra antes dele fica nil.
func lerTSVMascara(dados string, paginas int) ([]*ocr.CaixasPagina, error) {
	const cab = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext"
	type estado struct {
		c          ocr.CaixasPagina
		nivel, mau bool
	}
	pags := make([]estado, paginas)
	viuCab := false
	for linha := range strings.Lines(dados) {
		linha = strings.TrimRight(linha, "\r\n")
		if strings.TrimSpace(linha) == "" {
			continue
		}
		if !viuCab {
			if linha != cab {
				return nil, errors.New("tsv sem cabeçalho")
			}
			viuCab = true
			continue
		}
		cols := strings.Split(linha, "\t")
		if len(cols) < 12 {
			return nil, errors.New("tsv com colunas faltando")
		}
		var n [10]int
		for i := range n {
			v, err := strconv.Atoi(cols[i])
			if err != nil || v < 0 {
				return nil, errors.New("tsv com coluna inválida")
			}
			n[i] = v
		}
		if n[1] < 1 || n[1] > paginas {
			return nil, errors.New("tsv com page_num fora")
		}
		p := &pags[n[1]-1]
		switch n[0] {
		case 1:
			p.mau = p.mau || p.nivel
			p.nivel = true
			p.c.Largura, p.c.Altura = n[8], n[9]
		case 5:
			texto := strings.Join(cols[11:], "\t")
			if strings.TrimSpace(texto) == "" {
				continue
			}
			if !p.nivel {
				p.mau = true
				continue
			}
			p.c.Palavras = append(p.c.Palavras, ocr.PalavraOCR{Bloco: n[2], Paragrafo: n[3], Linha: n[4],
				Esq: n[6], Topo: n[7], Larg: n[8], Alt: n[9], Texto: texto})
		}
	}
	if !viuCab {
		return nil, errors.New("tsv vazio")
	}
	res := make([]*ocr.CaixasPagina, paginas)
	for i := range pags {
		if pags[i].nivel && !pags[i].mau {
			res[i] = &pags[i].c
		}
	}
	return res, nil
}

// ocrNormalMascara: o OCR normal cronometrado das páginas mascaradas; os
// testes trocam por um falso.
var ocrNormalMascara = ocr.RunOCRPaginasComCaixas

// ocrMascaradoBloco renderiza as páginas do bloco, pinta as caixas, roda o
// tesseract nas pintadas e, uma vez, o OCR normal das mesmas páginas, para o
// tempo. Página sem máscara não vai ao tesseract. erro: o bloco ficou sem OCR
// mascarado (as entradas das páginas sem máscara voltam assim mesmo).
func ocrMascaradoBloco(ctx context.Context, f ferramentasMascara, caminho string, bloco []paginaParaMascara, folga int) (map[int]entradaMascara, error) {
	dir, err := os.MkdirTemp("", "eprocia_rbc_mascara")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	nums := make([]int, len(bloco))
	for i, p := range bloco {
		nums[i] = p.p.pg
	}
	ini := time.Now()
	nomes, err := f.renderizar(ctx, caminho, dir, nums)
	if err != nil {
		return nil, err
	}
	out := map[int]entradaMascara{}
	var imagens []string
	var pintadas []int
	for _, p := range bloco {
		arq := filepath.Join(dir, nomes[p.p.pg])
		b, err := os.ReadFile(arq)
		if err != nil {
			return nil, err
		}
		im, err := lerPGM(b)
		if err != nil {
			return nil, err
		}
		plano := planejarMascara(p.p.tarefa, p.p.linhasInfo, im.larg, im.alt, folga)
		e := entradaMascara{Versao: versaoCacheMascara, SemMascara: plano.semMascara, Larg: im.larg, Alt: im.alt,
			Plano: hashPlano(plano, im.larg, im.alt, folga)}
		out[p.p.pg] = e
		if plano.semMascara != "" {
			continue
		}
		for _, r := range plano.rets {
			im.pintar(r)
		}
		if err := os.WriteFile(arq, im.dados, 0o644); err != nil {
			return nil, err
		}
		imagens = append(imagens, nomes[p.p.pg])
		pintadas = append(pintadas, p.p.pg)
	}
	if len(imagens) == 0 {
		return out, nil
	}
	res, err := f.reconhecer(ctx, dir, imagens)
	if err != nil {
		return out, err
	}
	msMascara := float64(time.Since(ini).Microseconds()) / 1000
	ini = time.Now()
	_, errNormal := ocrNormalMascara(ctx, caminho, pintadas, "normal", nil)
	msNormal := float64(time.Since(ini).Microseconds()) / 1000
	for i, pg := range pintadas {
		e := out[pg]
		e.Texto, e.TSV = res[i].Texto, res[i].Caixas
		if errNormal != nil {
			e.NormalFalhou = true
		} else {
			e.MsMascara = msMascara / float64(len(pintadas))
			e.MsNormal = msNormal / float64(len(pintadas))
		}
		out[pg] = e
	}
	return out, nil
}

// paginaParaMascara: a página da junção medida e o OCR cheio dela (do cache
// atual, só lido).
type paginaParaMascara struct {
	p paginaMedida
	e entradaCacheOCR
}

// prepararFerramentasMascaraMedidor: os testes trocam por um falso.
var prepararFerramentasMascaraMedidor = prepararFerramentasMascara

// medirMascaraPDF faz a etapa 2 nas páginas medidas de um PDF: OCR mascarado
// do cache próprio ou do tesseract, e as contagens de cada página.
func medirMascaraPDF(t *testing.T, ctx context.Context, r *relatorioMedicao, saida, hash, caminho string, paginas []paginaParaMascara, c *configMascara) {
	t.Helper()
	cache := lerCacheMascara(saida, hash, c.folgaPx)
	var faltam []paginaParaMascara
	for _, p := range paginas {
		if e, ok := cache[p.p.pg]; !entradaValida(e, ok, p, c.folgaPx) {
			faltam = append(faltam, p)
		}
	}
	if len(faltam) > 0 {
		f, err := prepararFerramentasMascaraMedidor(saida)
		if err != nil {
			t.Fatal("não deu para preparar o OCR mascarado")
		}
		for bloco := range slices.Chunk(faltam, maxPaginasBlocoOCR) {
			novas, err := ocrMascaradoBloco(ctx, f, caminho, bloco, c.folgaPx)
			for pg, e := range novas {
				if err == nil || e.SemMascara != "" {
					cache[pg] = e
				}
			}
			if err != nil {
				r.somar("mascara.blocos_erro", 1)
			}
		}
		if err := gravarCacheMascara(saida, hash, c.folgaPx, cache); err != nil {
			t.Fatal("não deu para gravar o cache do OCR mascarado")
		}
	}
	for _, p := range paginas {
		e, ok := cache[p.p.pg]
		if !entradaValida(e, ok, p, c.folgaPx) {
			// Bloco com erro: a página entra com a saída da RBc, para a Q4
			// comparar o mesmo conjunto de páginas.
			r.somar("mascara.paginas_erro", 1)
			e = entradaMascara{Versao: versaoCacheMascara, SemMascara: razaoErroBloco}
		}
		somarMascaraPagina(r, p, e, c.folgaPx)
	}
}

// somarMascaraPagina soma as chaves da etapa 2 de uma página. Página sem
// máscara ou de bloco com erro sai com a saída da RBc, para os totais valerem
// sobre as mesmas páginas que os da RBc.
func somarMascaraPagina(r *relatorioMedicao, p paginaParaMascara, em entradaMascara, folga int) {
	tarefa, ocrCheio := p.p.tarefa, p.e.TextoTxt
	nativo := tarefa.fallback
	r.somar("mascara.paginas", 1)
	saida, saidaSobra := "", ""
	var perdas perdasOCRCheio
	if em.SemMascara != "" {
		if em.SemMascara != razaoErroBloco {
			r.somar("mascara.paginas_sem_mascara", 1)
			r.somar("mascara.sem_mascara."+em.SemMascara, 1)
		}
		saida, _ = conteudoAposOCRComCaixas(tarefa, ocrCheio, caixasParaJuncao(tarefa, p.e.TSV))
		saidaSobra = saida
	} else {
		plano := planejarMascara(tarefa, p.p.linhasInfo, em.Larg, em.Alt, folga)
		r.somar("mascara.linhas_nativas_pintadas", float64(plano.pintadas))
		r.somar("mascara.linhas_nao_pintadas_invisiveis", float64(plano.invisiveis))
		r.somar("mascara.linhas_nao_pintadas_outras", float64(plano.outras))
		if plano.semInfo {
			r.somar("mascara.paginas_sem_info_linhas", 1)
		}
		nat := linhasNativas(nativo)
		var comPos bool
		saida, comPos = intercalarMascara(nat, chavesNativas(tarefa.geo, plano.b, em.Larg, em.Alt), em.Texto, em.TSV)
		if !comPos {
			r.somar("mascara.paginas_ocr_sem_posicao", 1)
		}
		res := juntarVariante(em.Texto, nativo, tarefa.linhasAcima, tarefa.geo, em.TSV, opcoesVariante{sobra: true})
		saidaSobra = res.saida
		r.somar("mascara_com_sobra.linhas_trocadas", float64(len(res.trocadas)))
		if em.NormalFalhou {
			r.somar("info.mascara.ocr_normal_falhou", 1)
		} else {
			r.somar("info.mascara.ocr_ms_total", em.MsMascara)
			r.somar("info.mascara.ocr_normal_ms_total", em.MsNormal)
		}
		perdas = separarPerdasOCRCheio(ocrCheio, p.e.TSV, nativo, saida, plano, tarefa.geo, em.Larg, em.Alt)
		if perdas.semTSV {
			r.somar("mascara.ocr_cheio_paginas_sem_tsv", 1)
		}
		if perdas.semDescontoRotacao {
			r.somar("mascara.ocr_cheio_paginas_sem_desconto_rotacao", 1)
		}
	}
	pedNat, pedOCR := pedacosMedidor(nativo), pedacosMedidor(ocrCheio)
	fichNat := fichasDoTexto(emNFC(nativo))
	for _, v := range []struct{ prefixo, saida string }{{"mascara.", saida}, {"mascara_com_sobra.", saidaSobra}} {
		r.somar(v.prefixo+"palavras_repetidas", float64(repetidas(pedNat, pedOCR, pedacosMedidor(v.saida))))
		r.somar(v.prefixo+"bytes", float64(len(v.saida)))
		r.somar(v.prefixo+"fichas_nativas_perdidas", float64(perdidos(fichNat, fichasDoTexto(emNFC(v.saida)))))
	}
	perd, dig := ocrCheioPerdidas(ocrCheio, nativo, saida)
	r.somar("mascara.ocr_cheio_perdidas", float64(perd))
	r.somar("mascara.ocr_cheio_perdidas_digito", float64(dig))
	if perd > 0 {
		r.somar("mascara.ocr_cheio_paginas_afetadas", 1)
	}
	if em.SemMascara != "" {
		chave := "perdidas_sem_mascara"
		if em.SemMascara == razaoErroBloco {
			chave = "perdidas_erro_bloco"
		}
		somarPerda(r, chave, perd, dig)
		return
	}
	somarPerda(r, "perdidas_sob_mascara", perdas.sob, perdas.sobDig)
	somarPerda(r, "perdidas_fora_mascara", perdas.fora, perdas.foraDig)
	somarPerda(r, "descontadas_par_sob_mascara", perdas.descSob, perdas.descSobDig)
	somarPerda(r, "descontadas_par_fora_mascara", perdas.descFora, perdas.descForaDig)
}

// contarEscuros: pixels abaixo de 128 na imagem (para os testes).
func contarEscuros(im imagemPGM) int {
	n := 0
	for _, b := range im.pix {
		if b < 128 {
			n++
		}
	}
	return n
}
