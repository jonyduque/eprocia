//go:build medir

package etl

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"eprocia/internal/models"
	"eprocia/internal/ocr"
)

// TestMedirRBc mede a junção nos ZIPs de EPROCIA_RBC_DIR (spec 8.1 e 8.2).
// Só roda com a tag medir e a variável; o gate nunca o roda:
//
//	go test -tags medir ./internal/etl -run TestMedirRBc -v -timeout 0
//
// A saída (EPROCIA_RBC_SAIDA, ou uma pasta em os.TempDir()) recebe a pasta de
// trabalho, o cache do OCR (com texto real: apague no fim) e o relatório, que
// só tem contagens, tempos e nomes de regra.
func TestMedirRBc(t *testing.T) {
	if testing.Short() {
		t.Skip("medidor da junção: roda o OCR real")
	}
	dir := os.Getenv("EPROCIA_RBC_DIR")
	if dir == "" {
		t.Skip("EPROCIA_RBC_DIR vazia: o medidor só roda na sessão principal")
	}
	saida, err := pastaSaidaMedidor(os.Getenv("EPROCIA_RBC_SAIDA"))
	if err != nil {
		t.Fatal(err)
	}

	antigo, antigoW, antigoF := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(antigo)
		log.SetOutput(antigoW)
		log.SetFlags(antigoF)
	})
	slog.SetDefault(slog.New(slog.DiscardHandler))
	trocarPoppler(t, ocr.InfoPDF, ocr.TextoPDF)

	trabalho := filepath.Join(saida, "trabalho")
	if err := os.MkdirAll(trabalho, 0o755); err != nil {
		t.Fatal(err)
	}
	entradas, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal("não deu para listar a pasta de EPROCIA_RBC_DIR")
	}

	ctx := context.Background()
	descarte := slog.New(slog.DiscardHandler)
	var r relatorioMedicao
	var ocrPorPagina, juncaoPorPagina []float64
	nZip := 0
	for _, e := range entradas {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".zip") {
			continue
		}
		nZip++
		r.somar("zips", 1)
		copia := filepath.Join(trabalho, fmt.Sprintf("zip-%d.zip", nZip))
		if err := copiarArquivo(filepath.Join(dir, e.Name()), copia); err != nil {
			t.Fatalf("zip %d: cópia falhou", nZip)
		}
		medirZip(t, ctx, &r, descarte, saida, trabalho, copia, nZip, &ocrPorPagina, &juncaoPorPagina)

		// Tempo do ZIP inteiro, sem a RBc: 3 repetições, mediana.
		cfg := &models.Config{OcrMode: "normal", CleaningLevel: "standard"}
		var tempos []float64
		for range 3 {
			ini := time.Now()
			if _, _, _, _, err := NewPipeline().ProcessarEntrada(ctx, Entrada{Kind: "zip", Caminhos: []string{copia}}, cfg, nil, nil); err != nil {
				t.Fatalf("zip %d: ProcessarEntrada falhou", nZip)
			}
			tempos = append(tempos, float64(time.Since(ini).Milliseconds()))
		}
		r.somar("zip.sem_rbc_ms_total", mediana(tempos))
	}
	r.somar("ocr.stdout_ms_mediana_por_pagina", mediana(ocrPorPagina))
	r.somar("r100m.juncao_ns_mediana_por_pagina", mediana(juncaoPorPagina))

	var b bytes.Buffer
	if err := r.escrever(&b); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(saida, "rbc-medicao-"+time.Now().Format("20060102-150405")+".txt")
	if err := os.WriteFile(rel, b.Bytes(), 0o644); err != nil {
		t.Fatal("não deu para gravar o relatório")
	}
	for l := range strings.SplitSeq(strings.TrimSuffix(b.String(), "\n"), "\n") {
		t.Log(l)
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
			got, err := ocr.RunOCRPaginas(ctx, caminho, nums, "normal", nil)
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

	tempos := make([]float64, 0, 20)
	for range 20 {
		ini := time.Now()
		_ = juntarOCRComNativo(texto, nativo, tarefa.linhasAcima)
		tempos = append(tempos, float64(time.Since(ini).Nanoseconds()))
	}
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

func copiarArquivo(de, para string) error {
	b, err := os.ReadFile(de)
	if err != nil {
		return err
	}
	return os.WriteFile(para, b, 0o644)
}
