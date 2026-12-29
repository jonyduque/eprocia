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
	pares, sem := parear([]string{"2o25", "2025"}, []string{"2025", "2026"})
	want := []parRBc{
		{tipo: parDigito, ocr: "2o25", nat: "2026", digito: true, difs: 1},
		{tipo: parIgual, ocr: "2025", nat: "2025", digito: true},
	}
	if len(sem) != 0 || !slices.Equal(pares, want) {
		t.Errorf("parear ordem = %+v, sem par %v; quero %+v", pares, sem, want)
	}
	// O pareamento consome: um pedaço nativo serve a um só do OCR.
	if pares, sem := parear([]string{"de", "de"}, []string{"de"}); len(pares) != 1 || !slices.Equal(sem, []int{1}) {
		t.Errorf("dois 'de' do OCR com um só nativo: pares %+v, sem par %v; quero 1 par e [1]", pares, sem)
	}
	// Sobrar pedaço nativo não impede.
	if _, sem := parear([]string{"assinado"}, []string{"assinado", "em"}); len(sem) != 0 {
		t.Error("nativo sobrando impediu o par")
	}
	pares, sem = parear(pedacosRBc("Folhas O5 l2 S0"), pedacosRBc("Folhas 05 12 50"))
	var tipos []tipoPar
	for _, p := range pares {
		tipos = append(tipos, p.tipo)
	}
	if len(sem) != 0 || !slices.Equal(tipos, []tipoPar{parIgual, parDobra, parDobra, parDobra}) {
		t.Errorf("caso 3 = %v, sem par %v", tipos, sem)
	}
	for _, c := range [][2]string{{"Item lo", "Item 10"}, {"Item o", "Item 0"}, {"Item sol", "Item 501"}, {"Item obs", "Item 085"}, {"Ano 1999", "Ano 2025"}} {
		if _, sem := parear(pedacosRBc(c[0]), pedacosRBc(c[1])); !slices.Equal(sem, []int{1}) {
			t.Errorf("parear(%q, %q): sem par %v, quero [1]", c[0], c[1], sem)
		}
	}
}

// A etapa aproximada vem por último: um pedaço que casa igual não é gasto
// por um aproximado anterior na ordem do campo.
func TestParear_AproximadoPorUltimo(t *testing.T) {
	pares, sem := parear([]string{"prazu", "prazo"}, []string{"prazo", "praza"})
	want := []parRBc{
		{tipo: parAproximado, ocr: "prazu", nat: "praza"},
		{tipo: parIgual, ocr: "prazo", nat: "prazo"},
	}
	if len(sem) != 0 || !slices.Equal(pares, want) {
		t.Errorf("pares %+v, sem par %v; quero %+v", pares, sem, want)
	}
	// Aproximado não casa com dígito nem com 3 letras.
	for _, c := range [][2]string{{"50012345", "5001234"}, {"itemk", "item7"}, {"azo", "prazo"}} {
		if pares, sem := parear([]string{c[0]}, []string{c[1]}); len(pares) != 0 || len(sem) != 1 {
			t.Errorf("parear(%q, %q) = %+v, sem par %v; quero nenhum par", c[0], c[1], pares, sem)
		}
	}
	if ok, _ := casaPedaco("assinadu", "assinado", parAproximado); !ok {
		t.Error("casaPedaco aproximado recusou assinadu/assinado")
	}
}

func TestCasaAproximado(t *testing.T) {
	casos := []struct {
		o, n string
		ok   bool
	}{
		{"assinadu", "assinado", true},  // 1 troca
		{"asinado", "assinado", true},   // 1 falta
		{"assinadoo", "assinado", true}, // 1 sobra
		{"asinadu", "assinado", true},   // 2, nativo com 8 letras
		{"asinadu", "assinad", true},    // 2, nativo com 7 letras
		{"asnadu", "assinad", false},    // 3
		{"pazo", "prazo", true},         // 1, nativo curto
		{"pazu", "prazo", false},        // 2 com nativo de 5 letras
		{"azo", "prazo", false},         // OCR com 3 letras
		{"lei", "leis", false},          // OCR com 3 letras, distância 1
		{"prazxx", "prazos", false},     // 2 com nativo de 6 letras: o limite 2 começa em 7
		{"asinad", "assinado", true},    // 2, OCR com 6 letras: o limite vem do nativo (8)
		{"item7", "itemx", false},       // dígito no OCR
		{"itemx", "item7", false},       // dígito no nativo
		{"2025", "2026", false},         // dígitos
	}
	for _, c := range casos {
		if got := casaAproximado(c.o, c.n); got != c.ok {
			t.Errorf("casaAproximado(%q, %q) = %t, quero %t", c.o, c.n, got, c.ok)
		}
	}
}

func TestDistanciaEdicao(t *testing.T) {
	for _, c := range []struct {
		a, b string
		d    int
	}{{"", "", 0}, {"abc", "", 3}, {"kitten", "sitting", 3}, {"ação", "acao", 2}, {"abc", "abc", 0}} {
		if got := distanciaEdicao(c.a, c.b); got != c.d {
			t.Errorf("distanciaEdicao(%q, %q) = %d, quero %d", c.a, c.b, got, c.d)
		}
	}
}
