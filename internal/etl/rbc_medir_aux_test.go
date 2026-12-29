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
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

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
// refeita. Versão 2: o texto do stdout (RunOCRPaginas) e o .txt e o tsv
// (RunOCRPaginasComCaixas), dos mesmos blocos.
const versaoCacheRBc = 2

type entradaCacheOCR struct {
	Versao      int
	TextoStdout string
	TextoTxt    string
	TSV         *ocr.CaixasPagina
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

// entradasDoCache devolve as entradas das páginas do bloco se todas estão no
// cache, na versão atual.
func entradasDoCache(cache map[int]entradaCacheOCR, bloco []int) ([]entradaCacheOCR, bool) {
	es := make([]entradaCacheOCR, len(bloco))
	for i, pg := range bloco {
		e, ok := cache[pg]
		if !ok || e.Versao != versaoCacheRBc {
			return nil, false
		}
		es[i] = e
	}
	return es, true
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
	cx := &ocr.CaixasPagina{Largura: 10, Altura: 20, Palavras: []ocr.PalavraOCR{{Bloco: 1, Paragrafo: 1, Linha: 1, Esq: 2, Topo: 3, Larg: 4, Alt: 5, Texto: "FULANO"}}}
	cache := map[int]entradaCacheOCR{
		2: {Versao: versaoCacheRBc, TextoStdout: "FULANO DE TAL", TextoTxt: "FULANO DE TAL.", TSV: cx},
		3: {Versao: versaoCacheRBc - 1, TextoStdout: "velho"},
	}
	if err := gravarCacheOCR(saida, "ab", cache); err != nil {
		t.Fatal(err)
	}
	lido := lerCacheOCR(saida, "ab")
	if es, ok := entradasDoCache(lido, []int{2}); !ok || es[0].TextoStdout != "FULANO DE TAL" || es[0].TextoTxt != "FULANO DE TAL." || !reflect.DeepEqual(es[0].TSV, cx) {
		t.Errorf("entradasDoCache([2]) = %+v, %v", es, ok)
	}
	if _, ok := entradasDoCache(lido, []int{2, 3}); ok {
		t.Error("entradasDoCache aceitou entrada de outra versão")
	}
	if _, ok := entradasDoCache(lido, []int{4}); ok {
		t.Error("entradasDoCache aceitou página ausente")
	}
}

// paginaMedida é uma página da junção com a tarefa que o ParsePages agendaria.
type paginaMedida struct {
	pg     int
	tarefa ocrTask
	// linhasInfo: modo de renderização e giro de cada linha nativa, alinhados
	// com tarefa.geo.linhas (diag2); nil sem a informação.
	linhasInfo []infoLinhaNativa
}

// temposMedidor junta os tempos por página que viram medianas no relatório.
// soContagem (EPROCIA_RBC_SO_CONTAGEM=1): nenhuma medição de tempo roda, e as
// listas ficam vazias.
type temposMedidor struct {
	ocrStdout, ocrCaixas   []float64 // ms por página, mediana das 3 repetições do bloco
	juncaoR100m, juncaoRBc []float64 // ns por junção, mediana das 20 medidas
	soContagem             bool
	// mascara: a etapa 2 (EPROCIA_RBC_MASCARA=1); nil a desliga.
	mascara *configMascara
}

// lerSoContagem: EPROCIA_RBC_SO_CONTAGEM=1 liga o modo só contagem do
// medidor; qualquer outro valor o deixa desligado.
func lerSoContagem() bool { return os.Getenv("EPROCIA_RBC_SO_CONTAGEM") == "1" }

// chavesMedidorTempo são as chaves de tempo do relatório. No modo só contagem
// nenhuma delas sai: um 0 se confundiria com um tempo medido, e o relatório só
// tem números, então a ausência (com info.so_contagem 1) é o marcador.
// ocr.blocos_tempo_erro conta falhas das execuções cronometradas, que não
// existem nesse modo.
var chavesMedidorTempo = []string{
	"ocr.stdout_ms_total", "ocr.caixas_ms_total", "ocr.blocos_tempo_erro",
	"zip.com_rbc_ms_total", "zip.sem_rbc_ms_total",
	"ocr.stdout_ms_mediana_por_pagina", "ocr.caixas_ms_mediana_por_pagina",
	"r100m.juncao_ns_mediana_por_pagina", "rbc.juncao_ns_mediana_por_pagina",
}

// fecharRelatorio soma as medianas dos tempos por página e, no modo só
// contagem, tira as chaves de tempo e grava info.so_contagem 1.
func fecharRelatorio(r *relatorioMedicao, tempos temposMedidor, soContagem bool) {
	somarMediana(r, "ocr.stdout_ms_mediana_por_pagina", tempos.ocrStdout)
	somarMediana(r, "ocr.caixas_ms_mediana_por_pagina", tempos.ocrCaixas)
	somarMediana(r, "r100m.juncao_ns_mediana_por_pagina", tempos.juncaoR100m)
	somarMediana(r, "rbc.juncao_ns_mediana_por_pagina", tempos.juncaoRBc)
	if !soContagem {
		return
	}
	for _, k := range chavesMedidorTempo {
		delete(r.valores, k)
	}
	r.somar("info.so_contagem", 1)
}

// conferirETempoZip roda a conferência com o pipeline (uma vez, nos dois
// modos) e, fora do modo só contagem, o tempo do ZIP inteiro com a RBc e sem
// ela: 3 repetições alternando a ordem, mediana de cada.
func conferirETempoZip(r *relatorioMedicao, soContagem bool, conferir func() (int, error), tempo func(comRBc bool) (float64, error)) error {
	div, err := conferir()
	if err != nil {
		return errors.New("ProcessarEntrada falhou na conferência")
	}
	r.somar("aceite.divergencias_pipeline", float64(div))
	if soContagem {
		return nil
	}
	var com, sem []float64
	for rep := range 3 {
		ordem := []bool{false, true} // true: com a RBc
		if rep%2 == 1 {
			slices.Reverse(ordem)
		}
		for _, comRBc := range ordem {
			ms, err := tempo(comRBc)
			if err != nil {
				return errors.New("ProcessarEntrada falhou")
			}
			if comRBc {
				com = append(com, ms)
			} else {
				sem = append(sem, ms)
			}
		}
	}
	r.somar("zip.com_rbc_ms_total", mediana(com))
	r.somar("zip.sem_rbc_ms_total", mediana(sem))
	return nil
}

// medicaoZip é o que a conferência com o pipeline precisa de um ZIP medido: o
// OCR das páginas medidas e, por página da junção, o conteúdo que o medidor
// calculou para a RBc.
type medicaoZip struct {
	cache    cacheOCR
	esperado map[chavePaginaMedida][]string
}

// medirZip lê os PDFs de um ZIP (cópia na pasta de trabalho) e mede as
// páginas da junção de cada um.
func medirZip(t *testing.T, ctx context.Context, r *relatorioMedicao, descarte *slog.Logger, saida, trabalho, copia string, nZip int, tempos *temposMedidor) *medicaoZip {
	t.Helper()
	mz := &medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}}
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
		paginas, ok := paginasDaJuncao(dados, descarte)
		if !ok {
			r.somar("pdfs_recusados", 1)
			continue
		}
		if len(paginas) == 0 {
			continue
		}
		caminho := filepath.Join(trabalho, hex.EncodeToString(soma[:])+".pdf")
		if err := os.WriteFile(caminho, dados, 0o644); err != nil {
			t.Fatal("não deu para gravar o PDF de trabalho")
		}
		medirPDF(t, ctx, r, saida, soma, caminho, paginas, tempos, mz)
	}
	return mz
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
		pm := paginaMedida{pg: i + 1, tarefa: tarefaDaAnalise(i+1, an)}
		if pm.tarefa.geo != nil {
			pm.linhasInfo = alinharInfoLinhas(infoLinhasDaPagina(p), pm.tarefa.geo)
		}
		out = append(out, pm)
	}
	return out, true
}

