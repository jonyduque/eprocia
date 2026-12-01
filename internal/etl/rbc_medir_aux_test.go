package etl

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// Auxiliares do medidor da junção (rbc_medir_test.go, tag medir). Ficam sem
// tag para o gate compilá-los e rodar os testes deles com dados sintéticos.

// pastaSaidaMedidor resolve a pasta de saída do medidor (EPROCIA_RBC_SAIDA).
// Vazia vira uma pasta em os.TempDir(). O caminho precisa ser absoluto, e nem
// ele nem nenhum ancestral pode ter .git (pasta ou arquivo, como numa
// worktree) ou go.mod: o cache tem texto real e não pode cair num checkout.
func pastaSaidaMedidor(pedida string) (string, error) {
	if pedida == "" {
		pedida = filepath.Join(os.TempDir(), "eprocia-rbc-medicao")
	}
	if !filepath.IsAbs(pedida) {
		return "", errors.New("a pasta de saída do medidor precisa ser um caminho absoluto")
	}
	abs, err := filepath.Abs(pedida)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	for d := abs; ; {
		for _, n := range []string{".git", "go.mod"} {
			if _, err := os.Lstat(filepath.Join(d, n)); err == nil {
				return "", fmt.Errorf("a pasta de saída do medidor está dentro de um repositório (%s num ancestral)", n)
			}
		}
		pai := filepath.Dir(d)
		if pai == d {
			break
		}
		d = pai
	}
	return abs, nil
}

// pedacosMedidor: as palavras nativas de 8.2, pedaços de letras e dígitos de
// qualquer tamanho, em NFC, normalizados por normalizarPalavra.
func pedacosMedidor(s string) []string {
	campos := strings.FieldsFunc(emNFC(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, c := range campos {
		campos[i] = normalizarPalavra(c)
	}
	return campos
}

// perdidos soma, por item, max(0, ocorrências em nativo - ocorrências em saida).
func perdidos(nativo, saida []string) int {
	naSaida := contarFichas(saida)
	total := 0
	for item, n := range contarFichas(nativo) {
		total += max(0, n-naSaida[item])
	}
	return total
}

// repetidas soma, por item, max(0, saida - max(nativo, ocr)).
func repetidas(nativo, ocr, saida []string) int {
	noNativo, noOCR := contarFichas(nativo), contarFichas(ocr)
	total := 0
	for item, n := range contarFichas(saida) {
		total += max(0, n-max(noNativo[item], noOCR[item]))
	}
	return total
}

// relatorioMedicao é a única saída do medidor: só contagens, tempos e nomes
// de regra. Nunca texto, nome de arquivo, caminho nem nome de documento.
type relatorioMedicao struct{ valores map[string]float64 }

func (r *relatorioMedicao) somar(chave string, v float64) {
	if r.valores == nil {
		r.valores = make(map[string]float64)
	}
	r.valores[chave] += v
}

// escrever grava uma linha "chave\tvalor" por chave, em ordem alfabética.
func (r *relatorioMedicao) escrever(w io.Writer) error {
	for _, k := range slices.Sorted(maps.Keys(r.valores)) {
		if _, err := fmt.Fprintf(w, "%s\t%s\n", k, strconv.FormatFloat(r.valores[k], 'f', -1, 64)); err != nil {
			return err
		}
	}
	return nil
}

// tarefaDaAnalise é a ocrTask que o ParsePages agendaria para a página.
func tarefaDaAnalise(pg int, an analisePagina) ocrTask {
	return ocrTask{pageNum: pg, fallback: an.texto, motivo: an.motivo, linhasAcima: an.linhasAcima}
}

// mediana de valores (a média dos dois do meio, com quantidade par); 0 sem
// valores. Não altera o slice recebido.
func mediana(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(v))
	m := len(s) / 2
	if len(s)%2 == 1 {
		return s[m]
	}
	return (s[m-1] + s[m]) / 2
}

// Cache do OCR do medidor: <saída>/cache/<sha256 do PDF em hex>.json, um
// map[int]entradaCacheOCR com a página como chave. Entrada de outra versão é
// refeita.
const versaoCacheRBc = 1

type entradaCacheOCR struct {
	Versao      int
	TextoStdout string
}

func caminhoCacheOCR(saida, hash string) string {
	return filepath.Join(saida, "cache", hash+".json")
}

// lerCacheOCR devolve o cache do PDF; arquivo ausente ou ilegível dá cache vazio.
func lerCacheOCR(saida, hash string) map[int]entradaCacheOCR {
	cache := make(map[int]entradaCacheOCR)
	b, err := os.ReadFile(caminhoCacheOCR(saida, hash))
	if err != nil {
		return cache
	}
	if json.Unmarshal(b, &cache) != nil {
		return make(map[int]entradaCacheOCR)
	}
	return cache
}

func gravarCacheOCR(saida, hash string, cache map[int]entradaCacheOCR) error {
	b, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(saida, "cache"), 0o755); err != nil {
		return err
	}
	return os.WriteFile(caminhoCacheOCR(saida, hash), b, 0o644)
}

