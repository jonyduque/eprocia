package etl

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"eprocia/internal/models"
)

func TestCodigosVistos(t *testing.T) {
	var files []models.ProcessFile
	for _, nome := range []string{
		"Evento 1 - INIC1.pdf",
		"Evento 2 - EXTR1.pdf",
		"Evento 3 - EXTR2.pdf",
		"Evento 4 - Contrato de Fulano.pdf",
		"anexo.pdf",
		"Evento 5 - CERT1.html",
	} {
		files = append(files, ParseNome(nome))
	}
	avulso := ParseNome("Evento 6 - PROC1.pdf")
	avulso.Avulso = true
	files = append(files, avulso)

	got := codigosVistos(files)
	want := []string{"CERT", "CONTRATO DE FULANO", "EXTR", "INIC"}
	if !slices.Equal(got, want) {
		t.Errorf("codigosVistos = %q, quer %q", got, want)
	}
}

func zipTiposVistos(t *testing.T) string {
	t.Helper()
	return gravarZip(t, []entradaZip{
		{"Evento 3 - EXTR2.pdf", pdfComTexto("Extrato segundo ficticio")},
		{"Evento 1 - INIC1.pdf", pdfComTexto("Texto da inicial ficticia")},
		{"anexo.pdf", pdfComTexto("Anexo ficticio sem evento")},
		{"Evento 2 - EXTR1.pdf", pdfComTexto("Extrato primeiro ficticio")},
	})
}

func TestPipeline_AoVerTiposNoZip(t *testing.T) {
	isolarTemp(t)
	zipPath := zipTiposVistos(t)
	cfg := cfgSemOCR()
	cfg.OmitirTipos = []string{"EXTR"}
	var chamadas [][]string
	p := NewPipeline()
	p.AoVerTipos = func(c []string) { chamadas = append(chamadas, c) }

	out, _, _, _, err := p.ProcessZip(context.Background(), zipPath, cfg, nil)
	if err != nil {
		t.Fatalf("ProcessZip: %v", err)
	}
	want := []string{"EXTR", "INIC"}
	if len(chamadas) != 1 || !slices.Equal(chamadas[0], want) {
		t.Fatalf("chamadas = %q, quer uma com %q", chamadas, want)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("ler saída: %v", err)
	}
	if !strings.Contains(string(b), "[documento omitido: EXTR, 1 página]") || strings.Contains(string(b), "Extrato primeiro") {
		t.Errorf("omitido fora do esperado:\n%s", b)
	}

	if _, _, _, _, err := p.ProcessZip(context.Background(), zipPath, cfg, nil); err != nil {
		t.Fatalf("ProcessZip de novo: %v", err)
	}
	if len(chamadas) != 2 || !slices.Equal(chamadas[1], want) {
		t.Errorf("reprocessar: chamadas = %q, quer a segunda com %q", chamadas, want)
	}
}

func TestPipeline_AoVerTiposAntesDaPreContagem(t *testing.T) {
	isolarTemp(t)
	zipPath := zipTiposVistos(t)
	atv := NovaAtividade("x")
	docsNoGancho := -1
	p := NewPipeline()
	p.AoVerTipos = func([]string) {
		docsNoGancho = 0
		if inst := atv.Instantaneo(); inst != nil {
			docsNoGancho = len(inst.Docs)
		}
	}
	if _, _, _, _, err := p.ProcessZipComAtividade(context.Background(), zipPath, cfgSemOCR(), nil, atv); err != nil {
		t.Fatalf("ProcessZipComAtividade: %v", err)
	}
	if docsNoGancho != 0 {
		t.Errorf("documentos na atividade quando o gancho rodou = %d, quer 0 (gancho não chamado = -1)", docsNoGancho)
	}
	docs := atv.Instantaneo().Docs
	if len(docs) != 4 {
		t.Fatalf("documentos depois = %d, quer 4", len(docs))
	}
	for _, d := range docs {
		if d.Paginas <= 0 {
			t.Errorf("documento %s sem páginas pré-contadas", d.Nome)
		}
	}
}

func TestPipeline_AoVerTiposAvulso(t *testing.T) {
	isolarTemp(t)
	caminho := gravarArquivo(t, filepath.Join(t.TempDir(), "Evento 1 - PROC1.pdf"), pdfComTexto("Procuracao ficticia avulsa"))
	chamado := false
	p := NewPipeline()
	p.AoVerTipos = func([]string) { chamado = true }
	if _, _, _, _, err := p.ProcessarEntrada(context.Background(), Entrada{Kind: "pdf", Caminhos: []string{caminho}}, cfgAvulso("none"), nil, nil); err != nil {
		t.Fatalf("ProcessarEntrada: %v", err)
	}
	if chamado {
		t.Error("AoVerTipos chamado para PDF avulso")
	}
}

func TestPipeline_AoVerTiposNil(t *testing.T) {
	isolarTemp(t)
	out, _, _, _, err := NewPipeline().ProcessZip(context.Background(), zipTiposVistos(t), cfgSemOCR(), nil)
	if err != nil {
		t.Fatalf("ProcessZip sem gancho: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("saída não gravada: %v", err)
	}
}
