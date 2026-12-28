package etl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"testing"

	"eprocia/internal/ocr"
)

// Modo só contagem do medidor (EPROCIA_RBC_SO_CONTAGEM=1): as medições de
// tempo não rodam e as chaves de tempo não saem; as contagens ficam iguais.

func TestLerSoContagem(t *testing.T) {
	for v, quero := range map[string]bool{"1": true, "": false, "0": false, "sim": false} {
		t.Setenv("EPROCIA_RBC_SO_CONTAGEM", v)
		if got := lerSoContagem(); got != quero {
			t.Errorf("EPROCIA_RBC_SO_CONTAGEM=%q: %v, quero %v", v, got, quero)
		}
	}
}

// ocrFalsoContado troca o OCR dos dois caminhos por falsos que contam as
// chamadas; falhasStdout é o número de chamadas do stdout que falham primeiro.
func ocrFalsoContado(t *testing.T, falhasStdout int) map[string]int {
	t.Helper()
	antigo, antigoCaixas := ocrMedidor, ocrCaixasMedidor
	t.Cleanup(func() { ocrMedidor, ocrCaixasMedidor = antigo, antigoCaixas })
	chamadas := map[string]int{}
	ocrMedidor = func(_ context.Context, _ string, ps []int, _ string, _ func(int)) ([]string, error) {
		chamadas["stdout"]++
		if chamadas["stdout"] <= falhasStdout {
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
		out := make([]ocr.PaginaOCR, len(ps))
		for i, pg := range ps {
			out[i] = ocr.PaginaOCR{Texto: fmt.Sprintf("FULANO DE TAL pagina %d", pg)}
		}
		return out, nil
	}
	return chamadas
}

// semTempo copia as contagens sem as chaves de chavesMedidorTempo: o tempo do
// OCR falso, no modo com tempo, pode sair diferente de zero numa preempção.
func semTempo(v map[string]float64) map[string]float64 {
	c := maps.Clone(v)
	maps.DeleteFunc(c, func(k string, _ float64) bool { return slices.Contains(chavesMedidorTempo, k) })
	return c
}

func paginasContagem() []paginaMedida {
	return []paginaMedida{
		{pg: 1, tarefa: ocrTask{pageNum: 1, fallback: "Assinado em 05/11/2025", motivo: motivoImagemDescoberta}},
		{pg: 2, tarefa: ocrTask{pageNum: 2, fallback: "Assinado em 06/11/2025", motivo: motivoImagemDescoberta}},
	}
}

// Só contagem: sem cache, cada caminho roda uma vez (não as 3 repetições do
// cronometrarBloco); com o cache cheio, nenhuma. As contagens e a conferência
// (mz) saem iguais às do modo com tempo, e nenhum tempo é guardado.
func TestMedirPDF_SoContagem(t *testing.T) {
	soma := sha256.Sum256([]byte("pdf fictício"))

	chamadas := ocrFalsoContado(t, 0)
	rTempo := novoRelatorioMedicao()
	mzTempo := &medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}}
	medirPDF(t, context.Background(), &rTempo, t.TempDir(), soma, "inexistente.pdf", paginasContagem(), &temposMedidor{}, mzTempo)
	if chamadas["stdout"] != 3 || chamadas["caixas"] != 3 {
		t.Fatalf("com tempo: %v chamadas, quero 3 de cada", chamadas)
	}

	chamadas = ocrFalsoContado(t, 0)
	saida := t.TempDir()
	r := novoRelatorioMedicao()
	tempos := temposMedidor{soContagem: true}
	mz := &medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}}
	medirPDF(t, context.Background(), &r, saida, soma, "inexistente.pdf", paginasContagem(), &tempos, mz)
	if chamadas["stdout"] != 1 || chamadas["caixas"] != 1 {
		t.Errorf("só contagem, sem cache: %v chamadas, quero 1 de cada", chamadas)
	}
	if len(tempos.ocrStdout)+len(tempos.ocrCaixas)+len(tempos.juncaoR100m)+len(tempos.juncaoRBc) != 0 {
		t.Errorf("só contagem guardou tempos: %+v", tempos)
	}
	if r.valores["ocr.blocos_tempo_erro"] != 0 {
		t.Errorf("só contagem somou falha de tempo: %v", r.valores)
	}
	if !maps.Equal(semTempo(r.valores), semTempo(rTempo.valores)) {
		t.Errorf("contagens diferentes:\nsó contagem %v\ncom tempo   %v", r.valores, rTempo.valores)
	}
	if !maps.EqualFunc(mz.esperado, mzTempo.esperado, slices.Equal) || len(mz.cache[soma]) != 2 {
		t.Errorf("conferência diferente: %v contra %v", mz.esperado, mzTempo.esperado)
	}
	if len(lerCacheOCR(saida, hex.EncodeToString(soma[:]))) != 2 {
		t.Error("só contagem não gravou o cache do OCR")
	}

	// Com o cache cheio, nenhuma execução do OCR.
	chamadas = ocrFalsoContado(t, 0)
	r2 := novoRelatorioMedicao()
	mz2 := &medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}}
	medirPDF(t, context.Background(), &r2, saida, soma, "inexistente.pdf", paginasContagem(), &temposMedidor{soContagem: true}, mz2)
	if chamadas["stdout"] != 0 || chamadas["caixas"] != 0 {
		t.Errorf("só contagem, cache cheio: %v chamadas, quero nenhuma", chamadas)
	}
	if r2.valores["paginas_juncao"] != 2 || len(mz2.esperado) != 2 {
		t.Errorf("cache cheio: paginas_juncao %v, esperado %d", r2.valores["paginas_juncao"], len(mz2.esperado))
	}

	// Uma falha passageira não tira o bloco: tenta de novo, até 3 vezes.
	chamadas = ocrFalsoContado(t, 2)
	r3 := novoRelatorioMedicao()
	mz3 := &medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}}
	medirPDF(t, context.Background(), &r3, t.TempDir(), soma, "inexistente.pdf", paginasContagem(), &temposMedidor{soContagem: true}, mz3)
	if chamadas["stdout"] != 3 || chamadas["caixas"] != 1 || r3.valores["ocr.blocos_erro"] != 0 || r3.valores["paginas_juncao"] != 2 {
		t.Errorf("falha passageira: %v chamadas, blocos_erro %v, paginas_juncao %v", chamadas, r3.valores["ocr.blocos_erro"], r3.valores["paginas_juncao"])
	}
	chamadas = ocrFalsoContado(t, 3)
	r4 := novoRelatorioMedicao()
	medirPDF(t, context.Background(), &r4, t.TempDir(), soma, "inexistente.pdf", paginasContagem(), &temposMedidor{soContagem: true},
		&medicaoZip{cache: cacheOCR{}, esperado: map[chavePaginaMedida][]string{}})
	if chamadas["stdout"] != 3 || r4.valores["ocr.blocos_erro"] != 1 || r4.valores["paginas_juncao"] != 0 {
		t.Errorf("3 falhas: %v chamadas, blocos_erro %v, paginas_juncao %v", chamadas, r4.valores["ocr.blocos_erro"], r4.valores["paginas_juncao"])
	}
}

