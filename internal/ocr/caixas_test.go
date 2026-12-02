package ocr

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"eprocia/scripts/bench/pdfgen"
)

// linhaTSV monta uma linha do tsv do tesseract; conf vem como o tesseract a
// grava: -1 nos níveis 1 a 4 e decimal no nível 5.
func linhaTSV(nivel, pagina, bloco, par, linha, palavra, esq, topo, larg, alt int, texto string) string {
	conf := "-1"
	if nivel == 5 {
		conf = "96.123456"
	}
	return fmt.Sprintf("%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%s\t%s", nivel, pagina, bloco, par, linha, palavra, esq, topo, larg, alt, conf, texto)
}

// tsvDuasPaginas: duas páginas, \r\n, um texto com tab e um nível 5 em branco.
func tsvDuasPaginas() []string {
	return []string{
		cabecalhoTSV,
		linhaTSV(1, 1, 0, 0, 0, 0, 0, 0, 1240, 1754, ""),
		linhaTSV(2, 1, 1, 0, 0, 0, 100, 200, 500, 40, ""),
		linhaTSV(3, 1, 1, 1, 0, 0, 100, 200, 500, 40, ""),
		linhaTSV(4, 1, 1, 1, 1, 0, 100, 200, 500, 40, ""),
		linhaTSV(5, 1, 1, 1, 1, 1, 100, 200, 120, 40, "Assinado"),
		linhaTSV(5, 1, 1, 1, 1, 2, 230, 200, 40, 40, "em\tx"),
		linhaTSV(5, 1, 1, 1, 1, 3, 280, 200, 40, 40, " "),
		linhaTSV(1, 2, 0, 0, 0, 0, 0, 0, 1240, 1754, ""),
		linhaTSV(5, 2, 2, 1, 3, 1, 10, 20, 30, 40, "FULANO"),
	}
}

func TestLerTSV_Valido(t *testing.T) {
	cx, err := lerTSV(strings.NewReader(strings.Join(tsvDuasPaginas(), "\r\n")+"\r\n"), 2)
	if err != nil {
		t.Fatal(err)
	}
	want1 := CaixasPagina{Largura: 1240, Altura: 1754, Palavras: []PalavraOCR{
		{Bloco: 1, Paragrafo: 1, Linha: 1, Esq: 100, Topo: 200, Larg: 120, Alt: 40, Texto: "Assinado"},
		{Bloco: 1, Paragrafo: 1, Linha: 1, Esq: 230, Topo: 200, Larg: 40, Alt: 40, Texto: "em\tx"},
	}}
	want2 := CaixasPagina{Largura: 1240, Altura: 1754, Palavras: []PalavraOCR{
		{Bloco: 2, Paragrafo: 1, Linha: 3, Esq: 10, Topo: 20, Larg: 30, Alt: 40, Texto: "FULANO"},
	}}
	if len(cx) != 2 || cx[0] == nil || cx[1] == nil {
		t.Fatalf("caixas = %v, quero duas páginas", cx)
	}
	for i, w := range []CaixasPagina{want1, want2} {
		if cx[i].Largura != w.Largura || cx[i].Altura != w.Altura || !slices.Equal(cx[i].Palavras, w.Palavras) {
			t.Errorf("página %d = %+v, quero %+v", i+1, *cx[i], w)
		}
	}
}

