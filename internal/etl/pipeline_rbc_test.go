package etl

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"
	"unicode/utf8"

	"eprocia/internal/ocr"
	"eprocia/scripts/bench/pdfgen"
)

// O lote com caixas de doDoc divide o semáforo e a atividade com o lote de
// hoje e conta o processo nas medidas; sem executarOCRComCaixas, é nil.
func TestDoDoc_LoteCaixas(t *testing.T) {
	antigo := executarOCRComCaixas
	t.Cleanup(func() { executarOCRComCaixas = antigo })

	executarOCRComCaixas = nil
	ex := &ocrDoZip{sem: make(chan struct{}, 1), modo: "normal"}
	if _, _, lc := ex.doDoc(0); lc != nil {
		t.Fatal("doDoc devolveu loteCaixas com executarOCRComCaixas nil")
	}

	atv := NovaAtividade("item")
	atv.iniciar([]AtividadeDoc{{Nome: "doc"}}, 1, 1)
	med := &medidasOCR{}
	ex = &ocrDoZip{sem: make(chan struct{}, 1), atv: atv, modo: "best", medidas: med}
	ocrDoc := func() int { return atv.Instantaneo().Docs[0].OCR }
	executarOCRComCaixas = func(_ context.Context, caminho string, paginas []int, modo string, aoConcluir func(int)) ([]ocr.PaginaOCR, error) {
		if caminho != "doc.pdf" || modo != "best" || !slices.Equal(paginas, []int{4, 5}) {
			t.Errorf("chamado com %q, %v, %q", caminho, paginas, modo)
		}
		if len(ex.sem) != 1 {
			t.Error("o lote com caixas rodou sem a vaga do semáforo")
		}
		if n := ocrDoc(); n != 2 {
			t.Errorf("OCR do documento = %d no início, quero 2", n)
		}
		aoConcluir(4)
		if n := ocrDoc(); n != 1 {
			t.Errorf("OCR do documento = %d depois da página 4, quero 1", n)
		}
		return []ocr.PaginaOCR{{Texto: "a"}, {Texto: "b"}}, nil
	}
	_, _, lc := ex.doDoc(0)
	if lc == nil {
		t.Fatal("doDoc devolveu loteCaixas nil")
	}
	var avisadas []int
	pgs, err := lc(context.Background(), "doc.pdf", []int{4, 5}, func(p int) { avisadas = append(avisadas, p) })
	if err != nil || len(pgs) != 2 || pgs[1].Texto != "b" {
		t.Fatalf("loteCaixas = %v, %v", pgs, err)
	}
	if !slices.Equal(avisadas, []int{4}) {
		t.Errorf("avisadas = %v, quero [4]", avisadas)
	}
	if n := ocrDoc(); n != 0 {
		t.Errorf("OCR do documento = %d no fim, quero 0", n)
	}
	if len(ex.sem) != 0 {
		t.Error("a vaga do semáforo não foi devolvida")
	}
	if o, _, _ := med.resumo(); o.Processos != 1 || o.Blocos != 1 {
		t.Errorf("medidas: Processos = %d, Blocos = %d; quero 1 e 1", o.Processos, o.Blocos)
	}

	// Cancelado esperando a vaga: não chama o OCR.
	ex.sem <- struct{}{}
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()
	executarOCRComCaixas = func(context.Context, string, []int, string, func(int)) ([]ocr.PaginaOCR, error) {
		t.Error("OCR chamado com o contexto cancelado")
		return nil, nil
	}
	_, _, lc = ex.doDoc(0)
	if _, err := lc(ctx, "doc.pdf", []int{1}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("erro = %v, quero context.Canceled", err)
	}
}

// linhasRBcPontaAPonta: as três linhas nativas do teste ponta a ponta.
var linhasRBcPontaAPonta = []string{
	"Certifico que o documento do processo 5000000-00.2026.8.26.0001 foi juntado aos autos em 05/11/2025.",
	"Recebido pela secretaria da vara na data acima, conforme registro numero 000123 do sistema.",
	"Assinado eletronicamente por FULANO DE TAL, servidor da secretaria, para os devidos fins.",
}

// paginaRBcPontaAPonta: a imagem de pdfgen.Text(30, 0) no topo (cerca de 59%
// da página) e as três linhas em Helvetica 9 pt embaixo, em x = 72.
func paginaRBcPontaAPonta() pdfgen.Page {
	p := pdfgen.ScannedPage(pdfgen.Text(30, 0))
	var b strings.Builder
	b.WriteString("\nBT /F1 9 Tf\n")
	for i, l := range linhasRBcPontaAPonta {
		fmt.Fprintf(&b, "1 0 0 1 72 %d Tm (%s) Tj\n", 200-14*i, l)
	}
	b.WriteString("ET")
	p.Content += b.String()
	return p
}

