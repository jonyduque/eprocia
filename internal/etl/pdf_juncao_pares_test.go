package etl

import (
	"slices"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestPedacosRBc(t *testing.T) {
	got := pedacosRBc("Fls. 12, " + norm.NFD.String("Petição") + " de 2O25/x")
	want := []string{"fls", "12", "peticao", "de", "2o25", "x"}
	if !slices.Equal(got, want) {
		t.Fatalf("pedacosRBc = %q, quero %q", got, want)
	}
	if got := pedacosRBc(" -- / "); len(got) != 0 {
		t.Fatalf("pedacosRBc só de pontuação = %q, quero nada", got)
	}
}

func TestDobrar(t *testing.T) {
	if got := dobrar("oilsbz2x"); got != "0115822x" {
		t.Fatalf("dobrar = %q", got)
	}
}

func TestCasaPedaco(t *testing.T) {
	casos := []struct {
		o, n string
		tipo tipoPar
		ok   bool
		difs int
	}{
		{"05", "05", parIgual, true, 0},
		{"o5", "05", parIgual, false, 0},
		{"o5", "05", parDobra, true, 0},
		{"l2", "12", parDobra, true, 0},
		{"s0", "50", parDobra, true, 0},
		// Pedaço do OCR sem dígito só faz par por igualdade (3.7).
		{"lo", "10", parDobra, false, 0},
		{"o", "0", parDobra, false, 0},
		{"sol", "501", parDobra, false, 0},
		{"obs", "085", parDobra, false, 0},
		{"lo", "10", parDigito, false, 0},
		{"obs", "085", parDigito, false, 0},
		// Dígito trocado: limite max(1, D/2), contado depois da dobra.
		{"06", "05", parDigito, true, 1},
		{"2025", "2026", parDigito, true, 1},
		{"2o25", "2026", parDigito, true, 1},
		{"2025", "2099", parDigito, true, 2},
		{"2025", "2199", parDigito, false, 0},
		{"2025", "1999", parDigito, false, 0},
		{"5", "6", parDigito, true, 1},
		{"12", "123", parDigito, false, 0},
		{"a1", "b1", parDigito, false, 0},
		{"1a", "2a", parDigito, true, 1},
	}
	for _, c := range casos {
		ok, difs := casaPedaco(c.o, c.n, c.tipo)
		if ok != c.ok || (ok && difs != c.difs) {
			t.Errorf("casaPedaco(%q, %q, %d) = %t, %d; quero %t, %d", c.o, c.n, c.tipo, ok, difs, c.ok, c.difs)
		}
	}
}

func TestParear(t *testing.T) {
	// Ordem fixa: primeiro os iguais, depois a dobra, depois o dígito trocado.
	pares, ok := parear([]string{"2o25", "2025"}, []string{"2025", "2026"})
	want := []parRBc{
		{tipo: parDigito, ocr: "2o25", nat: "2026", digito: true, difs: 1},
		{tipo: parIgual, ocr: "2025", nat: "2025", digito: true},
	}
	if !ok || !slices.Equal(pares, want) {
		t.Errorf("parear ordem = %+v, %t; quero %+v", pares, ok, want)
	}
	// O pareamento consome: um pedaço nativo serve a um só do OCR.
	if _, ok := parear([]string{"de", "de"}, []string{"de"}); ok {
		t.Error("dois 'de' do OCR pareados com um só nativo")
	}
	// Sobrar pedaço nativo não impede.
	if _, ok := parear([]string{"assinado"}, []string{"assinado", "em"}); !ok {
		t.Error("nativo sobrando impediu o par")
	}
	pares, ok = parear(pedacosRBc("Folhas O5 l2 S0"), pedacosRBc("Folhas 05 12 50"))
	var tipos []tipoPar
	for _, p := range pares {
		tipos = append(tipos, p.tipo)
	}
	if !ok || !slices.Equal(tipos, []tipoPar{parIgual, parDobra, parDobra, parDobra}) {
		t.Errorf("caso 3 = %v, %t", tipos, ok)
	}
	for _, c := range [][2]string{{"Item lo", "Item 10"}, {"Item o", "Item 0"}, {"Item sol", "Item 501"}, {"Item obs", "Item 085"}, {"Ano 1999", "Ano 2025"}} {
		if _, ok := parear(pedacosRBc(c[0]), pedacosRBc(c[1])); ok {
			t.Errorf("parear(%q, %q) fez par", c[0], c[1])
		}
	}
}
