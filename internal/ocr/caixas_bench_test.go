package ocr

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"eprocia/scripts/bench/pdfgen"
)

// BenchmarkOCRBloco compara o tempo de um bloco de 4 páginas pelo caminho de
// hoje (RunOCRPaginas, texto no stdout) e pelo da RBc (RunOCRPaginasComCaixas,
// .txt e tsv em arquivo), modo normal. Critério da spec (8.3.4): caixas no
// máximo 3% acima de stdout. Rode com a máquina parada:
//
//	go test ./internal/ocr -run '^$' -bench BenchmarkOCRBloco -count=10 -benchtime=1x -timeout 60m
func BenchmarkOCRBloco(b *testing.B) {
	if testing.Short() {
		b.Skip("roda o OCR real")
	}
	if _, err := InitBinaries(); err != nil {
		b.Fatalf("falha ao extrair os binários embutidos: %v", err)
	}
	var pags []pdfgen.Page
	for i := range 4 {
		pags = append(pags, pdfgen.ScannedPage(pdfgen.Text(30, i)))
	}
	caminho := filepath.Join(b.TempDir(), "bloco.pdf")
	if err := os.WriteFile(caminho, pdfgen.Document(pags), 0o644); err != nil {
		b.Fatal(err)
	}
	paginas := []int{1, 2, 3, 4}
	ctx := context.Background()
	b.ResetTimer()

	b.Run("caminho=stdout", func(b *testing.B) {
		for b.Loop() {
			if _, err := RunOCRPaginas(ctx, caminho, paginas, "normal", nil); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("caminho=caixas", func(b *testing.B) {
		for b.Loop() {
			if _, err := RunOCRPaginasComCaixas(ctx, caminho, paginas, "normal", nil); err != nil {
				b.Fatal(err)
			}
		}
	})
}