// medirPDF faz o OCR das páginas da junção em blocos (cache ou tesseract),
// pelos dois caminhos (stdout e .txt com tsv), e soma as contagens de cada
// página. As páginas medidas entram em mz: o OCR no cache e o conteúdo da RBc
// no esperado da conferência com o pipeline.
func medirPDF(t *testing.T, ctx context.Context, r *relatorioMedicao, saida string, soma [32]byte, caminho string, paginas []paginaMedida, tempos *temposMedidor, mz *medicaoZip) {
	t.Helper()
	hash := hex.EncodeToString(soma[:])
	cache := lerCacheOCR(saida, hash)
	mudou := false
	var paraMascara []paginaParaMascara
	for bloco := range slices.Chunk(paginas, maxPaginasBlocoOCR) {
		nums := make([]int, len(bloco))
		for i, p := range bloco {
			nums[i] = p.pg
		}
		entradas, cheio := entradasDoCache(cache, nums)
		// O conteúdo e o tempo são separados: o conteúdo vem do cache ou da
		// primeira execução boa de cada caminho; o tempo só conta com as 6
		// execuções boas. Uma falha só de tempo não tira as páginas da medição
		// nem da conferência com o pipeline.
		// No modo só contagem não há tempo: o conteúdo vem do cache ou de uma
		// execução boa de cada caminho (obterBloco).
		var tStdout, tCaixas []float64
		var gotStdout []string
		var gotCaixas []ocr.PaginaOCR
		tempoOK := false
		if tempos.soContagem {
			if !cheio {
				gotStdout, gotCaixas = obterBloco(ctx, caminho, nums)
			}
		} else {
			tStdout, tCaixas, gotStdout, gotCaixas, tempoOK = cronometrarBloco(ctx, caminho, nums)
		}
		if !cheio && gotStdout != nil && gotCaixas != nil {
			entradas = make([]entradaCacheOCR, len(nums))
			for i, pg := range nums {
				entradas[i] = entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: gotStdout[i], TextoTxt: gotCaixas[i].Texto, TSV: gotCaixas[i].Caixas}
				cache[pg] = entradas[i]
			}
			cheio, mudou = true, true
		}
		if !cheio {
			r.somar("ocr.blocos_erro", 1)
			r.somar("ocr.paginas_erro", float64(len(nums)))
			continue
		}
		if tempoOK {
			mS, mC := mediana(tStdout), mediana(tCaixas)
			r.somar("ocr.stdout_ms_total", mS)
			r.somar("ocr.caixas_ms_total", mC)
			for range nums {
				tempos.ocrStdout = append(tempos.ocrStdout, mS/float64(len(nums)))
				tempos.ocrCaixas = append(tempos.ocrCaixas, mC/float64(len(nums)))
			}
		} else if !tempos.soContagem {
			r.somar("ocr.blocos_tempo_erro", 1)
		}
		igual := true
		for _, e := range entradas {
			if e.TextoTxt != e.TextoStdout {
				igual = false
			}
			r.somar("ocr.palavras_txt_diferentes", float64(palavrasDiferentes(e.TextoTxt, e.TextoStdout)))
		}
		if igual {
			r.somar("ocr.blocos_txt_igual", 1)
		} else {
			r.somar("ocr.blocos_txt_diferente", 1)
		}
		if mz.cache[soma] == nil {
			mz.cache[soma] = make(map[int]entradaCacheOCR)
		}
		for i, p := range bloco {
			conteudo := medirPaginaJuncaoComInfo(t, r, p.tarefa, p.linhasInfo, entradas[i], tempos)
			mz.cache[soma][p.pg] = entradas[i]
			k := chaveDaTarefa(p.tarefa)
			mz.esperado[k] = append(mz.esperado[k], conteudo)
			if tempos.mascara != nil {
				paraMascara = append(paraMascara, paginaParaMascara{p: p, e: entradas[i]})
			}
		}
	}
	if mudou {
		if err := gravarCacheOCR(saida, hash, cache); err != nil {
			t.Fatal("não deu para gravar o cache do OCR")
		}
	}
	if tempos.mascara != nil && len(paraMascara) > 0 {
		medirMascaraPDF(t, ctx, r, saida, hash, caminho, paraMascara, tempos.mascara)
	}
}

// cronometrarBloco roda o OCR do bloco pelos dois caminhos, 3 repetições
// alternando a ordem (stdout primeiro nas repetições 0 e 2), e devolve os
// tempos em ms das execuções boas e o resultado da primeira execução boa de
// cada caminho (nil se nenhuma deu certo). tempoOK: as 6 execuções deram
// certo. Uma falha não interrompe as outras execuções.
func cronometrarBloco(ctx context.Context, caminho string, nums []int) (tStdout, tCaixas []float64, gotStdout []string, gotCaixas []ocr.PaginaOCR, tempoOK bool) {
	tempoOK = true
	for rep := range 3 {
		ordem := []bool{false, true} // true: com caixas
		if rep%2 == 1 {
			slices.Reverse(ordem)
		}
		for _, comCaixas := range ordem {
			ini := time.Now()
			if comCaixas {
				got, err := ocrCaixasMedidor(ctx, caminho, nums, "normal", nil)
				ms := float64(time.Since(ini).Microseconds()) / 1000
				if err != nil || len(got) != len(nums) {
					tempoOK = false
					continue
				}
				tCaixas = append(tCaixas, ms)
				if gotCaixas == nil {
					gotCaixas = got
				}
				continue
			}
			got, err := ocrMedidor(ctx, caminho, nums, "normal", nil)
			ms := float64(time.Since(ini).Microseconds()) / 1000
			if err != nil || len(got) != len(nums) {
				tempoOK = false
				continue
			}
			tStdout = append(tStdout, ms)
			if gotStdout == nil {
				gotStdout = got
			}
		}
	}
	return tStdout, tCaixas, gotStdout, gotCaixas, tempoOK
}

// obterBloco é o OCR do bloco no modo só contagem, sem cronômetro: cada
// caminho roda até dar certo, no máximo 3 vezes (as mesmas chances que o
// cronometrarBloco dá ao conteúdo). nil no caminho que nunca deu certo.
func obterBloco(ctx context.Context, caminho string, nums []int) (gotStdout []string, gotCaixas []ocr.PaginaOCR) {
	for range 3 {
		got, err := ocrMedidor(ctx, caminho, nums, "normal", nil)
		if err == nil && len(got) == len(nums) {
			gotStdout = got
			break
		}
	}
	for range 3 {
		got, err := ocrCaixasMedidor(ctx, caminho, nums, "normal", nil)
		if err == nil && len(got) == len(nums) {
			gotCaixas = got
			break
		}
	}
	return gotStdout, gotCaixas
}

// palavrasDiferentes soma, por palavra de strings.Fields, |contagem em a −
// contagem em b|.
func palavrasDiferentes(a, b string) int {
	ca, cb := contarFichas(strings.Fields(a)), contarFichas(strings.Fields(b))
	total := 0
	for w, n := range ca {
		total += max(n-cb[w], cb[w]-n)
	}
	for w, n := range cb {
		if _, ok := ca[w]; !ok {
			total += n
		}
	}
	return total
}

