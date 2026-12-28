package etl

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"eprocia/internal/ocr"
)

// Testes das variantes da junção do medidor (etapa 1 da RBc, chaves var.*).
// Tudo fictício.

var assinadoVar = natT{texto: "Assinado em 05/11/2025", x: 72, y: 100}

// rodarVariante monta a página sintética e roda a variante.
func rodarVariante(ocrL [][]palT, natL []natT, op opcoesVariante) (resultadoVariante, string, []string) {
	txt, cx := paginaOCRT(ocrL...)
	nativo, geo := geoT(natL...)
	return juntarVariante(txt, nativo, 0, geo, cx, op), txt, linhasNativas(nativo)
}

// semParDaVariante: os pedaços do OCR tirados sem par pelo oráculo estrito
// (8.3.2), como o medidor os conta.
func semParDaVariante(t *testing.T, txt string, nat []string, res resultadoVariante) int {
	t.Helper()
	tirados, trazidos, err := pedacosTirados(txt, nat, res.comoRBc())
	if err != nil {
		t.Fatalf("pedacosTirados: %v", err)
	}
	return semParOraculo(tirados, trazidos)
}

func TestVariante_ComSobraMantemPedacoSemPar(t *testing.T) {
	ocrL := [][]palT{imagemRBc, em(72, 100, "Assinado xm 06/11/2025")}
	natL := []natT{assinadoVar}

	base, _, _ := rodarVariante(ocrL, natL, opcoesVariante{})
	if len(base.trocadas) != 0 {
		t.Fatalf("sem opção, a variante trocou %v; a RBc recusa o campo com xm", base.trocadas)
	}

	res, txt, nat := rodarVariante(ocrL, natL, opcoesVariante{sobra: true})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025 xm"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if !slices.Equal(res.trocadas, []int{0}) || len(res.inseridas) != 0 {
		t.Errorf("trocadas %v, inseridas %v", res.trocadas, res.inseridas)
	}
	if res.pedacosMantidos != 1 || res.trocadasSemPar != 1 {
		t.Errorf("pedaços mantidos %d, trocadas com sobra %d; quero 1 e 1", res.pedacosMantidos, res.trocadasSemPar)
	}
	if n := semParDaVariante(t, txt, nat, res); n != 0 {
		t.Errorf("com_sobra tirou %d pedaço(s) do OCR sem par", n)
	}
	if err := conferirP1(strings.Join(nat, "\n"), res.saida); err != nil {
		t.Error(err)
	}
}

func TestVariante_AproximadoTrocaPalavraParecida(t *testing.T) {
	ocrL := [][]palT{imagemRBc, em(72, 100, "Assinadu em 05/11/2025")}
	natL := []natT{assinadoVar}
	if base, _, _ := rodarVariante(ocrL, natL, opcoesVariante{}); len(base.trocadas) != 0 {
		t.Fatalf("a RBc não troca assinadu por assinado: trocou %v", base.trocadas)
	}
	res, txt, nat := rodarVariante(ocrL, natL, opcoesVariante{aproximado: true})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if res.paresAproximados != 1 {
		t.Errorf("pares aproximados %d, quero 1", res.paresAproximados)
	}
	// O oráculo estrito de 8.3.2 não aceita o par aproximado: a violação sai
	// no relatório, por construção.
	if n := semParDaVariante(t, txt, nat, res); n != 1 {
		t.Errorf("sem par pelo oráculo estrito = %d, quero 1", n)
	}
}

