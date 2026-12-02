//go:build medir

package etl

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
	r := novoRelatorioMedicao()
	var tempos temposMedidor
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
		mz := medirZip(t, ctx, &r, descarte, saida, trabalho, copia, nZip, &tempos)

		// Conferência com o pipeline (R7), fora das execuções cronometradas.
		div, err := conferirPipeline(ctx, copia, mz)
		if err != nil {
			t.Fatalf("zip %d: ProcessarEntrada falhou na conferência", nZip)
		}
		r.somar("aceite.divergencias_pipeline", float64(div))

		// Tempo do ZIP inteiro, com a RBc e sem ela: 3 repetições alternando
		// a ordem, mediana de cada.
		var com, sem []float64
		for rep := range 3 {
			ordem := []bool{false, true} // true: com a RBc
			if rep%2 == 1 {
				slices.Reverse(ordem)
			}
			for _, comRBc := range ordem {
				ms, err := tempoZip(ctx, copia, comRBc)
				if err != nil {
					t.Fatalf("zip %d: ProcessarEntrada falhou", nZip)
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
	}
	// Um bloco sem OCR nenhum tira as páginas dele das contagens da d2 e da
	// conferência: a medição não vale até isso ser explicado.
	if n := r.valores["ocr.blocos_erro"]; n > 0 {
		t.Errorf("%v bloco(s) sem OCR em nenhum dos caminhos: as páginas deles ficaram fora da medição", n)
	}
	somarMediana(&r, "ocr.stdout_ms_mediana_por_pagina", tempos.ocrStdout)
	somarMediana(&r, "ocr.caixas_ms_mediana_por_pagina", tempos.ocrCaixas)
	somarMediana(&r, "r100m.juncao_ns_mediana_por_pagina", tempos.juncaoR100m)
	somarMediana(&r, "rbc.juncao_ns_mediana_por_pagina", tempos.juncaoRBc)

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

// tempoZip mede, em ms, um ProcessarEntrada do ZIP com o OCR real, modo
// normal, com a RBc (executarOCRComCaixas = ocr.RunOCRPaginasComCaixas) ou sem
// ela (nil). executarOCRComCaixas volta ao valor anterior no fim.
func tempoZip(ctx context.Context, copia string, comRBc bool) (float64, error) {
	antigo := executarOCRComCaixas
	defer func() { executarOCRComCaixas = antigo }()
	executarOCRComCaixas = nil
	if comRBc {
		executarOCRComCaixas = ocr.RunOCRPaginasComCaixas
	}
	cfg := &models.Config{OcrMode: "normal", CleaningLevel: "standard"}
	ini := time.Now()
	if _, _, _, _, err := NewPipeline().ProcessarEntrada(ctx, Entrada{Kind: "zip", Caminhos: []string{copia}}, cfg, nil, nil); err != nil {
		return 0, err
	}
	return float64(time.Since(ini).Microseconds()) / 1000, nil
}

func copiarArquivo(de, para string) error {
	b, err := os.ReadFile(de)
	if err != nil {
		return err
	}
	return os.WriteFile(para, b, 0o644)
}