// medirPaginaJuncao soma as contagens de 8.2 de uma página da junção, pelas
// duas regras, e devolve o conteúdo da RBc (o que o pipeline registraria).
// Perda e repetição se contam na página. A R100m sai do stdout, sem caixas; a
// RBc, do .txt com as caixas do tsv, pelo caminho da produção
// (conteudoAposOCRComCaixas).
func medirPaginaJuncao(t *testing.T, r *relatorioMedicao, tarefa ocrTask, e entradaCacheOCR, tempos *temposMedidor) string {
	t.Helper()
	return medirPaginaJuncaoComInfo(t, r, tarefa, nil, e, tempos)
}

// medirPaginaJuncaoComInfo é medirPaginaJuncao com a informação das linhas
// nativas para diag2 (linhasInfo, alinhada com tarefa.geo.linhas, ou nil).
func medirPaginaJuncaoComInfo(t *testing.T, r *relatorioMedicao, tarefa ocrTask, linhasInfo []infoLinhaNativa, e entradaCacheOCR, tempos *temposMedidor) string {
	t.Helper()
	r.somar("paginas_juncao", 1)
	n := int(r.valores["paginas_juncao"]) // número da página no relatório, nunca o texto
	nativo, texto := tarefa.fallback, e.TextoStdout
	saidaR100m, _ := conteudoAposOCRComCaixas(tarefa, texto, nil)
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
	if !reserva && nativo != "" {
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
		if !tempos.soContagem {
			ns := nsJuncao(20, func() { _ = juntarOCRComNativo(texto, nativo, tarefa.linhasAcima) })
			tempos.juncaoR100m = append(tempos.juncaoR100m, mediana(ns))
		}
	}

	// RBc.
	txt := e.TextoTxt
	caixas := caixasParaJuncao(tarefa, e.TSV)
	saidaRBc, comOCR := conteudoAposOCRComCaixas(tarefa, txt, caixas)
	pedSaidaRBc := pedacosMedidor(saidaRBc)
	fichSaidaRBc := fichasDoTexto(emNFC(saidaRBc))
	fichasPerdidas := float64(perdidos(fichNat, fichSaidaRBc))
	r.somar("rbc.palavras_perdidas", float64(perdidos(pedNat, pedSaidaRBc)))
	r.somar("rbc.fichas_perdidas", fichasPerdidas)
	r.somar("aceite.fichas_nativas_perdidas_rbc", fichasPerdidas)
	r.somar("rbc.fichas_digito_perdidas", float64(perdidos(digNat, comDigito(fichSaidaRBc))))
	r.somar("rbc.palavras_repetidas", float64(repetidas(pedNat, pedacosMedidor(txt), pedSaidaRBc)))
	r.somar("rbc.bytes", float64(len(saidaRBc)))
	if saidaRBc != saidaR100m {
		r.somar("rbc.paginas_saida_diferente", 1)
	}
	r.somar("info.pedaco_curto_a_menos", float64(curtosAMenos(pedSaida, pedSaidaRBc)))
	somarDiagRBc(r, diagPagina{tarefa: tarefa, texto: texto, txt: txt, saidaR100m: saidaR100m, saidaRBc: saidaRBc,
		reserva: reserva, comOCR: comOCR, caixas: caixas, linhasInfo: linhasInfo})
	if medirEtapa1 {
		for _, f := range somarVariantes(r, tarefa, txt, saidaRBc, comOCR, caixas) {
			t.Errorf("página da junção %d: %s", n, f)
		}
		somarDiag2Fichas(r, nativo, txt)
		if tarefa.geo != nil && linhasInfo == nil {
			r.somar("diag2.paginas_sem_info_linhas", 1)
		}
	}

	// As contagens da RBc só onde ela foi avaliada: sem a reserva e com nativo.
	if !comOCR || nativo == "" {
		return saidaRBc
	}
	res := juntarPosicionalDetalhado(txt, nativo, tarefa.linhasAcima, tarefa.geo, caixas)
	if res.saida != saidaRBc {
		t.Errorf("página da junção %d: juntarPosicionalDetalhado difere de conteudoAposOCRComCaixas", n)
	}
	somarDetalheRBc(t, r, n, txt, nat, res)
	if !tempos.soContagem {
		ns := nsJuncao(20, func() { _ = juntarPosicional(txt, nativo, tarefa.linhasAcima, tarefa.geo, caixas) })
		tempos.juncaoRBc = append(tempos.juncaoRBc, mediana(ns))
	}
	return saidaRBc
}

// nomesQueda: o sufixo da chave queda.<razão> de cada razão.
var nomesQueda = map[razaoQueda]string{
	quedaSemCaixas:           "sem_caixas",
	quedaSemGeo:              "sem_geo",
	quedaRotacao:             "rotacao",
	quedaUserUnit:            "user_unit",
	quedaCaixaNaoReconhecida: "caixa_nao_reconhecida",
	quedaNativasDesalinhadas: "nativas_desalinhadas",
	quedaOCRDesalinhado:      "ocr_desalinhado",
}

// somarDetalheRBc soma as contagens que saem de juntarPosicionalDetalhado:
// quedas, trocas, inserções, a conferência P4 (d2), os pedaços tirados sem par
// e os pares. Erro de conferência reprova com o número da página, sem texto.
func somarDetalheRBc(t *testing.T, r *relatorioMedicao, n int, ocrText string, nat []string, res resultadoRBc) {
	t.Helper()
	if res.queda != quedaNenhuma {
		nome, ok := nomesQueda[res.queda]
		if !ok {
			t.Errorf("página da junção %d: razão de queda %d sem nome", n, res.queda)
		}
		r.somar("queda."+nome, 1)
	}
	if len(res.trocadas) > 0 {
		r.somar("rbc.paginas_agiu", 1)
	}
	r.somar("rbc.linhas_trocadas", float64(len(res.trocadas)))
	r.somar("rbc.linhas_inseridas", float64(len(res.inseridas)))
	induzidas, fora := 0, 0
	for _, i := range res.inseridas {
		if i < len(res.presenteR100m) && res.presenteR100m[i] {
			induzidas++
		}
	}
	for i, p := range res.presenteR100m {
		if !p && !slices.Contains(res.trocadas, i) && !slices.Contains(res.inseridas, i) {
			fora++
		}
	}
	r.somar("rbc.insercoes_induzidas", float64(induzidas))
	if err := conferirP4(ocrText, nat, res); err != nil {
		t.Errorf("página da junção %d: a conferência P4 falhou", n)
	}
	r.somar("aceite.linhas_r100m_fora_da_rbc", float64(fora))

	tirados, trazidos, err := pedacosTirados(ocrText, nat, res)
	if err != nil {
		t.Errorf("página da junção %d: a conferência dos pedaços tirados falhou", n)
	}
	// 8.3.2 com o par aproximado contado como par (adendo 11.3).
	r.somar("aceite.palavras_ocr_tiradas_sem_par", float64(semParOraculoAprox(tirados, trazidos)))
	r.somar("rbc.pedacos_mantidos", float64(res.pedacosMantidos))

	for _, p := range res.pares {
		switch p.tipo {
		case parIgual:
			r.somar("pares.igual", 1)
		case parDobra:
			r.somar("pares.dobra", 1)
		case parDigito:
			r.somar("pares.digito", 1)
		case parAproximado:
			r.somar("rbc.pares_aproximados", 1)
		}
		if p.digito {
			r.somar("pares.com_digito", 1)
		}
		if p.tipo == parDigito && p.difs > 0 {
			r.somar("pares.digito_diferente", 1)
			switch {
			case p.difs == 1:
				r.somar("pares.digito_difs_1", 1)
			case p.difs == 2:
				r.somar("pares.digito_difs_2", 1)
			default:
				r.somar("pares.digito_difs_3_ou_mais", 1)
			}
		}
	}
}