// textosDoCache devolve os textos das páginas do bloco se todas estão no
// cache, na versão atual.
func textosDoCache(cache map[int]entradaCacheOCR, bloco []int) ([]string, bool) {
	textos := make([]string, len(bloco))
	for i, pg := range bloco {
		e, ok := cache[pg]
		if !ok || e.Versao != versaoCacheRBc {
			return nil, false
		}
		textos[i] = e.TextoStdout
	}
	return textos, true
}

// raizDoCheckout sobe de os.Getwd() até a pasta que tem go.mod.
func raizDoCheckout(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		pai := filepath.Dir(d)
		if pai == d {
			t.Fatal("go.mod não encontrado acima da pasta do teste")
		}
		d = pai
	}
}

// temRepoAcima diz se d ou algum ancestral tem .git ou go.mod.
func temRepoAcima(d string) bool {
	for {
		for _, n := range []string{".git", "go.mod"} {
			if _, err := os.Lstat(filepath.Join(d, n)); err == nil {
				return true
			}
		}
		pai := filepath.Dir(d)
		if pai == d {
			return false
		}
		d = pai
	}
}

func TestPastaSaidaMedidor(t *testing.T) {
	if _, err := pastaSaidaMedidor("x"); err == nil {
		t.Error(`pastaSaidaMedidor("x") sem erro; caminho relativo tem de dar erro`)
	}
	for _, c := range []struct {
		nome  string
		criar func(raiz string) error
	}{
		{"pasta .git", func(raiz string) error { return os.Mkdir(filepath.Join(raiz, ".git"), 0o755) }},
		{"arquivo .git", func(raiz string) error {
			return os.WriteFile(filepath.Join(raiz, ".git"), []byte("gitdir: C:/x/.git/worktrees/y\n"), 0o644)
		}},
		{"go.mod", func(raiz string) error {
			return os.WriteFile(filepath.Join(raiz, "go.mod"), []byte("module x\n"), 0o644)
		}},
	} {
		raiz := t.TempDir()
		if err := c.criar(raiz); err != nil {
			t.Fatal(err)
		}
		if got, err := pastaSaidaMedidor(filepath.Join(raiz, "a", "b")); err == nil {
			t.Errorf("%s no ancestral: devolveu %q sem erro", c.nome, got)
		}
	}
	dentro := filepath.Join(raizDoCheckout(t), "saida-medidor")
	if got, err := pastaSaidaMedidor(dentro); err == nil {
		t.Errorf("pasta dentro do checkout: devolveu %q sem erro", got)
	}

	outra := t.TempDir()
	if temRepoAcima(outra) {
		t.Skip("o TEMP desta máquina tem um ancestral com .git ou go.mod")
	}
	if got, err := pastaSaidaMedidor(outra); err != nil || got != outra {
		t.Errorf("pastaSaidaMedidor(%q) = %q, %v; quero a mesma pasta, sem erro", outra, got, err)
	}
	padrao := filepath.Join(os.TempDir(), "eprocia-rbc-medicao")
	if got, err := pastaSaidaMedidor(""); err != nil || got != padrao {
		t.Errorf(`pastaSaidaMedidor("") = %q, %v; quero %q`, got, err, padrao)
	}
}

