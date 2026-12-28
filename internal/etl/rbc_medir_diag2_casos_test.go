package etl

import (
	"math"
	"testing"
)

// Testes dos diagnósticos diag2.* do medidor (etapa 1 da RBc). Tudo fictício.

func TestClasseInelegivel(t *testing.T) {
	ok := linhaNativaPos{x0: 72, x1: 200, y: 100, tam: 10}
	semTam := ok
	semTam.tam = 0
	infinita := ok
	infinita.x0 = math.Inf(1)
	casos := []struct {
		nome  string
		pos   linhaNativaPos
		info  *infoLinhaNativa
		quero string
	}{
		{"invisível", ok, &infoLinhaNativa{invisivel: true}, diag2Invisivel},
		{"invisível e girada", ok, &infoLinhaNativa{invisivel: true, girada: true}, diag2Invisivel},
		{"girada", ok, &infoLinhaNativa{girada: true}, diag2Girada},
		{"sem tamanho", semTam, &infoLinhaNativa{}, diag2SemTamanho},
		{"caixa infinita", infinita, &infoLinhaNativa{}, diag2SemTamanho},
		{"sem informação dos trechos", ok, nil, diag2Outro},
		{"nada explica", ok, &infoLinhaNativa{}, diag2Outro},
	}
	for _, c := range casos {
		if got := classeInelegivel(c.pos, c.info); got != c.quero {
			t.Errorf("%s: %q, quero %q", c.nome, got, c.quero)
		}
	}
}

// infoLinhasDaPagina lê o modo de renderização e o giro de cada linha, na
// ordem e com o texto das linhas da geometria.
func TestInfoLinhasDaPagina(t *testing.T) {
	objs := paginaComImagemDeFundo(
		"BT /F1 12 Tf 72 700 Td 3 Tr (Invisivel) Tj ET\n" +
			"BT /F1 12 Tf 0 Tr 0 1 -1 0 300 650 Tm (Girada) Tj ET\n" + // Tr é do estado gráfico: 0 desfaz o 3
			"BT /F1 12 Tf 72 600 Td 7 Tr (Modo7) Tj ET\n" +
			"BT /F1 12 Tf 72 560 Td 0 Tr (Normal) Tj ET\n" +
			"BT /F1 12 Tf 72 520 Td 0 Tr (   ) Tj ET\n") // linha em branco: montar não a emite
	pg := primeiraPagina(t, objs)
	_, m, _, err := extrairNativoContando(pg)
	if err != nil || m.geo == nil {
		t.Fatalf("geometria: %v, %v", err, m.geo)
	}
	info := alinharInfoLinhas(infoLinhasDaPagina(pg), m.geo)
	if info == nil {
		t.Fatalf("info não alinhou com a geometria %+v", m.geo.linhas)
	}
	quero := map[string]infoLinhaNativa{
		"Invisivel": {invisivel: true}, "Girada": {girada: true}, "Modo7": {invisivel: true}, "Normal": {},
	}
	vistas := map[string]bool{}
	defer func() {
		for texto := range quero {
			if !vistas[texto] {
				t.Errorf("linha %q não apareceu na geometria", texto)
			}
		}
	}()
	for i, l := range m.geo.linhas {
		w, ok := quero[l.texto]
		if !ok {
			continue
		}
		vistas[l.texto] = true
		if info[i].invisivel != w.invisivel || info[i].girada != w.girada {
			t.Errorf("%s: %+v, quero invisível %t, girada %t", l.texto, info[i], w.invisivel, w.girada)
		}
		if l.elegivel == (w.invisivel || w.girada) {
			t.Errorf("%s: elegível %t não bate com a info %+v", l.texto, l.elegivel, info[i])
		}
	}
}

