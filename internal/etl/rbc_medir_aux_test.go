package etl

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"eprocia/internal/models"
	"eprocia/internal/ocr"
	"eprocia/scripts/bench/pdfgen"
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
	task := ocrTask{pageNum: pg, fallback: an.texto, motivo: an.motivo, linhasAcima: an.linhasAcima}
	if an.motivo == motivoImagemDescoberta {
		task.geo = an.geo
	}
	return task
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

	// A geo vai à tarefa só com motivoImagemDescoberta, como em agendar.
	g := &geometriaNativa{userUnit: 1}
	if got := tarefaDaAnalise(1, analisePagina{motivo: motivoImagemDescoberta, geo: g}); got.geo != g {
		t.Errorf("imagem descoberta: geo = %v, quero %v", got.geo, g)
	}
	if got := tarefaDaAnalise(1, analisePagina{motivo: motivoPadrao, geo: g}); got.geo != nil {
		t.Errorf("motivoPadrao: geo = %v, quero nil", got.geo)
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

// paginaMedida é uma página da junção com a tarefa que o ParsePages agendaria.
type paginaMedida struct {
	pg     int
	tarefa ocrTask
}

// medirZip lê os PDFs de um ZIP (cópia na pasta de trabalho) e mede as
// páginas da junção de cada um.
func medirZip(t *testing.T, ctx context.Context, r *relatorioMedicao, descarte *slog.Logger, saida, trabalho, copia string, nZip int, ocrPorPagina, juncaoPorPagina *[]float64) {
	t.Helper()
	arquivos, rc, err := LerEntrada([]string{copia})
	if err != nil {
		t.Fatalf("zip %d: LerEntrada falhou", nZip)
	}
	defer rc.Close()
	for _, f := range arquivos {
		if f.Extension != ".pdf" {
			continue
		}
		r.somar("pdfs", 1)
		dados, err := lerBytesDoc(f)
		if err != nil {
			r.somar("pdfs_recusados", 1)
			continue
		}
		soma := sha256.Sum256(dados)
		hash := hex.EncodeToString(soma[:])
		paginas, ok := paginasDaJuncao(dados, descarte)
		if !ok {
			r.somar("pdfs_recusados", 1)
			continue
		}
		if len(paginas) == 0 {
			continue
		}
		caminho := filepath.Join(trabalho, hash+".pdf")
		if err := os.WriteFile(caminho, dados, 0o644); err != nil {
			t.Fatal("não deu para gravar o PDF de trabalho")
		}
		medirPDF(t, ctx, r, saida, hash, caminho, paginas, ocrPorPagina, juncaoPorPagina)
	}
}

func lerBytesDoc(f models.ProcessFile) ([]byte, error) {
	rd, err := f.Abrir()
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	return io.ReadAll(rd)
}

// paginasDaJuncao analisa cada página com o OCR ligado e fica com as que vão
// ao OCR por motivoImagemDescoberta. false: a biblioteca recusou o PDF.
func paginasDaJuncao(dados []byte, descarte *slog.Logger) ([]paginaMedida, bool) {
	leitor, n, err := abrirLeitorPDF(bytes.NewReader(dados), int64(len(dados)), 0)
	if err != nil {
		return nil, false
	}
	pags, _, err := listarPaginas(leitor, n)
	if err != nil {
		return nil, false
	}
	var out []paginaMedida
	for i, p := range pags {
		an, err := analisarPagina(p, i+1, true, descarte)
		if err != nil || !an.precisaOcr || an.motivo != motivoImagemDescoberta {
			continue
		}
		out = append(out, paginaMedida{pg: i + 1, tarefa: tarefaDaAnalise(i+1, an)})
	}
	return out, true
}

// medirPDF faz o OCR das páginas da junção em blocos (cache ou tesseract) e
// soma as contagens de cada página.
func medirPDF(t *testing.T, ctx context.Context, r *relatorioMedicao, saida, hash, caminho string, paginas []paginaMedida, ocrPorPagina, juncaoPorPagina *[]float64) {
	t.Helper()
	cache := lerCacheOCR(saida, hash)
	mudou := false
	for bloco := range slices.Chunk(paginas, maxPaginasBlocoOCR) {
		nums := make([]int, len(bloco))
		for i, p := range bloco {
			nums[i] = p.pg
		}
		textos, cheio := textosDoCache(cache, nums)
		var tempos []float64
		falhou := false
		for range 3 {
			ini := time.Now()
			got, err := ocrMedidor(ctx, caminho, nums, "normal", nil)
			ms := float64(time.Since(ini).Microseconds()) / 1000
			if err != nil {
				falhou = true
				break
			}
			tempos = append(tempos, ms)
			if !cheio {
				textos, cheio = got, true
				for i, pg := range nums {
					cache[pg] = entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: got[i]}
				}
				mudou = true
			}
		}
		if falhou || !cheio {
			r.somar("ocr.blocos_erro", 1)
			r.somar("ocr.paginas_erro", float64(len(nums)))
			continue
		}
		m := mediana(tempos)
		r.somar("ocr.stdout_ms_total", m)
		for range nums {
			*ocrPorPagina = append(*ocrPorPagina, m/float64(len(nums)))
		}
		for i, p := range bloco {
			medirPaginaJuncao(r, p.tarefa, textos[i], juncaoPorPagina)
		}
	}
	if mudou {
		if err := gravarCacheOCR(saida, hash, cache); err != nil {
			t.Fatal("não deu para gravar o cache do OCR")
		}
	}
}

