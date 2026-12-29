package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"eprocia/internal/atualizacao"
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
		if m.app.tipos.Load() != nil {
			_ = m.app.tipos.Load().Fechar()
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
		if err := f("EXTR"); err == nil || err.Error() != msgCatalogoCarregando {
			t.Errorf("%s antes do startup = %v, quer %q", nome, err, msgCatalogoCarregando)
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
		if err := m.app.tipos.Load().Fechar(); err != nil {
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
	appData, cwd := t.TempDir(), t.TempDir()
	t.Setenv("APPDATA", appData)
	t.Chdir(cwd)
	a := NewApp()
	a.pipeline = etl.NewPipeline()
	a.iniciarTipos()
	t.Cleanup(func() {
		if a.tipos.Load() != nil {
			_ = a.tipos.Load().Fechar()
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
	// Fechar grava o que estiver pendente: depois dele, nenhum tipos* pode
	// existir no %APPDATA% nem na pasta atual (só memória, sem gravador).
	if err := a.tipos.Load().Fechar(); err != nil {
		t.Fatalf("Fechar só em memória = %v", err)
	}
	for _, raiz := range []string{appData, cwd} {
		_ = filepath.WalkDir(raiz, func(p string, d os.DirEntry, err error) error {
			if err == nil && strings.HasPrefix(d.Name(), "tipos") {
				t.Errorf("arquivo do catálogo gravado sem pasta de dados: %s", p)
			}
			return nil
		})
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

// lerTiposAgora lê o tipos.json para as esperas: um arquivo ausente, em uso
// pelo rename ou inválido conta como "ainda não" (ok false).
func lerTiposAgora(m *montagem) (padrao, vistos []string, ok bool) {
	b, err := os.ReadFile(caminhoTipos(m))
	if err != nil {
		return nil, nil, false
	}
	var d struct {
		Padrao []string `json:"padrao"`
		Tipos  []struct {
			Codigo string `json:"codigo"`
		} `json:"tipos"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, nil, false
	}
	for _, v := range d.Tipos {
		vistos = append(vistos, v.Codigo)
	}
	return d.Padrao, vistos, true
}

func vistoNoArquivo(m *montagem, codigo string) bool {
	_, vistos, ok := lerTiposAgora(m)
	return ok && slices.Contains(vistos, codigo)
}

// capturarSlog troca o slog por um que grava num buffer e restaura o slog e
// o pacote log no fim. O teste que a usa não roda com t.Parallel().
func capturarSlog(t *testing.T) *bufferSeguro {
	t.Helper()
	antes, saida, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(antes)
		log.SetOutput(saida)
		log.SetFlags(flags)
	})
	buf := &bufferSeguro{}
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	return buf
}

const (
	linhaTiposNaoGravado     = "atualização: o catálogo de tipos não foi gravado"
	linhaHistoricoNaoGravado = "atualização: o histórico não foi gravado"
)

// R3.8: no processo novo da atualização o catálogo carrega na partida, mas o
// gravador só nasce depois de o antigo sair; o registro feito antes fica em
// memória e vai ao disco então, e o tipos-*.tmp do antigo fica até lá.
func TestTipos_AposAtualizarAdia(t *testing.T) {
	m := montarTipos(t, cenario{apos: 4242, travaLivre: true})
	tmp := filepath.Join(m.app.pastaDados, "tipos-123.tmp")
	criarArquivo(t, tmp)

	m.iniciar()
	conferirSemente(t, m.app.GetTiposConhecidos())
	m.app.aoVerTipos([]string{"EXTR"})
	if tp, ok := tipoNaVisao(m.app.GetTiposConhecidos(), "EXTR"); !ok || tp.Vezes != 1 {
		t.Fatalf("EXTR na memória = %+v, %v; quer vezes 1", tp, ok)
	}
	if err := m.app.SalvarTipoPadrao("CERT"); err == nil || err.Error() != msgCatalogoIndisponivel {
		t.Fatalf("SalvarTipoPadrao antes de o antigo sair = %v; quer %q", err, msgCatalogoIndisponivel)
	}
	m.app.domPronto(nil)
	continua(t, 500*time.Millisecond, "sem tipos.json e com o .tmp do antigo antes de ele sair", func() bool {
		return !existe(caminhoTipos(m)) && existe(tmp)
	})

	close(m.f.liberaSair)
	esperarAte(t, 3*time.Second, "o .tmp sumir e o tipos.json ter EXTR", func() bool {
		return !existe(tmp) && vistoNoArquivo(m, "EXTR")
	})
	if err := m.app.SalvarTipoPadrao("CERT"); err != nil {
		t.Fatalf("SalvarTipoPadrao depois de o antigo sair = %v", err)
	}
}

func TestTipos_TrocaFechaEReabre(t *testing.T) {
	m := montarTipos(t, cenario{})
	m.iniciar()
	ad := tiposAtualizacao{m.app}

	m.app.aoVerTipos([]string{"EXTR"})
	if err := ad.Fechar(); err != nil {
		t.Fatalf("Fechar = %v", err)
	}
	if !vistoNoArquivo(m, "EXTR") {
		t.Fatal("Fechar não gravou o EXTR pendente")
	}
	m.app.aoVerTipos([]string{"CERT"})
	time.Sleep(1500 * time.Millisecond)
	if vistoNoArquivo(m, "CERT") {
		t.Fatal("o catálogo fechado pela troca gravou CERT")
	}
	if err := m.app.SalvarTipoPadrao("CERT"); err == nil || err.Error() != msgCatalogoIndisponivel {
		t.Fatalf("SalvarTipoPadrao com o catálogo fechado = %v; quer %q", err, msgCatalogoIndisponivel)
	}

	if err := ad.Reabrir(); err != nil {
		t.Fatalf("Reabrir = %v", err)
	}
	esperarAte(t, 1500*time.Millisecond, "o Reabrir gravar o CERT registrado na espera", func() bool {
		return vistoNoArquivo(m, "CERT")
	})
	if err := m.app.SalvarTipoPadrao("CERT"); err != nil {
		t.Fatalf("SalvarTipoPadrao depois do Reabrir = %v", err)
	}
	if padrao, _, ok := lerTiposAgora(m); !ok || !slices.Contains(padrao, "CERT") {
		t.Fatalf("padrao no arquivo = %v (ok %v); quer CERT", padrao, ok)
	}

	t.Run("sem_catalogo", func(t *testing.T) {
		ad := tiposAtualizacao{NewApp()}
		if err := ad.Fechar(); err != nil {
			t.Fatalf("Fechar sem catálogo = %v", err)
		}
		if err := ad.Reabrir(); err != nil {
			t.Fatalf("Reabrir sem catálogo = %v", err)
		}
	})
}

func TestTipos_TrocaComFalhaSegue(t *testing.T) {
	m := montarTipos(t, cenario{})
	m.iniciar()
	trocarTiposPorPasta(t, m)
	buf := capturarSlog(t)
	m.app.aoVerTipos([]string{"EXTR"})
	ad := tiposAtualizacao{m.app}
	if err := ad.Fechar(); err != nil {
		t.Fatalf("Fechar com a escrita falhando = %v; quer nil (a troca segue)", err)
	}
	if !strings.Contains(buf.String(), linhaTiposNaoGravado) {
		t.Fatalf("log sem %q; tem:\n%s", linhaTiposNaoGravado, buf.String())
	}
	if err := ad.Reabrir(); err != nil {
		t.Fatalf("Reabrir = %v", err)
	}
}

// gravadorFalso registra a ordem das chamadas e devolve o erro pedido.
type gravadorFalso struct {
	nome  string
	erro  error
	ordem *[]string
}

func (g gravadorFalso) Fechar() error {
	*g.ordem = append(*g.ordem, "fechar "+g.nome)
	return g.erro
}

func (g gravadorFalso) Reabrir() error {
	*g.ordem = append(*g.ordem, "reabrir "+g.nome)
	return g.erro
}

// R3.9: cada passo roda mesmo que o anterior devolva erro, na ordem dada, e
// a composição devolve nil (a troca segue).
func TestAtualizacao_GravadoresEmSequencia(t *testing.T) {
	var ordem []string
	falha := errors.New("falha no teste")
	gs := []atualizacao.Gravador{
		gravadorFalso{nome: "historico", erro: falha, ordem: &ordem},
		gravadorFalso{nome: "tipos", erro: falha, ordem: &ordem},
	}
	if err := fecharTodos(gs); err != nil {
		t.Fatalf("fecharTodos = %v; quer nil", err)
	}
	if err := reabrirTodos(gs); err != nil {
		t.Fatalf("reabrirTodos = %v; quer nil", err)
	}
	quer := []string{"fechar historico", "fechar tipos", "reabrir historico", "reabrir tipos"}
	if !slices.Equal(ordem, quer) {
		t.Fatalf("ordem = %v; quer %v", ordem, quer)
	}
	if got := (gravadoresTroca{NewApp()}).partes(); len(got) != 2 {
		t.Fatalf("partes = %d; quer 2", len(got))
	} else {
		if _, ok := got[0].(historicoAtualizacao); !ok {
			t.Errorf("primeira parte = %T; quer historicoAtualizacao", got[0])
		}
		if _, ok := got[1].(tiposAtualizacao); !ok {
			t.Errorf("segunda parte = %T; quer tiposAtualizacao", got[1])
		}
	}
}

func TestAtualizacao_GravadorFechaOsDois(t *testing.T) {
	t.Run("os_dois_gravam", func(t *testing.T) {
		m := montarTipos(t, cenario{})
		ligarHistoricoNaConfig(m)
		hist := arquivoHistoricoDe(m)
		m.iniciar()
		zip := filepath.Join(t.TempDir(), "a.zip")
		id := adicionarETerminar(t, m.app, zip)
		m.app.aoVerTipos([]string{"EXTR"})

		g := gravadoresTroca{m.app}
		if err := g.Fechar(); err != nil {
			t.Fatalf("Fechar = %v", err)
		}
		if got := carregados(t, hist); !caminhosIguais(got, zip) {
			t.Fatalf("historico.json = %v; quer [%s]", got, zip)
		}
		if !vistoNoArquivo(m, "EXTR") {
			t.Fatal("tipos.json sem EXTR depois do Fechar")
		}
		eh, et := lerEstado(t, hist), lerEstado(t, caminhoTipos(m))
		m.app.RemoveQueueItem(id)
		m.app.aoVerTipos([]string{"CERT"})
		time.Sleep(1500 * time.Millisecond)
		if !mesmoEstado(t, hist, eh) {
			t.Fatal("o histórico fechado gravou")
		}
		if !mesmoEstado(t, caminhoTipos(m), et) {
			t.Fatal("o catálogo fechado gravou")
		}

		if err := g.Reabrir(); err != nil {
			t.Fatalf("Reabrir = %v", err)
		}
		esperarAte(t, 2*time.Second, "os dois gravarem depois do Reabrir", func() bool {
			got, ok := carregadosAgora(hist)
			return ok && len(got) == 0 && vistoNoArquivo(m, "CERT")
		})
	})

	t.Run("historico_falha", func(t *testing.T) {
		m := montarTipos(t, cenario{})
		ligarHistoricoNaConfig(m)
		hist := arquivoHistoricoDe(m)
		m.iniciar()
		if err := os.Remove(hist); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if err := os.Mkdir(hist, 0o755); err != nil {
			t.Fatal(err)
		}
		buf := capturarSlog(t)
		adicionarETerminar(t, m.app, filepath.Join(t.TempDir(), "a.zip"))
		m.app.aoVerTipos([]string{"EXTR"})
		if err := (gravadoresTroca{m.app}).Fechar(); err != nil {
			t.Fatalf("Fechar = %v", err)
		}
		if !strings.Contains(buf.String(), linhaHistoricoNaoGravado) {
			t.Fatalf("log sem %q; tem:\n%s", linhaHistoricoNaoGravado, buf.String())
		}
		if !vistoNoArquivo(m, "EXTR") {
			t.Fatal("o catálogo não gravou depois da falha do histórico")
		}
		et := lerEstado(t, caminhoTipos(m))
		m.app.aoVerTipos([]string{"CERT"})
		time.Sleep(1500 * time.Millisecond)
		if !mesmoEstado(t, caminhoTipos(m), et) {
			t.Fatal("o catálogo não ficou fechado depois da falha do histórico")
		}
	})

	t.Run("tipos_falha", func(t *testing.T) {
		m := montarTipos(t, cenario{})
		ligarHistoricoNaConfig(m)
		hist := arquivoHistoricoDe(m)
		m.iniciar()
		trocarTiposPorPasta(t, m)
		buf := capturarSlog(t)
		zip := filepath.Join(t.TempDir(), "a.zip")
		adicionarETerminar(t, m.app, zip)
		m.app.aoVerTipos([]string{"EXTR"})
		if err := (gravadoresTroca{m.app}).Fechar(); err != nil {
			t.Fatalf("Fechar = %v", err)
		}
		if !strings.Contains(buf.String(), linhaTiposNaoGravado) {
			t.Fatalf("log sem %q; tem:\n%s", linhaTiposNaoGravado, buf.String())
		}
		if got := carregados(t, hist); !caminhosIguais(got, zip) {
			t.Fatalf("historico.json = %v; quer [%s]", got, zip)
		}
	})
}

// A ligação no Ambiente não pode ficar só no histórico.
func TestAtualizacao_AmbienteUsaOsDois(t *testing.T) {
	antes := novoAtualizador
	t.Cleanup(func() { novoAtualizador = antes })
	var amb atualizacao.Ambiente
	novoAtualizador = func(o atualizacao.Opcoes, a atualizacao.Ambiente) *atualizacao.Atualizador {
		amb = a
		return antes(o, a)
	}
	m := montarTipos(t, cenario{})
	m.iniciar()
	if _, ok := amb.Gravador.(gravadoresTroca); !ok {
		t.Fatalf("Ambiente.Gravador = %T; quer gravadoresTroca", amb.Gravador)
	}
}

// O Wails roda o startup numa goroutine enquanto a página carrega: os
// bindings podem ler o catálogo enquanto iniciarTipos o grava (-race).
func TestTipos_BindingsDuranteOInicio(t *testing.T) {
	m := montarTipos(t, cenario{})
	m.app.pipeline = etl.NewPipeline()
	pronto := make(chan struct{})
	go func() {
		defer close(pronto)
		m.app.iniciarTipos()
	}()
	for terminou := false; !terminou; {
		select {
		case <-pronto:
			terminou = true
		default:
		}
		_ = m.app.GetTiposConhecidos()
		// Início normal (apos 0): nenhuma resposta fala de atualização.
		for _, err := range []error{
			m.app.SalvarTipoPadrao("EXTR"), m.app.ExcluirTipoPadrao("EXTR"), m.app.EsquecerTipo("EXTR"),
		} {
			if err != nil && err.Error() == msgCatalogoIndisponivel {
				t.Fatalf("início normal respondeu %q", err)
			}
		}
		m.app.aoVerTipos([]string{"CERT"})
		_ = tiposAtualizacao{m.app}.Reabrir()
	}
}

// Num início normal, o catálogo publicado já tem o gravador: o binding que
// chega logo depois do Store grava. No processo novo da atualização, o
// gravador fica adiado e a resposta é a da atualização.
func TestTipos_GravadorLigadoAoPublicar(t *testing.T) {
	for _, c := range []struct {
		nome string
		apos int
		quer string
	}{
		{"inicio_normal", 0, ""},
		{"apos_atualizar", 4242, msgCatalogoIndisponivel},
	} {
		t.Run(c.nome, func(t *testing.T) {
			m := montarTipos(t, cenario{apos: c.apos})
			antes := publicarTipos
			t.Cleanup(func() { publicarTipos = antes })
			chamou := false
			var err error
			publicarTipos = func(a *App, cat *tipos.Catalogo) {
				antes(a, cat)
				chamou = true
				err = a.SalvarTipoPadrao("EXTR")
			}
			m.app.iniciarTipos()
			if !chamou {
				t.Fatal("iniciarTipos não passou por publicarTipos")
			}
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.quer {
				t.Errorf("SalvarTipoPadrao logo depois de publicar = %q, quer %q", got, c.quer)
			}
		})
	}
}

// Num início normal, o catálogo ainda nil não fala de atualização; no
// processo novo da atualização, fala.
func TestTipos_MensagemAntesDoCatalogo(t *testing.T) {
	for _, c := range []struct {
		nome string
		apos int
		quer string
	}{
		{"inicio_normal", 0, msgCatalogoCarregando},
		{"apos_atualizar", 4242, msgCatalogoIndisponivel},
	} {
		t.Run(c.nome, func(t *testing.T) {
			a := NewApp()
			a.apos = c.apos
			for nome, f := range map[string]func(string) error{
				"salvar": a.SalvarTipoPadrao, "excluir": a.ExcluirTipoPadrao, "esquecer": a.EsquecerTipo,
			} {
				if err := f("EXTR"); err == nil || err.Error() != c.quer {
					t.Errorf("%s = %v, quer %q", nome, err, c.quer)
				}
			}
		})
	}
	if strings.Contains(msgCatalogoCarregando, "atualizar") {
		t.Errorf("msgCatalogoCarregando fala de atualização: %q", msgCatalogoCarregando)
	}
}

// O erro do catálogo vai ao log sem o caminho da pasta de dados (o nome do
// usuário do Windows está nela).
func TestTipos_LogSemCaminho(t *testing.T) {
	semCaminho := func(t *testing.T, m *montagem, log string) {
		t.Helper()
		// Só as linhas do catálogo: as do watcher trazem a pasta monitorada,
		// que fica ao lado da pasta de dados no teste.
		var linhas []string
		for l := range strings.Lines(log) {
			if strings.Contains(l, "catálogo de tipos") {
				linhas = append(linhas, l)
			}
		}
		if len(linhas) == 0 {
			t.Fatalf("nenhuma linha do catálogo no log:\n%s", log)
		}
		for _, l := range linhas {
			for _, proibido := range []string{"tipos.json", "tipos-", filepath.Base(filepath.Dir(m.app.pastaDados))} {
				if strings.Contains(l, proibido) {
					t.Errorf("linha do catálogo com %q: %s", proibido, l)
				}
			}
		}
	}
	t.Run("carregar", func(t *testing.T) {
		m := montarTipos(t, cenario{})
		if err := os.Mkdir(caminhoTipos(m), 0o755); err != nil {
			t.Fatal(err)
		}
		buf := capturarSlog(t)
		m.iniciar()
		if !m.app.GetTiposConhecidos().Protegido {
			t.Fatal("catálogo não ficou protegido com tipos.json ilegível")
		}
		semCaminho(t, m, buf.String())
	})
	t.Run("operacao", func(t *testing.T) {
		m := montarTipos(t, cenario{})
		m.iniciar()
		trocarTiposPorPasta(t, m)
		buf := capturarSlog(t)
		if err := m.app.SalvarTipoPadrao("EXTR"); err == nil {
			t.Fatal("SalvarTipoPadrao com a escrita falhando = nil")
		}
		semCaminho(t, m, buf.String())
	})
	t.Run("troca", func(t *testing.T) {
		m := montarTipos(t, cenario{})
		m.iniciar()
		trocarTiposPorPasta(t, m)
		buf := capturarSlog(t)
		m.app.aoVerTipos([]string{"EXTR"})
		_ = tiposAtualizacao{m.app}.Fechar()
		if !strings.Contains(buf.String(), linhaTiposNaoGravado) {
			t.Fatalf("log sem %q; tem:\n%s", linhaTiposNaoGravado, buf.String())
		}
		semCaminho(t, m, buf.String())
	})
	t.Run("shutdown", func(t *testing.T) {
		m := montarTipos(t, cenario{})
		m.iniciar()
		trocarTiposPorPasta(t, m)
		buf := capturarSlog(t)
		m.app.aoVerTipos([]string{"EXTR"})
		m.app.shutdown(nil)
		if !strings.Contains(buf.String(), "não foi possível gravar o catálogo de tipos") {
			t.Fatalf("log sem a falha do shutdown; tem:\n%s", buf.String())
		}
		semCaminho(t, m, buf.String())
	})
}

// visaoSemente repete a forma de listarLocked: tem de dar o mesmo que a
// Listar de um catálogo só com a semente.
func TestTipos_VisaoSementeIgualListar(t *testing.T) {
	cat := tipos.NovoCatalogo(tipos.Dados{Padrao: slices.Clone(tipos.Semente)}, tipos.Opcoes{SoMemoria: true})
	t.Cleanup(func() { _ = cat.Fechar() })
	if got, quer := visaoSemente(), cat.Listar(); !reflect.DeepEqual(got, quer) {
		t.Errorf("visaoSemente() = %+v\nListar()       = %+v", got, quer)
	}
}
