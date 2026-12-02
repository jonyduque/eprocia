package etl

import (
	"math/rand/v2"
	"testing"

	"eprocia/internal/ocr"
)

// BenchmarkJuntar compara a junção de hoje (R100m) com a posicional (RBc)
// sobre 500 páginas do gerador das propriedades (semente fixa), montadas fora
// do laço. Informativo: o tempo da junção não é critério de aceite.
//
//	go test ./internal/etl -run '^$' -bench BenchmarkJuntar -count=10
func BenchmarkJuntar(b *testing.B) {
	type pagina struct {
		ocrText, nativo string
		acima           int
		geo             *geometriaNativa
		caixas          *ocr.CaixasPagina
	}
	r := rand.New(rand.NewPCG(20261202, 10))
	paginas := make([]pagina, 500)
	for i := range paginas {
		p := gerarPaginaRBc(r)
		ocrText, cx := paginaOCRT(p.ocr...)
		nativo, geo := geoT(p.nat...)
		paginas[i] = pagina{ocrText: ocrText, nativo: nativo, acima: p.acima, geo: geo, caixas: cx}
	}

	b.Run("regra=r100m", func(b *testing.B) {
		for b.Loop() {
			for _, p := range paginas {
				_ = juntarOCRComNativo(p.ocrText, p.nativo, p.acima)
			}
		}
	})
	b.Run("regra=rbc", func(b *testing.B) {
		for b.Loop() {
			for _, p := range paginas {
				_ = juntarPosicional(p.ocrText, p.nativo, p.acima, p.geo, p.caixas)
			}
		}
	})
}