// Problema no arquivo inteiro: erro, e nenhuma página tem caixas.
func TestLerTSV_IlegivelNoBloco(t *testing.T) {
	trocar := func(i int, l string) string {
		ls := tsvDuasPaginas()
		ls[i] = l
		return strings.Join(ls, "\n")
	}
	casos := map[string]string{
		"sem cabeçalho":          strings.Join(tsvDuasPaginas()[1:], "\n"),
		"cabeçalho trocado":      trocar(0, strings.Replace(cabecalhoTSV, "conf", "confianca", 1)),
		"coluna não numérica":    trocar(5, strings.Replace(linhaTSV(5, 1, 1, 1, 1, 1, 100, 200, 120, 40, "Assinado"), "\t100\t", "\tx\t", 1)),
		"coluna negativa":        trocar(5, linhaTSV(5, 1, 1, 1, 1, 1, -100, 200, 120, 40, "Assinado")),
		"poucas colunas":         trocar(5, "5\t1\t1\t1\t1\t1\t100\t200\t120\t40\t96.1"),
		"page_num fora da faixa": trocar(9, linhaTSV(5, 3, 2, 1, 3, 1, 10, 20, 30, 40, "FULANO")),
		"page_num zero":          trocar(9, linhaTSV(5, 0, 2, 1, 3, 1, 10, 20, 30, 40, "FULANO")),
		"mais de 1 MiB por página": strings.Join(tsvDuasPaginas(), "\n") + "\n" +
			strings.Repeat(linhaTSV(5, 2, 2, 1, 3, 1, 10, 20, 30, 40, "FULANO")+"\n", 2*tsvMaxBytesPorPagina/40),
	}
	for nome, tsv := range casos {
		if cx, err := lerTSV(strings.NewReader(tsv), 2); err == nil {
			t.Errorf("%s: sem erro, caixas %v", nome, cx)
		}
	}
}

// Problema numa página só: ela fica nil, a outra segue.
func TestLerTSV_PaginaSemCaixas(t *testing.T) {
	semLinha := func(i int) []string { return slices.Delete(tsvDuasPaginas(), i, i+1) }
	muitas := tsvDuasPaginas()
	for range tsvMaxPalavrasPorPagina {
		muitas = append(muitas, linhaTSV(5, 2, 2, 1, 3, 2, 10, 20, 30, 40, "x"))
	}
	casos := []struct {
		nome   string
		linhas []string
		nil1   bool // a página 1 fica sem caixas; senão a 2
	}{
		{"sem nível 1", semLinha(1), true},
		{"nível 1 repetido", slices.Insert(tsvDuasPaginas(), 9, linhaTSV(1, 2, 0, 0, 0, 0, 0, 0, 1240, 1754, "")), false},
		{"nível 5 antes do nível 1", slices.Insert(semLinha(8), 8, linhaTSV(5, 2, 2, 1, 3, 1, 10, 20, 30, 40, "antes"), linhaTSV(1, 2, 0, 0, 0, 0, 0, 0, 1240, 1754, "")), false},
		{"mais de 20.000 palavras", muitas, false},
	}
	for _, c := range casos {
		cx, err := lerTSV(strings.NewReader(strings.Join(c.linhas, "\n")), 2)
		if err != nil || len(cx) != 2 {
			t.Errorf("%s: erro %v, %d páginas", c.nome, err, len(cx))
			continue
		}
		ruim, boa := cx[1], cx[0]
		if c.nil1 {
			ruim, boa = cx[0], cx[1]
		}
		if ruim != nil || boa == nil {
			t.Errorf("%s: caixas = %v, quero só a página %d sem caixas", c.nome, cx, map[bool]int{true: 1, false: 2}[c.nil1])
		}
	}
}

// Um nível 5 em branco é ignorado mesmo antes do nível 1: não estraga a página.
func TestLerTSV_BrancoAntesDoNivel1(t *testing.T) {
	linhas := slices.Insert(tsvDuasPaginas(), 8, linhaTSV(5, 2, 2, 1, 3, 1, 10, 20, 30, 40, " "))
	cx, err := lerTSV(strings.NewReader(strings.Join(linhas, "\n")), 2)
	if err != nil || len(cx) != 2 {
		t.Fatalf("erro %v, %d páginas", err, len(cx))
	}
	if cx[1] == nil || len(cx[1].Palavras) != 1 || cx[1].Palavras[0].Texto != "FULANO" {
		t.Errorf("página 2 = %v, quero só FULANO", cx[1])
	}
}