// curtosAMenos conta os pedaços curtos (1 ou 2 letras, sem dígito) que saem
// menos vezes na RBc que na R100m, na mesma página.
func curtosAMenos(r100m, rbc []string) int {
	cR, cB := contarFichas(r100m), contarFichas(rbc)
	n := 0
	for p, v := range cR {
		if utf8.RuneCountInString(p) <= 2 && strings.IndexFunc(p, unicode.IsDigit) < 0 && cB[p] < v {
			n++
		}
	}
	return n
}

// conferirPipeline roda ProcessarEntrada uma vez sobre o ZIP com a RBc ligada
// e o OCR servido de mz.cache (página fora dele vai ao OCR real), recolhe pelo
// gancho aoRegistrarPagina o conteúdo de cada página da junção e devolve as
// divergências contra mz.esperado (conferirZip). Os quatro ganchos valem só
// durante esta execução e voltam com defer; as execuções cronometradas rodam
// com o OCR real e o gancho nil.
func conferirPipeline(ctx context.Context, copia string, mz *medicaoZip) (int, error) {
	antigoPagina, antigoPaginas, antigoCaixas, antigoGancho := executarOCR, executarOCRPaginas, executarOCRComCaixas, aoRegistrarPagina
	defer func() {
		executarOCR, executarOCRPaginas, executarOCRComCaixas, aoRegistrarPagina = antigoPagina, antigoPaginas, antigoCaixas, antigoGancho
	}()
	var mu sync.Mutex
	obtido := map[chavePaginaMedida][]string{}
	executarOCR = ocrPaginaDoCache(mz.cache, ocr.RunOCR)
	executarOCRPaginas = ocrPaginasDoCache(mz.cache, ocr.RunOCRPaginas)
	executarOCRComCaixas = ocrCaixasDoCache(mz.cache, ocr.RunOCRPaginasComCaixas)
	aoRegistrarPagina = func(task ocrTask, content string) {
		if task.motivo != motivoImagemDescoberta {
			return
		}
		k := chaveDaTarefa(task)
		mu.Lock()
		obtido[k] = append(obtido[k], content)
		mu.Unlock()
	}
	cfg := &models.Config{OcrMode: "normal", CleaningLevel: "standard"}
	if _, _, _, _, err := NewPipeline().ProcessarEntrada(ctx, Entrada{Kind: "zip", Caminhos: []string{copia}}, cfg, nil, nil); err != nil {
		return 0, err
	}
	mu.Lock()
	defer mu.Unlock()
	return conferirZip(mz.esperado, obtido), nil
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

// ocrMedidor e ocrCaixasMedidor são o OCR do medidor pelos dois caminhos
// (stdout e .txt com tsv); os testes trocam por falsos.
var (
	ocrMedidor       = ocr.RunOCRPaginas
	ocrCaixasMedidor = ocr.RunOCRPaginasComCaixas
)

// novoRelatorioMedicao começa com todas as chaves de chavesMedidorR100m e
// chavesMedidorRBc em 0, para uma contagem que nunca aconteceu sair como 0 e
// não sumir.
func novoRelatorioMedicao() relatorioMedicao {
	var r relatorioMedicao
	for _, k := range slices.Concat(chavesMedidorR100m, chavesMedidorRBc, chavesMedidorDiag) {
		r.somar(k, 0)
	}
	if medirEtapa1 {
		for _, k := range slices.Concat(chavesMedidorVar, chavesMedidorDiag2) {
			r.somar(k, 0)
		}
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
	for _, k := range slices.Concat(chavesMedidorR100m, chavesMedidorRBc) {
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

// Um bloco com erro de OCR, em qualquer dos dois caminhos, conta o bloco e as
// páginas dele, e as páginas não entram na conferência.
func TestMedirPDF_BlocoComErro(t *testing.T) {
	antigo, antigoCaixas := ocrMedidor, ocrCaixasMedidor
	t.Cleanup(func() { ocrMedidor, ocrCaixasMedidor = antigo, antigoCaixas })
	falsoStdout := func(_ context.Context, _ string, paginas []int, _ string, _ func(int)) ([]string, error) {
		return make([]string, len(paginas)), nil
	}
	falsoCaixas := func(_ context.Context, _ string, paginas []int, _ string, _ func(int)) ([]ocr.PaginaOCR, error) {
		return make([]ocr.PaginaOCR, len(paginas)), nil
	}
	erroStdout := func(context.Context, string, []int, string, func(int)) ([]string, error) {
		return nil, errors.New("falso")
	}
	erroCaixas := func(context.Context, string, []int, string, func(int)) ([]ocr.PaginaOCR, error) {
		return nil, errors.New("falso")
	}
	var paginas []paginaMedida
	for pg := 1; pg <= maxPaginasBlocoOCR+5; pg++ {
		paginas = append(paginas, paginaMedida{pg: pg, tarefa: ocrTask{pageNum: pg, fallback: "FULANO DE TAL", motivo: motivoImagemDescoberta}})
	}
	for _, c := range []struct {
		nome         string
		erroNoStdout bool
	}{{"stdout", true}, {"caixas", false}} {
		ocrMedidor, ocrCaixasMedidor = falsoStdout, erroCaixas
		if c.erroNoStdout {
			ocrMedidor, ocrCaixasMedidor = erroStdout, falsoCaixas
		}
		r := novoRelatorioMedicao()
		var tempos temposMedidor
		mz := &medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}}
		medirPDF(t, context.Background(), &r, t.TempDir(), [32]byte{}, "inexistente.pdf", paginas, &tempos, mz)
		if r.valores["ocr.blocos_erro"] != 2 || r.valores["ocr.paginas_erro"] != float64(len(paginas)) {
			t.Errorf("%s: blocos_erro = %v, paginas_erro = %v; quero 2 e %d", c.nome, r.valores["ocr.blocos_erro"], r.valores["ocr.paginas_erro"], len(paginas))
		}
		if r.valores["paginas_juncao"] != 0 || len(tempos.ocrStdout) != 0 || len(tempos.ocrCaixas) != 0 || len(mz.esperado) != 0 || len(mz.cache) != 0 {
			t.Errorf("%s: páginas de bloco com erro entraram nas contagens: %v", c.nome, r.valores)
		}
	}
}

// Uma execução de tempo que falha não tira o bloco da medição: o conteúdo sai
// da execução boa (ou do cache), as páginas entram nas contagens e em mz, e
// a falha conta só em ocr.blocos_tempo_erro, fora dos totais de tempo.
func TestMedirPDF_FalhaSoNoTempo(t *testing.T) {
	antigo, antigoCaixas := ocrMedidor, ocrCaixasMedidor
	t.Cleanup(func() { ocrMedidor, ocrCaixasMedidor = antigo, antigoCaixas })
	paginas := []paginaMedida{
		{pg: 1, tarefa: ocrTask{pageNum: 1, fallback: "Assinado em 05/11/2025", motivo: motivoImagemDescoberta}},
		{pg: 2, tarefa: ocrTask{pageNum: 2, fallback: "Assinado em 06/11/2025", motivo: motivoImagemDescoberta}},
	}
	for _, falha := range []string{"stdout", "caixas"} {
		for _, comCache := range []bool{false, true} {
			nome := fmt.Sprintf("falha no %s, cache %v", falha, comCache)
			chamadas := map[string]int{}
			ocrMedidor = func(_ context.Context, _ string, ps []int, _ string, _ func(int)) ([]string, error) {
				chamadas["stdout"]++
				if falha == "stdout" && chamadas["stdout"] == 2 {
					return nil, errors.New("falso")
				}
				out := make([]string, len(ps))
				for i, pg := range ps {
					out[i] = fmt.Sprintf("FULANO DE TAL pagina %d", pg)
				}
				return out, nil
			}
			ocrCaixasMedidor = func(_ context.Context, _ string, ps []int, _ string, _ func(int)) ([]ocr.PaginaOCR, error) {
				chamadas["caixas"]++
				if falha == "caixas" && chamadas["caixas"] == 2 {
					return nil, errors.New("falso")
				}
				out := make([]ocr.PaginaOCR, len(ps))
				for i, pg := range ps {
					out[i] = ocr.PaginaOCR{Texto: fmt.Sprintf("FULANO DE TAL pagina %d", pg)}
				}
				return out, nil
			}
			saida := t.TempDir()
			soma := sha256.Sum256([]byte("pdf fictício"))
			if comCache {
				cache := map[int]entradaCacheOCR{}
				for _, p := range paginas {
					cache[p.pg] = entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: "cache", TextoTxt: "cache"}
				}
				if err := gravarCacheOCR(saida, hex.EncodeToString(soma[:]), cache); err != nil {
					t.Fatal(err)
				}
			}
			r := novoRelatorioMedicao()
			var tempos temposMedidor
			mz := &medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}}
			medirPDF(t, context.Background(), &r, saida, soma, "inexistente.pdf", paginas, &tempos, mz)
			if len(mz.esperado) != 2 || len(mz.cache[soma]) != 2 || r.valores["paginas_juncao"] != 2 {
				t.Errorf("%s: esperado %d chaves, cache %d páginas, paginas_juncao %v; quero 2, 2 e 2", nome, len(mz.esperado), len(mz.cache[soma]), r.valores["paginas_juncao"])
			}
			if r.valores["ocr.blocos_erro"] != 0 || r.valores["ocr.blocos_tempo_erro"] != 1 {
				t.Errorf("%s: blocos_erro %v, blocos_tempo_erro %v; quero 0 e 1", nome, r.valores["ocr.blocos_erro"], r.valores["ocr.blocos_tempo_erro"])
			}
			if r.valores["ocr.stdout_ms_total"] != 0 || r.valores["ocr.caixas_ms_total"] != 0 || len(tempos.ocrStdout) != 0 || len(tempos.ocrCaixas) != 0 {
				t.Errorf("%s: o bloco com falha de tempo entrou nos tempos: %v, %+v", nome, r.valores, tempos)
			}
			if comCache && mz.cache[soma][1].TextoStdout != "cache" {
				t.Errorf("%s: com o cache cheio, o conteúdo não saiu dele: %+v", nome, mz.cache[soma][1])
			}
		}
	}
}