// Só contagem: o cronômetro da junção não roda, e as contagens da página são
// as mesmas.
func TestMedirPaginaJuncao_SoContagem(t *testing.T) {
	antigo := nsJuncao
	t.Cleanup(func() { nsJuncao = antigo })
	n := 0
	nsJuncao = func(reps int, f func()) []float64 {
		n++
		return antigo(reps, f)
	}
	pag := paginaJuncao()
	e := entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: pag.Texto, TextoTxt: pag.Texto, TSV: pag.Caixas}

	rTempo := novoRelatorioMedicao()
	var tempos temposMedidor
	quero := medirPaginaJuncao(t, &rTempo, tarefaJuncao(1), e, &tempos)
	if n != 2 || len(tempos.juncaoR100m) != 1 || len(tempos.juncaoRBc) != 1 {
		t.Fatalf("com tempo: %d cronômetros, tempos %+v; quero 2", n, tempos)
	}

	n = 0
	r := novoRelatorioMedicao()
	tempos = temposMedidor{soContagem: true}
	if got := medirPaginaJuncao(t, &r, tarefaJuncao(1), e, &tempos); got != quero {
		t.Errorf("só contagem: conteúdo %q, quero %q", got, quero)
	}
	if n != 0 || len(tempos.juncaoR100m) != 0 || len(tempos.juncaoRBc) != 0 {
		t.Errorf("só contagem: %d cronômetros, tempos %+v; quero nenhum", n, tempos)
	}
	if !maps.Equal(r.valores, rTempo.valores) {
		t.Errorf("contagens diferentes:\nsó contagem %v\ncom tempo   %v", r.valores, rTempo.valores)
	}
}

