package etl

import (
	"math"
	"strings"
	"unicode"

	"eprocia/internal/ocr"
)

// RBc: junção posicional conservadora do OCR com o texto nativo (spec
// docs/superpowers/specs/2026-12-01-rbc-juncao-posicional-design.md). O campo
// de uma linha nativa (as palavras do OCR na faixa dela) sai do OCR e a linha
// nativa entra no lugar, quando cada pedaço do campo tem um par na linha. O
// resto da página segue a R100m.

// Faixa de cada linha nativa (3.4); só mudam com nova medição.
const (
	rbcFaixaAbaixo = 0.25 // abaixo da linha de base, em tamanhos de fonte
	rbcFaixaAcima  = 0.85 // acima da linha de base
	rbcFolgaX      = 0.5  // antes de x0 e depois de x1
	rbcAlturaMax   = 2.5  // altura máxima da caixa da palavra
)

type razaoQueda int

const (
	quedaNenhuma razaoQueda = iota // a RBc avaliou a página (trocou ou não)
	quedaSemCaixas
	quedaSemGeo
	quedaRotacao
	quedaUserUnit
	quedaCaixaNaoReconhecida
	quedaNativasDesalinhadas
	quedaOCRDesalinhado
)

type resultadoRBc struct {
	saida         string
	queda         razaoQueda
	trocadas      []int    // índices em linhasNativas(nativo), crescentes; nil sem troca
	inseridas     []int    // índices das linhas inseridas na saída, crescentes
	presenteR100m []bool   // presencaR100m sobre o texto original do OCR
	pares         []parRBc // um por pedaço do OCR tirado; nil sem troca
}

// juntarPosicional devolve a saída da RBc para a página.
func juntarPosicional(ocrText, nativo string, linhasAcima int, geo *geometriaNativa, caixas *ocr.CaixasPagina) string {
	return juntarPosicionalDetalhado(ocrText, nativo, linhasAcima, geo, caixas).saida
}

// linhaTSV é uma linha do tsv: as palavras seguidas com a mesma chave (bloco,
// parágrafo, linha), de inicio a fim-1 em caixas.Palavras; ocr é o índice da
// linha correspondente em linhasDoOCR.
type linhaTSV struct {
	inicio, fim, ocr int
}

// campoRBc: as palavras de inicio a fim-1 de caixas.Palavras, todas numa
// linha do tsv, atribuídas à linha nativa nat.
type campoRBc struct {
	nat, inicio, fim int
	pares            []parRBc
}

// juntarPosicionalDetalhado é juntarPosicional com o que a medição conta.
func juntarPosicionalDetalhado(ocrText, nativo string, linhasAcima int, geo *geometriaNativa, caixas *ocr.CaixasPagina) resultadoRBc {
	nat := linhasNativas(nativo)
	natNFC := make([]string, len(nat))
	for i, l := range nat {
		natNFC[i] = emNFC(l)
	}
	presR := presencaR100m(natNFC, emNFC(ocrText))
	queda := func(r razaoQueda) resultadoRBc {
		res := resultadoRBc{saida: juntarOCRComNativo(ocrText, nativo, linhasAcima), queda: r, presenteR100m: presR}
		for i, p := range presR {
			if !p {
				res.inseridas = append(res.inseridas, i)
			}
		}
		return res
	}

	// Pré-condições (3.2).
	if caixas == nil {
		return queda(quedaSemCaixas)
	}
	if geo == nil {
		return queda(quedaSemGeo)
	}
	if geo.rotacao != 0 {
		return queda(quedaRotacao) // inclui o -1 (não inteiro ou não múltiplo de 90)
	}
	if geo.userUnit != 1 {
		return queda(quedaUserUnit)
	}
	if caixas.Largura <= 0 || caixas.Altura <= 0 {
		return queda(quedaCaixaNaoReconhecida)
	}
	b, ok := caixaRenderizada(geo, caixas.Largura, caixas.Altura)
	if !ok {
		return queda(quedaCaixaNaoReconhecida)
	}
	if len(geo.linhas) != len(nat) {
		return queda(quedaNativasDesalinhadas)
	}
	for i, l := range geo.linhas {
		if strings.TrimSpace(l.texto) != nat[i] {
			return queda(quedaNativasDesalinhadas)
		}
	}
	linhasOCR := linhasDoOCR(ocrText)
	tsv, ok := alinharTSV(linhasOCR, caixas.Palavras)
	if !ok {
		return queda(quedaOCRDesalinhado)
	}

	// Atribuição (3.3 a 3.5): dono[w] é a linha nativa da palavra w, ou -1.
	dono := atribuirPalavras(caixas, b, geo.linhas)

	// Campos (3.6).
	var campos []campoRBc
	trocada := make([]bool, len(nat))
	for i := range nat {
		if c, ok := campoDaLinha(i, nat[i], dono, tsv, caixas.Palavras); ok {
			campos = append(campos, c)
			trocada[i] = true
		}
	}
	if len(campos) == 0 {
		return queda(quedaNenhuma)
	}

	// Troca (3.9.1): campos já em ordem de linha nativa; por linha do OCR,
	// na ordem da posição.
	porInicio := make(map[int]campoRBc, len(campos))
	for _, c := range campos {
		porInicio[c.inicio] = c
	}
	linhas := append([]string(nil), linhasOCR...)
	for _, t := range tsv {
		mudou := false
		for w := t.inicio; w < t.fim; w++ {
			if _, ok := porInicio[w]; ok {
				mudou = true
				break
			}
		}
		if !mudou {
			continue
		}
		palavras := strings.Fields(linhasOCR[t.ocr])
		var nova []string
		for w := t.inicio; w < t.fim; {
			if c, ok := porInicio[w]; ok {
				nova = append(nova, nat[c.nat])
				w = c.fim
				continue
			}
			nova = append(nova, palavras[w-t.inicio])
			w++
		}
		linhas[t.ocr] = strings.Join(nova, " ")
	}
	fimEspaco := ocrText[len(strings.TrimRightFunc(ocrText, unicode.IsSpace)):]
	trocado := strings.Join(linhas, "\n") + fimEspaco

	saida, presente := juntarComTrocadas(trocado, nativo, linhasAcima, trocada, presR)
	res := resultadoRBc{saida: saida, queda: quedaNenhuma, presenteR100m: presR}
	for _, c := range campos {
		res.trocadas = append(res.trocadas, c.nat)
		for _, p := range c.pares {
			p.linha = c.nat
			res.pares = append(res.pares, p)
		}
	}
	for i := range nat {
		if !trocada[i] && !presente[i] {
			res.inseridas = append(res.inseridas, i)
		}
	}
	return res
}

