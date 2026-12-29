package etl

import (
	"slices"
	"strings"
	"testing"
)

// paginaDiag monta a diagPagina de um caso sintético como medirPaginaJuncao a
// montaria: o mesmo texto no stdout e no .txt, a R100m sem caixas e a RBc com
// elas (nil com semCaixas).
func paginaDiag(ocrL [][]palT, natL []natT, semCaixas bool) diagPagina {
	txt, cx := paginaOCRT(ocrL...)
	nativo, geo := geoT(natL...)
	if semCaixas {
		cx = nil
	}
	task := ocrTask{pageNum: 1, fallback: nativo, motivo: motivoImagemDescoberta, geo: geo}
	saidaR, _ := conteudoAposOCRComCaixas(task, txt, nil)
	saidaB, comOCR := conteudoAposOCRComCaixas(task, txt, cx)
	return diagPagina{
		tarefa: task, texto: txt, txt: txt, saidaR100m: saidaR, saidaRBc: saidaB,
		reserva: strings.TrimSpace(txt) == "" || textoIlegivel(txt), comOCR: comOCR, caixas: cx,
	}
}

// somaPrefixo soma as chaves com o prefixo.
func somaPrefixo(r relatorioMedicao, prefixo string) float64 {
	s := 0.0
	for k, v := range r.valores {
		if strings.HasPrefix(k, prefixo) {
			s += v
		}
	}
	return s
}

// conferirFechamento: as decomposições fecham com as chaves existentes,
// recalculadas aqui pelas funções do medidor.
func conferirFechamento(t *testing.T, r relatorioMedicao, p diagPagina) {
	t.Helper()
	nativo := p.tarefa.fallback
	nat := linhasNativas(nativo)
	natNFC := make([]string, len(nat))
	for i, l := range nat {
		natNFC[i] = emNFC(l)
	}
	ins := 0
	if !p.reserva && nativo != "" {
		for _, pres := range presencaR100m(natNFC, emNFC(p.texto)) {
			if !pres {
				ins++
			}
		}
	}
	if got := somaPrefixo(r, "diag.ins_r100m."); got != float64(ins) {
		t.Errorf("soma de diag.ins_r100m = %v, quero r100m.linhas_inseridas %d", got, ins)
	}
	pedNat := pedacosMedidor(nativo)
	if got, quero := somaPrefixo(r, "diag.r100m.repetidas."), repetidas(pedNat, pedacosMedidor(p.texto), pedacosMedidor(p.saidaR100m)); got != float64(quero) {
		t.Errorf("soma de diag.r100m.repetidas = %v, quero %d", got, quero)
	}
	if got, quero := somaPrefixo(r, "diag.rbc.repetidas."), repetidas(pedNat, pedacosMedidor(p.txt), pedacosMedidor(p.saidaRBc)); got != float64(quero) {
		t.Errorf("soma de diag.rbc.repetidas = %v, quero %d", got, quero)
	}
	trocadas := 0
	if p.comOCR && nativo != "" {
		trocadas = len(juntarPosicionalDetalhado(p.txt, nativo, p.tarefa.linhasAcima, p.tarefa.geo, p.caixas).trocadas)
	}
	if got := somaPrefixo(r, "diag.trocadas."); got != float64(trocadas) {
		t.Errorf("soma de diag.trocadas = %v, quero rbc.linhas_trocadas %d", got, trocadas)
	}
	if got, quero := somaPrefixo(r, "diag.sem_par_todas."), r.valores["diag.linhas_avaliadas"]-float64(trocadas); r.valores["diag.linhas_avaliadas"] > 0 && got != quero {
		t.Errorf("soma de diag.sem_par_todas = %v, quero linhas avaliadas menos trocadas %v", got, quero)
	}
}

// casoDiagClasse: um caso de classe de diag.ins_r100m. quero vale para a RBc
// de 3.6/3.7 (antes do adendo 11); comb, quando não é nil, é o que sai com a
// regra combinada da produção, que troca a linha.
type casoDiagClasse struct {
	nome      string
	ocr       [][]palT
	nat       []natT
	semCaixas bool
	semOCR    bool // força comOCR falso (a RBc não avaliada)
	quero     map[string]float64
	comb      map[string]float64
}

// trocadaComb: o que diag soma quando a combinada troca a linha que a R100m
// insere.
var trocadaComb = map[string]float64{"diag.ins_r100m.trocada": 1, "diag.trocadas.inserida_r100m": 1}