// A conferência com o pipeline roda uma vez nos dois modos; o tempo do ZIP
// inteiro (3 repetições alternadas de cada caminho) só sem a variável.
func TestConferirETempoZip(t *testing.T) {
	for _, so := range []bool{false, true} {
		conf := 0
		var ordem []bool
		r := novoRelatorioMedicao()
		err := conferirETempoZip(&r, so,
			func() (int, error) { conf++; return 2, nil },
			func(comRBc bool) (float64, error) {
				ordem = append(ordem, comRBc)
				if comRBc {
					return float64(10 + len(ordem)), nil
				}
				return float64(100 + len(ordem)), nil
			})
		if err != nil {
			t.Fatalf("só contagem %v: %v", so, err)
		}
		if conf != 1 || r.valores["aceite.divergencias_pipeline"] != 2 {
			t.Errorf("só contagem %v: %d conferências, divergências %v; quero 1 e 2", so, conf, r.valores["aceite.divergencias_pipeline"])
		}
		if so {
			if len(ordem) != 0 {
				t.Errorf("só contagem: o tempo do ZIP rodou %d vezes", len(ordem))
			}
			continue
		}
		if quero := []bool{false, true, true, false, false, true}; !slices.Equal(ordem, quero) {
			t.Errorf("ordem %v, quero %v", ordem, quero)
		}
		// com: 12, 13, 16 -> 13; sem: 101, 104, 105 -> 104.
		if r.valores["zip.com_rbc_ms_total"] != 13 || r.valores["zip.sem_rbc_ms_total"] != 104 {
			t.Errorf("tempos do ZIP: com %v, sem %v; quero 13 e 104", r.valores["zip.com_rbc_ms_total"], r.valores["zip.sem_rbc_ms_total"])
		}
	}
	r := novoRelatorioMedicao()
	if err := conferirETempoZip(&r, false, func() (int, error) { return 0, errors.New("falso") }, nil); err == nil {
		t.Error("falha da conferência não voltou")
	}
	if err := conferirETempoZip(&r, false, func() (int, error) { return 0, nil },
		func(bool) (float64, error) { return 0, errors.New("falso") }); err == nil {
		t.Error("falha do tempo do ZIP não voltou")
	}
}

var chaveDeTempo = regexp.MustCompile(`_(ms|ns)_|tempo`)

// Só contagem: nenhuma chave de tempo sai (nem com 0), e info.so_contagem sai
// com 1. Sem a variável, o relatório fica como antes: as chaves de tempo
// zeradas saem, as medianas com valores também, e info.so_contagem não sai.
func TestFecharRelatorio(t *testing.T) {
	tempos := temposMedidor{ocrStdout: []float64{1, 3}, ocrCaixas: []float64{2}, juncaoR100m: []float64{5}, juncaoRBc: []float64{7}}

	r := novoRelatorioMedicao()
	r.somar("paginas_juncao", 4)
	fecharRelatorio(&r, tempos, false)
	if _, ok := r.valores["info.so_contagem"]; ok {
		t.Error("sem a variável, info.so_contagem saiu")
	}
	for _, k := range chavesMedidorTempo {
		if _, ok := r.valores[k]; !ok {
			t.Errorf("sem a variável, %s não saiu", k)
		}
	}
	if r.valores["ocr.stdout_ms_mediana_por_pagina"] != 2 || r.valores["rbc.juncao_ns_mediana_por_pagina"] != 7 {
		t.Errorf("medianas: %v", r.valores)
	}

	r = novoRelatorioMedicao()
	r.somar("paginas_juncao", 4)
	fecharRelatorio(&r, tempos, true)
	if r.valores["info.so_contagem"] != 1 || r.valores["paginas_juncao"] != 4 {
		t.Errorf("só contagem: info.so_contagem %v, paginas_juncao %v", r.valores["info.so_contagem"], r.valores["paginas_juncao"])
	}
	for k := range r.valores {
		if chaveDeTempo.MatchString(k) {
			t.Errorf("só contagem: a chave de tempo %s saiu", k)
		}
	}
	// As contagens que não são tempo continuam todas.
	for _, k := range slices.Concat(chavesMedidorR100m, chavesMedidorRBc, chavesMedidorDiag) {
		if _, ok := r.valores[k]; !ok && !slices.Contains(chavesMedidorTempo, k) {
			t.Errorf("só contagem: a contagem %s sumiu", k)
		}
	}
	// Toda chave de tempo das listas está em chavesMedidorTempo.
	for _, k := range slices.Concat(chavesMedidorR100m, chavesMedidorRBc, chavesMedidorDiag) {
		if chaveDeTempo.MatchString(k) && !slices.Contains(chavesMedidorTempo, k) {
			t.Errorf("%s parece tempo e está fora de chavesMedidorTempo", k)
		}
	}
}
