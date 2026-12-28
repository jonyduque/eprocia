package etl

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"eprocia/internal/ocr"
)

// Diagnóstico do ganho da RBc (chaves diag.*): de onde vêm as palavras
// repetidas e por que a RBc não trocou uma linha. Só contagens; refaz os
// passos de juntarPosicionalDetalhado com as mesmas funções, sem mudar a
// regra. Fica sem tag, como os outros auxiliares do medidor.

// Sufixos das classes de diag.ins_r100m.<classe>: cada linha nativa que a
// R100m insere cai em exatamente uma, então a soma é r100m.linhas_inseridas.
const (
	diagTrocada            = "trocada"                       // a RBc trocou a linha
	diagQueda              = "queda"                         // a página caiu na R100m (queda.*)
	diagInelegivel         = "inelegivel"                    // linha invisível, girada ou sem tamanho
	diagCampoVazio         = "campo_vazio"                   // nenhuma palavra do OCR na faixa
	diagCampoNaoContiguo   = "campo_nao_contiguo"            // palavra alheia no meio do campo
	diagCampoDuasLinhas    = "campo_duas_linhas_tsv"         // campo em mais de uma linha do tsv
	diagCampoSemFicha      = "campo_sem_ficha"               // campo só de pedaços curtos sem dígito
	diagSemParPalavra      = "sem_par_palavra"               // pedaço de 3+ runas sem dígito sem par
	diagSemParDigitoLimite = "sem_par_digito_fora_do_limite" // pedaço com dígito que só casaria sem o limite
	diagSemParDigito       = "sem_par_digito_sem_candidato"  // pedaço com dígito sem candidato
	diagSemParCurto        = "sem_par_curto"                 // só pedaços de 1 ou 2 runas sem dígito sem par
	diagOutra              = "outra"                         // nenhuma das anteriores (deve ficar em 0)
)

// diagClassesIns: as classes de diag.ins_r100m, na ordem do relatório.
var diagClassesIns = []string{
	diagTrocada, diagQueda, diagInelegivel, diagCampoVazio, diagCampoNaoContiguo,
	diagCampoDuasLinhas, diagCampoSemFicha, diagSemParPalavra, diagSemParDigitoLimite,
	diagSemParDigito, diagSemParCurto, diagOutra,
}

// Classes de um pedaço do OCR sem par (diag.sem_par_ins_pedacos.<classe>).
const (
	pedacoPalavra      = "palavra"
	pedacoCurto        = "curto"
	pedacoDigitoLimite = "digito_fora_do_limite"
	pedacoDigito       = "digito_sem_candidato"
)

// Origens das palavras repetidas (diag.<regra>.repetidas.<origem>); a soma é
// <regra>.palavras_repetidas.
const (
	origemCampoMantido = "campo_mantido"        // a linha inserida repete o campo dela, que ficou no OCR
	origemInsercao     = "insercao_outra"       // a linha inserida repete outra coisa
	origemSemPosicao   = "insercao_sem_posicao" // linha inserida numa página sem campos (queda)
	origemOutras       = "outras"               // o resto (na RBc, a linha trocada traz a mais)
)

var diagOrigens = []string{origemCampoMantido, origemInsercao, origemSemPosicao, origemOutras}

var diagFaixasSemPar = []string{"0", "1", "2", "3_ou_mais"}

// chavesMedidorDiag: todas as chaves diag.*, gravadas com 0 quando nada foi
// somado.
var chavesMedidorDiag = func() []string {
	var ks []string
	for _, c := range diagClassesIns {
		ks = append(ks, "diag.ins_r100m."+c)
	}
	ks = append(ks, "diag.trocadas.ja_presente_r100m", "diag.trocadas.inserida_r100m", "diag.linhas_avaliadas")
	for _, regra := range []string{"r100m", "rbc"} {
		for _, o := range diagOrigens {
			ks = append(ks, "diag."+regra+".repetidas."+o)
		}
	}
	for _, f := range diagFaixasSemPar {
		ks = append(ks, "diag.sem_par_todas."+f, "diag.sem_par_ins."+f)
	}
	for _, p := range []string{pedacoPalavra, pedacoCurto, pedacoDigitoLimite, pedacoDigito} {
		ks = append(ks, "diag.sem_par_ins_pedacos."+p)
	}
	return ks
}()

