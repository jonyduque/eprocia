package etl

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Gerador das propriedades da RBc (7.3 da spec). Tudo fictício.

var palavrasGerRBc = []string{"Processo", "autos", "de", "a", "Prazo", "Ver", "plano", "Data:", "juntada",
	"conclusos", "FULANO", "TAL", "Evento", "folha", "Petição", "o", "em", "sol", "obs"}

func numeroGerRBc(r *rand.Rand) string {
	switch r.IntN(4) {
	case 0:
		return fmt.Sprintf("%02d/%02d/%04d", r.IntN(28)+1, r.IntN(12)+1, 2020+r.IntN(8))
	case 1:
		return fmt.Sprintf("%d", r.IntN(10000))
	case 2:
		return "5001234"
	}
	return fmt.Sprintf("%02d", r.IntN(100))
}

// tokenGerRBc sorteia uma palavra (60%), um token misto de letras e dígitos
// (10%, como Fls12 ou n5) ou um número (30%).
func tokenGerRBc(r *rand.Rand) string {
	switch k := r.IntN(10); {
	case k < 6:
		return palavrasGerRBc[r.IntN(len(palavrasGerRBc))]
	case k == 6:
		if r.IntN(2) == 0 {
			return fmt.Sprintf("Fls%d", r.IntN(100))
		}
		return fmt.Sprintf("n%d", r.IntN(10))
	}
	return numeroGerRBc(r)
}

// defeitoOCR devolve a leitura do OCR de um token: às vezes um dígito
// trocado, às vezes a dobra (0→O, 1→l, 5→S), às vezes um dígito lido como
// letra fora da dobra (a, e, x, k), às vezes uma letra trocada numa palavra
// de 4+ letras sem dígito (o par aproximado do adendo 11), quase sempre
// igual.
func defeitoOCR(r *rand.Rand, tk string) string {
	rs := []rune(tk)
	var ds []int
	for i, c := range rs {
		if unicode.IsDigit(c) {
			ds = append(ds, i)
		}
	}
	switch r.IntN(8) {
	case 3:
		if len(ds) == 0 && len(rs) >= 4 {
			rs[r.IntN(len(rs))] = []rune("uxqw")[r.IntN(4)]
		}
	case 0:
		if len(ds) > 0 {
			i := ds[r.IntN(len(ds))]
			rs[i] = rune('0' + (int(rs[i]-'0')+1+r.IntN(9))%10)
		}
	case 2:
		if len(ds) > 0 {
			rs[ds[r.IntN(len(ds))]] = []rune("aexk")[r.IntN(4)]
		}
	case 1:
		for i, c := range rs {
			switch c {
			case '0':
				rs[i] = 'O'
			case '1':
				rs[i] = 'l'
			case '5':
				rs[i] = 'S'
			}
		}
	}
	return string(rs)
}

type paginaGerRBc struct {
	ocr   [][]palT
	nat   []natT
	acima int
}