func TestVariante_AproximadoRecusaDigitoDiferente(t *testing.T) {
	// 50012345 contra 5001234: distância 1, mas tem dígito; o dígito trocado
	// não casa (tamanhos diferentes), e o aproximado não pode casar.
	ocrL := [][]palT{imagemRBc, em(72, 100, "Processo 50012345")}
	natL := []natT{{texto: "Processo 5001234", x: 72, y: 100}}
	res, _, _ := rodarVariante(ocrL, natL, opcoesVariante{aproximado: true})
	if len(res.trocadas) != 0 || res.paresAproximados != 0 {
		t.Errorf("aproximado trocou %v com %d par(es) aproximado(s); dígito exige igualdade", res.trocadas, res.paresAproximados)
	}
	// Dígito no nativo e não no OCR também não.
	ocrL = [][]palT{imagemRBc, em(72, 100, "Anexo itemk")}
	natL = []natT{{texto: "Anexo item7", x: 72, y: 100}}
	if res, _, _ := rodarVariante(ocrL, natL, opcoesVariante{aproximado: true}); len(res.trocadas) != 0 {
		t.Errorf("aproximado casou itemk com item7: trocou %v", res.trocadas)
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

func TestVariante_GeometriaCampoEmDuasLinhasTSV(t *testing.T) {
	// A mesma linha nativa lida em duas linhas do tsv na mesma altura.
	ocrL := [][]palT{imagemRBc, em(72, 100, "Assinado em"), em(138, 100, "06/11/2025")}
	natL := []natT{assinadoVar}
	if base, _, _ := rodarVariante(ocrL, natL, opcoesVariante{}); len(base.trocadas) != 0 {
		t.Fatalf("a RBc recusa campo em duas linhas do tsv: trocou %v", base.trocadas)
	}
	res, txt, nat := rodarVariante(ocrL, natL, opcoesVariante{geometria: true})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if n := semParDaVariante(t, txt, nat, res); n != 0 {
		t.Errorf("geometria tirou %d pedaço(s) sem par", n)
	}
}

func TestVariante_GeometriaCampoNaoContiguo(t *testing.T) {
	// Uma palavra de outra altura no meio do campo, na ordem do tsv.
	linha := []palT{{"Assinado", 72, 100, tamRBc}, {"em", 123, 100, tamRBc}, {"QQQQ", 300, 400, tamRBc}, {"06/11/2025", 138, 100, tamRBc}}
	ocrL := [][]palT{imagemRBc, linha}
	natL := []natT{assinadoVar}
	if base, _, _ := rodarVariante(ocrL, natL, opcoesVariante{}); len(base.trocadas) != 0 {
		t.Fatalf("a RBc recusa campo não contíguo: trocou %v", base.trocadas)
	}
	res, _, _ := rodarVariante(ocrL, natL, opcoesVariante{geometria: true})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025 QQQQ"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
}

func TestVariante_CombinadaJuntaAsTres(t *testing.T) {
	ocrL := [][]palT{imagemRBc, em(72, 100, "Assinadu em"), em(138, 100, "06/11/2025 xm")}
	natL := []natT{assinadoVar}
	for _, op := range []opcoesVariante{{sobra: true}, {aproximado: true}, {geometria: true}} {
		if res, _, _ := rodarVariante(ocrL, natL, op); len(res.trocadas) != 0 {
			t.Errorf("%+v sozinha trocou %v; o caso pede as três", op, res.trocadas)
		}
	}
	res, _, _ := rodarVariante(ocrL, natL, opcoesVariante{sobra: true, aproximado: true, geometria: true})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025 xm"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if res.paresAproximados != 1 || res.pedacosMantidos != 1 {
		t.Errorf("aproximados %d, mantidos %d; quero 1 e 1", res.paresAproximados, res.pedacosMantidos)
	}
}

// paginasGeradasVar: os casos da spec e 3000 páginas do gerador das
// propriedades da RBc.
func paginasGeradasVar() []paginaGerRBc {
	r := rand.New(rand.NewPCG(20261228, 1))
	var ps []paginaGerRBc
	for _, c := range casosRBc() {
		ps = append(ps, paginaGerRBc{ocr: c.ocr, nat: c.nat, acima: c.acima})
	}
	for range 3000 {
		ps = append(ps, gerarPaginaRBc(r))
	}
	return ps
}

// Sem opção nenhuma, a variante é a RBc da produção, byte a byte.
func TestVariante_SemOpcaoIgualARBc(t *testing.T) {
	for n, p := range paginasGeradasVar() {
		txt, cx := paginaOCRT(p.ocr...)
		nativo, geo := geoT(p.nat...)
		got := juntarVariante(txt, nativo, p.acima, geo, cx, opcoesVariante{})
		want := juntarPosicionalDetalhado(txt, nativo, p.acima, geo, cx)
		if !mesmaRBc(got, want) {
			t.Fatalf("página %d: variante %+v, RBc %+v", n, got, want)
		}
	}
}

// Propriedades das quatro variantes no gerador: nenhuma ficha nativa some
// (8.3.1), a garantia por linha vale, e só o aproximado tira pedaço do OCR
// sem par estrito; com_sobra e geometria agem onde a RBc agiu e mais.
func TestVariante_Propriedades(t *testing.T) {
	agiu := map[string]int{}
	rbc := 0
	for n, p := range paginasGeradasVar() {
		txt, cx := paginaOCRT(p.ocr...)
		nativo, geo := geoT(p.nat...)
		nat := linhasNativas(nativo)
		if len(juntarPosicionalDetalhado(txt, nativo, p.acima, geo, cx).trocadas) > 0 {
			rbc++
		}
		for _, v := range variantesMedidor {
			res := juntarVariante(txt, nativo, p.acima, geo, cx, v.op)
			onde := fmt.Sprintf("página %d, %s (ocr %q, nativo %q, saída %q)", n, v.nome, txt, nativo, res.saida)
			if len(res.trocadas) > 0 {
				agiu[v.nome]++
			}
			if err := conferirP1(nativo, res.saida); err != nil {
				t.Errorf("%s: %v", onde, err)
			}
			if err := conferirP4(txt, nat, res.comoRBc()); err != nil {
				t.Errorf("%s: %v", onde, err)
			}
			tirados, trazidos, err := pedacosTirados(txt, nat, res.comoRBc())
			if err != nil {
				t.Errorf("%s: %v", onde, err)
				continue
			}
			if sem := semParOraculo(tirados, trazidos); sem > res.paresAproximados {
				t.Errorf("%s: %d pedaço(s) sem par, só %d par(es) aproximado(s)", onde, sem, res.paresAproximados)
			}
		}
	}
	for _, nome := range []string{"com_sobra", "geometria", "combinada"} {
		if agiu[nome] <= rbc {
			t.Errorf("%s agiu em %d páginas, a RBc em %d; quero mais", nome, agiu[nome], rbc)
		}
	}
}

// O medidor soma as chaves var.* na página medida.
func TestMedirPaginaJuncao_Variantes(t *testing.T) {
	txt, cx := paginaOCRT(imagemRBc, em(72, 100, "Assinado xm 06/11/2025"))
	nativo, geo := geoT(assinadoVar)
	task := ocrTask{pageNum: 1, fallback: nativo, motivo: motivoImagemDescoberta, geo: geo}
	e := entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: txt, TextoTxt: txt, TSV: cx}
	r := novoRelatorioMedicao()
	medirPaginaJuncao(t, &r, task, e, &temposMedidor{soContagem: true})
	want := map[string]float64{
		"rbc.linhas_trocadas":                        0,
		"rbc.linhas_inseridas":                       1,
		"var.com_sobra.linhas_trocadas":              1,
		"var.com_sobra.linhas_inseridas":             0,
		"var.com_sobra.pedacos_mantidos":             1,
		"var.com_sobra.linhas_trocadas_sem_par":      1,
		"var.com_sobra.palavras_ocr_tiradas_sem_par": 0,
		"var.com_sobra.fichas_nativas_perdidas":      0,
		"var.com_sobra.paginas_agiu":                 1,
		"var.com_sobra.paginas_saida_diferente_rbc":  1,
		"var.com_sobra.bytes":                        float64(len("TEXTO DA IMAGEM\nAssinado em 05/11/2025 xm")),
		"var.aproximado.linhas_trocadas":             0,
		"var.aproximado.linhas_inseridas":            1,
		"var.geometria.linhas_trocadas":              0,
		"var.combinada.linhas_trocadas":              1,
		"var.conferencia_base_divergente":            0,
	}
	for k, v := range want {
		if got, ok := r.valores[k]; !ok || got != v {
			t.Errorf("%s = %v (presente %t), quero %v", k, got, ok, v)
		}
	}
	// Onde a variante não age, a saída é a da RBc: mesmos bytes e repetidas.
	for _, k := range []string{"bytes", "palavras_repetidas"} {
		if r.valores["var.aproximado."+k] != r.valores["rbc."+k] {
			t.Errorf("var.aproximado.%s = %v, rbc.%s = %v", k, r.valores["var.aproximado."+k], k, r.valores["rbc."+k])
		}
	}
}