// campoDiag é o campo de uma linha nativa visto pelo diagnóstico.
type campoDiag struct {
	motivo  string   // classe de diagClassesIns; "" quando o campo seria trocado
	pedacos []string // pedacosMedidor das palavras atribuídas à linha
	semPar  []string // pedaços do campo (pedacosRBc) sem par na linha
	classes []string // classe de cada pedaço de semPar
}

// diagPagina: o que medirPaginaJuncao já tem de uma página da junção.
type diagPagina struct {
	tarefa               ocrTask
	texto, txt           string // OCR pelo stdout (R100m) e pelo .txt (RBc)
	saidaR100m, saidaRBc string
	reserva, comOCR      bool // reserva pelo stdout; comOCR da RBc
	caixas               *ocr.CaixasPagina
	linhasInfo           []infoLinhaNativa // diag2: por linha nativa; nil sem a informação
}

// somarDiagRBc soma as chaves diag.* de uma página. As condições seguem as das
// chaves que cada decomposição fecha: diag.ins_r100m com r100m.linhas_inseridas
// (sem reserva e com nativo, presença sobre o stdout); diag.trocadas com
// rbc.linhas_trocadas (RBc avaliada); diag.<regra>.repetidas com
// <regra>.palavras_repetidas (toda página).
func somarDiagRBc(r *relatorioMedicao, p diagPagina) {
	nativo := p.tarefa.fallback
	nat := linhasNativas(nativo)
	natNFC := make([]string, len(nat))
	for i, l := range nat {
		natNFC[i] = emNFC(l)
	}

	avaliada := p.comOCR && nativo != ""
	var res resultadoRBc
	var campos []campoDiag // nil: página sem campos (não avaliada ou queda)
	if avaliada {
		res = juntarPosicionalDetalhado(p.txt, nativo, p.tarefa.linhasAcima, p.tarefa.geo, p.caixas)
		if res.queda == quedaNenhuma {
			campos = analisarCampos(p.txt, nat, p.tarefa.geo, p.caixas)
		}
	}

	// 1. Linhas que a R100m insere.
	var insR100m []int
	if !p.reserva && nativo != "" {
		for i, pres := range presencaR100m(natNFC, emNFC(p.texto)) {
			if !pres {
				insR100m = append(insR100m, i)
			}
		}
	}
	for _, i := range insR100m {
		classe := classeLinhaInserida(i, avaliada, res, campos)
		r.somar("diag.ins_r100m."+classe, 1)
		if classe == diagInelegivel && medirEtapa1 {
			somarDiag2Inelegivel(r, p, i)
		}
		if classe == diagTrocada || classe == diagQueda || classe == diagOutra {
			continue
		}
		r.somar("diag.sem_par_ins."+faixaSemPar(len(campos[i].semPar)), 1)
		for _, c := range campos[i].classes {
			r.somar("diag.sem_par_ins_pedacos."+c, 1)
		}
	}

	// 2. Linhas trocadas, pela presença na R100m.
	if avaliada {
		for _, i := range res.trocadas {
			if res.presenteR100m[i] {
				r.somar("diag.trocadas.ja_presente_r100m", 1)
			} else {
				r.somar("diag.trocadas.inserida_r100m", 1)
			}
		}
	}

	// 4. Pedaços sem par por linha não trocada, nas páginas com campos.
	if campos != nil {
		r.somar("diag.linhas_avaliadas", float64(len(nat)))
		for i := range nat {
			if !slices.Contains(res.trocadas, i) {
				r.somar("diag.sem_par_todas."+faixaSemPar(len(campos[i].semPar)), 1)
			}
		}
	}

	// 3. Palavras repetidas por origem, com as mesmas entradas de repetidas.
	pedNat := pedacosMedidor(nativo)
	camposDe := func(idx []int) [][]string {
		if campos == nil {
			return nil
		}
		out := make([][]string, len(idx))
		for k, i := range idx {
			out[k] = campos[i].pedacos
		}
		return out
	}
	linhasDe := func(idx []int) [][]string {
		out := make([][]string, len(idx))
		for k, i := range idx {
			out[k] = pedacosMedidor(nat[i])
		}
		return out
	}
	for o, v := range decomporRepetidas(pedNat, pedacosMedidor(p.texto), pedacosMedidor(p.saidaR100m), linhasDe(insR100m), camposDe(insR100m)) {
		r.somar("diag.r100m.repetidas."+o, float64(v))
	}
	var insRBc []int
	if avaliada {
		insRBc = res.inseridas
	}
	for o, v := range decomporRepetidas(pedNat, pedacosMedidor(p.txt), pedacosMedidor(p.saidaRBc), linhasDe(insRBc), camposDe(insRBc)) {
		r.somar("diag.rbc.repetidas."+o, float64(v))
	}
}

