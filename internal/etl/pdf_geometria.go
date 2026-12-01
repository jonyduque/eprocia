package etl

import (
	"math"

	"github.com/dslipak/pdf"
)

// linhaNativaPos é uma linha emitida por montarEContar, com a posição.
type linhaNativaPos struct {
	texto          string  // a linha montada, como sai no texto nativo
	x0, x1, y, tam float64 // menor x, maior fimX, linha de base, maior tamanho
	elegivel       bool    // todos os trechos horizontais e visíveis
}

// geometriaNativa: o que a RBc precisa da página. Só existe com imagem útil e
// métricas válidas.
type geometriaNativa struct {
	caixaMedia, caixaCrop caixa
	temCrop               bool    // há /CropBox e a interseção com a MediaBox não é vazia
	rotacao               int     // /Rotate módulo 360, em [0, 360); -1 se não inteiro ou não múltiplo de 90
	userUnit              float64 // 1 sem /UserUnit; 0 se ilegível
	linhas                []linhaNativaPos
}

const (
	rbcPxPorPonto   = 150.0 / 72 // pdftoppm -r 150 (dpiRender)
	rbcToleranciaPx = 2.0
)

// novaGeometria lê da página as caixas, a rotação e a unidade, para as linhas
// já montadas.
func novaGeometria(page pdf.Page, mediaBox caixa, linhas []linhaNativaPos) *geometriaNativa {
	g := &geometriaNativa{caixaMedia: mediaBox, rotacao: rotacaoDe(page), userUnit: userUnitDe(page), linhas: linhas}
	if c, ok := cropBoxDe(page); ok {
		// A CropBox efetiva é a interseção com a MediaBox.
		x := caixa{max(c.x0, mediaBox.x0), max(c.y0, mediaBox.y0), min(c.x1, mediaBox.x1), min(c.y1, mediaBox.y1)}
		if x.x0 < x.x1 && x.y0 < x.y1 {
			g.caixaCrop, g.temCrop = x, true
		}
	}
	return g
}

// caixaRenderizada reconhece, pelo tamanho da imagem do tsv, a caixa que o
// pdftoppm renderizou: a MediaBox e depois (com temCrop) a CropBox, a
// primeira que bate a até rbcToleranciaPx nas duas medidas.
func caixaRenderizada(g *geometriaNativa, largPx, altPx int) (caixa, bool) {
	candidatas := []caixa{g.caixaMedia}
	if g.temCrop {
		candidatas = append(candidatas, g.caixaCrop)
	}
	for _, c := range candidatas {
		larg, alt := (c.x1-c.x0)*rbcPxPorPonto, (c.y1-c.y0)*rbcPxPorPonto
		if math.Abs(larg-float64(largPx)) <= rbcToleranciaPx && math.Abs(alt-float64(altPx)) <= rbcToleranciaPx {
			return c, true
		}
	}
	return caixa{}, false
}

// herdado devolve a chave da página ou do primeiro /Parent que a tem (no
// máximo 32 níveis), como mediaBoxDe. Nula quando não há.
func herdado(page pdf.Page, chave string) pdf.Value {
	v := page.V
	for range 33 {
		if v.IsNull() {
			return pdf.Value{}
		}
		if x := v.Key(chave); !x.IsNull() {
			return x
		}
		v = v.Key("Parent")
	}
	return pdf.Value{}
}

// cropBoxDe lê a /CropBox própria ou herdada. Pânico da biblioteca = não há.
func cropBoxDe(page pdf.Page) (c caixa, ok bool) {
	defer func() {
		if recover() != nil {
			c, ok = caixa{}, false
		}
	}()
	v := herdado(page, "CropBox")
	if v.IsNull() {
		return caixa{}, false
	}
	return caixaDe(v)
}

// rotacaoDe lê o /Rotate própria ou herdado: 0 sem ele; inteiro múltiplo de
// 90 levado a [0, 360); outro valor ou pânico, -1.
func rotacaoDe(page pdf.Page) (r int) {
	defer func() {
		if recover() != nil {
			r = -1
		}
	}()
	v := herdado(page, "Rotate")
	if v.IsNull() {
		return 0
	}
	if v.Kind() != pdf.Integer || v.Int64()%90 != 0 {
		return -1
	}
	return int(((v.Int64() % 360) + 360) % 360)
}

// userUnitDe lê o /UserUnit próprio ou herdado: 1 sem ele; o número; outro
// tipo ou pânico, 0.
func userUnitDe(page pdf.Page) (u float64) {
	defer func() {
		if recover() != nil {
			u = 0
		}
	}()
	v := herdado(page, "UserUnit")
	if v.IsNull() {
		return 1
	}
	if v.Kind() != pdf.Integer && v.Kind() != pdf.Real {
		return 0
	}
	return v.Float64()
}
