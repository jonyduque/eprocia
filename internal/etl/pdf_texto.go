package etl

import (
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/dslipak/pdf"
)

// Limiares do extrator posicional.
const (
	// larguraGlifoEm estima a largura de um glifo, em frações do tamanho da
	// fonte, quando a fonte não traz /Widths (as 14 padrão sem /Widths e as
	// compostas). O plano dava 0,5; calibrado para 0,4, que fica dentro da
	// faixa [0,334; 0,447] em que passam "R$1.234 OK" (glifos a 7 pt, Helvetica
	// 12) e palavras em minúscula posicionadas uma a uma ("estimativa" + espaço
	// = 57,3 pt). Abaixo da média das maiúsculas (~0,67), então maiúsculas
	// posicionadas letra a letra por Td numa fonte sem /Widths podem ganhar
	// espaço falso.
	larguraGlifoEm = 0.4
	// espacoTJMilesimos: deslocamento acumulado num TJ, em milésimos de em, a
	// partir do qual (≤) dois trechos são palavras distintas.
	espacoTJMilesimos = -200
	// espacoPosicaoEm: folga horizontal, em frações do tamanho da fonte, além do
	// fim estimado do trecho anterior que conta como espaço entre palavras.
	espacoPosicaoEm = 0.25
	// mesmaLinhaEm: diferença vertical, em frações do tamanho, dentro da mesma linha.
	mesmaLinhaEm = 0.5
)

// matriz é uma matriz afim do PDF [a b c d e f] (vetor-linha: p' = p × M).
type matriz [6]float64

var identidade = matriz{1, 0, 0, 1, 0, 0}

// vezes devolve m × n.
func (m matriz) vezes(n matriz) matriz {
	return matriz{
		m[0]*n[0] + m[1]*n[2],
		m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2],
		m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4],
		m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

func translacao(tx, ty float64) matriz { return matriz{1, 0, 0, 1, tx, ty} }

// matrizDe lê uma matriz [a b c d e f]. Devolve false quando não são 6
// números (quem chama a trata como ausente).
func matrizDe(v pdf.Value) (matriz, bool) {
	var m matriz
	if v.Kind() != pdf.Array || v.Len() != len(m) {
		return m, false
	}
	for i := range m {
		e := v.Index(i)
		if e.Kind() != pdf.Integer && e.Kind() != pdf.Real {
			return m, false
		}
		m[i] = e.Float64()
	}
	return m, true
}

func matrizDosArgs(args []pdf.Value) matriz {
	var m matriz
	for i := range m {
		m[i] = args[i].Float64()
	}
	return m
}

// fonteTexto é o que o extrator usa de uma fonte: o decodificador e, se a
// fonte trouxer /Widths, as larguras dos códigos em milésimos de em.
type fonteTexto struct {
	enc      pdf.TextEncoding
	larguras []float64
	primeiro int
}

// carregarFonte valida os streams que Encoder() interpreta antes de chamá-lo:
// a biblioteca lê o /ToUnicode com o mesmo lexer que gira para sempre num
// stream ilegível. Com /ToUnicode ou /Encoding ilegível, a fonte é decodificada
// como sem ToUnicode (pdfDocEncoding, o Encoder de uma fonte vazia).
func carregarFonte(f pdf.Font) *fonteTexto {
	ft := &fonteTexto{larguras: f.Widths(), primeiro: f.FirstChar()}
	if fonteLegivel(f) {
		ft.enc = f.Encoder()
	} else {
		ft.enc = pdf.Font{}.Encoder()
	}
	return ft
}

// fonteLegivel diz se o /ToUnicode e o /Encoding da fonte, quando são
// streams, podem ser lidos por inteiro.
func fonteLegivel(f pdf.Font) bool {
	for _, chave := range []string{"ToUnicode", "Encoding"} {
		if v := f.V.Key(chave); v.Kind() == pdf.Stream && lerStream(v) != nil {
			return false
		}
	}
	return true
}