// Página fora da RBc (reserva ou sem nativo): as variantes saem como a RBc e
// não contam linhas.
func TestMedirPaginaJuncao_VariantesNaReserva(t *testing.T) {
	r := novoRelatorioMedicao()
	branco := entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: "  ", TextoTxt: "  "}
	medirPaginaJuncao(t, &r, tarefaJuncao(1), branco, &temposMedidor{soContagem: true})
	for _, v := range variantesMedidor {
		p := "var." + v.nome + "."
		if r.valores[p+"bytes"] != r.valores["rbc.bytes"] || r.valores[p+"linhas_trocadas"] != 0 || r.valores[p+"linhas_inseridas"] != 0 {
			t.Errorf("%s: bytes %v (rbc %v), trocadas %v, inseridas %v", v.nome, r.valores[p+"bytes"], r.valores["rbc.bytes"],
				r.valores[p+"linhas_trocadas"], r.valores[p+"linhas_inseridas"])
		}
	}
}

// chavesAntigasMedidor: as chaves que o relatório tinha antes da etapa 1
// (HEAD 22a64d1), escritas à mão para a lista não mudar junto com o código.
var chavesAntigasMedidor = func() []string {
	ks := []string{
		"zips", "pdfs", "pdfs_recusados", "paginas_juncao", "paginas_reserva",
		"linhas_nativas", "palavras_nativas", "fichas_nativas", "fichas_nativas_digito",
		"r100m.palavras_perdidas", "r100m.fichas_perdidas", "r100m.fichas_digito_perdidas",
		"r100m.linhas_inseridas", "r100m.palavras_repetidas", "r100m.bytes",
		"ocr.stdout_ms_total", "ocr.blocos_erro", "ocr.paginas_erro", "zip.sem_rbc_ms_total",
		"queda.sem_caixas", "queda.sem_geo", "queda.rotacao", "queda.user_unit",
		"queda.caixa_nao_reconhecida", "queda.nativas_desalinhadas", "queda.ocr_desalinhado",
		"rbc.paginas_agiu", "rbc.palavras_perdidas", "rbc.fichas_perdidas", "rbc.fichas_digito_perdidas",
		"rbc.linhas_inseridas", "rbc.palavras_repetidas", "rbc.bytes", "rbc.linhas_trocadas",
		"rbc.insercoes_induzidas", "rbc.paginas_saida_diferente",
		"aceite.linhas_r100m_fora_da_rbc", "aceite.fichas_nativas_perdidas_rbc",
		"aceite.palavras_ocr_tiradas_sem_par", "aceite.divergencias_pipeline",
		"pares.igual", "pares.dobra", "pares.digito", "pares.com_digito", "pares.digito_diferente",
		"pares.digito_difs_1", "pares.digito_difs_2", "pares.digito_difs_3_ou_mais",
		"info.pedaco_curto_a_menos",
		"ocr.caixas_ms_total", "ocr.blocos_tempo_erro", "ocr.blocos_txt_igual", "ocr.blocos_txt_diferente", "ocr.palavras_txt_diferentes",
		"zip.com_rbc_ms_total",
		"diag.trocadas.ja_presente_r100m", "diag.trocadas.inserida_r100m", "diag.linhas_avaliadas",
	}
	for _, c := range []string{"trocada", "queda", "inelegivel", "campo_vazio", "campo_nao_contiguo",
		"campo_duas_linhas_tsv", "campo_sem_ficha", "sem_par_palavra", "sem_par_digito_fora_do_limite",
		"sem_par_digito_sem_candidato", "sem_par_curto", "outra"} {
		ks = append(ks, "diag.ins_r100m."+c)
	}
	for _, regra := range []string{"r100m", "rbc"} {
		for _, o := range []string{"campo_mantido", "insercao_outra", "insercao_sem_posicao", "outras"} {
			ks = append(ks, "diag."+regra+".repetidas."+o)
		}
	}
	for _, f := range []string{"0", "1", "2", "3_ou_mais"} {
		ks = append(ks, "diag.sem_par_todas."+f, "diag.sem_par_ins."+f)
	}
	for _, p := range []string{"palavra", "curto", "digito_fora_do_limite", "digito_sem_candidato"} {
		ks = append(ks, "diag.sem_par_ins_pedacos."+p)
	}
	return ks
}()