// tessCaixasFalso devolve ferramentas cujo tesseract é o próprio binário de
// teste no modo pedido de EPROCIA_TESTE_TESS_CAIXAS (ver TestMain), e a pasta
// em que ele roda.
func tessCaixasFalso(t *testing.T, modo string) (ferramentas, string) {
	t.Helper()
	t.Setenv("EPROCIA_TESTE_FILHO", "1")
	t.Setenv("EPROCIA_TESTE_TESS_CAIXAS", modo)
	dir := t.TempDir()
	return ferramentas{tess: os.Args[0], pdftoppm: os.Args[0], tessDir: dir, popplerDir: dir, tessdata: dir}, dir
}

func TestReconhecerComCaixas_Ok(t *testing.T) {
	f, dir := tessCaixasFalso(t, "ok")
	pags, err := f.reconhecerComCaixas(context.Background(), dir, "p-1.pgm", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(pags) != 1 || pags[0].Texto != "linha um\n" {
		t.Fatalf("páginas = %+v, quero o texto %q", pags, "linha um\n")
	}
	cx := pags[0].Caixas
	if cx == nil || cx.Largura != 1240 || cx.Altura != 1754 || len(cx.Palavras) != 1 || cx.Palavras[0].Texto != "linha" {
		t.Fatalf("caixas = %+v, quero 1240x1754 e a palavra linha", cx)
	}
	args, err := os.ReadFile(filepath.Join(dir, "saida.args"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"p-1.pgm", "saida", "--dpi", "150", "-l", "por", "-c", "tessedit_create_txt=1", "-c", "tessedit_create_tsv=1"}
	if got := strings.Split(string(args), "\n"); !slices.Equal(got, want) {
		t.Errorf("argumentos = %q, quero %q", got, want)
	}
}

func TestReconhecerComCaixas_SemTSV(t *testing.T) {
	for _, modo := range []string{"sem_tsv", "tsv_ruim"} {
		t.Run(modo, func(t *testing.T) {
			f, dir := tessCaixasFalso(t, modo)
			pags, err := f.reconhecerComCaixas(context.Background(), dir, "p-1.pgm", 1)
			if err != nil {
				t.Fatalf("erro = %v, quero texto sem caixas", err)
			}
			if len(pags) != 1 || pags[0].Texto != "linha um\n" || pags[0].Caixas != nil {
				t.Fatalf("páginas = %+v, quero o texto sem caixas", pags)
			}
		})
	}
}

func TestReconhecerComCaixas_SemTXT(t *testing.T) {
	f, dir := tessCaixasFalso(t, "sem_txt")
	if pags, err := f.reconhecerComCaixas(context.Background(), dir, "p-1.pgm", 1); err == nil {
		t.Fatalf("sem erro, páginas %+v", pags)
	}
}

// O português falha e deixa um saida.txt parcial: a segunda tentativa roda
// sem -l por depois de apagar saida.*, e o texto é o dela.
func TestReconhecerComCaixas_FallbackSemPortugues(t *testing.T) {
	f, dir := tessCaixasFalso(t, "por_falha")
	pags, err := f.reconhecerComCaixas(context.Background(), dir, "p-1.pgm", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(pags) != 1 || pags[0].Texto != "linha um\n" {
		t.Fatalf("páginas = %+v, quero o texto da segunda tentativa", pags)
	}
}

func TestReconhecerComCaixas_PartesErradas(t *testing.T) {
	f, dir := tessCaixasFalso(t, "duas_partes_erradas")
	if pags, err := f.reconhecerComCaixas(context.Background(), dir, "lista.txt", 2); err == nil {
		t.Fatalf("sem erro, páginas %+v", pags)
	}
}

// Real: o tesseract embutido grava txt e tsv numa execução, o texto é o mesmo
// de RunOCRPaginas e as linhas do texto batem com as do tsv.
func TestRunOCRPaginasComCaixas_Real(t *testing.T) {
	if testing.Short() {
		t.Skip("roda o OCR real")
	}
	if _, err := InitBinaries(); err != nil {
		t.Fatalf("falha ao extrair os binários embutidos: %v", err)
	}
	duas := filepath.Join(t.TempDir(), "duas.pdf")
	pdf := pdfgen.Document([]pdfgen.Page{pdfgen.ScannedPage(pdfgen.Text(20, 0)), pdfgen.ScannedPage(pdfgen.Text(20, 3))})
	if err := os.WriteFile(duas, pdf, 0o644); err != nil {
		t.Fatal(err)
	}
	blocos := []struct {
		caminho string
		paginas []int
	}{
		{filepath.Join("..", "..", "scripts", "bench", "fixtures", "escaneado.pdf"), []int{1}},
		{duas, []int{1, 2}},
	}
	ctx := context.Background()
	for _, b := range blocos {
		textos, err := RunOCRPaginas(ctx, b.caminho, b.paginas, "normal", nil)
		if err != nil {
			t.Fatalf("RunOCRPaginas(%s): %v", filepath.Base(b.caminho), err)
		}
		var avisadas []int
		pags, err := RunOCRPaginasComCaixas(ctx, b.caminho, b.paginas, "normal", func(p int) { avisadas = append(avisadas, p) })
		if err != nil {
			t.Fatalf("RunOCRPaginasComCaixas(%s): %v", filepath.Base(b.caminho), err)
		}
		if !slices.Equal(avisadas, b.paginas) {
			t.Errorf("%s: avisadas %v, quero %v", filepath.Base(b.caminho), avisadas, b.paginas)
		}
		if len(pags) != len(textos) {
			t.Fatalf("%s: %d páginas, quero %d", filepath.Base(b.caminho), len(pags), len(textos))
		}
		for i, p := range pags {
			nome := fmt.Sprintf("%s p%d", filepath.Base(b.caminho), b.paginas[i])
			if p.Texto != textos[i] {
				t.Errorf("%s: texto com caixas %q, quero o de RunOCRPaginas %q", nome, p.Texto, textos[i])
			}
			if p.Caixas == nil {
				t.Errorf("%s: sem caixas", nome)
				continue
			}
			if math.Abs(float64(p.Caixas.Largura)-595*150.0/72) > 2 || math.Abs(float64(p.Caixas.Altura)-842*150.0/72) > 2 {
				t.Errorf("%s: imagem %dx%d, quero A4 a 150 dpi", nome, p.Caixas.Largura, p.Caixas.Altura)
			}
			conferirLinhasTSV(t, nome, p)
		}
	}
}

// conferirLinhasTSV exige que as linhas não vazias do texto batam uma a uma
// com as linhas do tsv (chave bloco, parágrafo, linha, na ordem das palavras).
func conferirLinhasTSV(t *testing.T, nome string, p PaginaOCR) {
	t.Helper()
	type chave struct{ b, p, l int }
	var linhasTSV [][]string
	var atual chave
	for i, w := range p.Caixas.Palavras {
		k := chave{w.Bloco, w.Paragrafo, w.Linha}
		if i == 0 || k != atual {
			linhasTSV = append(linhasTSV, nil)
			atual = k
		}
		linhasTSV[len(linhasTSV)-1] = append(linhasTSV[len(linhasTSV)-1], w.Texto)
	}
	var linhasTexto [][]string
	for l := range strings.Lines(p.Texto) {
		if f := strings.Fields(l); len(f) > 0 {
			linhasTexto = append(linhasTexto, f)
		}
	}
	if len(linhasTexto) != len(linhasTSV) {
		t.Errorf("%s: %d linhas no texto, %d no tsv", nome, len(linhasTexto), len(linhasTSV))
		return
	}
	if len(linhasTexto) == 0 {
		t.Errorf("%s: OCR sem texto", nome)
	}
	for i := range linhasTexto {
		if !slices.Equal(linhasTexto[i], linhasTSV[i]) {
			t.Errorf("%s linha %d: texto %q, tsv %q", nome, i+1, linhasTexto[i], linhasTSV[i])
		}
	}
}