// largura devolve a largura de um trecho em frações do tamanho da fonte: a
// soma de /Widths dos códigos crus, se a fonte as tiver; senão, a estimativa
// por runa decodificada. Um código fora de /Widths (ou com largura 0) usa a
// estimativa.
func (f *fonteTexto) largura(cru, texto string) float64 {
	if len(f.larguras) == 0 {
		return float64(utf8.RuneCountInString(texto)) * larguraGlifoEm
	}
	var soma float64
	for i := 0; i < len(cru); i++ {
		if j := int(cru[i]) - f.primeiro; j >= 0 && j < len(f.larguras) && f.larguras[j] > 0 {
			soma += f.larguras[j] / 1000
		} else {
			soma += larguraGlifoEm
		}
	}
	return soma
}

// streamMaximo limita o stream descomprimido que lerStream aceita guardar em
// memória: um conteúdo de página real tem poucos MB, e uma bomba de
// descompressão vira página sem texto nativo.
const streamMaximo = 64 << 20

// Tetos por página, para que um PDF montado de propósito não faça uma página
// ler sem fim: o limite de streamMaximo vale para cada stream, e estes valem
// para a soma. São variáveis só para os testes poderem baixá-los.
var (
	// paginaBytesMaximo: soma dos streams do /Contents da página, descomprimidos.
	paginaBytesMaximo = 64 << 20
	// formBytesMaxPorPagina: soma dos streams de Form lidos na página,
	// descomprimidos, contando cada chamada (o mesmo Form chamado 100 vezes
	// conta 100 vezes).
	formBytesMaxPorPagina = 64 << 20
	// trechosMaxPorPagina: trechos de texto guardados por página (da página e
	// dos Forms). Uma página real tem poucos milhares.
	trechosMaxPorPagina = 200_000
)

// errStreamGrande: o stream passou do limite pedido a lerStreamAte.
var errStreamGrande = errors.New("stream acima do limite")

// lerStream lê o stream por inteiro e devolve o erro de leitura, se houver,
// ou um erro quando o lexer da biblioteca giraria para sempre nele (dicionário,
// array ou string sem fecho; veja pdf_lexer.go).
func lerStream(v pdf.Value) error {
	_, err := lerStreamAte(v, streamMaximo)
	return err
}

// lerStreamAte é lerStream com o limite dado (no máximo streamMaximo) e devolve
// também quantos bytes descomprimidos leu, mesmo com erro.
func lerStreamAte(v pdf.Value, limite int) (int, error) {
	rc := v.Reader()
	defer rc.Close()
	dados, err := io.ReadAll(io.LimitReader(rc, int64(limite)+1))
	if err != nil {
		return len(dados), err
	}
	if len(dados) > limite {
		return len(dados), fmt.Errorf("%w (%d MiB)", errStreamGrande, limite>>20)
	}
	if !lexerTermina(dados) {
		return len(dados), errors.New("dicionário, array ou string sem fecho")
	}
	return len(dados), nil
}

// trecho é um pedaço de texto mostrado por um Tj ou por uma string de TJ, em
// coordenadas do usuário.
type trecho struct {
	texto      string
	x, y, fimX float64
	tamanho    float64
	espacoTJ   bool // o TJ pede espaço antes deste trecho (regra a)
	deForm     bool // mostrado dentro de um Form XObject
	// horizontal: sem giro, espelho nem inclinação (tm × ctm diagonal e
	// positiva); invisivel: modo de renderização 3 ou 7. Só a RBc os lê.
	horizontal, invisivel bool
}

// Limites da interpretação de Form XObjects.
const (
	// formMaxProfundidade: o Form chamado pela página está na profundidade 1;
	// um Do que levaria além desta é ignorado.
	formMaxProfundidade = 4
	// formMaxPorPagina: Forms interpretados por página, contando os aninhados.
	formMaxPorPagina = 256
)

// motivoFormIgnorado diz por que um Form chamado por Do não foi interpretado.
type motivoFormIgnorado int

const (
	formIgnoradoStreamIlegivel motivoFormIgnorado = iota
	formIgnoradoProfundidade
	formIgnoradoLimite
	formIgnoradoPanico
	numMotivosForm
)

