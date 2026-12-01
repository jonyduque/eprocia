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
	somarMediana(&r, "ocr.stdout_ms_mediana_por_pagina", ocrPorPagina)
	somarMediana(&r, "r100m.juncao_ns_mediana_por_pagina", juncaoPorPagina)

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

func copiarArquivo(de, para string) error {
	b, err := os.ReadFile(de)
	if err != nil {
		return err
	}
	return os.WriteFile(para, b, 0o644)
}