// Os dois caminhos rodam 3 vezes, alternando a ordem; os textos do cache vêm
// da primeira execução de cada um, e a diferença entre o .txt e o stdout é
// contada por bloco e por palavra.
func TestMedirPDF_DoisCaminhos(t *testing.T) {
	antigo, antigoCaixas := ocrMedidor, ocrCaixasMedidor
	t.Cleanup(func() { ocrMedidor, ocrCaixasMedidor = antigo, antigoCaixas })
	var ordem []string
	ocrMedidor = func(_ context.Context, _ string, paginas []int, _ string, _ func(int)) ([]string, error) {
		ordem = append(ordem, "stdout")
		out := make([]string, len(paginas))
		for i, pg := range paginas {
			out[i] = fmt.Sprintf("FULANO DE TAL pagina %d", pg)
		}
		return out, nil
	}
	ocrCaixasMedidor = func(_ context.Context, _ string, paginas []int, _ string, _ func(int)) ([]ocr.PaginaOCR, error) {
		ordem = append(ordem, "caixas")
		out := make([]ocr.PaginaOCR, len(paginas))
		for i, pg := range paginas {
			out[i] = ocr.PaginaOCR{Texto: fmt.Sprintf("FULANO DE TAL pagina %d", pg)}
			if pg == 2 {
				out[i].Texto = "FULANO DE TEL pagina 2 extra" // TAL→TEL (2) e extra (1)
			}
		}
		return out, nil
	}
	paginas := []paginaMedida{
		{pg: 1, tarefa: ocrTask{pageNum: 1, fallback: "Assinado em 05/11/2025", motivo: motivoImagemDescoberta}},
		{pg: 2, tarefa: ocrTask{pageNum: 2, fallback: "Assinado em 05/11/2025", motivo: motivoImagemDescoberta}},
	}
	r := novoRelatorioMedicao()
	var tempos temposMedidor
	mz := &medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}}
	saida := t.TempDir()
	soma := sha256.Sum256([]byte("pdf fictício"))
	medirPDF(t, context.Background(), &r, saida, soma, "inexistente.pdf", paginas, &tempos, mz)
	if quero := []string{"stdout", "caixas", "caixas", "stdout", "stdout", "caixas"}; !slices.Equal(ordem, quero) {
		t.Errorf("ordem = %v, quero %v", ordem, quero)
	}
	if r.valores["ocr.blocos_txt_diferente"] != 1 || r.valores["ocr.blocos_txt_igual"] != 0 || r.valores["ocr.palavras_txt_diferentes"] != 3 {
		t.Errorf("txt contra stdout: %v", r.valores)
	}
	if len(tempos.ocrStdout) != 2 || len(tempos.ocrCaixas) != 2 || r.valores["paginas_juncao"] != 2 {
		t.Errorf("tempos %+v, paginas_juncao %v", tempos, r.valores["paginas_juncao"])
	}
	e := mz.cache[soma][2]
	if e.Versao != versaoCacheRBc || e.TextoStdout != "FULANO DE TAL pagina 2" || e.TextoTxt != "FULANO DE TEL pagina 2 extra" {
		t.Errorf("cache da página 2 = %+v", e)
	}
	if got := lerCacheOCR(saida, hex.EncodeToString(soma[:]))[2]; !reflect.DeepEqual(got, e) {
		t.Errorf("cache gravado = %+v, quero %+v", got, e)
	}
	// Duas páginas com números diferentes: duas chaves, um conteúdo cada.
	if len(mz.esperado) != 2 {
		t.Errorf("esperado com %d chaves, quero 2", len(mz.esperado))
	}
	for k, v := range mz.esperado {
		if len(v) != 1 {
			t.Errorf("chave da página %d com %d conteúdos", k.pagina, len(v))
		}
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
	// O DOC2 é só imagem: vai ao OCR por outro motivo, fica fora da junção e,
	// na conferência, sai do OCR real (fora do cache) e não entra no obtido.
	escaneado := pdfgen.Document([]pdfgen.Page{pdfgen.ScannedPage(pdfgen.Text(20, 5))})
	zipDados := pdfgen.Zip([]pdfgen.Entry{
		{Name: "Evento 1 - DOC1.pdf", Data: pdfJuncaoSintetico()},
		{Name: "Evento 2 - DOC2.pdf", Data: escaneado},
	})
	if err := os.WriteFile(copia, zipDados, 0o644); err != nil {
		t.Fatal(err)
	}
	saida := t.TempDir()
	descarte := slog.New(slog.DiscardHandler)
	ctx := context.Background()

	r := novoRelatorioMedicao()
	var tempos temposMedidor
	mz := medirZip(t, ctx, &r, descarte, saida, dir, copia, 1, &tempos)
	if r.valores["pdfs"] != 2 || r.valores["pdfs_recusados"] != 0 {
		t.Fatalf("pdfs = %v, recusados = %v", r.valores["pdfs"], r.valores["pdfs_recusados"])
	}
	if r.valores["paginas_juncao"] != 1 || r.valores["ocr.blocos_erro"] != 0 {
		t.Fatalf("paginas_juncao = %v, blocos_erro = %v; quero 1 e 0", r.valores["paginas_juncao"], r.valores["ocr.blocos_erro"])
	}
	if r.valores["paginas_reserva"] != 0 || len(tempos.juncaoR100m) != 1 || len(tempos.ocrStdout) != 1 || mediana(tempos.ocrStdout) <= 0 || mediana(tempos.juncaoR100m) <= 0 {
		t.Fatalf("reserva = %v, tempos %+v: a página precisa passar pela junção com tempos medidos", r.valores["paginas_reserva"], tempos)
	}
	if len(tempos.ocrCaixas) != 1 || mediana(tempos.ocrCaixas) <= 0 || r.valores["ocr.caixas_ms_total"] <= 0 {
		t.Fatalf("tempo do OCR com caixas: %+v, total %v", tempos, r.valores["ocr.caixas_ms_total"])
	}
	if r.valores["linhas_nativas"] == 0 || r.valores["r100m.bytes"] == 0 || r.valores["rbc.bytes"] == 0 {
		t.Errorf("contagens vazias: %v", r.valores)
	}
	// O .txt do tesseract é o mesmo texto do stdout (8.3.3).
	if r.valores["ocr.blocos_txt_igual"] != 1 || r.valores["ocr.blocos_txt_diferente"] != 0 || r.valores["ocr.palavras_txt_diferentes"] != 0 {
		t.Errorf("txt contra stdout: igual %v, diferente %v, palavras %v", r.valores["ocr.blocos_txt_igual"], r.valores["ocr.blocos_txt_diferente"], r.valores["ocr.palavras_txt_diferentes"])
	}
	// A página da junção tem geo e caixas: a RBc é avaliada (agiu ou não, sem
	// queda por falta de caixas) e mantém os aceites em zero.
	if r.valores["queda.sem_caixas"] != 0 || r.valores["queda.sem_geo"] != 0 || len(tempos.juncaoRBc) != 1 {
		t.Errorf("RBc não avaliada: %v, tempos %+v", r.valores, tempos)
	}
	for _, k := range []string{"aceite.fichas_nativas_perdidas_rbc", "aceite.linhas_r100m_fora_da_rbc", "aceite.palavras_ocr_tiradas_sem_par"} {
		if r.valores[k] != 0 {
			t.Errorf("%s = %v, quero 0", k, r.valores[k])
		}
	}

	// A conferência com o pipeline, com o OCR do cache, não diverge (R7).
	if n, err := conferirPipeline(ctx, copia, mz); err != nil || n != 0 {
		t.Errorf("conferirPipeline = %d, %v; quero 0 sem erro", n, err)
	}
	// Com o esperado adulterado, acusa: um a menos e um a mais.
	adulterado := &medicaoZip{cache: mz.cache, esperado: map[chavePaginaMedida][]string{}}
	for k := range mz.esperado {
		adulterado.esperado[k] = []string{"FULANO DE TAL"}
	}
	if n, err := conferirPipeline(ctx, copia, adulterado); err != nil || n != 2 {
		t.Errorf("com o esperado adulterado, conferirPipeline = %d, %v; quero 2", n, err)
	}
	if executarOCRComCaixas != nil || aoRegistrarPagina != nil {
		t.Error("conferirPipeline não restaurou executarOCRComCaixas (nil no TestMain) ou aoRegistrarPagina")
	}

	// O cache foi gravado com o texto do OCR, na versão atual.
	soma := sha256.Sum256(pdfJuncaoSintetico())
	hash := hex.EncodeToString(soma[:])
	cache := lerCacheOCR(saida, hash)
	e, ok := cache[1]
	if !ok || e.Versao != versaoCacheRBc || !strings.Contains(strings.ToUpper(e.TextoStdout), "PROCESSO") || e.TextoTxt != e.TextoStdout || e.TSV == nil {
		t.Fatalf("cache da página 1 = %+v, %v; quero o texto do OCR, o .txt e o tsv", e, ok)
	}

	// E é lido de volta: com um texto marcado no cache, a contagem sai dele.
	marca := "FULANO DE TAL CONFORME CACHE 5000000-00.2026.8.26.0001"
	cache[1] = entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: marca, TextoTxt: marca}
	if err := gravarCacheOCR(saida, hash, cache); err != nil {
		t.Fatal(err)
	}
	r2 := novoRelatorioMedicao()
	tempos = temposMedidor{}
	medirZip(t, ctx, &r2, descarte, saida, dir, copia, 1, &tempos)
	paginas, _ := paginasDaJuncao(pdfJuncaoSintetico(), descarte)
	if len(paginas) != 1 {
		t.Fatalf("%d páginas da junção, quero 1", len(paginas))
	}
	quero, _ := conteudoAposOCR(paginas[0].tarefa, marca)
	if r2.valores["r100m.bytes"] != float64(len(quero)) {
		t.Errorf("r100m.bytes = %v com o cache marcado, quero %d", r2.valores["r100m.bytes"], len(quero))
	}
	if len(tempos.ocrStdout) != 1 || mediana(tempos.ocrStdout) <= 0 || len(tempos.ocrCaixas) != 1 {
		t.Errorf("com o cache cheio o tempo do OCR não foi refeito: %+v", tempos)
	}
}