// String devolve o texto fixo do motivo, para a linha de log.
func (m motivoFormIgnorado) String() string {
	switch m {
	case formIgnoradoStreamIlegivel:
		return "stream ilegível"
	case formIgnoradoProfundidade:
		return "profundidade"
	case formIgnoradoLimite:
		return "limite por página"
	case formIgnoradoPanico:
		return "pânico"
	}
	return "desconhecido"
}

// passadaPagina é o que uma passada pelos operadores da página produz.
type passadaPagina struct {
	trechos     []trecho         // da página e dos Forms, em coordenadas da página
	trechosForm int              // quantos vieram de Form, depois das proteções
	imagens     []imagemColocada // da página e dos Forms, no máximo imagensMaxPorPagina
	mediaBox    caixa
	temMediaBox bool
	// formsIgnorados conta os Forms não interpretados, por motivo. Form em
	// camada opcional (/OC) não entra: é regra, não falha.
	formsIgnorados [numMotivosForm]int
	// opsTexto conta as operações de mostrar texto vistas, Forms incluídos,
	// mesmo as que não viraram trecho.
	opsTexto int
}

// estadoForm é a parte do interpretador que um Form salva antes e restaura
// depois, como num q … Q.
type estadoForm struct {
	ctm          matriz
	modoTexto    int             // operador Tr; 3 e 7 não pintam o texto
	pilha        []estadoGrafico // q … Q
	tm, tlm      matriz
	fonte        *fonteTexto
	tfs, leading float64
	marcado      []bool // pilha de BDC/BMC: true quando o trecho é /OC
	profundidade int    // 0 na página, 1 no Form chamado por ela...
	recursos     pdf.Value
	fontes       map[string]*fonteTexto // cache de fontes do escopo de recursos
}

// estadoGrafico é o que q salva e Q restaura.
type estadoGrafico struct {
	ctm       matriz
	modoTexto int
}

// interpretador percorre os operadores da página e dos Forms que ela chama.
type interpretador struct {
	estadoForm
	trechos        []trecho
	imagens        []imagemColocada
	formsVistos    int
	bytesForms     int // descomprimidos, somados sobre os Forms lidos
	formsIgnorados [numMotivosForm]int
	opsTexto       int
}

// fonteDe devolve a fonte do escopo de recursos atual, carregada uma vez.
func (it *interpretador) fonteDe(nome string) *fonteTexto {
	if f, ok := it.fontes[nome]; ok {
		return f
	}
	f := carregarFonte(pdf.Font{V: it.recursos.Key("Font").Key(nome)})
	it.fontes[nome] = f
	return f
}

// emOC diz se o operador atual está dentro de um trecho /OC … BDC … EMC.
func (it *interpretador) emOC() bool {
	for _, oc := range it.marcado {
		if oc {
			return true
		}
	}
	return false
}

func (it *interpretador) td(tx, ty float64) {
	it.tlm = translacao(tx, ty).vezes(it.tlm)
	it.tm = it.tlm
}

func (it *interpretador) proximaLinha() { it.td(0, -it.leading) }

// mostrar decodifica s, registra o trecho na posição atual e avança a matriz
// de texto pela largura do trecho (real ou estimada). Dentro de um Form, o
// texto de um trecho /OC não é registrado.
func (it *interpretador) mostrar(s string, espacoTJ bool) {
	it.opsTexto++
	texto := it.fonte.enc.Decode(s)
	m := it.tm.vezes(it.ctm)
	tamanho := it.tfs * math.Hypot(m[2], m[3])
	x, y := m[4], m[5]
	it.tm = translacao(it.fonte.largura(s, texto)*it.tfs, 0).vezes(it.tm)
	if texto == "" || (it.profundidade > 0 && it.emOC()) || len(it.trechos) >= trechosMaxPorPagina {
		return
	}
	horizontal := m[0] > 0 && m[3] > 0 && math.Abs(m[1]) <= 0.001*math.Abs(m[0]) && math.Abs(m[2]) <= 0.001*math.Abs(m[3])
	invisivel := it.modoTexto == 3 || it.modoTexto == 7
	it.trechos = append(it.trechos, trecho{texto: texto, x: x, y: y, fimX: it.tm.vezes(it.ctm)[4], tamanho: tamanho, espacoTJ: espacoTJ, deForm: it.profundidade > 0,
		horizontal: horizontal, invisivel: invisivel})
}