func TestAlinharInfoLinhas_Desalinhada(t *testing.T) {
	_, geo := geoT(natT{texto: "Linha um", x: 72, y: 700}, natT{texto: "Linha dois", x: 72, y: 680})
	if got := alinharInfoLinhas([]infoLinhaNativa{{texto: "Linha um"}}, geo); got != nil {
		t.Errorf("quantidade diferente: %+v, quero nil", got)
	}
	if got := alinharInfoLinhas([]infoLinhaNativa{{texto: "Linha um"}, {texto: "Outra"}}, geo); got != nil {
		t.Errorf("texto diferente: %+v, quero nil", got)
	}
	if got := alinharInfoLinhas([]infoLinhaNativa{{texto: "Linha um"}, {texto: "Linha dois"}}, geo); len(got) != 2 {
		t.Errorf("alinhada: %+v", got)
	}
	if got := alinharInfoLinhas(nil, nil); got != nil {
		t.Errorf("sem geo: %+v", got)
	}
}

// As linhas inelegíveis que a R100m insere se separam em diag2.inelegivel.*,
// com a soma igual a diag.ins_r100m.inelegivel.
func TestDiag2_InelegivelSeparado(t *testing.T) {
	nat := []natT{
		{texto: "Assinado em 05/11/2025", x: 72, y: 100, invisivel: true},
		{texto: "Processo 5001234", x: 72, y: 200, girada: true},
		{texto: "Prazo de 15 dias", x: 72, y: 300, invisivel: true},
	}
	p := paginaDiag([][]palT{imagemRBc}, nat, false)
	p.linhasInfo = []infoLinhaNativa{
		{texto: nat[0].texto, invisivel: true}, {texto: nat[1].texto, girada: true}, {texto: nat[2].texto, invisivel: true},
	}
	r := novoRelatorioMedicao()
	somarDiagRBc(&r, p)
	for k, v := range map[string]float64{
		"diag.ins_r100m.inelegivel":       3,
		"diag2.inelegivel.invisivel":      2,
		"diag2.inelegivel.girada":         1,
		"diag2.inelegivel.sem_tamanho":    0,
		"diag2.inelegivel.outro":          0,
		"diag2.inelegivel_sem_info_linha": 0,
	} {
		if r.valores[k] != v {
			t.Errorf("%s = %v, quero %v", k, r.valores[k], v)
		}
	}

	// Sem a informação dos trechos: tudo em outro, contado como sem info.
	p.linhasInfo = nil
	r = novoRelatorioMedicao()
	somarDiagRBc(&r, p)
	if r.valores["diag2.inelegivel.outro"] != 3 || r.valores["diag2.inelegivel_sem_info_linha"] != 3 {
		t.Errorf("sem info: outro %v, sem info %v; quero 3 e 3", r.valores["diag2.inelegivel.outro"], r.valores["diag2.inelegivel_sem_info_linha"])
	}
	if somaPrefixo(r, "diag2.inelegivel.") != r.valores["diag.ins_r100m.inelegivel"] {
		t.Errorf("diag2.inelegivel soma %v, diag.ins_r100m.inelegivel %v", somaPrefixo(r, "diag2.inelegivel."), r.valores["diag.ins_r100m.inelegivel"])
	}
}

func TestDiag2_FichasDoOCRForaDoNativo(t *testing.T) {
	r := novoRelatorioMedicao()
	// "texto", "imagem" (duas vezes) e "2024" não estão no nativo; "assinado"
	// e "05" estão; "da" não é ficha.
	somarDiag2Fichas(&r, "Assinado em 05", "TEXTO DA IMAGEM imagem 2024\nAssinado 05")
	somarDiag2Fichas(&r, "Assinado em 05", "Assinado 05") // nada fora
	somarDiag2Fichas(&r, "Assinado", "   ")               // OCR em branco
	for k, v := range map[string]float64{
		"diag2.ocr_fichas_fora_do_nativo.paginas":   1,
		"diag2.ocr_fichas_fora_do_nativo.fichas":    4,
		"diag2.ocr_fichas_fora_do_nativo.distintas": 3,
	} {
		if r.valores[k] != v {
			t.Errorf("%s = %v, quero %v", k, r.valores[k], v)
		}
	}
}