// medirPaginaJuncao soma as contagens de 8.2 que não dependem da RBc. Perda e
// repetição se contam na página.
func medirPaginaJuncao(r *relatorioMedicao, tarefa ocrTask, texto string, juncaoPorPagina *[]float64) {
	r.somar("paginas_juncao", 1)
	nativo := tarefa.fallback
	saidaR100m, _ := conteudoAposOCR(tarefa, texto)
	reserva := nativo != "" && (strings.TrimSpace(texto) == "" || textoIlegivel(texto))
	if reserva {
		r.somar("paginas_reserva", 1)
	}

	nat := linhasNativas(nativo)
	r.somar("linhas_nativas", float64(len(nat)))
	pedNat, pedOCR, pedSaida := pedacosMedidor(nativo), pedacosMedidor(texto), pedacosMedidor(saidaR100m)
	fichNat, fichSaida := fichasDoTexto(emNFC(nativo)), fichasDoTexto(emNFC(saidaR100m))
	digNat, digSaida := comDigito(fichNat), comDigito(fichSaida)
	r.somar("palavras_nativas", float64(len(pedNat)))
	r.somar("fichas_nativas", float64(len(fichNat)))
	r.somar("fichas_nativas_digito", float64(len(digNat)))
	r.somar("r100m.palavras_perdidas", float64(perdidos(pedNat, pedSaida)))
	r.somar("r100m.fichas_perdidas", float64(perdidos(fichNat, fichSaida)))
	r.somar("r100m.fichas_digito_perdidas", float64(perdidos(digNat, digSaida)))
	r.somar("r100m.palavras_repetidas", float64(repetidas(pedNat, pedOCR, pedSaida)))
	r.somar("r100m.bytes", float64(len(saidaR100m)))

	// Só a página que passa por juntarOCRComNativo tem linhas inseridas e
	// tempo de junção; a reserva devolve o nativo antes.
	if reserva || nativo == "" {
		return
	}
	natNFC := make([]string, len(nat))
	for i, l := range nat {
		natNFC[i] = emNFC(l)
	}
	inseridas := 0
	for _, p := range presencaR100m(natNFC, emNFC(texto)) {
		if !p {
			inseridas++
		}
	}
	r.somar("r100m.linhas_inseridas", float64(inseridas))

	tempos := nsPorExecucao(20, func() { _ = juntarOCRComNativo(texto, nativo, tarefa.linhasAcima) })
	*juncaoPorPagina = append(*juncaoPorPagina, mediana(tempos))
}

// comDigito: as fichas que têm algum dígito.
func comDigito(fichas []string) []string {
	var out []string
	for _, f := range fichas {
		if strings.IndexFunc(f, unicode.IsDigit) >= 0 {
			out = append(out, f)
		}
	}
	return out
}

// ocrMedidor é o OCR do medidor; os testes trocam por um falso.
var ocrMedidor = ocr.RunOCRPaginas

// novoRelatorioMedicao começa com todas as chaves de chavesMedidorR100m em 0,
// para uma contagem que nunca aconteceu sair como 0 e não sumir.
func novoRelatorioMedicao() relatorioMedicao {
	var r relatorioMedicao
	for _, k := range chavesMedidorR100m {
		r.somar(k, 0)
	}
	return r
}

// somarMediana grava a mediana de v em chave só quando há valores: sem
// valores (nenhuma página medida), a chave não sai no relatório.
func somarMediana(r *relatorioMedicao, chave string, v []float64) {
	if len(v) == 0 {
		return
	}
	r.somar(chave, mediana(v))
}