func casosDiagClasse() []casoDiagClasse {
	assinado := natT{texto: "Assinado em 05/11/2025", x: 72, y: 100}
	longo := natT{texto: "Assinado em 05/11/2025 pelo servidor", x: 72, y: 100}
	return []casoDiagClasse{
		{nome: "trocada", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{assinado},
			quero: map[string]float64{"diag.ins_r100m.trocada": 1, "diag.trocadas.inserida_r100m": 1, "diag.linhas_avaliadas": 1}},
		{nome: "já presente na R100m", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 05/11/2025")}, nat: []natT{assinado},
			quero: map[string]float64{"diag.trocadas.ja_presente_r100m": 1}},
		{nome: "queda", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{assinado}, semCaixas: true,
			quero: map[string]float64{"diag.ins_r100m.queda": 1, "diag.linhas_avaliadas": 0}},
		{nome: "não avaliada", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{assinado}, semOCR: true,
			quero: map[string]float64{"diag.ins_r100m.outra": 1}},
		{nome: "inelegível", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100, invisivel: true}},
			quero: map[string]float64{"diag.ins_r100m.inelegivel": 1, "diag.sem_par_ins.0": 1}},
		{nome: "campo vazio", ocr: [][]palT{imagemRBc}, nat: []natT{assinado},
			quero: map[string]float64{"diag.ins_r100m.campo_vazio": 1, "diag.sem_par_ins.0": 1}},
		{nome: "não contíguo", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Assinado"), []palT{{"XYZ", 123, 95, 30}}, em(180, 100, "em 06/11/2025"))}, nat: []natT{longo},
			quero: map[string]float64{"diag.ins_r100m.campo_nao_contiguo": 1}, comb: trocadaComb},
		{nome: "duas linhas do tsv", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em"), em(150, 100, "06/11/2025")}, nat: []natT{assinado},
			quero: map[string]float64{"diag.ins_r100m.campo_duas_linhas_tsv": 1}, comb: trocadaComb},
		{nome: "sem ficha", ocr: [][]palT{imagemRBc, em(72, 100, "de")}, nat: []natT{{texto: "de 2025", x: 72, y: 100}},
			quero: map[string]float64{"diag.ins_r100m.campo_sem_ficha": 1, "diag.sem_par_ins.0": 1}},
		{nome: "palavra sem par", ocr: [][]palT{imagemRBc, em(72, 100, "FULANO Assinado em 06/11/2025")}, nat: []natT{assinado},
			quero: map[string]float64{"diag.ins_r100m.sem_par_palavra": 1, "diag.sem_par_ins.1": 1, "diag.sem_par_ins_pedacos.palavra": 1}, comb: trocadaComb},
		{nome: "dígito fora do limite", ocr: [][]palT{imagemRBc, em(72, 100, "Ano 1999")}, nat: []natT{{texto: "Ano 2025", x: 72, y: 100}},
			quero: map[string]float64{"diag.ins_r100m.sem_par_digito_fora_do_limite": 1, "diag.sem_par_ins_pedacos.digito_fora_do_limite": 1}, comb: trocadaComb},
		{nome: "dígito sem candidato", ocr: [][]palT{imagemRBc, em(72, 100, "Ano 123")}, nat: []natT{{texto: "Ano 2025", x: 72, y: 100}},
			quero: map[string]float64{"diag.ins_r100m.sem_par_digito_sem_candidato": 1, "diag.sem_par_ins_pedacos.digito_sem_candidato": 1}, comb: trocadaComb},
		{nome: "curto sem par", ocr: [][]palT{imagemRBc, em(72, 100, "Item lo")}, nat: []natT{{texto: "Item 10", x: 72, y: 100}},
			quero: map[string]float64{"diag.ins_r100m.sem_par_curto": 1, "diag.sem_par_ins_pedacos.curto": 1}, comb: trocadaComb},
		// A palavra vence o dígito: a linha conta uma vez, os pedaços duas.
		{nome: "palavra e dígito", ocr: [][]palT{imagemRBc, em(72, 100, "FULANO Ano 1999")}, nat: []natT{{texto: "Ano 2025 do Processo", x: 72, y: 100}},
			quero: map[string]float64{"diag.ins_r100m.sem_par_palavra": 1, "diag.sem_par_ins.2": 1,
				"diag.sem_par_ins_pedacos.palavra": 1, "diag.sem_par_ins_pedacos.digito_fora_do_limite": 1}, comb: trocadaComb},
		{nome: "três sem par", ocr: [][]palT{imagemRBc, em(72, 100, "FULANO BELTRANO CICRANO Assinado em 06/11/2025")}, nat: []natT{assinado},
			quero: map[string]float64{"diag.ins_r100m.sem_par_palavra": 1, "diag.sem_par_ins.3_ou_mais": 1, "diag.sem_par_ins_pedacos.palavra": 3}, comb: trocadaComb},
		// A linha presente na R100m e não trocada entra só no histograma de todas.
		{nome: "histograma de todas", ocr: [][]palT{imagemRBc, em(72, 100, "FULANO Assinado em 06/11/2025")}, nat: []natT{{texto: "TEXTO DA IMAGEM", x: 72, y: 300}, assinado},
			quero: map[string]float64{"diag.ins_r100m.sem_par_palavra": 1, "diag.linhas_avaliadas": 2, "diag.sem_par_todas.0": 1, "diag.sem_par_todas.1": 1, "diag.sem_par_ins.1": 1, "diag.sem_par_ins.0": 0}, comb: trocadaComb},
	}
}

