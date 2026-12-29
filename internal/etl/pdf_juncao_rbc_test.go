package etl

import (
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"eprocia/internal/ocr"
)

// a4LargPx e a4AltPx: o tamanho que o pdftoppm dá à MediaBox A4 (a4) a 150 dpi.
const a4LargPx, a4AltPx = 1240, 1754

// tamRBc: tamanho de fonte das linhas e das palavras dos casos, em pontos.
const tamRBc = 10.0

// palT é uma palavra do OCR: x é a borda esquerda e y a linha de base, em
// pontos da página; a caixa vai de y-0,2·tam a y+0,7·tam e tem 0,6·tam de
// largura por runa.
type palT struct {
	texto string
	x, y  float64
	tam   float64
}

// em põe as palavras de texto em sequência a partir de x, na linha de base y,
// com 0,3·tam de espaço entre elas.
func em(x, y float64, texto string) []palT {
	var ps []palT
	for w := range strings.FieldsSeq(texto) {
		ps = append(ps, palT{w, x, y, tamRBc})
		x += 0.6*tamRBc*float64(utf8.RuneCountInString(w)) + 0.3*tamRBc
	}
	return ps
}

// paginaOCRT monta o texto do OCR (uma linha por elemento, as palavras unidas
// por espaço) e as caixas do tsv (bloco 1, parágrafo 1, linha k+1), em pixels
// da página A4 renderizada a 150 dpi.
func paginaOCRT(linhas ...[]palT) (string, *ocr.CaixasPagina) {
	cx := &ocr.CaixasPagina{Largura: a4LargPx, Altura: a4AltPx}
	sx, sy := 595.0/a4LargPx, 842.0/a4AltPx
	txt := make([]string, 0, len(linhas))
	for k, l := range linhas {
		ws := make([]string, 0, len(l))
		for _, p := range l {
			ws = append(ws, p.texto)
			larg := 0.6 * p.tam * float64(utf8.RuneCountInString(p.texto))
			topo := 842 - (p.y + 0.7*p.tam)
			cx.Palavras = append(cx.Palavras, ocr.PalavraOCR{
				Bloco: 1, Paragrafo: 1, Linha: k + 1,
				Esq: int(math.Round(p.x / sx)), Topo: int(math.Round(topo / sy)),
				Larg: int(math.Round(larg / sx)), Alt: int(math.Round(0.9 * p.tam / sy)),
				Texto: p.texto,
			})
		}
		txt = append(txt, strings.Join(ws, " "))
	}
	return strings.Join(txt, "\n"), cx
}

// natT é uma linha nativa: o texto como a extração o monta (pode ter espaço
// nas pontas), x0 e a linha de base em pontos, e o que a tira da troca.
type natT struct {
	texto             string
	x, y              float64
	invisivel, girada bool
}

// geoT monta o texto nativo (as linhas unidas por \n) e a geometria: A4, sem
// CropBox, sem /Rotate, /UserUnit 1, tam 10 e x1 = x0 + 0,6·tam por runa do
// texto sem as pontas.
func geoT(linhas ...natT) (string, *geometriaNativa) {
	g := &geometriaNativa{caixaMedia: a4, userUnit: 1}
	txt := make([]string, 0, len(linhas))
	for _, l := range linhas {
		n := utf8.RuneCountInString(strings.TrimSpace(l.texto))
		g.linhas = append(g.linhas, linhaNativaPos{
			texto: l.texto, x0: l.x, x1: l.x + 0.6*tamRBc*float64(n), y: l.y, tam: tamRBc,
			elegivel: !l.invisivel && !l.girada,
		})
		txt = append(txt, l.texto)
	}
	return strings.Join(txt, "\n"), g
}

// imagemRBc é uma linha do OCR fora de qualquer faixa (o texto da imagem).
var imagemRBc = em(72, 600, "TEXTO DA IMAGEM")