// Todas as chaves de contagem saem, com 0 quando nada foi somado; as medianas
// só saem quando há valores.
func TestRelatorioMedicao_ChavesZeradas(t *testing.T) {
	r := novoRelatorioMedicao()
	var b strings.Builder
	if err := r.escrever(&b); err != nil {
		t.Fatal(err)
	}
	for _, k := range chavesMedidorR100m {
		if !strings.Contains(b.String(), k+"\t0\n") {
			t.Errorf("chave %q fora do relatório zerado %q", k, b.String())
		}
	}
	if strings.Contains(b.String(), "mediana") {
		t.Errorf("mediana sem valores saiu no relatório: %q", b.String())
	}
	somarMediana(&r, "ocr.stdout_ms_mediana_por_pagina", nil)
	if _, ok := r.valores["ocr.stdout_ms_mediana_por_pagina"]; ok {
		t.Error("somarMediana sem valores gravou a chave")
	}
	somarMediana(&r, "ocr.stdout_ms_mediana_por_pagina", []float64{1, 3})
	if v := r.valores["ocr.stdout_ms_mediana_por_pagina"]; v != 2 {
		t.Errorf("somarMediana = %v, quero 2", v)
	}
}

// Um bloco com erro de OCR conta o bloco e as páginas dele.
func TestMedirPDF_BlocoComErro(t *testing.T) {
	antigo := ocrMedidor
	t.Cleanup(func() { ocrMedidor = antigo })
	ocrMedidor = func(context.Context, string, []int, string, func(int)) ([]string, error) {
		return nil, errors.New("falso")
	}
	var paginas []paginaMedida
	for pg := 1; pg <= maxPaginasBlocoOCR+5; pg++ {
		paginas = append(paginas, paginaMedida{pg: pg, tarefa: ocrTask{pageNum: pg, fallback: "FULANO DE TAL", motivo: motivoImagemDescoberta}})
	}
	r := novoRelatorioMedicao()
	var ocrPorPagina, juncaoPorPagina []float64
	medirPDF(t, context.Background(), &r, t.TempDir(), "ab", "inexistente.pdf", paginas, &ocrPorPagina, &juncaoPorPagina)
	if r.valores["ocr.blocos_erro"] != 2 || r.valores["ocr.paginas_erro"] != float64(len(paginas)) {
		t.Errorf("blocos_erro = %v, paginas_erro = %v; quero 2 e %d", r.valores["ocr.blocos_erro"], r.valores["ocr.paginas_erro"], len(paginas))
	}
	if r.valores["paginas_juncao"] != 0 || len(ocrPorPagina) != 0 {
		t.Errorf("páginas de bloco com erro entraram nas contagens: %v", r.valores)
	}
}

// pdfJuncaoSintetico: uma página com imagem de texto legível (pdfgen) no alto,
// sem texto perto, e uma legenda nativa embaixo: vai ao OCR por
// motivoImagemDescoberta.
func pdfJuncaoSintetico() []byte {
	p := pdfgen.ScannedPage(pdfgen.Text(30, 0))
	p.Content += "\n" + legendaEmbaixo()
	return pdfgen.Document([]pdfgen.Page{p})
}