// A página do caso 02 (data lida errada) com as caixas: a RBc troca a linha;
// sem caixas, cai em queda.sem_caixas e sai igual à R100m; com o OCR em
// branco, fica a reserva e a RBc não é avaliada.
func TestMedirPaginaJuncao_RBc(t *testing.T) {
	pag := paginaJuncao()
	e := entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: pag.Texto, TextoTxt: pag.Texto, TSV: pag.Caixas}
	r := novoRelatorioMedicao()
	var tempos temposMedidor
	if got := medirPaginaJuncao(t, &r, tarefaJuncao(1), e, &tempos); got != saidaRBcCaso02 {
		t.Errorf("conteúdo = %q, quero %q", got, saidaRBcCaso02)
	}
	quero := map[string]float64{
		"paginas_juncao": 1, "r100m.linhas_inseridas": 1, "r100m.bytes": float64(len(saidaR100mCaso02)),
		"rbc.paginas_agiu": 1, "rbc.linhas_trocadas": 1, "rbc.linhas_inseridas": 0, "rbc.insercoes_induzidas": 0,
		"rbc.bytes": float64(len(saidaRBcCaso02)), "rbc.paginas_saida_diferente": 1,
		"rbc.fichas_perdidas": 0, "rbc.palavras_perdidas": 0, "rbc.fichas_digito_perdidas": 0,
		"aceite.linhas_r100m_fora_da_rbc": 0, "aceite.fichas_nativas_perdidas_rbc": 0, "aceite.palavras_ocr_tiradas_sem_par": 0,
		// assinado, em, 11 e 2025 iguais; 06 contra 05, dígito trocado em 1 posição.
		"pares.igual": 4, "pares.dobra": 0, "pares.digito": 1, "pares.com_digito": 3, "pares.digito_diferente": 1,
		"pares.digito_difs_1": 1, "pares.digito_difs_2": 0, "pares.digito_difs_3_ou_mais": 0,
		// "em" sai 2 vezes na R100m e 1 na RBc.
		"info.pedaco_curto_a_menos": 1,
		"queda.sem_caixas":          0,
	}
	for k, v := range quero {
		if r.valores[k] != v {
			t.Errorf("%s = %v, quero %v", k, r.valores[k], v)
		}
	}
	if r.valores["rbc.palavras_repetidas"] >= r.valores["r100m.palavras_repetidas"] {
		t.Errorf("repetidas: rbc %v, r100m %v; quero a RBc abaixo", r.valores["rbc.palavras_repetidas"], r.valores["r100m.palavras_repetidas"])
	}
	if len(tempos.juncaoR100m) != 1 || len(tempos.juncaoRBc) != 1 || tempos.juncaoRBc[0] <= 0 {
		t.Errorf("tempos da junção: %+v; quero um de cada regra, > 0", tempos)
	}

	// Sem o tsv: queda.sem_caixas, saída igual à R100m.
	e.TSV = nil
	r2 := novoRelatorioMedicao()
	if got := medirPaginaJuncao(t, &r2, tarefaJuncao(1), e, &temposMedidor{}); got != saidaR100mCaso02 {
		t.Errorf("sem caixas: conteúdo = %q, quero a R100m", got)
	}
	for k, v := range map[string]float64{"queda.sem_caixas": 1, "rbc.paginas_agiu": 0, "rbc.paginas_saida_diferente": 0, "rbc.linhas_inseridas": 1, "pares.igual": 0, "info.pedaco_curto_a_menos": 0} {
		if r2.valores[k] != v {
			t.Errorf("sem caixas: %s = %v, quero %v", k, r2.valores[k], v)
		}
	}

	// Sem geo (a tarefa não é da junção posicional): queda.sem_geo.
	semGeo := tarefaJuncao(1)
	semGeo.geo = nil
	e.TSV = pag.Caixas
	r4 := novoRelatorioMedicao()
	medirPaginaJuncao(t, &r4, semGeo, e, &temposMedidor{})
	if r4.valores["queda.sem_caixas"] != 1 {
		// caixasParaJuncao corta as caixas sem geo, como na produção.
		t.Errorf("sem geo: queda.sem_caixas = %v, quero 1", r4.valores["queda.sem_caixas"])
	}

	// OCR em branco: a reserva fica, e a RBc não é avaliada.
	r3 := novoRelatorioMedicao()
	branco := entradaCacheOCR{Versao: versaoCacheRBc, TSV: pag.Caixas}
	if got := medirPaginaJuncao(t, &r3, tarefaJuncao(1), branco, &temposMedidor{}); got != tarefaJuncao(1).fallback {
		t.Errorf("OCR em branco: conteúdo = %q, quero a reserva", got)
	}
	if r3.valores["rbc.paginas_agiu"] != 0 || r3.valores["queda.sem_caixas"] != 0 || r3.valores["paginas_reserva"] != 1 {
		t.Errorf("OCR em branco: %v", r3.valores)
	}
}