// classeLinhaInserida dá a classe da linha i, que a R100m insere.
func classeLinhaInserida(i int, avaliada bool, res resultadoRBc, campos []campoDiag) string {
	switch {
	case !avaliada:
		return diagOutra
	case slices.Contains(res.trocadas, i):
		return diagTrocada
	case !slices.Contains(res.inseridas, i):
		return diagOutra // presente na RBc sem troca: não deveria acontecer (d2)
	case res.queda != quedaNenhuma:
		return diagQueda
	case campos == nil || campos[i].motivo == "":
		return diagOutra // o diagnóstico trocaria e a regra não trocou
	}
	return campos[i].motivo
}

func faixaSemPar(n int) string {
	if n >= 3 {
		return diagFaixasSemPar[3]
	}
	return diagFaixasSemPar[n]
}

// analisarCampos refaz a atribuição de juntarPosicionalDetalhado (página que
// passou pelas pré-condições) e diagnostica o campo de cada linha nativa.
func analisarCampos(ocrText string, nat []string, geo *geometriaNativa, caixas *ocr.CaixasPagina) []campoDiag {
	b, ok := caixaRenderizada(geo, caixas.Largura, caixas.Altura)
	if !ok {
		return nil
	}
	tsv, ok := alinharTSV(linhasDoOCR(ocrText), caixas.Palavras)
	if !ok {
		return nil
	}
	dono := atribuirPalavras(caixas, b, geo.linhas)
	out := make([]campoDiag, len(nat))
	for i := range nat {
		out[i] = diagnosticarCampo(i, nat[i], geo.linhas[i], dono, tsv, caixas.Palavras)
	}
	return out
}

// diagnosticarCampo segue a ordem de campoDaLinha (3.6) e devolve o primeiro
// motivo que impede a troca; a elegibilidade da linha (3.4) vem antes. Com
// pedaço sem par, a classe da linha é a do pior pedaço: palavra, dígito fora
// do limite, dígito sem candidato, curto.
func diagnosticarCampo(i int, linha string, pos linhaNativaPos, dono []int, tsv []linhaTSV, palavras []ocr.PalavraOCR) campoDiag {
	var idx []int
	for w, d := range dono {
		if d == i {
			idx = append(idx, w)
		}
	}
	textos := make([]string, 0, len(idx))
	for _, w := range idx {
		textos = append(textos, palavras[w].Texto)
	}
	campo := strings.Join(textos, " ")
	natPed := pedacosRBc(linha)
	c := campoDiag{pedacos: pedacosMedidor(campo), semPar: pedacosSemPar(pedacosRBc(campo), natPed)}
	for _, o := range c.semPar {
		c.classes = append(c.classes, classePedacoSemPar(o, natPed))
	}
	switch {
	case !pos.elegivel || !finito(pos.x0, pos.x1, pos.y, pos.tam) || pos.tam <= 0:
		c.motivo = diagInelegivel
	case len(idx) == 0:
		c.motivo = diagCampoVazio
	case idx[len(idx)-1]+1-idx[0] != len(idx):
		c.motivo = diagCampoNaoContiguo
	case cruzaLinhasTSV(idx[0], idx[len(idx)-1]+1, tsv):
		c.motivo = diagCampoDuasLinhas
	case len(fichasDoTexto(emNFC(campo))) == 0:
		c.motivo = diagCampoSemFicha
	case slices.Contains(c.classes, pedacoPalavra):
		c.motivo = diagSemParPalavra
	case slices.Contains(c.classes, pedacoDigitoLimite):
		c.motivo = diagSemParDigitoLimite
	case slices.Contains(c.classes, pedacoDigito):
		c.motivo = diagSemParDigito
	case slices.Contains(c.classes, pedacoCurto):
		c.motivo = diagSemParCurto
	}
	return c
}

