package etl

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"eprocia/internal/ocr"
)

// Variantes da junção medidas no cache (etapa 1 da RBc, chaves var.*). Não
// são código de produção: refazem os passos de juntarPosicionalDetalhado com
// as mesmas funções, mudando só o que cada variante pede. Sem opção nenhuma,
// juntarVariante é a RBc byte a byte (TestVariante_SemOpcaoIgualARBc, e a
// conferência var.conferencia_base_divergente em cada página medida).

// opcoesVariante liga as mudanças sobre a regra da RBc.
type opcoesVariante struct {
	// sobra: troca o campo também com pedaço do OCR sem par e mantém esses
	// pedaços logo depois da linha nativa, na mesma linha.
	sobra bool
	// aproximado: pedaço do OCR de 4+ runas, sem dígito, faz par com pedaço
	// nativo sem dígito a distância de edição ≤ 1 (≤ 2 se o nativo tiver 7+
	// runas), depois das etapas da RBc.
	aproximado bool
	// geometria: o campo são todas as palavras atribuídas à linha nativa,
	// mesmo não contíguas no tsv ou em mais de uma linha do tsv.
	geometria bool
}

// variantesMedidor: as variantes do relatório, na ordem.
var variantesMedidor = []struct {
	nome string
	op   opcoesVariante
}{
	{"com_sobra", opcoesVariante{sobra: true}},
	{"aproximado", opcoesVariante{aproximado: true}},
	{"geometria", opcoesVariante{geometria: true}},
	{"combinada", opcoesVariante{sobra: true, aproximado: true, geometria: true}},
}

// Sufixos das chaves var.<nome>.<sufixo>.
var sufixosVariante = []string{
	"palavras_repetidas",           // repetidas(nativo, OCR do .txt, saída), toda página da junção
	"bytes",                        // tamanho da saída, toda página da junção
	"fichas_nativas_perdidas",      // 8.3.1, toda página da junção
	"palavras_ocr_tiradas_sem_par", // 8.3.2 pelo oráculo estrito, onde a RBc é avaliada
	"linhas_trocadas",              // onde a RBc é avaliada
	"linhas_inseridas",             // onde a RBc é avaliada
	"paginas_agiu",                 // páginas com alguma linha trocada
	"paginas_saida_diferente_rbc",  // páginas com saída diferente da RBc
	"pares_aproximados",            // pares feitos pela etapa aproximada
	"pedacos_mantidos",             // pedaços do OCR sem par mantidos junto da linha
	"linhas_trocadas_sem_par",      // linhas trocadas com algum pedaço sem par mantido
	"conferencia_erro",             // pedacosTirados recusou a saída (deve ficar em 0; reprova)
	"conferencia_p4_erro",          // conferirP4 recusou as trocadas/inseridas declaradas (deve ficar em 0; reprova)
}

// chavesMedidorVar: todas as chaves var.*, gravadas com 0 quando nada foi
// somado.
var chavesMedidorVar = func() []string {
	ks := []string{"var.conferencia_base_divergente"}
	for _, v := range variantesMedidor {
		for _, s := range sufixosVariante {
			ks = append(ks, "var."+v.nome+"."+s)
		}
	}
	return ks
}()

// medirEtapa1 liga as chaves var.* e diag2.* em medirPaginaJuncao; só o teste
// que prova que as chaves antigas não mudam a desliga.
var medirEtapa1 = true

// parAproximado: tipo de par só das variantes, fora dos tipos da produção.
const parAproximado tipoPar = 100

// resultadoVariante: resultadoRBc mais o que só as variantes contam.
type resultadoVariante struct {
	saida            string
	queda            razaoQueda
	trocadas         []int
	inseridas        []int
	presenteR100m    []bool
	pares            []parRBc
	paresAproximados int
	pedacosMantidos  int
	trocadasSemPar   int
}

// comoRBc devolve o resultado no tipo da RBc, para as conferências dela.
func (r resultadoVariante) comoRBc() resultadoRBc {
	return resultadoRBc{saida: r.saida, queda: r.queda, trocadas: r.trocadas, inseridas: r.inseridas,
		presenteR100m: r.presenteR100m, pares: r.pares}
}