// Autoteste do medidor (passos 4 a 7) com o OCR real, num ZIP sintético.
func TestMedidor_PontaAPontaOCRReal(t *testing.T) {
	if testing.Short() {
		t.Skip("roda o OCR real")
	}
	dir := t.TempDir()
	copia := filepath.Join(dir, "zip-1.zip")
	zipDados := pdfgen.Zip([]pdfgen.Entry{{Name: "Evento 1 - DOC1.pdf", Data: pdfJuncaoSintetico()}})
	if err := os.WriteFile(copia, zipDados, 0o644); err != nil {
		t.Fatal(err)
	}
	saida := t.TempDir()
	descarte := slog.New(slog.DiscardHandler)
	ctx := context.Background()

	r := novoRelatorioMedicao()
	var ocrPorPagina, juncaoPorPagina []float64
	medirZip(t, ctx, &r, descarte, saida, dir, copia, 1, &ocrPorPagina, &juncaoPorPagina)
	if r.valores["pdfs"] != 1 || r.valores["pdfs_recusados"] != 0 {
		t.Fatalf("pdfs = %v, recusados = %v", r.valores["pdfs"], r.valores["pdfs_recusados"])
	}
	if r.valores["paginas_juncao"] != 1 || r.valores["ocr.blocos_erro"] != 0 {
		t.Fatalf("paginas_juncao = %v, blocos_erro = %v; quero 1 e 0", r.valores["paginas_juncao"], r.valores["ocr.blocos_erro"])
	}
	if r.valores["paginas_reserva"] != 0 || len(juncaoPorPagina) != 1 || len(ocrPorPagina) != 1 || mediana(ocrPorPagina) <= 0 || mediana(juncaoPorPagina) <= 0 {
		t.Fatalf("reserva = %v, junção %v, OCR %v: a página precisa passar pela junção com tempos medidos", r.valores["paginas_reserva"], juncaoPorPagina, ocrPorPagina)
	}
	if r.valores["linhas_nativas"] == 0 || r.valores["r100m.bytes"] == 0 {
		t.Errorf("contagens vazias: %v", r.valores)
	}

	// O cache foi gravado com o texto do OCR, na versão atual.
	soma := sha256.Sum256(pdfJuncaoSintetico())
	hash := hex.EncodeToString(soma[:])
	cache := lerCacheOCR(saida, hash)
	e, ok := cache[1]
	if !ok || e.Versao != versaoCacheRBc || !strings.Contains(strings.ToUpper(e.TextoStdout), "PROCESSO") {
		t.Fatalf("cache da página 1 = %+v, %v; quero o texto do OCR", e, ok)
	}

	// E é lido de volta: com um texto marcado no cache, a contagem sai dele.
	marca := "FULANO DE TAL CONFORME CACHE 5000000-00.2026.8.26.0001"
	cache[1] = entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: marca}
	if err := gravarCacheOCR(saida, hash, cache); err != nil {
		t.Fatal(err)
	}
	r2 := novoRelatorioMedicao()
	ocrPorPagina, juncaoPorPagina = nil, nil
	medirZip(t, ctx, &r2, descarte, saida, dir, copia, 1, &ocrPorPagina, &juncaoPorPagina)
	paginas, _ := paginasDaJuncao(pdfJuncaoSintetico(), descarte)
	if len(paginas) != 1 {
		t.Fatalf("%d páginas da junção, quero 1", len(paginas))
	}
	quero, _ := conteudoAposOCR(paginas[0].tarefa, marca)
	if r2.valores["r100m.bytes"] != float64(len(quero)) {
		t.Errorf("r100m.bytes = %v com o cache marcado, quero %d", r2.valores["r100m.bytes"], len(quero))
	}
	if len(ocrPorPagina) != 1 || mediana(ocrPorPagina) <= 0 {
		t.Errorf("com o cache cheio o tempo do OCR não foi refeito: %v", ocrPorPagina)
	}
}

// chavesMedidorR100m são as contagens da linha de base, todas gravadas (com 0
// quando nada foi somado). As medianas não entram: só saem com valores.
var chavesMedidorR100m = []string{
	"zips", "pdfs", "pdfs_recusados", "paginas_juncao", "paginas_reserva",
	"linhas_nativas", "palavras_nativas", "fichas_nativas", "fichas_nativas_digito",
	"r100m.palavras_perdidas", "r100m.fichas_perdidas", "r100m.fichas_digito_perdidas",
	"r100m.linhas_inseridas", "r100m.palavras_repetidas", "r100m.bytes",
	"ocr.stdout_ms_total", "ocr.blocos_erro", "ocr.paginas_erro", "zip.sem_rbc_ms_total",
}

// nsPorExecucao devolve reps medidas, em ns por execução de f. O relógio
// monotônico do Go no Windows anda em passos grossos (o tick do sistema), e uma
// junção sozinha cabe dentro de um passo e mede 0. Cada medida roda f n vezes,
// com n dobrado até a primeira rodada levar ao menos minTempoMedida, e divide
// o tempo por n.
func nsPorExecucao(reps int, f func()) []float64 {
	const minTempoMedida = 20 * time.Millisecond
	n := 1
	for n < 1<<20 {
		ini := time.Now()
		for range n {
			f()
		}
		if time.Since(ini) >= minTempoMedida {
			break
		}
		n *= 2
	}
	v := make([]float64, reps)
	for i := range v {
		ini := time.Now()
		for range n {
			f()
		}
		v[i] = float64(time.Since(ini).Nanoseconds()) / float64(n)
	}
	return v
}

// Uma execução curta mede mais que 0 ns mesmo com o relógio grosso do Windows.
func TestNsPorExecucao(t *testing.T) {
	soma := 0
	v := nsPorExecucao(20, func() {
		for i := range 50 {
			soma += i
		}
	})
	if len(v) != 20 {
		t.Fatalf("%d medidas, quero 20", len(v))
	}
	for _, x := range v {
		if x <= 0 {
			t.Fatalf("medida %v, quero > 0 (todas: %v)", x, v)
		}
	}
	_ = soma
}