// alinharTSV casa as linhas do tsv (palavras seguidas com a mesma chave, na
// ordem do arquivo) com as linhas não vazias do OCR, uma a uma (pré-condição
// 6): mesma quantidade e strings.Fields da linha do OCR igual aos textos das
// palavras da linha do tsv. false se algo difere.
func alinharTSV(linhasOCR []string, palavras []ocr.PalavraOCR) ([]linhaTSV, bool) {
	var tsv []linhaTSV
	for w := 0; w < len(palavras); {
		fim := w + 1
		for fim < len(palavras) && mesmaLinhaTSV(palavras[w], palavras[fim]) {
			fim++
		}
		tsv = append(tsv, linhaTSV{inicio: w, fim: fim})
		w = fim
	}
	g := 0
	for k, l := range linhasOCR {
		campos := strings.Fields(l)
		if len(campos) == 0 {
			continue
		}
		if g >= len(tsv) || tsv[g].fim-tsv[g].inicio != len(campos) {
			return nil, false
		}
		for j, c := range campos {
			if palavras[tsv[g].inicio+j].Texto != c {
				return nil, false
			}
		}
		tsv[g].ocr = k
		g++
	}
	if g != len(tsv) {
		return nil, false
	}
	return tsv, true
}

func mesmaLinhaTSV(a, b ocr.PalavraOCR) bool {
	return a.Bloco == b.Bloco && a.Paragrafo == b.Paragrafo && a.Linha == b.Linha
}

// finito diz se todos os números são finitos.
func finito(v ...float64) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

// atribuirPalavras leva cada palavra do tsv, convertida para pontos na caixa
// renderizada b (3.3), à linha nativa elegível com o centro dela na faixa e a
// altura até rbcAlturaMax·tam (3.4); com várias, a de linha de base mais
// próxima do centro, no empate a de menor índice (3.5). -1: não atribuída.
func atribuirPalavras(caixas *ocr.CaixasPagina, b caixa, linhas []linhaNativaPos) []int {
	sx := (b.x1 - b.x0) / float64(caixas.Largura)
	sy := (b.y1 - b.y0) / float64(caixas.Altura)
	dono := make([]int, len(caixas.Palavras))
	for w, p := range caixas.Palavras {
		x0 := b.x0 + float64(p.Esq)*sx
		x1 := b.x0 + float64(p.Esq+p.Larg)*sx
		yTopo := b.y1 - float64(p.Topo)*sy
		yBase := b.y1 - float64(p.Topo+p.Alt)*sy
		xc, yc, h := (x0+x1)/2, (yTopo+yBase)/2, yTopo-yBase
		dono[w] = -1
		melhor := math.Inf(1)
		for i, l := range linhas {
			if !l.elegivel || !finito(l.x0, l.x1, l.y, l.tam) || l.tam <= 0 {
				continue
			}
			if yc < l.y-rbcFaixaAbaixo*l.tam || yc > l.y+rbcFaixaAcima*l.tam ||
				xc < l.x0-rbcFolgaX*l.tam || xc > l.x1+rbcFolgaX*l.tam ||
				h > rbcAlturaMax*l.tam {
				continue
			}
			if d := math.Abs(yc - l.y); d < melhor {
				dono[w], melhor = i, d
			}
		}
	}
	return dono
}

// campoDaLinha monta o campo da linha nativa i e diz se ele é trocado (3.6):
// não vazio, numa linha do tsv só, contíguo, com ficha e com par para cada
// pedaço.
func campoDaLinha(i int, linha string, dono []int, tsv []linhaTSV, palavras []ocr.PalavraOCR) (campoRBc, bool) {
	inicio, fim, n := -1, -1, 0
	for w, d := range dono {
		if d != i {
			continue
		}
		if inicio < 0 {
			inicio = w
		}
		fim = w + 1
		n++
	}
	if n == 0 || fim-inicio != n {
		return campoRBc{}, false // vazio ou com palavra alheia no meio
	}
	for _, t := range tsv {
		if inicio >= t.inicio && inicio < t.fim {
			if fim > t.fim {
				return campoRBc{}, false // em duas linhas do tsv
			}
			break
		}
	}
	textos := make([]string, 0, n)
	for _, p := range palavras[inicio:fim] {
		textos = append(textos, p.Texto)
	}
	campo := strings.Join(textos, " ")
	if len(fichasDoTexto(emNFC(campo))) == 0 {
		return campoRBc{}, false
	}
	pares, ok := parear(pedacosRBc(campo), pedacosRBc(linha))
	if !ok {
		return campoRBc{}, false
	}
	return campoRBc{nat: i, inicio: inicio, fim: fim, pares: pares}, true
}