// mesmaRBc: a variante deu o mesmo que a RBc da produção.
func mesmaRBc(v resultadoVariante, r resultadoRBc) bool {
	return v.saida == r.saida && v.queda == r.queda && slices.Equal(v.trocadas, r.trocadas) &&
		slices.Equal(v.inseridas, r.inseridas) && slices.Equal(v.presenteR100m, r.presenteR100m) &&
		slices.Equal(v.pares, r.pares)
}

// campoVariante: o campo de uma linha nativa trocada.
type campoVariante struct {
	nat      int
	palavras []int    // índices em caixas.Palavras, crescentes
	sobras   []string // pedaços do OCR sem par, como estavam (em NFC)
	pares    []parRBc
	aprox    int
}

// juntarVariante é juntarPosicionalDetalhado com as opções de op.
func juntarVariante(ocrText, nativo string, linhasAcima int, geo *geometriaNativa, caixas *ocr.CaixasPagina, op opcoesVariante) resultadoVariante {
	nat := linhasNativas(nativo)
	natNFC := make([]string, len(nat))
	for i, l := range nat {
		natNFC[i] = emNFC(l)
	}
	presR := presencaR100m(natNFC, emNFC(ocrText))
	queda := func(r razaoQueda) resultadoVariante {
		res := resultadoVariante{saida: juntarOCRComNativo(ocrText, nativo, linhasAcima), queda: r, presenteR100m: presR}
		for i, p := range presR {
			if !p {
				res.inseridas = append(res.inseridas, i)
			}
		}
		return res
	}

	// Pré-condições (3.2), as mesmas da RBc.
	switch {
	case caixas == nil:
		return queda(quedaSemCaixas)
	case geo == nil:
		return queda(quedaSemGeo)
	case geo.rotacao != 0:
		return queda(quedaRotacao)
	case geo.userUnit != 1:
		return queda(quedaUserUnit)
	case caixas.Largura <= 0 || caixas.Altura <= 0:
		return queda(quedaCaixaNaoReconhecida)
	}
	b, ok := caixaRenderizada(geo, caixas.Largura, caixas.Altura)
	if !ok {
		return queda(quedaCaixaNaoReconhecida)
	}
	if len(geo.linhas) != len(nat) {
		return queda(quedaNativasDesalinhadas)
	}
	for i, l := range geo.linhas {
		if strings.TrimSpace(l.texto) != nat[i] {
			return queda(quedaNativasDesalinhadas)
		}
	}
	linhasOCR := linhasDoOCR(ocrText)
	tsv, ok := alinharTSV(linhasOCR, caixas.Palavras)
	if !ok {
		return queda(quedaOCRDesalinhado)
	}

	dono := atribuirPalavras(caixas, b, geo.linhas)
	var campos []campoVariante
	trocada := make([]bool, len(nat))
	for i := range nat {
		if c, ok := campoDaLinhaVariante(i, nat[i], dono, tsv, caixas.Palavras, op); ok {
			campos = append(campos, c)
			trocada[i] = true
		}
	}
	if len(campos) == 0 {
		return queda(quedaNenhuma)
	}

	// Troca: a linha nativa (e as sobras) no lugar da primeira palavra do
	// campo; as outras palavras do campo saem. Sem geometria o campo é
	// contíguo numa linha do tsv, e isto é a troca da RBc. Uma linha do OCR
	// que ficou sem palavra nenhuma (só com geometria) sai do texto.
	campoDe := make(map[int]int)
	for k, c := range campos {
		for _, w := range c.palavras {
			campoDe[w] = k
		}
	}
	linhas := append([]string(nil), linhasOCR...)
	esvaziada := make([]bool, len(linhasOCR))
	for _, t := range tsv {
		mudou := false
		for w := t.inicio; w < t.fim && !mudou; w++ {
			_, mudou = campoDe[w]
		}
		if !mudou {
			continue
		}
		palavras := strings.Fields(linhasOCR[t.ocr])
		var nova []string
		for w := t.inicio; w < t.fim; w++ {
			k, ok := campoDe[w]
			if !ok {
				nova = append(nova, palavras[w-t.inicio])
				continue
			}
			if c := campos[k]; c.palavras[0] == w {
				nova = append(nova, nat[c.nat])
				nova = append(nova, c.sobras...)
			}
		}
		linhas[t.ocr] = strings.Join(nova, " ")
		esvaziada[t.ocr] = len(nova) == 0
	}
	var ficam []string
	for k, l := range linhas {
		if !esvaziada[k] {
			ficam = append(ficam, l)
		}
	}
	fimEspaco := ocrText[len(strings.TrimRightFunc(ocrText, unicode.IsSpace)):]
	trocado := strings.Join(ficam, "\n") + fimEspaco

	saida, presente := juntarComTrocadas(trocado, nativo, linhasAcima, trocada, presR)
	res := resultadoVariante{saida: saida, queda: quedaNenhuma, presenteR100m: presR}
	for _, c := range campos {
		res.trocadas = append(res.trocadas, c.nat)
		for _, p := range c.pares {
			p.linha = c.nat
			res.pares = append(res.pares, p)
		}
		res.paresAproximados += c.aprox
		res.pedacosMantidos += len(c.sobras)
		if len(c.sobras) > 0 {
			res.trocadasSemPar++
		}
	}
	for i := range nat {
		if !trocada[i] && !presente[i] {
			res.inseridas = append(res.inseridas, i)
		}
	}
	return res
}