// gerarPaginaRBc: 1 a 5 linhas nativas de 1 a 4 tokens; cada uma com 85% de
// chance de ter uma cópia no OCR, com defeitos, palavra a menos (8%), palavra
// a mais (15%), a linha deslocada para fora da faixa (10%) e a cópia partida
// em duas linhas do tsv na mesma altura (5%, pré-condição 3.6.2); entre elas,
// linhas só do OCR (30%) em x = 470, fora de toda faixa.
func gerarPaginaRBc(r *rand.Rand) paginaGerRBc {
	var p paginaGerRBc
	n := 1 + r.IntN(5)
	for i := range n {
		y := 700 - 20*float64(i)
		var tks []string
		for range 1 + r.IntN(4) {
			tks = append(tks, tokenGerRBc(r))
		}
		p.nat = append(p.nat, natT{texto: strings.Join(tks, " "), x: 72, y: y})
		if r.IntN(10) < 3 {
			var img []string
			for range 1 + r.IntN(3) {
				img = append(img, tokenGerRBc(r))
			}
			p.ocr = append(p.ocr, em(470, y-10, strings.Join(img, " ")))
		}
		if r.IntN(100) < 85 {
			var lido []string
			for _, tk := range tks {
				if len(tks) > 1 && r.IntN(100) < 8 {
					continue
				}
				lido = append(lido, defeitoOCR(r, tk))
			}
			if r.IntN(100) < 15 {
				lido = append(lido, tokenGerRBc(r))
			}
			x := 72.0
			if r.IntN(10) == 0 {
				x = 470
			}
			ws := em(x, y, strings.Join(lido, " "))
			if len(ws) > 1 && r.IntN(100) < 5 {
				k := 1 + r.IntN(len(ws)-1)
				p.ocr = append(p.ocr, ws[:k], ws[k:])
			} else {
				p.ocr = append(p.ocr, ws)
			}
		}
	}
	if len(p.ocr) == 0 {
		p.ocr = append(p.ocr, imagemRBc)
	}
	p.acima = r.IntN(n + 1)
	return p
}

// --- oráculo: não chama nada de pdf_juncao*.go nem de lingua.go -------------

// pedacosOraculoRBc: sequências de letras e dígitos de qualquer tamanho, em
// NFC, minúsculas e sem acento.
func pedacosOraculoRBc(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(norm.NFC.String(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		d := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Mn, r) {
				return -1
			}
			return r
		}, norm.NFD.String(strings.ToLower(w)))
		out = append(out, norm.NFC.String(d))
	}
	return out
}

func dobraOraculo(s string) string {
	return strings.NewReplacer("o", "0", "i", "1", "l", "1", "s", "5", "b", "8", "z", "2").Replace(s)
}

func comDigitoOraculo(s string) bool { return strings.IndexFunc(s, unicode.IsDigit) >= 0 }

// serveOraculo: o pedaço do OCR o pode sair pelo pedaço nativo n (3.7):
// igual; ou, com dígito em o, mesmo tamanho depois da dobra, posições iguais
// ou ambas dígito, e no máximo max(1, D/2) diferenças (a dobra é o caso de 0).
func serveOraculo(o, n string) bool {
	if o == n {
		return true
	}
	if !comDigitoOraculo(o) {
		return false
	}
	a, b := []rune(dobraOraculo(o)), []rune(dobraOraculo(n))
	if len(a) != len(b) || !comDigitoOraculo(string(b)) {
		return false
	}
	d, difs := 0, 0
	for i := range a {
		da, db := unicode.IsDigit(a[i]), unicode.IsDigit(b[i])
		if da && db {
			d++
		}
		if a[i] != b[i] {
			if !da || !db {
				return false
			}
			difs++
		}
	}
	return difs <= max(1, d/2)
}

// levOraculo: distância de edição por runa, pela matriz inteira.
func levOraculo(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			c := d[i-1][j-1]
			if ra[i-1] != rb[j-1] {
				c++
			}
			d[i][j] = min(c, d[i-1][j]+1, d[i][j-1]+1)
		}
	}
	return d[len(ra)][len(rb)]
}

// aproxOraculo: o par aproximado do adendo 11.2.2, refeito aqui: o com 4+
// runas, nenhum lado com dígito, distância ≤ 1 (≤ 2 com n de 7+ runas).
func aproxOraculo(o, n string) bool {
	if comDigitoOraculo(o) || comDigitoOraculo(n) || len([]rune(o)) < 4 {
		return false
	}
	lim := 1
	if len([]rune(n)) >= 7 {
		lim = 2
	}
	return levOraculo(o, n) <= lim
}

// serveOraculoAprox: serveOraculo ou o par aproximado. É o par da 8.3.2
// desde o adendo 11 (11.3).
func serveOraculoAprox(o, n string) bool { return serveOraculo(o, n) || aproxOraculo(o, n) }