// chavesMedidorRBc são as contagens que a Task 10 acrescenta (8.2), todas
// gravadas com 0 quando nada foi somado.
var chavesMedidorRBc = []string{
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
	"rbc.pares_aproximados", "rbc.pedacos_mantidos", // adendo 11 (chavesNovasCombinada)
}

// chavesNovasCombinada: as chaves que a regra combinada (adendo 11 da spec)
// acrescenta fora de var.* e diag2.*.
var chavesNovasCombinada = []string{"rbc.pares_aproximados", "rbc.pedacos_mantidos"}

// Toda razão de queda tem nome em nomesQueda, e cada nome tem a sua chave.
func TestNomesQueda(t *testing.T) {
	for q := quedaSemCaixas; q <= quedaOCRDesalinhado; q++ {
		nome, ok := nomesQueda[q]
		if !ok {
			t.Errorf("razão %d sem nome", q)
			continue
		}
		if !slices.Contains(chavesMedidorRBc, "queda."+nome) {
			t.Errorf("queda.%s fora de chavesMedidorRBc", nome)
		}
	}
	if len(nomesQueda) != int(quedaOCRDesalinhado) {
		t.Errorf("%d nomes, quero %d", len(nomesQueda), quedaOCRDesalinhado)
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
// nsJuncao é o cronômetro das junções em medirPaginaJuncao; os testes o trocam
// para contar as chamadas.
var nsJuncao = nsPorExecucao

func nsPorExecucao(reps int, f func()) []float64 {
	const minTempoMedida = 20 * time.Millisecond
	n := 1
	// Teto de 1<<20 execuções por medida: só um f de menos de ~20 ns
	// (20 ms / 2^20) chega a ele, como um f vazio que o compilador esvazie;
	// sem o teto, a calibração dobraria n até dezenas de milhões. A junção de
	// uma página leva microssegundos e para muito antes, então o teto não muda
	// a medida dela; só limita o custo de um f trivial a 2^20 chamadas.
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

func TestConferirZip(t *testing.T) {
	k1 := chavePaginaMedida{pagina: 1, nativo: sha256.Sum256([]byte("FULANO DE TAL"))}
	k1b := chavePaginaMedida{pagina: 1, nativo: sha256.Sum256([]byte("OUTRO NATIVO"))}
	k2 := chavePaginaMedida{pagina: 2, nativo: sha256.Sum256([]byte("FULANO DE TAL"))}
	casos := []struct {
		nome             string
		esperado, obtido map[chavePaginaMedida][]string
		quero            int
	}{
		{"iguais", map[chavePaginaMedida][]string{k1: {"a"}, k2: {"b"}}, map[chavePaginaMedida][]string{k1: {"a"}, k2: {"b"}}, 0},
		{"conteúdo diferente", map[chavePaginaMedida][]string{k1: {"a"}}, map[chavePaginaMedida][]string{k1: {"x"}}, 2},
		{"chave só no esperado", map[chavePaginaMedida][]string{k1: {"a"}, k2: {"b"}}, map[chavePaginaMedida][]string{k1: {"a"}}, 1},
		{"chave só no obtido", map[chavePaginaMedida][]string{k1: {"a"}}, map[chavePaginaMedida][]string{k1: {"a"}, k2: {"b"}}, 1},
		{"mesmo número, nativos diferentes", map[chavePaginaMedida][]string{k1: {"a"}}, map[chavePaginaMedida][]string{k1b: {"a"}}, 2},
		{"colisão em outra ordem", map[chavePaginaMedida][]string{k1: {"a", "b"}}, map[chavePaginaMedida][]string{k1: {"b", "a"}}, 0},
		{"colisão com um a menos", map[chavePaginaMedida][]string{k1: {"a", "a"}}, map[chavePaginaMedida][]string{k1: {"a"}}, 1},
		{"colisão com um trocado", map[chavePaginaMedida][]string{k1: {"a", "b"}}, map[chavePaginaMedida][]string{k1: {"a", "a"}}, 2},
	}
	for _, c := range casos {
		if got := conferirZip(c.esperado, c.obtido); got != c.quero {
			t.Errorf("%s: conferirZip = %d, quero %d", c.nome, got, c.quero)
		}
	}
}

func TestOCRDoCache(t *testing.T) {
	dados := pdfJuncaoSintetico()
	caminho := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(caminho, dados, 0o644); err != nil {
		t.Fatal(err)
	}
	cx1 := &ocr.CaixasPagina{Largura: 1, Altura: 1}
	cx3 := &ocr.CaixasPagina{Largura: 3, Altura: 3}
	c := cacheOCR{sha256.Sum256(dados): {
		1: {Versao: versaoCacheRBc, TextoStdout: "stdout 1", TextoTxt: "txt 1", TSV: cx1},
		3: {Versao: versaoCacheRBc, TextoStdout: "stdout 3", TextoTxt: "txt 3", TSV: cx3},
	}}
	ctx := context.Background()

	// executarOCRComCaixas
	var pedidas, avisadas []int
	realCaixas := func(_ context.Context, _ string, paginas []int, _ string, aoConcluir func(int)) ([]ocr.PaginaOCR, error) {
		if aoConcluir != nil {
			t.Error("o OCR real com caixas recebeu aoConcluir; quero nil")
		}
		pedidas = append(pedidas, paginas...)
		out := make([]ocr.PaginaOCR, len(paginas))
		for i, pg := range paginas {
			out[i] = ocr.PaginaOCR{Texto: fmt.Sprintf("real %d", pg)}
		}
		return out, nil
	}
	pgs, err := ocrCaixasDoCache(c, realCaixas)(ctx, caminho, []int{3, 2, 1}, "normal", func(p int) { avisadas = append(avisadas, p) })
	if err != nil {
		t.Fatal(err)
	}
	quero := []ocr.PaginaOCR{{Texto: "txt 3", Caixas: cx3}, {Texto: "real 2"}, {Texto: "txt 1", Caixas: cx1}}
	if !slices.Equal(pgs, quero) {
		t.Errorf("caixas: %+v, quero %+v", pgs, quero)
	}
	if !slices.Equal(pedidas, []int{2}) || !slices.Equal(avisadas, []int{3, 2, 1}) {
		t.Errorf("caixas: real pedido com %v, avisadas %v; quero [2] e [3 2 1]", pedidas, avisadas)
	}

	// executarOCRPaginas
	pedidas, avisadas = nil, nil
	realPaginas := func(_ context.Context, _ string, paginas []int, _ string, aoConcluir func(int)) ([]string, error) {
		if aoConcluir != nil {
			t.Error("o OCR real em lote recebeu aoConcluir; quero nil")
		}
		pedidas = append(pedidas, paginas...)
		out := make([]string, len(paginas))
		for i, pg := range paginas {
			out[i] = fmt.Sprintf("real %d", pg)
		}
		return out, nil
	}
	textos, err := ocrPaginasDoCache(c, realPaginas)(ctx, caminho, []int{3, 2, 1}, "normal", func(p int) { avisadas = append(avisadas, p) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(textos, []string{"stdout 3", "real 2", "stdout 1"}) {
		t.Errorf("lote: %q", textos)
	}
	if !slices.Equal(pedidas, []int{2}) || !slices.Equal(avisadas, []int{3, 2, 1}) {
		t.Errorf("lote: real pedido com %v, avisadas %v; quero [2] e [3 2 1]", pedidas, avisadas)
	}

	// executarOCR, página a página
	pedidas = nil
	realPagina := func(_ context.Context, _ string, pg int, _ string) (string, error) {
		pedidas = append(pedidas, pg)
		return fmt.Sprintf("real %d", pg), nil
	}
	f := ocrPaginaDoCache(c, realPagina)
	if got, err := f(ctx, caminho, 1, "normal"); err != nil || got != "stdout 1" {
		t.Errorf("página 1 = %q, %v; quero o cache", got, err)
	}
	if got, err := f(ctx, caminho, 2, "normal"); err != nil || got != "real 2" {
		t.Errorf("página 2 = %q, %v; quero o real", got, err)
	}
	if !slices.Equal(pedidas, []int{2}) {
		t.Errorf("página a página: real pedido com %v, quero [2]", pedidas)
	}

	// Outro arquivo (outro hash) não sai do cache.
	outro := filepath.Join(t.TempDir(), "outro.pdf")
	if err := os.WriteFile(outro, append(slices.Clone(dados), ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := f(ctx, outro, 1, "normal"); got != "real 1" {
		t.Errorf("outro arquivo, página 1 = %q; quero o real", got)
	}
}

// ---- Conferência com o pipeline (spec 8.1, passo 5; R7) ---------------------

// chavePaginaMedida localiza uma página da junção num ZIP: o número da página
// e o sha256 do texto nativo (task.fallback). O plano a chama chavePagina, nome
// que formatter.go já usa.
type chavePaginaMedida struct {
	pagina int
	nativo [32]byte
}

func chaveDaTarefa(task ocrTask) chavePaginaMedida {
	return chavePaginaMedida{pagina: task.pageNum, nativo: sha256.Sum256([]byte(task.fallback))}
}

// cacheOCR: o OCR guardado de um ZIP, pelo sha256 do PDF e pela página.
type cacheOCR map[[32]byte]map[int]entradaCacheOCR

// conferirZip compara, por chave, as listas de conteúdo como multiconjuntos:
// a soma, sobre cada conteúdo, de |ocorrências no esperado − no obtido|. Uma
// chave de um lado só conta todos os seus conteúdos.
func conferirZip(esperado, obtido map[chavePaginaMedida][]string) int {
	contar := func(v []string) map[string]int {
		m := make(map[string]int, len(v))
		for _, s := range v {
			m[s]++
		}
		return m
	}
	total := 0
	for k, v := range esperado {
		ce, co := contar(v), contar(obtido[k])
		for s, n := range ce {
			total += max(n-co[s], co[s]-n)
		}
		for s, n := range co {
			if _, ok := ce[s]; !ok {
				total += n
			}
		}
	}
	for k, v := range obtido {
		if _, ok := esperado[k]; !ok {
			total += len(v)
		}
	}
	return total
}

func hashArquivo(caminho string) ([32]byte, error) {
	b, err := os.ReadFile(caminho)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(b), nil
}

// ocrPaginaDoCache serve executarOCR do cache (TextoStdout); página fora dele
// vai a real.
func ocrPaginaDoCache(c cacheOCR, real func(context.Context, string, int, string) (string, error)) func(context.Context, string, int, string) (string, error) {
	return func(ctx context.Context, caminho string, pg int, modo string) (string, error) {
		h, err := hashArquivo(caminho)
		if err != nil {
			return "", err
		}
		if e, ok := c[h][pg]; ok {
			return e.TextoStdout, nil
		}
		return real(ctx, caminho, pg, modo)
	}
}

// ocrPaginasDoCache serve executarOCRPaginas do cache (TextoStdout), página a
// página na ordem pedida; página fora dele vai a real sozinha, sem aoConcluir.
// Só o wrapper avisa aoConcluir, uma vez por página.
func ocrPaginasDoCache(c cacheOCR, real func(context.Context, string, []int, string, func(int)) ([]string, error)) func(context.Context, string, []int, string, func(int)) ([]string, error) {
	return func(ctx context.Context, caminho string, paginas []int, modo string, aoConcluir func(int)) ([]string, error) {
		h, err := hashArquivo(caminho)
		if err != nil {
			return nil, err
		}
		out := make([]string, len(paginas))
		for i, pg := range paginas {
			if e, ok := c[h][pg]; ok {
				out[i] = e.TextoStdout
			} else {
				r, err := real(ctx, caminho, []int{pg}, modo, nil)
				if err != nil {
					return nil, err
				}
				if len(r) != 1 {
					return nil, fmt.Errorf("o OCR real devolveu %d páginas, quero 1", len(r))
				}
				out[i] = r[0]
			}
			if aoConcluir != nil {
				aoConcluir(pg)
			}
		}
		return out, nil
	}
}

// ocrCaixasDoCache serve executarOCRComCaixas do cache (TextoTxt e TSV), como
// ocrPaginasDoCache.
func ocrCaixasDoCache(c cacheOCR, real func(context.Context, string, []int, string, func(int)) ([]ocr.PaginaOCR, error)) func(context.Context, string, []int, string, func(int)) ([]ocr.PaginaOCR, error) {
	return func(ctx context.Context, caminho string, paginas []int, modo string, aoConcluir func(int)) ([]ocr.PaginaOCR, error) {
		h, err := hashArquivo(caminho)
		if err != nil {
			return nil, err
		}
		out := make([]ocr.PaginaOCR, len(paginas))
		for i, pg := range paginas {
			if e, ok := c[h][pg]; ok {
				out[i] = ocr.PaginaOCR{Texto: e.TextoTxt, Caixas: e.TSV}
			} else {
				r, err := real(ctx, caminho, []int{pg}, modo, nil)
				if err != nil {
					return nil, err
				}
				if len(r) != 1 {
					return nil, fmt.Errorf("o OCR real devolveu %d páginas, quero 1", len(r))
				}
				out[i] = r[0]
			}
			if aoConcluir != nil {
				aoConcluir(pg)
			}
		}
		return out, nil
	}
}