// operador trata um operador do stream de conteúdo.
func (it *interpretador) operador(stk *pdf.Stack, op string) {
	n := stk.Len()
	args := make([]pdf.Value, n)
	for i := n - 1; i >= 0; i-- {
		args[i] = stk.Pop()
	}
	switch op {
	case "q":
		it.pilha = append(it.pilha, estadoGrafico{it.ctm, it.modoTexto})
	case "Q":
		if len(it.pilha) > 0 {
			e := it.pilha[len(it.pilha)-1]
			it.ctm, it.modoTexto = e.ctm, e.modoTexto
			it.pilha = it.pilha[:len(it.pilha)-1]
		}
	case "Tr":
		// Só marca os trechos seguintes; não muda o texto nem as métricas.
		if n == 1 && args[0].Kind() == pdf.Integer {
			it.modoTexto = int(args[0].Int64())
		}
	case "cm":
		if n == 6 {
			it.ctm = matrizDosArgs(args).vezes(it.ctm)
		}
	case "BT":
		it.tm, it.tlm = identidade, identidade
	case "Tf":
		if n == 2 {
			it.fonte = it.fonteDe(args[0].Name())
			it.tfs = args[1].Float64()
		}
	case "TL":
		if n == 1 {
			it.leading = args[0].Float64()
		}
	case "Td":
		if n == 2 {
			it.td(args[0].Float64(), args[1].Float64())
		}
	case "TD":
		if n == 2 {
			it.leading = -args[1].Float64()
			it.td(args[0].Float64(), args[1].Float64())
		}
	case "Tm":
		if n == 6 {
			it.tm = matrizDosArgs(args)
			it.tlm = it.tm
		}
	case "T*":
		it.proximaLinha()
	case "'":
		if n == 1 {
			it.proximaLinha()
			it.mostrar(args[0].RawString(), false)
		}
	case "\"":
		if n == 3 {
			it.proximaLinha()
			it.mostrar(args[2].RawString(), false)
		}
	case "Tj":
		if n == 1 {
			it.mostrar(args[0].RawString(), false)
		}
	case "TJ":
		if n != 1 {
			return
		}
		v := args[0]
		var acumulado float64
		houveTrecho := false
		for i := 0; i < v.Len(); i++ {
			x := v.Index(i)
			switch x.Kind() {
			case pdf.String:
				it.mostrar(x.RawString(), houveTrecho && acumulado <= espacoTJMilesimos)
				houveTrecho, acumulado = true, 0
			case pdf.Integer, pdf.Real:
				acumulado += x.Float64()
				it.tm = translacao(-x.Float64()/1000*it.tfs, 0).vezes(it.tm)
			}
		}
	case "BDC":
		it.marcado = append(it.marcado, n == 2 && args[0].Name() == "OC")
	case "BMC":
		it.marcado = append(it.marcado, false)
	case "EMC":
		if len(it.marcado) > 0 {
			it.marcado = it.marcado[:len(it.marcado)-1]
		}
	case "Do":
		if n == 1 {
			it.fazerDo(args[0].Name())
		}
	case "ID":
		// A biblioteca entrega o dicionário da imagem inline (BI … ID) como
		// pares nome-valor antes do ID; os dados até o EI viram operadores
		// que ninguém trata.
		var w, h pdf.Value
		for i := 0; i+1 < n; i += 2 {
			switch args[i].Name() {
			case "W", "Width":
				w = args[i+1]
			case "H", "Height":
				h = args[i+1]
			}
		}
		it.registrarImagem(w, h)
	}
}

// pixels lê /Width ou /Height: um inteiro positivo, ou 0.
func pixels(v pdf.Value) int {
	if v.Kind() != pdf.Integer || v.Int64() <= 0 || v.Int64() > math.MaxInt32 {
		return 0
	}
	return int(v.Int64())
}

