package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"eprocia/internal/config"
	"eprocia/internal/etl"
	"eprocia/internal/tipos"
)

// montarTipos é a montagem de app_atualizacao_test.go com o %APPDATA% num
// diretório temporário e o catálogo fechado no fim (nenhum debounce grava
// depois do teste).
func montarTipos(t *testing.T, c cenario) *montagem {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	m := novoAppAtualizacao(t, c)
	t.Cleanup(func() {
		if m.app.tipos != nil {
			_ = m.app.tipos.Fechar()
		}
	})
	return m
}

func caminhoTipos(m *montagem) string {
	return filepath.Join(m.app.pastaDados, "tipos.json")
}

func gravarTiposJSON(t *testing.T, m *montagem, conteudo string) {
	t.Helper()
	if err := os.WriteFile(caminhoTipos(m), []byte(conteudo), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tiposNoArquivo devolve os códigos vistos gravados no tipos.json.
func tiposNoArquivo(t *testing.T, m *montagem) []string {
	t.Helper()
	b, err := os.ReadFile(caminhoTipos(m))
	if err != nil {
		t.Fatalf("lendo tipos.json: %v", err)
	}
	var d struct {
		Tipos []struct {
			Codigo string `json:"codigo"`
		} `json:"tipos"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("tipos.json inválido: %v", err)
	}
	var out []string
	for _, v := range d.Tipos {
		out = append(out, v.Codigo)
	}
	return out
}

// trocarTiposPorPasta põe uma pasta no lugar do tipos.json: o rename falha.
func trocarTiposPorPasta(t *testing.T, m *montagem) {
	t.Helper()
	if err := os.Remove(caminhoTipos(m)); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Mkdir(caminhoTipos(m), 0o755); err != nil {
		t.Fatal(err)
	}
}

func contarEventoTipos(m *montagem) int {
	n := 0
	for _, e := range m.f.eventos() {
		if e == eventoTiposCatalogo {
			n++
		}
	}
	return n
}

func tipoNaVisao(v tipos.Visao, codigo string) (tipos.Tipo, bool) {
	for _, t := range v.Tipos {
		if t.Codigo == codigo {
			return t, true
		}
	}
	return tipos.Tipo{}, false
}

func conferirSemente(t *testing.T, v tipos.Visao) {
	t.Helper()
	quer := slices.Clone(tipos.Semente)
	slices.Sort(quer)
	var tem []string
	for _, tp := range v.Tipos {
		if !tp.Padrao {
			t.Errorf("%s fora da lista padrão", tp.Codigo)
		}
		tem = append(tem, tp.Codigo)
	}
	if !slices.Equal(tem, quer) {
		t.Errorf("tipos = %v, quer a semente %v", tem, quer)
	}
}

func TestTipos_GetSemArquivo(t *testing.T) {
	m := montarTipos(t, cenario{})
	m.iniciar()
	v := m.app.GetTiposConhecidos()
	if v.Protegido {
		t.Error("Protegido = true sem arquivo")
	}
	conferirSemente(t, v)
}

func TestTipos_AntesDoStartup(t *testing.T) {
	a := NewApp()
	conferirSemente(t, a.GetTiposConhecidos())
	for nome, f := range map[string]func(string) error{
		"salvar": a.SalvarTipoPadrao, "excluir": a.ExcluirTipoPadrao, "esquecer": a.EsquecerTipo,
	} {
		if err := f("EXTR"); err == nil || err.Error() != msgCatalogoIndisponivel {
			t.Errorf("%s antes do startup = %v, quer %q", nome, err, msgCatalogoIndisponivel)
		}
	}
}

func TestTipos_GetVersaoNova(t *testing.T) {
	m := montarTipos(t, cenario{})
	gravarTiposJSON(t, m, `{"versao":2,"padrao":["XYZ"],"tipos":[]}`)
	antes, err := os.ReadFile(caminhoTipos(m))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(caminhoTipos(m))
	if err != nil {
		t.Fatal(err)
	}
	m.iniciar()
	v := m.app.GetTiposConhecidos()
	if !v.Protegido {
		t.Error("Protegido = false com versao 2")
	}
	conferirSemente(t, v)
	m.app.aoVerTipos([]string{"EXTR"})
	time.Sleep(1500 * time.Millisecond)
	m.app.shutdown(nil)
	depois, err := os.ReadFile(caminhoTipos(m))
	if err != nil {
		t.Fatal(err)
	}
	info2, err := os.Stat(caminhoTipos(m))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(antes, depois) || !info.ModTime().Equal(info2.ModTime()) {
		t.Error("tipos.json de versão nova foi regravado")
	}
}

func TestTipos_Evento(t *testing.T) {
	m := montarTipos(t, cenario{})
	m.iniciar()
	passo := func(o string, quer int) {
		t.Helper()
		if n := contarEventoTipos(m); n != quer {
			t.Fatalf("%s: %d eventos %s, quer %d", o, n, eventoTiposCatalogo, quer)
		}
	}
	m.app.aoVerTipos([]string{"PET"})
	passo("PET da semente", 0)
	m.app.aoVerTipos([]string{"EXTR"})
	passo("EXTR novo", 1)
	m.app.aoVerTipos([]string{"EXTR"})
	passo("EXTR de novo", 1)
	if err := m.app.SalvarTipoPadrao("EXTR"); err != nil {
		t.Fatal(err)
	}
	if err := m.app.ExcluirTipoPadrao("EXTR"); err != nil {
		t.Fatal(err)
	}
	if err := m.app.EsquecerTipo("EXTR"); err != nil {
		t.Fatal(err)
	}
	passo("salvar, excluir e esquecer", 1)
	m.app.aoVerTipos([]string{"EXTR"})
	passo("EXTR depois de esquecido", 2)
}

func TestTipos_Erros(t *testing.T) {
	salvar := func(c string) func(*App) error { return func(a *App) error { return a.SalvarTipoPadrao(c) } }
	excluir := func(c string) func(*App) error { return func(a *App) error { return a.ExcluirTipoPadrao(c) } }
	esquecer := func(c string) func(*App) error { return func(a *App) error { return a.EsquecerTipo(c) } }
	versao2 := func(t *testing.T, m *montagem) {
		gravarTiposJSON(t, m, `{"versao":2,"padrao":[],"tipos":[]}`)
	}
	cheio := func(t *testing.T, m *montagem) {
		var p []string
		for i := range tipos.MaxPadrao {
			p = append(p, fmt.Sprintf("T%c%c", 'A'+i/26, 'A'+i%26))
		}
		b, _ := json.Marshal(p)
		gravarTiposJSON(t, m, `{"versao":1,"padrao":`+string(b)+`,"tipos":[]}`)
	}
	fechar := func(t *testing.T, m *montagem) {
		if err := m.app.tipos.Fechar(); err != nil {
			t.Fatal(err)
		}
	}
	pasta := func(t *testing.T, m *montagem) { trocarTiposPorPasta(t, m) }
	vistoEPasta := func(t *testing.T, m *montagem) {
		m.app.aoVerTipos([]string{"EXTR"})
		trocarTiposPorPasta(t, m)
	}
	casos := []struct {
		nome   string
		c      cenario
		antes  func(*testing.T, *montagem)
		depois func(*testing.T, *montagem)
		chamar func(*App) error
		quer   string
	}{
		{"salvar inválido", cenario{}, nil, nil, salvar("123"), msgTipoInvalido},
		{"excluir inválido", cenario{}, nil, nil, excluir("-"), msgTipoInvalido},
		{"salvar cheio", cenario{}, cheio, nil, salvar("EXTR"), msgPadraoCheio},
		{"salvar protegido", cenario{}, versao2, nil, salvar("EXTR"), msgCatalogoProtegido},
		{"excluir protegido", cenario{}, versao2, nil, excluir("COMP"), msgCatalogoProtegido},
		{"esquecer protegido", cenario{}, versao2, nil, esquecer("EXTR"), msgCatalogoProtegido},
		{"salvar antes do arranque", cenario{apos: 4242}, nil, nil, salvar("EXTR"), msgCatalogoIndisponivel},
		{"excluir antes do arranque", cenario{apos: 4242}, nil, nil, excluir("COMP"), msgCatalogoIndisponivel},
		{"esquecer antes do arranque", cenario{apos: 4242}, nil, nil, esquecer("EXTR"), msgCatalogoIndisponivel},
		{"salvar fechado", cenario{}, nil, fechar, salvar("EXTR"), msgCatalogoIndisponivel},
		{"excluir fechado", cenario{}, nil, fechar, excluir("COMP"), msgCatalogoIndisponivel},
		{"esquecer fechado", cenario{}, nil, fechar, esquecer("EXTR"), msgCatalogoIndisponivel},
		{"salvar com escrita falhando", cenario{}, nil, pasta, salvar("EXTR"), msgPadraoNaoGravado},
		{"excluir com escrita falhando", cenario{}, nil, pasta, excluir("COMP"), msgPadraoNaoGravado},
		{"esquecer com escrita falhando", cenario{}, nil, vistoEPasta, esquecer("EXTR"), msgTipoNaoEsquecido},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			m := montarTipos(t, c.c)
			if c.antes != nil {
				c.antes(t, m)
			}
			m.iniciar()
			if c.depois != nil {
				c.depois(t, m)
			}
			err := c.chamar(m.app)
			if err == nil {
				t.Fatalf("erro nil, quer %q", c.quer)
			}
			msg := err.Error()
			if msg != c.quer {
				t.Errorf("erro = %q, quer %q", msg, c.quer)
			}
			if strings.Contains(msg, `\`) || strings.Contains(msg, ":/") || strings.Contains(msg, m.app.pastaDados) {
				t.Errorf("erro com caminho: %q", msg)
			}
			if strings.HasPrefix(c.nome, "esquecer") && strings.Contains(msg, "lista padrão") {
				t.Errorf("erro do esquecer fala da lista padrão: %q", msg)
			}
		})
	}
}

func TestTipos_NaoMudamOmitirTipos(t *testing.T) {
	m := montarTipos(t, cenario{})
	cfg := *m.app.configAtual()
	cfg.OmitirTipos = []string{"COMP", "EXTR"}
	m.app.guardarConfig(&cfg)
	m.iniciar()
	m.app.aoVerTipos([]string{"EXTR"})
	if err := m.app.ExcluirTipoPadrao("COMP"); err != nil {
		t.Fatal(err)
	}
	if err := m.app.EsquecerTipo("EXTR"); err != nil {
		t.Fatal(err)
	}
	got, err := m.app.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.OmitirTipos, []string{"COMP", "EXTR"}) {
		t.Errorf("OmitirTipos = %v, quer [COMP EXTR]", got.OmitirTipos)
	}
}

func TestTipos_ShutdownGravaPendente(t *testing.T) {
	m := montarTipos(t, cenario{})
	m.iniciar()
	m.app.aoVerTipos([]string{"EXTR"})
	m.app.shutdown(nil)
	if got := tiposNoArquivo(t, m); !slices.Contains(got, "EXTR") {
		t.Errorf("tipos.json depois do shutdown = %v, quer EXTR", got)
	}
}

func TestTipos_SemPastaDados(t *testing.T) {
	a := NewApp()
	a.pipeline = etl.NewPipeline()
	a.iniciarTipos()
	t.Cleanup(func() {
		if a.tipos != nil {
			_ = a.tipos.Fechar()
		}
	})
	if a.tiposArquivo != "" {
		t.Errorf("tiposArquivo = %q sem pasta de dados", a.tiposArquivo)
	}
	if err := a.SalvarTipoPadrao("EXTR"); err != nil {
		t.Fatalf("SalvarTipoPadrao só em memória = %v", err)
	}
	tp, ok := tipoNaVisao(a.GetTiposConhecidos(), "EXTR")
	if !ok || !tp.Padrao {
		t.Errorf("EXTR = %+v, %v; quer na lista padrão", tp, ok)
	}
	if _, err := os.Stat("tipos.json"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("tipos.json criado na pasta atual: %v", err)
	}
}

func TestTipos_GanchoLigado(t *testing.T) {
	m := montarTipos(t, cenario{})
	m.iniciar()
	if m.app.pipeline.AoVerTipos == nil {
		t.Fatal("pipeline.AoVerTipos nil depois do startup")
	}
	m.app.pipeline.AoVerTipos([]string{"EXTR"})
	tp, ok := tipoNaVisao(m.app.GetTiposConhecidos(), "EXTR")
	if !ok || tp.Vezes != 1 {
		t.Errorf("EXTR = %+v, %v; quer vezes 1", tp, ok)
	}
}

func TestSaveConfig_NormalizaOmitirTipos(t *testing.T) {
	m := montarTipos(t, cenario{})
	m.iniciar()
	cfg := *m.app.configAtual()
	cfg.OmitirTipos = []string{"extr", " comp ", "EXTR"}
	if err := m.app.SaveConfig(&cfg); err != nil {
		t.Fatal(err)
	}
	quer := []string{"EXTR", "COMP"}
	got, err := m.app.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.OmitirTipos, quer) {
		t.Errorf("GetConfig().OmitirTipos = %v, quer %v", got.OmitirTipos, quer)
	}
	caminho, err := config.GetConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatal(err)
	}
	var gravado struct {
		OmitirTipos []string `json:"omitir_tipos"`
	}
	if err := json.Unmarshal(b, &gravado); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gravado.OmitirTipos, quer) {
		t.Errorf("config.json omitir_tipos = %v, quer %v", gravado.OmitirTipos, quer)
	}
}