// Cada classe de diag.ins_r100m num caso pequeno; a soma fecha em todos. Os
// casos que a combinada troca dão trocada; a classe de 3.6/3.7 deles fica em
// TestDiagRBc_ClassesComARBcDe37.
func TestDiagRBc_ClassesDasLinhasInseridas(t *testing.T) {
	for _, c := range casosDiagClasse() {
		t.Run(c.nome, func(t *testing.T) {
			p := paginaDiag(c.ocr, c.nat, c.semCaixas)
			if c.semOCR {
				p.comOCR = false
			}
			r := novoRelatorioMedicao()
			somarDiagRBc(&r, p)
			quero := c.quero
			if c.comb != nil {
				quero = c.comb
			}
			for k, v := range quero {
				if r.valores[k] != v {
					t.Errorf("%s = %v, quero %v", k, r.valores[k], v)
				}
			}
			// Uma linha inserida só por caso, com a classe esperada.
			for k, v := range r.valores {
				if strings.HasPrefix(k, "diag.ins_r100m.") && v != 0 && quero[k] == 0 {
					t.Errorf("%s = %v, fora do esperado", k, v)
				}
			}
			conferirFechamento(t, r, p)
		})
	}
}

// O classificador continua dando os motivos de 3.6/3.7: com o resultado da RBc
// de antes do adendo 11 (a variante sem opção), a linha que a R100m insere cai
// na classe de quero.
func TestDiagRBc_ClassesComARBcDe37(t *testing.T) {
	for _, c := range casosDiagClasse() {
		if c.comb == nil {
			continue
		}
		p := paginaDiag(c.ocr, c.nat, c.semCaixas)
		nativo := p.tarefa.fallback
		nat := linhasNativas(nativo)
		natNFC := make([]string, len(nat))
		for i, l := range nat {
			natNFC[i] = emNFC(l)
		}
		base := juntarVariante(p.txt, nativo, p.tarefa.linhasAcima, p.tarefa.geo, p.caixas, opcoesVariante{}).comoRBc()
		campos := analisarCampos(p.txt, nat, p.tarefa.geo, p.caixas)
		n := 0
		for i, pres := range presencaR100m(natNFC, emNFC(p.texto)) {
			if pres {
				continue
			}
			n++
			if classe := classeLinhaInserida(i, true, base, campos); c.quero["diag.ins_r100m."+classe] != 1 {
				t.Errorf("%s: linha %d na classe %q, fora de quero", c.nome, i, classe)
			}
		}
		if n != 1 {
			t.Errorf("%s: %d linhas inseridas pela R100m, quero 1", c.nome, n)
		}
	}
}