// registrarImagem guarda a imagem pintada agora, com a CTM atual, quando ela é
// útil. Imagem inútil (pequena, de baixa resolução, CTM singular) não entra nem
// conta para imagensMaxPorPagina; imagem em trecho /OC também não entra.
func (it *interpretador) registrarImagem(w, h pdf.Value) {
	if it.emOC() || len(it.imagens) >= imagensMaxPorPagina {
		return
	}
	im := imagemColocada{ctm: it.ctm, largPx: pixels(w), altPx: pixels(h)}
	if !im.util() {
		return
	}
	it.imagens = append(it.imagens, im)
}

// fazerDo interpreta o XObject nome quando é um Form e registra a imagem
// quando é uma imagem. Nome que não existe nos recursos, XObject em camada
// opcional e Do dentro de um trecho /OC não fazem nada.
func (it *interpretador) fazerDo(nome string) {
	if it.emOC() {
		return
	}
	xo, form := it.resolverXObject(nome)
	if !form {
		return
	}
	if it.profundidade >= formMaxProfundidade {
		it.formsIgnorados[formIgnoradoProfundidade]++
		return
	}
	if it.formsVistos >= formMaxPorPagina || it.bytesForms >= formBytesMaxPorPagina {
		it.formsIgnorados[formIgnoradoLimite]++
		return
	}
	// Conta antes de ler o stream: o limite também segura uma página que
	// chama milhares de vezes um Form ilegível.
	it.formsVistos++
	it.rodarForm(xo)
}

// resolverXObject resolve o XObject nome e registra a imagem quando ele é uma.
// Devolve o XObject e true quando é um Form visível, a interpretar. A
// biblioteca resolve os objetos sob demanda e entra em pânico quando a tabela
// de objetos aponta para outro objeto; o pânico conta como XObject
// inexistente: o Do não faz nada e a página segue, sem log (não se sabe se
// era um Form).
func (it *interpretador) resolverXObject(nome string) (xo pdf.Value, form bool) {
	nImagens := len(it.imagens)
	defer func() {
		if recover() != nil {
			it.imagens = it.imagens[:nImagens]
			xo, form = pdf.Value{}, false
		}
	}()
	xo = it.recursos.Key("XObject").Key(nome)
	if xo.Key("Subtype").Name() == "Image" {
		if xo.Key("OC").IsNull() {
			it.registrarImagem(xo.Key("Width"), xo.Key("Height"))
		}
		return pdf.Value{}, false
	}
	if xo.Kind() != pdf.Stream || xo.Key("Subtype").Name() != "Form" || !xo.Key("OC").IsNull() {
		return pdf.Value{}, false
	}
	return xo, true
}

// rodarForm interpreta o stream do Form com o estado salvo antes e restaurado
// depois, mesmo se a interpretação parar no meio. Um pânico descarta os
// trechos e as imagens do Form (e dos que ele chamou) e a página segue.
func (it *interpretador) rodarForm(xo pdf.Value) {
	salvo := it.estadoForm
	inicio := len(it.trechos)
	nImagens := len(it.imagens)
	defer func() {
		if r := recover(); r != nil {
			it.trechos = it.trechos[:inicio]
			it.imagens = it.imagens[:nImagens]
			it.formsIgnorados[formIgnoradoPanico]++
		}
		it.estadoForm = salvo
	}()
	// O lexer da biblioteca gira para sempre num stream ilegível; um filtro
	// não suportado entra em pânico já aqui. O que foi lido gasta o teto de
	// bytes da página, legível ou não.
	restante := formBytesMaxPorPagina - it.bytesForms
	n, err := lerStreamAte(xo, min(streamMaximo, restante))
	it.bytesForms += n
	if err != nil {
		if errors.Is(err, errStreamGrande) && restante < streamMaximo {
			it.bytesForms = formBytesMaxPorPagina
			it.formsIgnorados[formIgnoradoLimite]++
			return
		}
		it.formsIgnorados[formIgnoradoStreamIlegivel]++
		return
	}
	if mf, ok := matrizDe(xo.Key("Matrix")); ok {
		it.ctm = mf.vezes(it.ctm)
	}
	if r := xo.Key("Resources"); r.Kind() == pdf.Dict {
		it.recursos = r
		it.fontes = map[string]*fonteTexto{}
	}
	it.pilha = nil
	it.marcado = nil
	it.profundidade++
	pdf.Interpret(xo, it.operador)
}

