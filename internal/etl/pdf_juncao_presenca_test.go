package etl

import (
	"slices"
	"strings"
	"testing"
)

// presencaR100m é o primeiro laço de juntarOCRComNativo; a P4 da RBc a usa
// para recalcular a presença na R100m.
func TestPresencaR100m(t *testing.T) {
	// Nenhuma linha falta: juntarOCRComNativo volta antes, e o auxiliar
	// devolve o vetor mesmo assim.
	if got := presencaR100m([]string{"alfa beta gama", "Página 12"}, "alfa beta gama\nPágina 12 de 40"); !slices.Equal(got, []bool{true, true}) {
		t.Errorf("presencaR100m = %v, quero [true true]", got)
	}
	// Consumo em ordem: a segunda linha não reaproveita o único 2025.
	if got := presencaR100m([]string{"Processo 2025", "Ano 2025 de"}, "Processo 2O25\nAno 2025"); !slices.Equal(got, []bool{true, false}) {
		t.Errorf("presencaR100m = %v, quero [true false]", got)
	}
	// Toda linha que ele marca false aparece inteira na saída da R100m.
	for _, c := range casosJuntar {
		nat := linhasNativas(c.nativo)
		natNFC := make([]string, len(nat))
		for i, l := range nat {
			natNFC[i] = emNFC(l)
		}
		pres := presencaR100m(natNFC, emNFC(c.ocr))
		if len(pres) != len(nat) {
			t.Fatalf("caso %q/%q: %d presenças para %d linhas", c.ocr, c.nativo, len(pres), len(nat))
		}
		saida := strings.Split(juntarOCRComNativo(c.ocr, c.nativo, c.acima), "\n")
		for i, p := range pres {
			if !p && !slices.Contains(saida, nat[i]) {
				t.Errorf("caso %q/%q: linha ausente %q fora da saída %q", c.ocr, c.nativo, nat[i], saida)
			}
		}
	}
}