// semParOraculo: quantos pedaços de ocr ficam sem par distinto em nat no
// melhor emparelhamento possível, pelo par estrito de 3.7 (sem o aproximado;
// as chaves var.* da etapa 1 o usam).
func semParOraculo(ocr, nat []string) int { return semParOraculoCom(serveOraculo, ocr, nat) }

// semParOraculoAprox: semParOraculo com o par aproximado aceito (8.3.2 desde
// o adendo 11).
func semParOraculoAprox(ocr, nat []string) int { return semParOraculoCom(serveOraculoAprox, ocr, nat) }

// semParOraculoCom: quantos pedaços de ocr ficam sem par distinto em nat no
// melhor emparelhamento possível, com o par serve. Busca exata por caminhos
// aumentantes (Kuhn): não depende da ordem nem das etapas do pareamento da
// produção.
func semParOraculoCom(serve func(o, n string) bool, ocr, nat []string) int {
	dono := make([]int, len(nat)) // pedaço de ocr que usa nat[j], ou -1
	for j := range dono {
		dono[j] = -1
	}
	var aumentar func(i int, visto []bool) bool
	aumentar = func(i int, visto []bool) bool {
		for j := range nat {
			if visto[j] || !serve(ocr[i], nat[j]) {
				continue
			}
			visto[j] = true
			if dono[j] < 0 || aumentar(dono[j], visto) {
				dono[j] = i
				return true
			}
		}
		return false
	}
	sem := 0
	for i := range ocr {
		if !aumentar(i, make([]bool, len(nat))) {
			sem++
		}
	}
	return sem
}

func contarOraculo(ps []string) map[string]int {
	m := map[string]int{}
	for _, p := range ps {
		m[p]++
	}
	return m
}

// conferirP1: cada ficha nativa, com repetição, aparece na saída ao menos
// tantas vezes quanto no nativo.
func conferirP1(nativo, saida string) error {
	cNat, cSai := contarOraculo(fichasOraculo(nativo)), contarOraculo(fichasOraculo(saida))
	for f, v := range cNat {
		if cSai[f] < v {
			return fmt.Errorf("P1: ficha %q aparece %d vez(es), quero %d", f, cSai[f], v)
		}
	}
	return nil
}

// pedacosTirados (P2) devolve os pedaços do OCR que sumiram da saída e os
// pedaços que as linhas nativas trocadas trouxeram. Sumir: a contagem no OCR é
// maior que a da saída descontado o que as linhas trocadas e as inseridas
// trazem.
func pedacosTirados(ocrText string, nat []string, res resultadoRBc) (tirados, trazidos []string, err error) {
	cO, cS := contarOraculo(pedacosOraculoRBc(ocrText)), contarOraculo(pedacosOraculoRBc(res.saida))
	for _, i := range res.trocadas {
		trazidos = append(trazidos, pedacosOraculoRBc(nat[i])...)
	}
	cT := contarOraculo(trazidos)
	cI := map[string]int{}
	for _, i := range res.inseridas {
		for _, x := range pedacosOraculoRBc(nat[i]) {
			cI[x]++
		}
	}
	for x := range cS {
		if cS[x] > cO[x]+cT[x]+cI[x] {
			return nil, nil, fmt.Errorf("P2: pedaço %q aparece mais na saída do que o OCR e as linhas nativas explicam", x)
		}
	}
	for x, v := range cO {
		for range max(0, v-(cS[x]-cT[x]-cI[x])) {
			tirados = append(tirados, x)
		}
	}
	slices.Sort(tirados)
	return tirados, trazidos, nil
}

