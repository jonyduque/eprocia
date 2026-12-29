package etl

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Pares da junção posicional (RBc, spec 3.7 e adendo 11.2.2): um pedaço do
// OCR só sai da página se um pedaço da linha nativa que entra no lugar dele o
// explica; o que fica sem par vai para depois da linha nativa (sobra).

type tipoPar int

const (
	parIgual tipoPar = iota + 1
	parDobra
	parDigito
	parAproximado // 4+ runas, sem dígito, distância de edição pequena (11.2.2)
)

// parRBc: um pedaço do OCR tirado e o pedaço nativo que o explica.
type parRBc struct {
	tipo     tipoPar
	ocr, nat string // pedaços normalizados
	digito   bool   // o pedaço do OCR tem dígito
	difs     int    // posições que diferem (só parDigito; 0 nos outros)
	linha    int    // índice da linha nativa (em linhasNativas) do campo; parear deixa 0, juntarPosicionalDetalhado preenche
}

// pedacosRBc corta s, em NFC, nas sequências de letras e dígitos de qualquer
// tamanho, normalizadas por normalizarPalavra. Mais estrito que as fichas:
// um "de" ou um "a" também é pedaço.
func pedacosRBc(s string) []string {
	s = emNFC(s)
	var pedacos []string
	inicio := -1
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if inicio < 0 {
				inicio = i
			}
			continue
		}
		if inicio >= 0 {
			pedacos = append(pedacos, normalizarPalavra(s[inicio:i]))
			inicio = -1
		}
	}
	if inicio >= 0 {
		pedacos = append(pedacos, normalizarPalavra(s[inicio:]))
	}
	return pedacos
}

// dobrar troca as letras que o OCR confunde com dígitos: o→0, i→1, l→1,
// s→5, b→8, z→2. O pedaço já vem em minúsculas.
func dobrar(p string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case 'o':
			return '0'
		case 'i', 'l':
			return '1'
		case 's':
			return '5'
		case 'b':
			return '8'
		case 'z':
			return '2'
		}
		return r
	}, p)
}

// temDigito diz se o pedaço tem algum dígito.
func temDigito(p string) bool {
	return strings.IndexFunc(p, unicode.IsDigit) >= 0
}

// casaPedaco aplica a regra de um tipo de par ao pedaço do OCR o e ao nativo
// n. O int são as posições que diferem, só em parDigito. Dobra e dígito
// trocado só valem quando o pedaço do OCR tem dígito: sem dígito, ele foi
// lido como palavra.
func casaPedaco(o, n string, tipo tipoPar) (bool, int) {
	switch tipo {
	case parIgual:
		return o == n, 0
	case parAproximado:
		return casaAproximado(o, n), 0
	case parDobra:
		return temDigito(o) && dobrar(o) == dobrar(n), 0
	case parDigito:
		if !temDigito(o) {
			return false, 0
		}
		a, b := []rune(dobrar(o)), []rune(dobrar(n))
		if len(a) != len(b) || !temDigito(string(a)) || !temDigito(string(b)) {
			return false, 0
		}
		// D: posições com dígito nos dois lados; o limite de diferenças é
		// max(1, D/2), para um número não casar com qualquer outro do mesmo
		// tamanho.
		d, difs := 0, 0
		for i := range a {
			ambos := unicode.IsDigit(a[i]) && unicode.IsDigit(b[i])
			if ambos {
				d++
			}
			if a[i] != b[i] {
				if !ambos {
					return false, 0
				}
				difs++
			}
		}
		if difs > max(1, d/2) {
			return false, 0
		}
		return true, difs
	}
	return false, 0
}

// casaAproximado: o pedaço do OCR o (4+ runas) e o nativo n, ambos sem dígito,
// a distância de edição ≤ 1, ou ≤ 2 quando n tem 7+ runas (11.2.2). Os
// pedaços já vêm normalizados (NFC, minúsculas, sem acento).
func casaAproximado(o, n string) bool {
	ro := utf8.RuneCountInString(o)
	if ro < 4 || temDigito(o) || temDigito(n) {
		return false
	}
	rn := utf8.RuneCountInString(n)
	limite := 1
	if rn >= 7 {
		limite = 2
	}
	// A distância é pelo menos a diferença de tamanho: sem o Levenshtein.
	if ro-rn > limite || rn-ro > limite {
		return false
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

// etapasPar: as etapas do pareamento, na ordem (3.7 e 11.2.2).
var etapasPar = []tipoPar{parIgual, parDobra, parDigito, parAproximado}

// parear dá a cada pedaço do OCR um pedaço nativo distinto, em quatro etapas
// (igual, dobra, dígito trocado, aproximado); em cada uma, os pedaços do OCR
// ainda sem par, na ordem, cada um com o primeiro nativo livre que serve.
// Devolve os pares dos pedaços que casaram, na ordem de ocr, e os índices (em
// ocr) dos que ficaram sem par. Sobrar pedaço nativo não impede nada.
func parear(ocr, nat []string) (pares []parRBc, semPar []int) {
	feitos := make([]parRBc, len(ocr))
	feito := make([]bool, len(ocr))
	usado := make([]bool, len(nat))
	for _, tipo := range etapasPar {
		for i, o := range ocr {
			if feito[i] {
				continue
			}
			for j, n := range nat {
				if usado[j] {
					continue
				}
				if ok, difs := casaPedaco(o, n, tipo); ok {
					feitos[i] = parRBc{tipo: tipo, ocr: o, nat: n, digito: temDigito(o), difs: difs}
					feito[i], usado[j] = true, true
					break
				}
			}
		}
	}
	for i := range ocr {
		if feito[i] {
			pares = append(pares, feitos[i])
		} else {
			semPar = append(semPar, i)
		}
	}
	return pares, semPar
}