// campoDaLinhaVariante é campoDaLinha com as opções de op.
func campoDaLinhaVariante(i int, linha string, dono []int, tsv []linhaTSV, palavras []ocr.PalavraOCR, op opcoesVariante) (campoVariante, bool) {
	var idx []int
	for w, d := range dono {
		if d == i {
			idx = append(idx, w)
		}
	}
	if len(idx) == 0 {
		return campoVariante{}, false
	}
	if !op.geometria {
		if idx[len(idx)-1]+1-idx[0] != len(idx) || cruzaLinhasTSV(idx[0], idx[len(idx)-1]+1, tsv) {
			return campoVariante{}, false
		}
	}
	textos := make([]string, 0, len(idx))
	for _, w := range idx {
		textos = append(textos, palavras[w].Texto)
	}
	campo := strings.Join(textos, " ")
	if len(fichasDoTexto(emNFC(campo))) == 0 {
		return campoVariante{}, false
	}
	crus := pedacosCrus(campo)
	ped := make([]string, len(crus))
	for k, c := range crus {
		ped[k] = normalizarPalavra(c)
	}
	pares, semPar, aprox := parearVariante(ped, pedacosRBc(linha), op.aproximado)
	if len(semPar) > 0 && !op.sobra {
		return campoVariante{}, false
	}
	c := campoVariante{nat: i, palavras: idx, pares: pares, aprox: aprox}
	for _, k := range semPar {
		c.sobras = append(c.sobras, crus[k])
	}
	return c, true
}