// conferirP2: todo pedaço tirado tem par distinto entre os trazidos (o par
// aproximado conta, adendo 11.3), e os pares que a RBc declara são exatamente
// os pedaços tirados, cada um servido pelo seu pedaço nativo.
func conferirP2(ocrText string, nat []string, res resultadoRBc) error {
	tirados, trazidos, err := pedacosTirados(ocrText, nat, res)
	if err != nil {
		return err
	}
	if n := semParOraculoAprox(tirados, trazidos); n > 0 {
		return fmt.Errorf("P2: %d pedaço(s) do OCR tirado(s) sem par: %q contra %q", n, tirados, trazidos)
	}
	// Cada par declarado consome dos pedaços da sua própria linha nativa, que
	// precisa estar entre as trocadas.
	sobra := map[int]map[string]int{}
	var declarados []string
	for _, p := range res.pares {
		if !serveOraculoAprox(p.ocr, p.nat) {
			return fmt.Errorf("P2: par declarado %q -> %q não serve", p.ocr, p.nat)
		}
		if !slices.Contains(res.trocadas, p.linha) {
			return fmt.Errorf("P2: par %q -> %q declarado na linha %d, que não foi trocada", p.ocr, p.nat, p.linha)
		}
		if sobra[p.linha] == nil {
			sobra[p.linha] = contarOraculo(pedacosOraculoRBc(nat[p.linha]))
		}
		if sobra[p.linha][p.nat]--; sobra[p.linha][p.nat] < 0 {
			return fmt.Errorf("P2: pedaço nativo %q usado mais vezes do que a linha %d traz", p.nat, p.linha)
		}
		declarados = append(declarados, p.ocr)
	}
	slices.Sort(declarados)
	if !slices.Equal(declarados, tirados) {
		return fmt.Errorf("P2: pares declarados %q, pedaços tirados %q", declarados, tirados)
	}
	return nil
}

// conferirP4 confere a garantia por linha (d2) com as três conferências de
// 7.3: (a) presença na R100m recalculada; (b) cada índice trocado ou inserido
// com uma ocorrência própria na saída; (c) trocadas e inseridas sem cruzar.
func conferirP4(ocrText string, nat []string, res resultadoRBc) error {
	natNFC := make([]string, len(nat))
	for i := range nat {
		natNFC[i] = emNFC(nat[i])
	}
	if pres := presencaR100m(natNFC, emNFC(ocrText)); !slices.Equal(pres, res.presenteR100m) {
		return fmt.Errorf("P4(a): presença recalculada %v, devolvida %v", pres, res.presenteR100m)
	}
	for _, i := range res.trocadas {
		if slices.Contains(res.inseridas, i) {
			return fmt.Errorf("P4(c): linha %d trocada e inserida", i)
		}
	}
	for i, p := range res.presenteR100m {
		if !p && !slices.Contains(res.trocadas, i) && !slices.Contains(res.inseridas, i) {
			return fmt.Errorf("P4: linha %d, inserida pela R100m, não está entre as trocadas nem entre as inseridas", i)
		}
	}
	if strings.Contains(res.saida, "\x00") || slices.ContainsFunc(nat, func(l string) bool { return strings.Contains(l, "\x00") }) {
		return errors.New("P4(b): premissa quebrada, \\x00 no texto")
	}
	idx := slices.Concat(res.trocadas, res.inseridas)
	slices.SortStableFunc(idx, func(a, b int) int {
		if d := len(nat[b]) - len(nat[a]); d != 0 {
			return d
		}
		return a - b
	})
	linhas := strings.Split(res.saida, "\n")
	for _, i := range idx {
		achou := false
		for k, l := range linhas {
			if j := strings.Index(l, nat[i]); j >= 0 {
				linhas[k] = l[:j] + "\x00" + l[j+len(nat[i]):]
				achou = true
				break
			}
		}
		if !achou {
			return fmt.Errorf("P4(b): linha %d %q sem ocorrência própria na saída", i, nat[i])
		}
	}
	return nil
}