func TestMedidor_Contagens(t *testing.T) {
	got := pedacosMedidor("Fls. 12, Petição de 2O25")
	quero := []string{"fls", "12", "peticao", "de", "2o25"}
	if strings.Join(got, "|") != strings.Join(quero, "|") || len(got) != len(quero) {
		t.Errorf("pedacosMedidor = %q, quero %q", got, quero)
	}
	if n := perdidos(pedacosMedidor("a b b c"), pedacosMedidor("b c d")); n != 2 {
		t.Errorf("perdidos = %d, quero 2", n)
	}
	if n := repetidas(pedacosMedidor("a b"), pedacosMedidor("a a"), pedacosMedidor("a a a b b")); n != 2 {
		t.Errorf("repetidas = %d, quero 2", n)
	}
}

func TestRelatorioMedicao_SoNumeros(t *testing.T) {
	var r relatorioMedicao
	r.somar("r100m.bytes", 1234)
	r.somar("paginas_juncao", 3)
	r.somar("ocr.stdout_ms_mediana_por_pagina", 812.5)
	var b strings.Builder
	if err := r.escrever(&b); err != nil {
		t.Fatal(err)
	}
	quero := "ocr.stdout_ms_mediana_por_pagina\t812.5\npaginas_juncao\t3\nr100m.bytes\t1234\n"
	if b.String() != quero {
		t.Errorf("escrever = %q, quero %q", b.String(), quero)
	}
	linha := regexp.MustCompile(`^[a-z0-9_.]+\t-?[0-9]+(\.[0-9]+)?$`)
	for l := range strings.SplitSeq(strings.TrimSuffix(b.String(), "\n"), "\n") {
		if !linha.MatchString(l) {
			t.Errorf("linha fora do formato: %q", l)
		}
	}
}

func TestTarefaDaAnalise(t *testing.T) {
	got := tarefaDaAnalise(3, analisePagina{texto: "nativo", motivo: motivoImagemDescoberta, linhasAcima: 2})
	quero := ocrTask{pageNum: 3, fallback: "nativo", motivo: motivoImagemDescoberta, linhasAcima: 2}
	if got != quero {
		t.Errorf("tarefaDaAnalise = %+v, quero %+v", got, quero)
	}
}

func TestMedidor_CacheEMediana(t *testing.T) {
	if m := mediana([]float64{5, 1, 3}); m != 3 {
		t.Errorf("mediana ímpar = %v, quero 3", m)
	}
	if m := mediana([]float64{4, 1, 3, 2}); m != 2.5 {
		t.Errorf("mediana par = %v, quero 2.5", m)
	}
	if m := mediana(nil); m != 0 {
		t.Errorf("mediana vazia = %v, quero 0", m)
	}

	saida := t.TempDir()
	if c := lerCacheOCR(saida, "ab"); len(c) != 0 {
		t.Fatalf("cache ausente = %v, quero vazio", c)
	}
	cache := map[int]entradaCacheOCR{
		2: {Versao: versaoCacheRBc, TextoStdout: "FULANO DE TAL"},
		3: {Versao: versaoCacheRBc - 1, TextoStdout: "velho"},
	}
	if err := gravarCacheOCR(saida, "ab", cache); err != nil {
		t.Fatal(err)
	}
	lido := lerCacheOCR(saida, "ab")
	if textos, ok := textosDoCache(lido, []int{2}); !ok || textos[0] != "FULANO DE TAL" {
		t.Errorf("textosDoCache([2]) = %q, %v", textos, ok)
	}
	if _, ok := textosDoCache(lido, []int{2, 3}); ok {
		t.Error("textosDoCache aceitou entrada de outra versão")
	}
	if _, ok := textosDoCache(lido, []int{4}); ok {
		t.Error("textosDoCache aceitou página ausente")
	}
}