// Repetidas por origem: na R100m, a linha inserida repete o campo dela; na
// RBc, a linha trocada traz o que a faixa não cobriu (outras); sem caixas,
// sem posição.
func TestDiagRBc_RepetidasPorOrigem(t *testing.T) {
	assinado := natT{texto: "Assinado em 05/11/2025", x: 72, y: 100}
	longo := natT{texto: "Assinado em 05/11/2025 pelo servidor", x: 72, y: 100}
	casos := []struct {
		nome      string
		ocr       [][]palT
		nat       []natT
		semCaixas bool
		quero     map[string]float64
	}{
		// assinado, em, 11 e 2025 saem duas vezes; todos no campo da linha.
		{nome: "data lida errada", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{assinado},
			quero: map[string]float64{"diag.r100m.repetidas.campo_mantido": 4, "diag.r100m.repetidas.insercao_outra": 0, "diag.rbc.repetidas.outras": 0, "diag.rbc.repetidas.campo_mantido": 0}},
		// O 06/11/2025 fica fora da faixa: na R100m, 11 e 2025 repetem fora do
		// campo; na RBc, a linha trocada os traz de novo ao lado do 06/11/2025.
		{nome: "parte fora da faixa", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Assinado em"), em(140, 115, "06/11/2025"))}, nat: []natT{longo},
			quero: map[string]float64{"diag.r100m.repetidas.campo_mantido": 2, "diag.r100m.repetidas.insercao_outra": 2, "diag.r100m.repetidas.outras": 0, "diag.rbc.repetidas.outras": 2}},
		{nome: "sem caixas", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{assinado}, semCaixas: true,
			quero: map[string]float64{"diag.r100m.repetidas.insercao_sem_posicao": 4, "diag.rbc.repetidas.insercao_sem_posicao": 4, "diag.r100m.repetidas.campo_mantido": 0}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := paginaDiag(c.ocr, c.nat, c.semCaixas)
			r := novoRelatorioMedicao()
			somarDiagRBc(&r, p)
			for k, v := range c.quero {
				if r.valores[k] != v {
					t.Errorf("%s = %v, quero %v", k, r.valores[k], v)
				}
			}
			conferirFechamento(t, r, p)
		})
	}
}

// pedacosSemPar é o pareamento estrito da RBc de antes do adendo 11 (o de
// parearVariante sem o aproximado), contado: mesmos pedaços sem par.
func TestPedacosSemPar_ComoParear(t *testing.T) {
	alfabeto := []string{"de", "a", "2025", "2o25", "1999", "2026", "ano", "lo", "10", "05", "06", "sol", "501"}
	var listas [][]string
	listas = append(listas, nil)
	for _, x := range alfabeto {
		listas = append(listas, []string{x})
		for _, y := range alfabeto {
			listas = append(listas, []string{x, y})
		}
	}
	for _, o := range listas {
		for _, n := range listas {
			_, semIdx, _ := parearVariante(o, n, false)
			var quero []string
			for _, k := range semIdx {
				quero = append(quero, o[k])
			}
			if sem := pedacosSemPar(o, n); !slices.Equal(sem, quero) {
				t.Fatalf("ocr %q, nat %q: sem par %q, parearVariante %q", o, n, sem, quero)
			}
		}
	}
}

// O medidor soma as chaves diag na página medida, e o relatório zerado as traz.
func TestMedirPaginaJuncao_Diag(t *testing.T) {
	pag := paginaJuncao()
	e := entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: pag.Texto, TextoTxt: pag.Texto, TSV: pag.Caixas}
	r := novoRelatorioMedicao()
	medirPaginaJuncao(t, &r, tarefaJuncao(1), e, &temposMedidor{})
	for k, v := range map[string]float64{"diag.ins_r100m.trocada": 1, "diag.trocadas.inserida_r100m": 1} {
		if r.valores[k] != v {
			t.Errorf("%s = %v, quero %v", k, r.valores[k], v)
		}
	}
	if somaPrefixo(r, "diag.ins_r100m.") != r.valores["r100m.linhas_inseridas"] {
		t.Errorf("diag.ins_r100m soma %v, r100m.linhas_inseridas %v", somaPrefixo(r, "diag.ins_r100m."), r.valores["r100m.linhas_inseridas"])
	}
	for _, regra := range []string{"r100m", "rbc"} {
		if somaPrefixo(r, "diag."+regra+".repetidas.") != r.valores[regra+".palavras_repetidas"] {
			t.Errorf("diag.%s.repetidas soma %v, %s.palavras_repetidas %v", regra, somaPrefixo(r, "diag."+regra+".repetidas."), regra, r.valores[regra+".palavras_repetidas"])
		}
	}
	if somaPrefixo(r, "diag.trocadas.") != r.valores["rbc.linhas_trocadas"] {
		t.Errorf("diag.trocadas soma %v, rbc.linhas_trocadas %v", somaPrefixo(r, "diag.trocadas."), r.valores["rbc.linhas_trocadas"])
	}

	z := novoRelatorioMedicao()
	for _, k := range chavesMedidorDiag {
		if v, ok := z.valores[k]; !ok || v != 0 {
			t.Errorf("chave %q fora do relatório zerado", k)
		}
	}
}