// O par aproximado do oráculo segue 11.2.2: mesma tabela do da produção.
func TestAproxOraculo(t *testing.T) {
	for _, c := range []struct {
		o, n string
		ok   bool
	}{
		{"assinadu", "assinado", true}, {"asinado", "assinado", true}, {"assinadoo", "assinado", true},
		{"asinadu", "assinado", true}, {"asinadu", "assinad", true}, {"asnadu", "assinad", false},
		{"pazo", "prazo", true}, {"pazu", "prazo", false}, {"azo", "prazo", false}, {"lei", "leis", false},
		{"prazxx", "prazos", false}, {"asinad", "assinado", true},
		{"item7", "itemx", false}, {"itemx", "item7", false}, {"2025", "2026", false},
	} {
		if got := aproxOraculo(c.o, c.n); got != c.ok {
			t.Errorf("aproxOraculo(%q, %q) = %t, quero %t", c.o, c.n, got, c.ok)
		}
		if got := serveOraculoAprox(c.o, c.n); got != (c.ok || serveOraculo(c.o, c.n)) {
			t.Errorf("serveOraculoAprox(%q, %q) = %t", c.o, c.n, got)
		}
	}
	if n := semParOraculoAprox([]string{"assinadu", "em"}, []string{"assinado", "em"}); n != 0 {
		t.Errorf("semParOraculoAprox = %d, quero 0", n)
	}
	if n := semParOraculo([]string{"assinadu", "em"}, []string{"assinado", "em"}); n != 1 {
		t.Errorf("semParOraculo (estrito) = %d, quero 1", n)
	}
}

func TestJuntarPosicional_Propriedades(t *testing.T) {
	r := rand.New(rand.NewPCG(20261201, 3))
	var paginas []paginaGerRBc
	for _, c := range casosRBc() {
		paginas = append(paginas, paginaGerRBc{ocr: c.ocr, nat: c.nat, acima: c.acima})
	}
	for range 3000 {
		paginas = append(paginas, gerarPaginaRBc(r))
	}
	agiu, aprox, mantidos := 0, 0, 0
	for n, p := range paginas {
		ocrText, cx := paginaOCRT(p.ocr...)
		nativo, geo := geoT(p.nat...)
		res := juntarPosicionalDetalhado(ocrText, nativo, p.acima, geo, cx)
		nat := linhasNativas(nativo)
		onde := fmt.Sprintf("página %d (ocr %q, nativo %q, acima %d, saída %q)", n, ocrText, nativo, p.acima, res.saida)
		if len(res.trocadas) > 0 {
			agiu++
		}
		mantidos += res.pedacosMantidos
		for _, par := range res.pares {
			if par.tipo == parAproximado {
				aprox++
			}
		}
		if err := conferirP1(nativo, res.saida); err != nil {
			t.Errorf("%s: %v", onde, err)
		}
		if err := conferirP2(ocrText, nat, res); err != nil {
			t.Errorf("%s: %v", onde, err)
		}
		if got, want := juntarPosicional(ocrText, nativo, p.acima, geo, nil), juntarOCRComNativo(ocrText, nativo, p.acima); got != want {
			t.Errorf("%s: P3: com caixas nil deu %q, a R100m dá %q", onde, got, want)
		}
		if err := conferirP4(ocrText, nat, res); err != nil {
			t.Errorf("%s: %v", onde, err)
		}
	}
	// O gerador precisa exercitar a troca, não só as quedas.
	if agiu < len(paginas)/2 {
		t.Errorf("a RBc agiu em %d de %d páginas; o gerador não exercita a troca", agiu, len(paginas))
	}
	// E a regra combinada (adendo 11): pares aproximados e sobras.
	if aprox < 50 || mantidos < 50 {
		t.Errorf("%d pares aproximados e %d pedaços mantidos; o gerador não exercita a combinada", aprox, mantidos)
	}
	t.Logf("agiu %d de %d, pares aproximados %d, pedaços mantidos %d", agiu, len(paginas), aprox, mantidos)
}
