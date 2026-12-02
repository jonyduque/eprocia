package etl

import (
	"math"
	"slices"
	"strings"
	"testing"

	"eprocia/internal/ocr"
)

// Linha vazia no meio do OCR e espaço no fim não desalinham o texto do tsv, e
// o espaço do fim fica como estava.
func TestJuntarPosicional_LinhaVaziaNoOCR(t *testing.T) {
	ocrText, cx := paginaOCRT(imagemRBc, em(72, 100, "Assinado em 06/11/2025"))
	ocrText = strings.Replace(ocrText, "\n", "\n\n", 1) + "\n"
	nativo, geo := geoT(natT{texto: "Assinado em 05/11/2025", x: 72, y: 100})
	if got := juntarPosicional(ocrText, nativo, 0, geo, cx); got != "TEXTO DA IMAGEM\n\nAssinado em 05/11/2025\n" {
		t.Fatalf("RBc = %q", got)
	}
}

func TestJuntarPosicional_Quedas(t *testing.T) {
	casos := []struct {
		nome  string
		mudar func(ocrText *string, geo **geometriaNativa, cx **ocr.CaixasPagina)
		queda razaoQueda
	}{
		{"caixas nil", func(_ *string, _ **geometriaNativa, cx **ocr.CaixasPagina) { *cx = nil }, quedaSemCaixas},
		{"geo nil", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) { *g = nil }, quedaSemGeo},
		{"/Rotate 90", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) { (*g).rotacao = 90 }, quedaRotacao},
		{"/Rotate não múltiplo de 90", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) { (*g).rotacao = -1 }, quedaRotacao},
		{"/UserUnit 2", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) { (*g).userUnit = 2 }, quedaUserUnit},
		{"caixa não reconhecida", func(_ *string, _ **geometriaNativa, cx **ocr.CaixasPagina) { (*cx).Largura = 1000 }, quedaCaixaNaoReconhecida},
		{"linha nativa com outro texto", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) {
			(*g).linhas[0].texto = "Assinado em 05/11/2024"
		}, quedaNativasDesalinhadas},
		{"linha nativa a mais na geometria", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) {
			(*g).linhas = append((*g).linhas, linhaNativaPos{texto: "outra", x0: 72, x1: 102, y: 60, tam: 10, elegivel: true})
		}, quedaNativasDesalinhadas},
		{"palavra a mais no texto do OCR", func(s *string, _ **geometriaNativa, _ **ocr.CaixasPagina) { *s += " extra" }, quedaOCRDesalinhado},
		{"linha a mais no texto do OCR", func(s *string, _ **geometriaNativa, _ **ocr.CaixasPagina) { *s += "\nlinha nova" }, quedaOCRDesalinhado},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			ocrText, cx := paginaOCRT(imagemRBc, em(72, 100, "Assinado em 06/11/2025"))
			nativo, geo := geoT(natT{texto: "Assinado em 05/11/2025", x: 72, y: 100})
			c.mudar(&ocrText, &geo, &cx)
			res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
			if want := juntarOCRComNativo(ocrText, nativo, 0); res.saida != want {
				t.Errorf("saída = %q, quero a da R100m %q", res.saida, want)
			}
			if res.queda != c.queda || res.trocadas != nil || res.pares != nil {
				t.Errorf("queda = %d, trocadas = %v, pares = %v; quero queda %d e nada trocado", res.queda, res.trocadas, res.pares, c.queda)
			}
			if !slices.Equal(res.inseridas, []int{0}) || !slices.Equal(res.presenteR100m, []bool{false}) {
				t.Errorf("inseridas = %v, presenteR100m = %v; quero [0] e [false]", res.inseridas, res.presenteR100m)
			}
		})
	}
}

// Espaços repetidos dentro da linha do OCR não desalinham do tsv; a linha
// remontada sai com espaço simples.
func TestJuntarPosicional_EspacosNoOCR(t *testing.T) {
	_, cx := paginaOCRT(slices.Concat(em(60, 100, "Fls. 12"), em(150, 100, "assinado em 06/11/2025"), em(400, 100, "por")))
	nativo, geo := geoT(natT{texto: "assinado em 05/11/2025", x: 150, y: 100})
	res := juntarPosicionalDetalhado("Fls.  12 \tassinado em 06/11/2025   por", nativo, 0, geo, cx)
	if res.queda != quedaNenhuma || res.saida != "Fls. 12 assinado em 05/11/2025 por" {
		t.Fatalf("queda %d, RBc = %q", res.queda, res.saida)
	}
}

// Página hostil: 20.000 palavras numa linha do OCR e 500 linhas nativas, sem
// pânico e em tempo curto; números absurdos na geometria não derrubam nada.
func TestJuntarPosicional_EntradaHostil(t *testing.T) {
	var nat []natT
	for i := range 500 {
		nat = append(nat, natT{texto: "linha nativa 2025", x: 72, y: 650 - 0.3*float64(i)})
	}
	nativo, geo := geoT(nat...)
	ocrText, cx := paginaOCRT(em(72, 500, strings.TrimSpace(strings.Repeat("palavra 2O25 ", 10000))))
	comPrazo(t, func() { juntarPosicional(ocrText, nativo, 0, geo, cx) })

	ocrText, cx = paginaOCRT(imagemRBc, em(72, 100, "Assinado em 06/11/2025"))
	nativo, geo = geoT(natT{texto: "Assinado em 05/11/2025", x: 72, y: 100})
	for _, mudar := range []func(){
		func() { geo.linhas[0].tam = 0 },
		func() { geo.linhas[0].tam = math.NaN() },
		func() { geo.linhas[0].x1 = math.Inf(1) },
		func() { cx.Largura, cx.Altura = 0, 0 },
		func() { cx.Palavras = nil },
	} {
		mudar()
		comPrazo(t, func() { juntarPosicional(ocrText, nativo, 0, geo, cx) })
	}
}