// As chaves antigas continuam todas no relatório zerado, e toda chave nova é
// var.* ou diag2.*.
func TestRelatorioMedicao_ChavesAntigasIntactas(t *testing.T) {
	r := novoRelatorioMedicao()
	for _, k := range chavesAntigasMedidor {
		if _, ok := r.valores[k]; !ok {
			t.Errorf("chave antiga %q sumiu do relatório zerado", k)
		}
	}
	for k := range r.valores {
		if !slices.Contains(chavesAntigasMedidor, k) && !strings.HasPrefix(k, "var.") && !strings.HasPrefix(k, "diag2.") {
			t.Errorf("chave nova %q fora de var.* e diag2.*", k)
		}
	}
	for _, k := range slices.Concat(chavesMedidorVar, chavesMedidorDiag2) {
		if slices.Contains(chavesAntigasMedidor, k) {
			t.Errorf("chave nova %q repete uma antiga", k)
		}
	}
}

// Os valores das chaves antigas saem iguais com e sem a etapa 1, e sem ela o
// relatório só tem as chaves antigas.
func TestMedirPaginaJuncao_Etapa1NaoMudaChavesAntigas(t *testing.T) {
	paginas := []struct {
		task ocrTask
		e    entradaCacheOCR
	}{}
	for _, p := range paginasGeradasVar()[:400] {
		txt, cx := paginaOCRT(p.ocr...)
		nativo, geo := geoT(p.nat...)
		paginas = append(paginas, struct {
			task ocrTask
			e    entradaCacheOCR
		}{ocrTask{pageNum: 1, fallback: nativo, motivo: motivoImagemDescoberta, geo: geo, linhasAcima: p.acima},
			entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: txt, TextoTxt: txt, TSV: cx}})
	}
	medir := func(etapa1 bool) relatorioMedicao {
		antigo := medirEtapa1
		medirEtapa1 = etapa1
		defer func() { medirEtapa1 = antigo }()
		r := novoRelatorioMedicao()
		for _, p := range paginas {
			medirPaginaJuncao(t, &r, p.task, p.e, &temposMedidor{soContagem: true})
		}
		return r
	}
	com, sem := medir(true), medir(false)
	for k, v := range sem.valores {
		if !slices.Contains(chavesAntigasMedidor, k) && v != 0 {
			t.Errorf("sem a etapa 1, a chave %q saiu com %v", k, v)
		}
	}
	antigas := func(v map[string]float64) map[string]float64 {
		c := maps.Clone(v)
		maps.DeleteFunc(c, func(k string, _ float64) bool { return !slices.Contains(chavesAntigasMedidor, k) })
		return c
	}
	if a, b := antigas(com.valores), antigas(sem.valores); !maps.Equal(a, b) {
		for k := range a {
			if a[k] != b[k] {
				t.Errorf("%s: com a etapa 1 %v, sem ela %v", k, a[k], b[k])
			}
		}
	}
	if com.valores["var.combinada.linhas_trocadas"] <= com.valores["rbc.linhas_trocadas"] {
		t.Errorf("as variantes não agiram nas páginas do teste: combinada %v, rbc %v",
			com.valores["var.combinada.linhas_trocadas"], com.valores["rbc.linhas_trocadas"])
	}
}