// cruzaLinhasTSV: o campo de inicio a fim-1 passa do fim da linha do tsv em
// que começa (a mesma conta de campoDaLinha).
func cruzaLinhasTSV(inicio, fim int, tsv []linhaTSV) bool {
	for _, t := range tsv {
		if inicio >= t.inicio && inicio < t.fim {
			return fim > t.fim
		}
	}
	return false
}

// pedacosSemPar é parear (mesmas etapas, mesma ordem, mesmo consumo) devolvendo
// os pedaços do OCR que ficaram sem par, na ordem do campo.
func pedacosSemPar(ocrPed, nat []string) []string {
	feito := make([]bool, len(ocrPed))
	usado := make([]bool, len(nat))
	for _, tipo := range []tipoPar{parIgual, parDobra, parDigito} {
		for i, o := range ocrPed {
			if feito[i] {
				continue
			}
			for j, n := range nat {
				if usado[j] {
					continue
				}
				if ok, _ := casaPedaco(o, n, tipo); ok {
					feito[i], usado[j] = true, true
					break
				}
			}
		}
	}
	var sem []string
	for i, o := range ocrPed {
		if !feito[i] {
			sem = append(sem, o)
		}
	}
	return sem
}

// classePedacoSemPar: com dígito, "fora do limite" quando algum pedaço da
// linha nativa (usado ou não por outro par) casaria por dígito trocado sem o
// limite de 3.7; sem dígito, palavra (3+ runas) ou curto.
func classePedacoSemPar(o string, nat []string) string {
	if !temDigito(o) {
		if utf8.RuneCountInString(o) >= juncaoMinRunasPalavra {
			return pedacoPalavra
		}
		return pedacoCurto
	}
	for _, n := range nat {
		if digitoForaDoLimite(o, n) {
			return pedacoDigitoLimite
		}
	}
	return pedacoDigito
}

// digitoForaDoLimite: o e n casariam por dígito trocado (3.7) se não houvesse o
// limite max(1, D/2), e passam dele.
func digitoForaDoLimite(o, n string) bool {
	a, b := []rune(dobrar(o)), []rune(dobrar(n))
	if len(a) != len(b) || !temDigito(string(a)) || !temDigito(string(b)) {
		return false
	}
	d, difs := 0, 0
	for i := range a {
		ambos := unicode.IsDigit(a[i]) && unicode.IsDigit(b[i])
		if ambos {
			d++
		}
		if a[i] != b[i] {
			if !ambos {
				return false
			}
			difs++
		}
	}
	return difs > max(1, d/2)
}

// decomporRepetidas reparte repetidas(nativo, ocr, saida) por origem. Por
// pedaço w, o excesso e = max(0, saída − max(nativo, OCR)); a parte das
// linhas inseridas é min(e, ocorrências de w nas linhas inseridas); dela, o
// campo mantido leva até a soma, por linha inserida, de min(na linha, no campo
// dela); o resto da parte inserida é insercao_outra (ou insercao_sem_posicao
// quando campos é nil e há linha inserida), e o que sobra de e é outras. Na
// R100m a saída é o OCR mais as inseridas, então outras fica em 0.
func decomporRepetidas(nativo, ocrPed, saida []string, inseridas, campos [][]string) map[string]int {
	noNat, noOCR := contarFichas(nativo), contarFichas(ocrPed)
	ins, dup := map[string]int{}, map[string]int{}
	for k, l := range inseridas {
		cl := contarFichas(l)
		var cf map[string]int
		if campos != nil {
			cf = contarFichas(campos[k])
		}
		for w, v := range cl {
			ins[w] += v
			dup[w] += min(v, cf[w])
		}
	}
	out := map[string]int{}
	for w, n := range contarFichas(saida) {
		e := max(0, n-max(noNat[w], noOCR[w]))
		if e == 0 {
			continue
		}
		parte := min(e, ins[w])
		if campos == nil {
			out[origemSemPosicao] += parte
		} else {
			cm := min(parte, dup[w])
			out[origemCampoMantido] += cm
			out[origemInsercao] += parte - cm
		}
		out[origemOutras] += e - parte
	}
	return out
}