// mediaBoxSeguro é mediaBoxDe com o pânico da biblioteca (objeto que a tabela
// aponta para outro) tratado como página sem MediaBox: as métricas ficam
// inválidas e a página fica no texto nativo.
func mediaBoxSeguro(page pdf.Page) (c caixa, ok bool) {
	defer func() {
		if recover() != nil {
			c, ok = caixa{}, false
		}
	}()
	return mediaBoxDe(page)
}

// interpretarPagina lê os operadores de texto do /Contents da página e dos
// Forms que ele chama. Os trechos de Form passam por duas proteções: o que
// começa fora do MediaBox é descartado (sem MediaBox legível, entra) e o
// mesmo texto na mesma posição, arredondada a 0,5 pt, conta uma vez. Os
// trechos do /Contents da página saem como sempre saíram.
//
// O chamador garante que /Contents é um stream ou um array de streams legíveis
// (o lexer da biblioteca gira para sempre num stream ilegível) e recupera os
// pânicos de fora dos Forms.
func interpretarPagina(page pdf.Page) (passadaPagina, error) {
	contents := page.V.Key("Contents")
	streams := []pdf.Value{contents}
	if contents.Kind() == pdf.Array {
		streams = streams[:0]
		for i := 0; i < contents.Len(); i++ {
			streams = append(streams, contents.Index(i))
		}
	}

	it := &interpretador{
		ctm:      identidade,
		tm:       identidade,
		tlm:      identidade,
		fonte:    carregarFonte(pdf.Font{}),
		recursos: page.Resources(),
		fontes:   map[string]*fonteTexto{},
	}
	for _, strm := range streams {
		pdf.Interpret(strm, it.operador)
	}

	p := passadaPagina{formsIgnorados: it.formsIgnorados, imagens: it.imagens, opsTexto: it.opsTexto}
	p.mediaBox, p.temMediaBox = mediaBoxSeguro(page)
	type chave struct {
		texto string
		x, y  float64
	}
	vistos := map[chave]bool{}
	p.trechos = it.trechos[:0]
	for _, tr := range it.trechos {
		if tr.deForm {
			if p.temMediaBox && !p.mediaBox.contem(tr.x, tr.y) {
				continue
			}
			k := chave{tr.texto, math.Round(tr.x * 2), math.Round(tr.y * 2)}
			if vistos[k] {
				continue
			}
			vistos[k] = true
			p.trechosForm++
		}
		p.trechos = append(p.trechos, tr)
	}
	return p, nil
}

// extrairTextoPosicional lê os operadores de texto da página (e dos Forms que
// ela chama) e monta as linhas pela posição dos glifos: uma linha por Y, do
// topo para baixo, e trechos ordenados por X, separados por espaço só quando a
// distância entre eles o indica. Junta assim as letras de PDFs com kerning
// ("C O N T E S T A").
//
// O chamador garante que /Contents é um stream ou um array de streams legíveis
// (o lexer da biblioteca gira para sempre num stream ilegível) e recupera pânicos.
func extrairTextoPosicional(page pdf.Page) (string, error) {
	texto, _, err := extrairNativo(page)
	return texto, err
}

// extrairNativo é extrairTextoPosicional mais as métricas da estrutura da
// página, tiradas da mesma passada. Pede ao chamador as mesmas garantias.
func extrairNativo(page pdf.Page) (string, metricasPagina, error) {
	texto, m, _, err := extrairNativoContando(page)
	return texto, m, err
}