// pdfRBcPontaAPonta grava o PDF de uma página do teste ponta a ponta.
func pdfRBcPontaAPonta(t *testing.T) (string, []byte) {
	t.Helper()
	dados := pdfgen.Document([]pdfgen.Page{paginaRBcPontaAPonta()})
	caminho := filepath.Join(t.TempDir(), "rbc.pdf")
	if err := os.WriteFile(caminho, dados, 0o644); err != nil {
		t.Fatal(err)
	}
	return caminho, dados
}

// ParsePages põe a geo só na tarefa da junção: a página escaneada (motivo
// padrão, também com imagem útil) segue pelo lote de hoje, e a da junção vai
// pelo lote com caixas.
func TestParsePages_RBcAgendaSoAJuncao(t *testing.T) {
	// Página 1 escaneada, página 2 da junção.
	caminho := filepath.Join(t.TempDir(), "duas.pdf")
	paginas := []pdfgen.Page{pdfgen.ScannedPage(pdfgen.Text(30, 0)), paginaRBcPontaAPonta()}
	if err := os.WriteFile(caminho, pdfgen.Document(paginas), 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var lote, caixas [][]int
	loteF := func(_ context.Context, _ string, paginas []int, aoConcluir func(int)) ([]string, error) {
		mu.Lock()
		lote = append(lote, slices.Clone(paginas))
		mu.Unlock()
		return make([]string, len(paginas)), nil
	}
	caixasF := func(_ context.Context, _ string, paginas []int, aoConcluir func(int)) ([]ocr.PaginaOCR, error) {
		mu.Lock()
		caixas = append(caixas, slices.Clone(paginas))
		mu.Unlock()
		return make([]ocr.PaginaOCR, len(paginas)), nil
	}
	runner := func(_ context.Context, _ string, pg int) (string, error) {
		mu.Lock()
		lote = append(lote, []int{pg})
		mu.Unlock()
		return "", nil
	}
	// Dois blocos de uma página (blocos = 2): a escaneada e a da junção.
	pages, err := parserDeArquivo(t, caminho).comOCREmLote(loteF, 2).comOCRComCaixas(caixasF).
		ParsePages(context.Background(), true, runner, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(caixas, [][]int{{2}}, slices.Equal) {
		t.Errorf("loteCaixas = %v, quero [[2]]", caixas)
	}
	if !slices.EqualFunc(lote, [][]int{{1}}, slices.Equal) {
		t.Errorf("lote ou runner = %v, quero [[1]]", lote)
	}
	if m := pages["2"].(map[string]any)["motivo_ocr"]; m != "imagem_descoberta" {
		t.Errorf("motivo da página 2 = %v", m)
	}

	// Forçar OCR não muda o motivo de quem já ia ao OCR: a da junção segue
	// pelo lote com caixas.
	lote, caixas = nil, nil
	if _, err := parserDeArquivo(t, caminho).comOCREmLote(loteF, 2).comOCRComCaixas(caixasF).comForcarOCR(true).
		ParsePages(context.Background(), true, runner, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(caixas, [][]int{{2}}, slices.Equal) {
		t.Errorf("forçado: loteCaixas = %v, quero [[2]]", caixas)
	}
}

// O pipeline liga o lote com caixas ao parser: com executarOCRComCaixas
// religado, a página da junção de um PDF avulso vai por ele.
func TestProcessarEntrada_LigaRBc(t *testing.T) {
	isolarTemp(t)
	antigoCaixas, antigoPagina, antigoPaginas := executarOCRComCaixas, executarOCR, executarOCRPaginas
	t.Cleanup(func() {
		executarOCRComCaixas, executarOCR, executarOCRPaginas = antigoCaixas, antigoPagina, antigoPaginas
	})
	var mu sync.Mutex
	var chamadas [][]int
	var caixasDevolvidas []*ocr.CaixasPagina
	executarOCRComCaixas = func(_ context.Context, _ string, paginas []int, _ string, aoConcluir func(int)) ([]ocr.PaginaOCR, error) {
		txt, cx := paginaOCRT(imagemRBc)
		mu.Lock()
		chamadas = append(chamadas, slices.Clone(paginas))
		caixasDevolvidas = append(caixasDevolvidas, cx)
		mu.Unlock()
		pgs := make([]ocr.PaginaOCR, len(paginas))
		for i, pg := range paginas {
			pgs[i] = ocr.PaginaOCR{Texto: txt, Caixas: cx}
			aoConcluir(pg)
		}
		return pgs, nil
	}
	executarOCR = func(_ context.Context, _ string, pg int, _ string) (string, error) {
		t.Errorf("OCR por página chamado para a página %d", pg)
		return "", nil
	}
	executarOCRPaginas = func(_ context.Context, _ string, paginas []int, _ string, _ func(int)) ([]string, error) {
		t.Errorf("lote sem caixas chamado com %v", paginas)
		return make([]string, len(paginas)), nil
	}

	caminho := filepath.Join(t.TempDir(), "rbc.pdf")
	if err := os.WriteFile(caminho, pdfgen.Document([]pdfgen.Page{paginaRBcPontaAPonta()}), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := NewPipeline().ProcessarEntrada(context.Background(),
		Entrada{Kind: "pdf", Caminhos: []string{caminho}}, cfgAvulso("normal"), nil, nil); err != nil {
		t.Fatalf("ProcessarEntrada: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.EqualFunc(chamadas, [][]int{{1}}, slices.Equal) {
		t.Errorf("lote com caixas = %v, quero [[1]]", chamadas)
	}
	if len(caixasDevolvidas) != 1 || caixasDevolvidas[0] == nil {
		t.Errorf("caixas devolvidas = %v", caixasDevolvidas)
	}
}

// palavrasLongas: as palavras de 5 letras ou mais de s, com repetição.
func palavrasLongas(s string) []string {
	var ps []string
	for w := range strings.FieldsFuncSeq(s, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if utf8.RuneCountInString(w) >= 5 {
			ps = append(ps, w)
		}
	}
	return ps
}

// Spec 7.5: a RBc com o tesseract real, numa página sintética da junção.
func TestParsePages_RBcPontaAPonta(t *testing.T) {
	if testing.Short() {
		t.Skip("roda o OCR real")
	}
	antigo := executarOCRComCaixas
	executarOCRComCaixas = ocr.RunOCRPaginasComCaixas
	t.Cleanup(func() { executarOCRComCaixas = antigo })

	caminho, dados := pdfRBcPontaAPonta(t)
	an, err := analisarPagina(primeiraPaginaDe(t, dados), 1, true, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if !an.precisaOcr || an.motivo != motivoImagemDescoberta || an.geo == nil {
		t.Fatalf("análise: precisaOcr = %v, motivo = %v, geo = %v; quero imagem descoberta com geo", an.precisaOcr, an.motivo, an.geo)
	}

	lote := func(ctx context.Context, c string, paginas []int, aoConcluir func(int)) ([]string, error) {
		return ocr.RunOCRPaginas(ctx, c, paginas, "normal", aoConcluir)
	}
	runner := func(ctx context.Context, c string, pg int) (string, error) {
		return ocr.RunOCR(ctx, c, pg, "normal")
	}
	var mu sync.Mutex
	var lidas []ocr.PaginaOCR
	loteCaixas := func(ctx context.Context, c string, paginas []int, aoConcluir func(int)) ([]ocr.PaginaOCR, error) {
		pgs, err := executarOCRComCaixas(ctx, c, paginas, "normal", aoConcluir)
		mu.Lock()
		lidas = append(lidas, pgs...)
		mu.Unlock()
		return pgs, err
	}

	com, err := parserDeArquivo(t, caminho).comOCREmLote(lote, 1).comOCRComCaixas(loteCaixas).
		ParsePages(context.Background(), true, runner, nil)
	if err != nil {
		t.Fatal(err)
	}
	sem, err := parserDeArquivo(t, caminho).comOCREmLote(lote, 1).
		ParsePages(context.Background(), true, runner, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lidas) != 1 || lidas[0].Caixas == nil {
		t.Fatalf("loteCaixas leu %d páginas; caixas presentes: %v", len(lidas), len(lidas) == 1 && lidas[0].Caixas != nil)
	}

	pCom, pSem := com["1"].(map[string]any), sem["1"].(map[string]any)
	if pCom["motivo_ocr"] != "imagem_descoberta" {
		t.Errorf("motivo_ocr = %v", pCom["motivo_ocr"])
	}
	content := pCom["content"].(string)
	for _, l := range linhasRBcPontaAPonta {
		if n := strings.Count(content, l); n != 1 {
			t.Errorf("linha nativa %q aparece %d vezes, quero 1", l, n)
		}
	}
	naImagem := map[string]bool{}
	for _, w := range palavrasLongas(strings.Join(pdfgen.Text(30, 0), "\n")) {
		naImagem[w] = true
	}
	noCom := map[string]bool{}
	for _, w := range palavrasLongas(content) {
		noCom[w] = true
	}
	for _, w := range palavrasLongas(pSem["content"].(string)) {
		if naImagem[w] && !noCom[w] {
			t.Errorf("palavra da imagem %q saiu com a RBc", w)
		}
	}
	if a, b := categoriaPagina(pCom), categoriaPagina(pSem); a != b {
		t.Errorf("categoria = %q com a RBc e %q sem", a, b)
	}

	// Pré-condições 4 e 6 sobre o tesseract real.
	res := juntarPosicionalDetalhado(lidas[0].Texto, an.texto, an.linhasAcima, an.geo, lidas[0].Caixas)
	if res.queda != quedaNenhuma || len(res.trocadas) == 0 {
		t.Errorf("RBc sobre o real: queda = %v, trocadas = %v; quero nenhuma queda e alguma troca", res.queda, res.trocadas)
	}
}