// paginaConferencia: a página do caso 02 (data lida errada), com a tarefa e a
// saída da RBc.
func paginaConferencia() (ocrTask, string, string, bool, *ocr.CaixasPagina) {
	txt, cx := paginaOCRT(imagemRBc, em(72, 100, "Assinado em 06/11/2025"))
	nativo, geo := geoT(assinadoVar)
	task := ocrTask{pageNum: 1, fallback: nativo, motivo: motivoImagemDescoberta, geo: geo}
	saidaRBc, comOCR := conteudoAposOCRComCaixas(task, txt, cx)
	return task, txt, saidaRBc, comOCR, cx
}

// trocarJuncaoVariante troca juntarVarianteMedidor até o fim do teste: estraga
// muda o resultado da variante de opções op (as outras ficam corretas).
func trocarJuncaoVariante(t *testing.T, alvo opcoesVariante, estraga func(*resultadoVariante)) {
	antiga := juntarVarianteMedidor
	t.Cleanup(func() { juntarVarianteMedidor = antiga })
	juntarVarianteMedidor = func(ocrText, nativo string, linhasAcima int, geo *geometriaNativa, caixas *ocr.CaixasPagina, op opcoesVariante) resultadoVariante {
		res := antiga(ocrText, nativo, linhasAcima, geo, caixas, op)
		if op == alvo {
			estraga(&res)
		}
		return res
	}
}