type casoRBc struct {
	nome  string
	ocr   [][]palT
	nat   []natT
	acima int
	r100m string // saída de juntarOCRComNativo, conferida também
	want  string // saída da RBc de 3.6/3.7 (a variante sem opção); "=" quando é a mesma da R100m
	troca []int  // índices (em linhasNativas) trocados por ela
	// comb e combTroca: saída e trocadas da regra combinada (adendo 11, a da
	// produção) quando diferem de want e troca; "" quando são as mesmas.
	comb      string
	combTroca []int
}

// saidaProducao e trocaProducao: o que juntarPosicional deve dar no caso.
func (c casoRBc) saidaProducao() string {
	switch {
	case c.comb != "":
		return c.comb
	case c.want == "=":
		return c.r100m
	}
	return c.want
}

func (c casoRBc) trocaProducao() []int {
	if c.comb != "" {
		return c.combTroca
	}
	return c.troca
}

// casosRBc são os casos 1 a 10 e 12 a 18 da seção 7.3 da spec (o 11 está em
// TestJuntarPosicional_Quedas).
func casosRBc() []casoRBc {
	assinado := natT{texto: "Assinado em 05/11/2025", x: 72, y: 100}
	longo := natT{texto: "Assinado em 05/11/2025 pelo servidor", x: 72, y: 100}
	return []casoRBc{
		{nome: "01 campo idêntico", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 05/11/2025")}, nat: []natT{assinado},
			r100m: "TEXTO DA IMAGEM\nAssinado em 05/11/2025", want: "TEXTO DA IMAGEM\nAssinado em 05/11/2025", troca: []int{0}},
		{nome: "02 data lida errada", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{assinado},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025", want: "TEXTO DA IMAGEM\nAssinado em 05/11/2025", troca: []int{0}},
		{nome: "03a dobra", ocr: [][]palT{imagemRBc, em(72, 100, "Folhas O5 l2 S0")}, nat: []natT{{texto: "Folhas 05 12 50", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nFolhas O5 l2 S0\n\nFolhas 05 12 50", want: "TEXTO DA IMAGEM\nFolhas 05 12 50", troca: []int{0}},
		{nome: "03b dobra e dígito trocado", ocr: [][]palT{imagemRBc, em(72, 100, "Ano 2O25")}, nat: []natT{{texto: "Ano 2026", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nAno 2O25\n\nAno 2026", want: "TEXTO DA IMAGEM\nAno 2026", troca: []int{0}},
		{nome: "03c lo contra 10", ocr: [][]palT{imagemRBc, em(72, 100, "Item lo")}, nat: []natT{{texto: "Item 10", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nItem lo\n\nItem 10", want: "=", comb: "TEXTO DA IMAGEM\nItem 10 lo", combTroca: []int{0}},
		{nome: "03d o contra 0", ocr: [][]palT{imagemRBc, em(72, 100, "Item o")}, nat: []natT{{texto: "Item 0", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nItem o\n\nItem 0", want: "=", comb: "TEXTO DA IMAGEM\nItem 0 o", combTroca: []int{0}},
		{nome: "03e sol contra 501", ocr: [][]palT{imagemRBc, em(72, 100, "Item sol")}, nat: []natT{{texto: "Item 501", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nItem sol\n\nItem 501", want: "=", comb: "TEXTO DA IMAGEM\nItem 501 sol", combTroca: []int{0}},
		{nome: "03f obs contra 085", ocr: [][]palT{imagemRBc, em(72, 100, "Item obs")}, nat: []natT{{texto: "Item 085", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nItem obs\n\nItem 085", want: "=", comb: "TEXTO DA IMAGEM\nItem 085 obs", combTroca: []int{0}},
		// Campo sem ficha (3.6.4): só um pedaço curto sem dígito não troca nada.
		{nome: "03g campo sem ficha", ocr: [][]palT{imagemRBc, em(72, 100, "de")}, nat: []natT{{texto: "de 2025", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nde\n\nde 2025", want: "="},
		{nome: "04 palavra sem par", ocr: [][]palT{imagemRBc, em(72, 100, "FULANO Assinado em 06/11/2025")}, nat: []natT{assinado},
			r100m: "TEXTO DA IMAGEM\nFULANO Assinado em 06/11/2025\n\nAssinado em 05/11/2025", want: "=", comb: "TEXTO DA IMAGEM\nAssinado em 05/11/2025 FULANO", combTroca: []int{0}},
		{nome: "05a campo em duas linhas do tsv", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em"), em(150, 100, "06/11/2025")}, nat: []natT{assinado},
			r100m: "TEXTO DA IMAGEM\nAssinado em\n06/11/2025\n\nAssinado em 05/11/2025", want: "=", comb: "TEXTO DA IMAGEM\nAssinado em 05/11/2025", combTroca: []int{0}},
		{nome: "05b palavra não atribuída no meio", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Assinado"), []palT{{"XYZ", 123, 95, 30}}, em(180, 100, "em 06/11/2025"))}, nat: []natT{longo},
			r100m: "TEXTO DA IMAGEM\nAssinado XYZ em 06/11/2025\n\nAssinado em 05/11/2025 pelo servidor", want: "=", comb: "TEXTO DA IMAGEM\nAssinado em 05/11/2025 pelo servidor XYZ", combTroca: []int{0}},
		{nome: "06a fora da faixa vertical", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Assinado em"), em(140, 115, "06/11/2025"))}, nat: []natT{longo},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025 pelo servidor",
			want:  "TEXTO DA IMAGEM\nAssinado em 05/11/2025 pelo servidor 06/11/2025", troca: []int{0}},
		{nome: "06b alta demais", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Assinado em"), []palT{{"06/11/2025", 140, 95, 30}})}, nat: []natT{longo},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025 pelo servidor",
			want:  "TEXTO DA IMAGEM\nAssinado em 05/11/2025 pelo servidor 06/11/2025", troca: []int{0}},
		{nome: "07 campo no meio da linha", ocr: [][]palT{slices.Concat(em(60, 100, "Fls. 12"), em(150, 100, "assinado em 06/11/2025"), em(400, 100, "por"))},
			nat:   []natT{{texto: "  assinado em 05/11/2025 ", x: 150, y: 100}},
			r100m: "Fls. 12 assinado em 06/11/2025 por\n\nassinado em 05/11/2025", want: "Fls. 12 assinado em 05/11/2025 por", troca: []int{0}},
		{nome: "08 duas linhas nativas numa linha do OCR", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Data: 06/11/2025"), em(300, 100, "Folha l2"))},
			nat:   []natT{{texto: "Data: 05/11/2025", x: 72, y: 100}, {texto: "Folha 12", x: 300, y: 102}},
			r100m: "TEXTO DA IMAGEM\nData: 06/11/2025 Folha l2\n\nData: 05/11/2025\nFolha 12", want: "TEXTO DA IMAGEM\nData: 05/11/2025 Folha 12", troca: []int{0, 1}},
		{nome: "09 linha nativa em NFD", ocr: [][]palT{imagemRBc, em(72, 100, "Peticao 2O25")}, nat: []natT{{texto: norm.NFD.String("Petição 2025"), x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nPeticao 2O25\n\n" + norm.NFD.String("Petição 2025"), want: "TEXTO DA IMAGEM\n" + norm.NFD.String("Petição 2025"), troca: []int{0}},
		{nome: "10 trocada com fichas repetidas na ausente", ocr: [][]palT{imagemRBc, em(72, 100, "Autos 5OO1234 conclusos")},
			nat:   []natT{{texto: "Autos 5001234 conclusos", x: 72, y: 100}, {texto: "Autos 5001234 remetidos", x: 72, y: 80}},
			r100m: "TEXTO DA IMAGEM\nAutos 5OO1234 conclusos\n\nAutos 5001234 conclusos\nAutos 5001234 remetidos",
			want:  "TEXTO DA IMAGEM\nAutos 5001234 conclusos\nAutos 5001234 remetidos", troca: []int{0}},
		{nome: "12a linha invisível", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100, invisivel: true}},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025", want: "="},
		{nome: "12b linha girada", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100, girada: true}},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025", want: "="},
		{nome: "13 inserção induzida", ocr: [][]palT{em(72, 100, "Processo 5001234 assinado")},
			nat:   []natT{{texto: "Processo 5001234 assinado hoje", x: 72, y: 100}, {texto: "Processo 5001234", x: 72, y: 80}},
			r100m: "Processo 5001234 assinado hoje\nProcesso 5001234 assinado", want: "Processo 5001234 assinado hoje\nProcesso 5001234", troca: []int{0}},
		{nome: "14 dígito trocado acima do limite", ocr: [][]palT{imagemRBc, em(72, 100, "Ano 1999")}, nat: []natT{{texto: "Ano 2025", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nAno 1999\n\nAno 2025", want: "=", comb: "TEXTO DA IMAGEM\nAno 2025 1999", combTroca: []int{0}},
		{nome: "15a carimbo pareado", ocr: [][]palT{imagemRBc, em(130, 100, "12/03/2024")}, nat: []natT{{texto: "Data: 12/08/2024", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\n12/03/2024\n\nData: 12/08/2024", want: "TEXTO DA IMAGEM\nData: 12/08/2024", troca: []int{0}},
		{nome: "15b carimbo com palavra a mais", ocr: [][]palT{imagemRBc, {{"Data:", 72, 100, 10}, {"12/03/2024", 105, 100, 10}, {"Cartório", 140, 100, 10}}},
			nat: []natT{{texto: "Data: 12/08/2024", x: 72, y: 100}}, r100m: "TEXTO DA IMAGEM\nData: 12/03/2024 Cartório\n\nData: 12/08/2024", want: "=", comb: "TEXTO DA IMAGEM\nData: 12/08/2024 Cartório", combTroca: []int{0}},
		{nome: "16a nativo coberto, OCR sem par", ocr: [][]palT{em(72, 100, "RECEBIDO")}, nat: []natT{{texto: "Protocolo 2024", x: 72, y: 100}},
			r100m: "RECEBIDO\n\nProtocolo 2024", want: "=", comb: "Protocolo 2024 RECEBIDO", combTroca: []int{0}},
		{nome: "16b nativo coberto, OCR com par", ocr: [][]palT{em(72, 100, "Protocolo 2021")}, nat: []natT{{texto: "Protocolo 2024", x: 72, y: 100}},
			r100m: "Protocolo 2021\n\nProtocolo 2024", want: "Protocolo 2024", troca: []int{0}},
		{nome: "17 linha que a R100m inseria segue inserida", ocr: [][]palT{em(72, 100, "Processo 2O25"), em(72, 600, "Ano 2025")},
			nat:   []natT{{texto: "Processo 2025", x: 72, y: 100}, {texto: "Ano 2025 de", x: 72, y: 80}},
			r100m: "Processo 2O25\nAno 2025 de\nAno 2025", want: "Processo 2025\nAno 2025 de\nAno 2025", troca: []int{0}},
		{nome: "18 pedaço curto a menos, aceito", ocr: [][]palT{em(72, 100, "Prazo de 2O25"), em(72, 600, "Ver plano anexo")},
			nat:   []natT{{texto: "Prazo de 2025", x: 72, y: 100}, {texto: "Ver de plano", x: 72, y: 80}},
			r100m: "Prazo de 2O25\nPrazo de 2025\nVer plano anexo", want: "Prazo de 2025\nVer plano anexo", troca: []int{0}},
	}
}

func TestJuntarPosicional_Casos(t *testing.T) {
	for _, c := range casosRBc() {
		t.Run(c.nome, func(t *testing.T) {
			ocrText, cx := paginaOCRT(c.ocr...)
			nativo, geo := geoT(c.nat...)
			if got := juntarOCRComNativo(ocrText, nativo, c.acima); got != c.r100m {
				t.Fatalf("R100m = %q, quero %q", got, c.r100m)
			}
			want := c.saidaProducao()
			res := juntarPosicionalDetalhado(ocrText, nativo, c.acima, geo, cx)
			if res.saida != want {
				t.Errorf("RBc = %q, quero %q", res.saida, want)
			}
			if got := juntarPosicional(ocrText, nativo, c.acima, geo, cx); got != res.saida {
				t.Errorf("juntarPosicional = %q, detalhado = %q", got, res.saida)
			}
			if !slices.Equal(res.trocadas, c.trocaProducao()) {
				t.Errorf("trocadas = %v, quero %v", res.trocadas, c.trocaProducao())
			}
			if err := conferirP1(nativo, res.saida); err != nil {
				t.Error(err)
			}
			if res.queda != quedaNenhuma {
				t.Errorf("queda = %d, quero quedaNenhuma", res.queda)
			}
		})
	}
}

// Campo não contíguo (adendo 11.2.1): a palavra no meio do campo, fora da
// faixa (alta demais), não é atribuída, mesmo tendo par na linha nativa; o
// campo partido troca assim mesmo, e a palavra não atribuída fica no OCR.
func TestJuntarPosicional_CampoNaoContiguo(t *testing.T) {
	ocrText, cx := paginaOCRT(imagemRBc, slices.Concat(em(72, 100, "Assinado"), []palT{{"XYZ", 123, 95, 30}}, em(180, 100, "em 06/11/2025")))
	nativo, geo := geoT(natT{texto: "Assinado XYZ em 05/11/2025 pelo servidor", x: 72, y: 100})
	res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
	want := "TEXTO DA IMAGEM\nAssinado XYZ em 05/11/2025 pelo servidor XYZ"
	if res.queda != quedaNenhuma || !slices.Equal(res.trocadas, []int{0}) || res.saida != want {
		t.Fatalf("queda = %d, trocadas = %v, saída = %q; quero [0] e %q", res.queda, res.trocadas, res.saida, want)
	}
}

// Os pares devolvidos são os do campo trocado, na ordem do campo.
func TestJuntarPosicional_ParesDoCampo(t *testing.T) {
	ocrText, cx := paginaOCRT(imagemRBc, em(72, 100, "Ano 2O25 06"))
	nativo, geo := geoT(natT{texto: "Folha 12", x: 72, y: 120}, natT{texto: "Ano 2026 05", x: 72, y: 100})
	res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
	want := []parRBc{
		{tipo: parIgual, ocr: "ano", nat: "ano", linha: 1},
		{tipo: parDigito, ocr: "2o25", nat: "2026", digito: true, difs: 1, linha: 1},
		{tipo: parDigito, ocr: "06", nat: "05", digito: true, difs: 1, linha: 1},
	}
	if !slices.Equal(res.pares, want) {
		t.Fatalf("pares = %+v, quero %+v", res.pares, want)
	}
}

// Duas faixas que se cruzam: a palavra vai para a linha de base mais próxima
// do centro dela.
func TestJuntarPosicional_LinhaDeBaseMaisProxima(t *testing.T) {
	ocrText, cx := paginaOCRT(em(72, 98, "Folha l2"), []palT{{"Anexo", 72, 105.5, 10}, {"8", 108, 105.5, 10}})
	nativo, geo := geoT(natT{texto: "Folha 12", x: 72, y: 100}, natT{texto: "Anexo 3", x: 72, y: 110})
	res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
	if res.saida != "Folha 12\nAnexo 3" || !slices.Equal(res.trocadas, []int{0, 1}) {
		t.Fatalf("RBc = %q, trocadas %v; quero \"Folha 12\nAnexo 3\" e [0 1]", res.saida, res.trocadas)
	}
}

// Empate (3.5): duas linhas nativas na mesma linha de base, com as faixas
// horizontais cruzadas; a palavra no cruzamento vai para a de menor índice.
func TestJuntarPosicional_EmpateMenorIndice(t *testing.T) {
	ocrText, cx := paginaOCRT(slices.Concat(em(72, 100, "Folha"), []palT{{"l2", 114, 100, 10}}))
	nativo, geo := geoT(natT{texto: "Folha 12", x: 72, y: 100}, natT{texto: "Anexo 12", x: 118, y: 100})
	res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
	if res.saida != "Folha 12\nAnexo 12" || !slices.Equal(res.trocadas, []int{0}) {
		t.Fatalf("RBc = %q, trocadas %v", res.saida, res.trocadas)
	}
}