// extrairNativoContando é extrairNativo mais quantas operações de mostrar
// texto a passada viu.
func extrairNativoContando(page pdf.Page) (string, metricasPagina, int, error) {
	p, err := interpretarPagina(page)
	if err != nil {
		return "", metricasPagina{}, 0, err
	}
	m := p.metricas()
	t, ok := topoImagens(p.imagens, p.mediaBox)
	if !ok || !m.valida {
		// Sem imagem útil ou sem página válida, nenhuma linha conta e não
		// há geometria.
		texto, n := montarEContar(p.trechos, math.Inf(1))
		m.linhasAcima = n
		return texto, m, p.opsTexto, nil
	}
	texto, n, linhas := montarComPosicao(p.trechos, t)
	m.linhasAcima = n
	m.geo = novaGeometria(page, p.mediaBox, linhas)
	return texto, m, p.opsTexto, nil
}

// montarLinhas agrupa os trechos por Y, do maior para o menor, e junta cada
// linha em ordem de X. Ordena trechos no lugar.
func montarLinhas(trechos []trecho) string {
	texto, _ := montarEContar(trechos, math.Inf(1))
	return texto
}

// montarEContar é montarLinhas que também conta, das linhas emitidas, as de
// linha de base em y >= topo. Ordena trechos no lugar.
func montarEContar(trechos []trecho, topo float64) (string, int) {
	return montar(trechos, topo, nil)
}

// montarComPosicao é montarEContar que também devolve a posição de cada linha
// emitida (as linhas em branco, que não são emitidas, também não entram).
// Ordena trechos no lugar.
func montarComPosicao(trechos []trecho, topo float64) (string, int, []linhaNativaPos) {
	var linhas []linhaNativaPos
	texto, n := montar(trechos, topo, &linhas)
	return texto, n, linhas
}

// montar é montarEContar com a posição das linhas acrescentada a pos, quando
// pos não é nil.
func montar(trechos []trecho, topo float64, pos *[]linhaNativaPos) (string, int) {
	var sb strings.Builder
	n := 0
	paraCadaLinha(trechos, func(y float64, linha string, trs []trecho) {
		if strings.TrimSpace(linha) == "" {
			return
		}
		sb.WriteString(linha)
		sb.WriteString("\n")
		if y >= topo {
			n++
		}
		if pos == nil {
			return
		}
		l := linhaNativaPos{texto: linha, x0: math.Inf(1), x1: math.Inf(-1), y: y, elegivel: true}
		for _, tr := range trs {
			l.x0, l.x1, l.tam = min(l.x0, tr.x), max(l.x1, tr.fimX), max(l.tam, tr.tamanho)
			l.elegivel = l.elegivel && tr.horizontal && !tr.invisivel
		}
		*pos = append(*pos, l)
	})
	return sb.String(), n
}

// paraCadaLinha agrupa os trechos por Y, do maior para o menor, junta cada
// linha em ordem de X e chama f com a linha de base (o Y do trecho mais alto
// da linha), o texto montado, vazio ou não, e os trechos da linha em ordem de
// X. Ordena trechos no lugar.
func paraCadaLinha(trechos []trecho, f func(y float64, linha string, trechos []trecho)) {
	sort.SliceStable(trechos, func(i, j int) bool { return trechos[i].y > trechos[j].y })

	for ini := 0; ini < len(trechos); {
		fim := ini + 1
		for fim < len(trechos) && math.Abs(trechos[ini].y-trechos[fim].y) < mesmaLinhaEm*trechos[ini].tamanho {
			fim++
		}
		y := trechos[ini].y
		linha := trechos[ini:fim]
		ini = fim

		sort.SliceStable(linha, func(i, j int) bool { return linha[i].x < linha[j].x })
		var lb strings.Builder
		for i, tr := range linha {
			if i > 0 {
				ant := linha[i-1]
				afastado := tr.x > ant.fimX+espacoPosicaoEm*ant.tamanho
				if (tr.espacoTJ || afastado) && !strings.HasSuffix(lb.String(), " ") && !strings.HasPrefix(tr.texto, " ") {
					lb.WriteByte(' ')
				}
			}
			lb.WriteString(tr.texto)
		}
		f(y, lb.String(), linha)
	}
}