// pedacosCrus corta s, em NFC, como pedacosRBc, sem normalizar: as sequências
// de letras e dígitos como estão no texto.
func pedacosCrus(s string) []string {
	return strings.FieldsFunc(emNFC(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// parearVariante é parear com a etapa aproximada opcional no fim. Devolve os
// pares dos pedaços que casaram (na ordem de ocr), os índices dos que ficaram
// sem par e quantos pares vieram da etapa aproximada.
func parearVariante(ocrPed, nat []string, aproximado bool) (pares []parRBc, semPar []int, aprox int) {
	feitos := make([]parRBc, len(ocrPed))
	feito := make([]bool, len(ocrPed))
	usado := make([]bool, len(nat))
	tipos := []tipoPar{parIgual, parDobra, parDigito}
	if aproximado {
		tipos = append(tipos, parAproximado)
	}
	for _, tipo := range tipos {
		for i, o := range ocrPed {
			if feito[i] {
				continue
			}
			for j, n := range nat {
				if usado[j] {
					continue
				}
				var ok bool
				var difs int
				if tipo == parAproximado {
					ok = casaAproximado(o, n)
				} else {
					ok, difs = casaPedaco(o, n, tipo)
				}
				if ok {
					feitos[i] = parRBc{tipo: tipo, ocr: o, nat: n, digito: temDigito(o), difs: difs}
					feito[i], usado[j] = true, true
					if tipo == parAproximado {
						aprox++
					}
					break
				}
			}
		}
	}
	for i := range ocrPed {
		if feito[i] {
			pares = append(pares, feitos[i])
		} else {
			semPar = append(semPar, i)
		}
	}
	return pares, semPar, aprox
}

// casaAproximado: o pedaço do OCR o (4+ runas) e o nativo n, ambos sem dígito,
// a distância de edição ≤ 1, ou ≤ 2 quando n tem 7+ runas. Os pedaços já vêm
// normalizados (NFC, minúsculas, sem acento).
func casaAproximado(o, n string) bool {
	if temDigito(o) || temDigito(n) || utf8.RuneCountInString(o) < 4 {
		return false
	}
	limite := 1
	if utf8.RuneCountInString(n) >= 7 {
		limite = 2
	}
	return distanciaEdicao(o, n) <= limite
}

// distanciaEdicao: Levenshtein por runa.
func distanciaEdicao(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	ant := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range ant {
		ant[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			custo := 1
			if ra[i-1] == rb[j-1] {
				custo = 0
			}
			cur[j] = min(ant[j]+1, cur[j-1]+1, ant[j-1]+custo)
		}
		ant, cur = cur, ant
	}
	return ant[len(rb)]
}

// somarVariantes soma as chaves var.* de uma página da junção. A saída da
// variante é a da RBc onde a RBc não é avaliada (reserva ou sem nativo), para
// os totais de repetidas, bytes e fichas perdidas valerem sobre as mesmas
// páginas que os da RBc; as contagens por linha e 8.3.2 só saem onde a RBc é
// avaliada, como as dela. falhas: um texto fixo (sem texto da página) por
// conferência que falhou: a variante sem opção difere da RBc, ou a P4 ou os
// pedaços tirados recusaram uma variante. Com falha, a medição das variantes
// não vale e o chamador reprova.
func somarVariantes(r *relatorioMedicao, tarefa ocrTask, txt, saidaRBc string, comOCR bool, caixas *ocr.CaixasPagina) (falhas []string) {
	nativo := tarefa.fallback
	avaliada := comOCR && nativo != ""
	nat := linhasNativas(nativo)
	pedNat, pedTxt := pedacosMedidor(nativo), pedacosMedidor(txt)
	fichNat := fichasDoTexto(emNFC(nativo))
	if avaliada {
		base := juntarVarianteMedidor(txt, nativo, tarefa.linhasAcima, tarefa.geo, caixas, opcoesVariante{})
		if !mesmaRBc(base, juntarPosicionalDetalhado(txt, nativo, tarefa.linhasAcima, tarefa.geo, caixas)) {
			r.somar("var.conferencia_base_divergente", 1)
			falhas = append(falhas, "a variante sem opção difere da RBc")
		}
	}
	for _, v := range variantesMedidor {
		p := "var." + v.nome + "."
		saida := saidaRBc
		if avaliada {
			res := juntarVarianteMedidor(txt, nativo, tarefa.linhasAcima, tarefa.geo, caixas, v.op)
			saida = res.saida
			r.somar(p+"linhas_trocadas", float64(len(res.trocadas)))
			r.somar(p+"linhas_inseridas", float64(len(res.inseridas)))
			r.somar(p+"pares_aproximados", float64(res.paresAproximados))
			r.somar(p+"pedacos_mantidos", float64(res.pedacosMantidos))
			r.somar(p+"linhas_trocadas_sem_par", float64(res.trocadasSemPar))
			if len(res.trocadas) > 0 {
				r.somar(p+"paginas_agiu", 1)
			}
			if err := conferirP4(txt, nat, res.comoRBc()); err != nil {
				r.somar(p+"conferencia_p4_erro", 1)
				falhas = append(falhas, v.nome+": a conferência P4 falhou")
			}
			tirados, trazidos, err := pedacosTirados(txt, nat, res.comoRBc())
			if err != nil {
				r.somar(p+"conferencia_erro", 1)
				falhas = append(falhas, v.nome+": a conferência dos pedaços tirados falhou")
			} else {
				r.somar(p+"palavras_ocr_tiradas_sem_par", float64(semParOraculo(tirados, trazidos)))
			}
		}
		pedSaida := pedacosMedidor(saida)
		r.somar(p+"palavras_repetidas", float64(repetidas(pedNat, pedTxt, pedSaida)))
		r.somar(p+"bytes", float64(len(saida)))
		r.somar(p+"fichas_nativas_perdidas", float64(perdidos(fichNat, fichasDoTexto(emNFC(saida)))))
		if saida != saidaRBc {
			r.somar(p+"paginas_saida_diferente_rbc", 1)
		}
	}
	return falhas
}

// juntarVarianteMedidor é a junção que somarVariantes usa; o teste da
// conferência base a troca por uma quebrada.
var juntarVarianteMedidor = juntarVariante