// A conferência base pega uma variante sem opção que difere da RBc.
func TestSomarVariantes_ConferenciaBase(t *testing.T) {
	task, txt, saidaRBc, comOCR, cx := paginaConferencia()
	r := novoRelatorioMedicao()
	if f := somarVariantes(&r, task, txt, saidaRBc, comOCR, cx); len(f) != 0 {
		t.Fatalf("falhas na página correta: %q", f)
	}
	trocarJuncaoVariante(t, opcoesVariante{}, func(res *resultadoVariante) { res.saida += "!" })
	r = novoRelatorioMedicao()
	if f := somarVariantes(&r, task, txt, saidaRBc, comOCR, cx); len(f) != 1 || r.valores["var.conferencia_base_divergente"] != 1 {
		t.Errorf("variante quebrada: falhas %q, divergência %v; quero 1 e 1", f, r.valores["var.conferencia_base_divergente"])
	}
}

// Uma linha declarada trocada que não está na saída reprova a P4 da variante
// (a 8.3.2 dela confiaria na troca declarada).
func TestSomarVariantes_ConferenciaP4(t *testing.T) {
	task, txt, saidaRBc, comOCR, cx := paginaConferencia()
	alvo := variantesMedidor[0].op
	trocarJuncaoVariante(t, alvo, func(res *resultadoVariante) { res.saida = "TEXTO DA IMAGEM" })
	r := novoRelatorioMedicao()
	f := somarVariantes(&r, task, txt, saidaRBc, comOCR, cx)
	p := "var." + variantesMedidor[0].nome + "."
	if len(f) != 1 || r.valores[p+"conferencia_p4_erro"] != 1 {
		t.Errorf("falhas %q, %sconferencia_p4_erro %v; quero 1 e 1", f, p, r.valores[p+"conferencia_p4_erro"])
	}
	for _, v := range variantesMedidor[1:] {
		if n := r.valores["var."+v.nome+".conferencia_p4_erro"]; n != 0 {
			t.Errorf("%s: conferencia_p4_erro %v, quero 0", v.nome, n)
		}
	}
}

// Uma saída com pedaço que nem o OCR nem as linhas nativas explicam reprova a
// conferência dos pedaços tirados.
func TestSomarVariantes_ConferenciaTirados(t *testing.T) {
	task, txt, saidaRBc, comOCR, cx := paginaConferencia()
	alvo := variantesMedidor[1].op
	trocarJuncaoVariante(t, alvo, func(res *resultadoVariante) { res.saida += "\nZZZZ" })
	r := novoRelatorioMedicao()
	f := somarVariantes(&r, task, txt, saidaRBc, comOCR, cx)
	p := "var." + variantesMedidor[1].nome + "."
	if len(f) != 1 || r.valores[p+"conferencia_erro"] != 1 {
		t.Errorf("falhas %q, %sconferencia_erro %v; quero 1 e 1", f, p, r.valores[p+"conferencia_erro"])
	}
}
