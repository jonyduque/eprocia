package etl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestTipoDocumento_TabelaComum amarra a tabela comum do catálogo de tipos
// (internal/tipos/testdata/codigos.json) à função real do pipeline:
// tipoDocumento de um nome "Evento 1 - <entrada>.pdf" dá o mesmo que
// tipos.NormalizarCodigo(<entrada>). Entradas com "/", "\" ou ":" não cabem
// num nome de arquivo e ficam de fora.
func TestTipoDocumento_TabelaComum(t *testing.T) {
	dados, err := os.ReadFile(filepath.Join("..", "tipos", "testdata", "codigos.json"))
	if err != nil {
		t.Fatalf("lendo a tabela: %v", err)
	}
	var casos []struct {
		Entrada string `json:"entrada"`
		Go      string `json:"go"`
	}
	if err := json.Unmarshal(dados, &casos); err != nil {
		t.Fatalf("tabela inválida: %v", err)
	}
	conferidos := 0
	for _, c := range casos {
		if strings.ContainsAny(c.Entrada, `/\:`) {
			continue
		}
		conferidos++
		nome := "Evento 1 - " + c.Entrada + ".pdf"
		if got := tipoDocumento(nome); got != c.Go {
			t.Errorf("tipoDocumento(%s) = %q, quer %q", strconv.Quote(nome), got, c.Go)
		}
	}
	if conferidos == 0 {
		t.Fatal("nenhum caso da tabela conferido")
	}
}
