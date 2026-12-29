package tipos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const atrasoTeste = 50 * time.Millisecond

// ctlGravacao controla as variáveis de pacote do gravador num teste: conta as
// escritas e faz o rename falhar (falhar 0 = nunca, -1 = sempre, N = as N
// próximas vezes). O renomear trocado consulta o contador atômico, então o
// teste muda o comportamento sem corrida com os timers do debounce.
type ctlGravacao struct {
	escritas atomic.Int64
	falhar   atomic.Int32
}

// prepararGravacao troca renomear, esperaRenomear e aoGravarTeste. Chame antes
// de criar o catálogo: a limpeza roda por último (LIFO), depois do Fechar.
func prepararGravacao(t *testing.T) *ctlGravacao {
	t.Helper()
	ctl := &ctlGravacao{}
	origR, origE, origA := renomear, esperaRenomear, aoGravarTeste
	renomear = func(velho, novo string) error {
		for {
			n := ctl.falhar.Load()
			if n == 0 {
				return os.Rename(velho, novo)
			}
			if n < 0 || ctl.falhar.CompareAndSwap(n, n-1) {
				return &os.LinkError{Op: "rename", Old: velho, New: novo, Err: errors.New("acesso negado")}
			}
		}
	}
	esperaRenomear = time.Millisecond
	aoGravarTeste = func() { ctl.escritas.Add(1) }
	t.Cleanup(func() {
		renomear, esperaRenomear, aoGravarTeste = origR, origE, origA
	})
	return ctl
}

// novoComGravador cria o catálogo com o gravador ligado num tipos.json de uma
// pasta temporária. Atraso zero nas opções vira atrasoTeste.
func novoComGravador(t *testing.T, d Dados, o Opcoes) (*Catalogo, string) {
	t.Helper()
	arq := filepath.Join(t.TempDir(), "tipos.json")
	c := novoSemGravador(t, d, o)
	c.LigarGravador(NovoGravador(arq))
	return c, arq
}

func novoSemGravador(t *testing.T, d Dados, o Opcoes) *Catalogo {
	t.Helper()
	if o.Atraso == 0 {
		o.Atraso = atrasoTeste
	}
	if o.Agora == nil {
		o.Agora = func() time.Time { return hojeTeste }
	}
	c := NovoCatalogo(d, o)
	t.Cleanup(func() { _ = c.Fechar() })
	return c
}

func esperarAte(t *testing.T, prazo time.Duration, cond func() bool) bool {
	t.Helper()
	fim := time.Now().Add(prazo)
	for time.Now().Before(fim) {
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return cond()
}

func existe(arq string) bool {
	_, err := os.Stat(arq)
	return err == nil
}

func carregarOK(t *testing.T, arq string) Dados {
	t.Helper()
	d, err := Carregar(arq)
	if err != nil {
		t.Fatalf("Carregar: %v", err)
	}
	return d
}

func temVisto(d Dados, codigo string) (Visto, bool) {
	for _, v := range d.Vistos {
		if v.Codigo == codigo {
			return v, true
		}
	}
	return Visto{}, false
}

func temporarios(t *testing.T, pasta string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(pasta, "tipos-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestGravador_ApagaTemporarios(t *testing.T) {
	pasta := t.TempDir()
	for _, n := range []string{"tipos-1.tmp", "tipos-2.tmp", "outro.tmp"} {
		if err := os.WriteFile(filepath.Join(pasta, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	NovoGravador(filepath.Join(pasta, "tipos.json"))
	if m := temporarios(t, pasta); len(m) != 0 {
		t.Errorf("sobraram %v", m)
	}
	if !existe(filepath.Join(pasta, "outro.tmp")) {
		t.Error("outro.tmp foi apagado")
	}
}

func TestRegistrar_Debounce(t *testing.T) {
	ctl := prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{})
	for _, cod := range []string{"EXTR", "PET", "INIC", "COMP"} {
		c.Registrar([]string{cod})
	}
	if !esperarAte(t, 3*atrasoTeste, func() bool { return existe(arq) }) {
		t.Fatal("o debounce não gravou")
	}
	time.Sleep(3 * atrasoTeste)
	if n := ctl.escritas.Load(); n != 1 {
		t.Errorf("escritas = %d; want 1", n)
	}
	if d := carregarOK(t, arq); len(d.Vistos) != 4 {
		t.Errorf("vistos no arquivo = %v; want os quatro", d.Vistos)
	}
}

func TestRegistrar_SemGravadorFicaEmMemoria(t *testing.T) {
	prepararGravacao(t)
	arq := filepath.Join(t.TempDir(), "tipos.json")
	c := novoSemGravador(t, Dados{Padrao: []string{}}, Opcoes{})
	c.Registrar([]string{"EXTR"})
	time.Sleep(3 * atrasoTeste)
	if existe(arq) {
		t.Fatal("gravou sem gravador")
	}
	c.LigarGravador(NovoGravador(arq))
	if !esperarAte(t, 3*atrasoTeste, func() bool { return existe(arq) }) {
		t.Fatal("LigarGravador não gravou o registro feito antes")
	}
	if _, ok := temVisto(carregarOK(t, arq), "EXTR"); !ok {
		t.Error("EXTR não chegou ao arquivo")
	}
}

func TestSalvarPadrao_GravaNaHora(t *testing.T) {
	ctl := prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{"COMP"}}, Opcoes{})
	c.Registrar([]string{"PET"})
	if err := c.SalvarPadrao("  extr2 "); err != nil {
		t.Fatalf("SalvarPadrao: %v", err)
	}
	d := carregarOK(t, arq)
	if !slices.Contains(d.Padrao, "EXTR") {
		t.Errorf("padrao no arquivo = %v; want com EXTR", d.Padrao)
	}
	if _, ok := temVisto(d, "PET"); !ok {
		t.Error("o Registrar pendente não foi na mesma escrita")
	}
	time.Sleep(3 * atrasoTeste)
	if n := ctl.escritas.Load(); n != 1 {
		t.Errorf("escritas = %d; want 1 (o salvar cancela o debounce)", n)
	}
}

func TestSalvarPadrao_JaNaLista(t *testing.T) {
	ctl := prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{"COMP"}}, Opcoes{})
	if err := c.SalvarPadrao("comp"); err != nil {
		t.Fatalf("SalvarPadrao: %v", err)
	}
	if n := ctl.escritas.Load(); n != 0 || existe(arq) {
		t.Errorf("escritas = %d; want 0", n)
	}
}

func TestSalvarPadrao_Invalido(t *testing.T) {
	ctl := prepararGravacao(t)
	c, _ := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{})
	for _, cod := range []string{"123", strings.Repeat("A", 256)} {
		if err := c.SalvarPadrao(cod); !errors.Is(err, ErrCodigoInvalido) {
			t.Errorf("SalvarPadrao(%.10q...) = %v; want ErrCodigoInvalido", cod, err)
		}
	}
	if n := ctl.escritas.Load(); n != 0 {
		t.Errorf("escritas = %d; want 0", n)
	}
}

func TestSalvarPadrao_Cheio(t *testing.T) {
	ctl := prepararGravacao(t)
	var padrao []string
	for i := range MaxPadrao {
		padrao = append(padrao, codigoTeste("P", i))
	}
	c, _ := novoComGravador(t, Dados{Padrao: padrao}, Opcoes{})
	if err := c.SalvarPadrao("EXTR"); !errors.Is(err, ErrPadraoCheio) {
		t.Fatalf("SalvarPadrao = %v; want ErrPadraoCheio", err)
	}
	if _, ok := acharTipo(c.Listar(), "EXTR"); ok {
		t.Error("EXTR entrou na lista cheia")
	}
	if n := ctl.escritas.Load(); n != 0 {
		t.Errorf("escritas = %d; want 0", n)
	}
}

func TestExcluirPadrao_MantemVisto(t *testing.T) {
	ctl := prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{
		Padrao: []string{"COMP", "PET"},
		Vistos: []Visto{{Codigo: "COMP", Vezes: 3, VistoEm: "2026-12-01"}},
	}, Opcoes{})
	if err := c.ExcluirPadrao("COMP"); err != nil {
		t.Fatalf("ExcluirPadrao: %v", err)
	}
	tp, ok := acharTipo(c.Listar(), "COMP")
	if !ok || tp.Padrao || tp.Vezes != 3 {
		t.Errorf("COMP = %+v, %v; want visto fora da lista padrão com 3 vezes", tp, ok)
	}
	d := carregarOK(t, arq)
	if !slices.Equal(d.Padrao, []string{"PET"}) {
		t.Errorf("padrao no arquivo = %v; want [PET]", d.Padrao)
	}
	if _, ok := temVisto(d, "COMP"); !ok {
		t.Error("o visto COMP sumiu do arquivo")
	}
	if err := c.ExcluirPadrao("XYZ"); err != nil {
		t.Errorf("ExcluirPadrao fora da lista = %v; want nil", err)
	}
	if n := ctl.escritas.Load(); n != 1 {
		t.Errorf("escritas = %d; want 1", n)
	}
}

func TestExcluirPadrao_SementeNaoVolta(t *testing.T) {
	prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: slices.Clone(Semente)}, Opcoes{})
	for _, cod := range Semente {
		if err := c.ExcluirPadrao(cod); err != nil {
			t.Fatalf("ExcluirPadrao(%s): %v", cod, err)
		}
	}
	if err := c.Fechar(); err != nil {
		t.Fatal(err)
	}
	d := carregarOK(t, arq)
	if d.Padrao == nil || len(d.Padrao) != 0 {
		t.Errorf("padrao recarregado = %#v; want vazio, sem a semente", d.Padrao)
	}
	if v := NovoCatalogo(d, Opcoes{}).Listar(); len(v.Tipos) != 0 {
		t.Errorf("Listar depois de reabrir = %v; want vazio", codigosDe(v))
	}
}

func TestEsquecer_SoVistos(t *testing.T) {
	ctl := prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{
		Padrao: []string{"COMP"},
		Vistos: []Visto{
			{Codigo: "COMP", Vezes: 5, VistoEm: "2026-12-01"},
			{Codigo: "EXTR", Vezes: 2, VistoEm: "2026-12-01"},
		},
	}, Opcoes{})
	if err := c.Esquecer("COMP"); err != nil {
		t.Fatalf("Esquecer(COMP): %v", err)
	}
	if tp, ok := acharTipo(c.Listar(), "COMP"); !ok || !tp.Padrao || tp.Vezes != 0 {
		t.Errorf("COMP = %+v, %v; want na lista padrão com 0 vezes", tp, ok)
	}
	if err := c.Esquecer("extr"); err != nil {
		t.Fatalf("Esquecer(extr): %v", err)
	}
	if _, ok := acharTipo(c.Listar(), "EXTR"); ok {
		t.Error("EXTR continua no Listar")
	}
	if _, ok := temVisto(carregarOK(t, arq), "EXTR"); ok {
		t.Error("EXTR continua no arquivo")
	}
	if err := c.Esquecer("INIC"); err != nil {
		t.Errorf("Esquecer fora dos vistos = %v; want nil", err)
	}
	if n := ctl.escritas.Load(); n != 2 {
		t.Errorf("escritas = %d; want 2", n)
	}
	if !c.Registrar([]string{"EXTR"}) {
		t.Error("Registrar do esquecido devolveu novo = false")
	}
	if tp, _ := acharTipo(c.Listar(), "EXTR"); tp.Vezes != 1 {
		t.Errorf("EXTR depois de voltar = %+v; want 1 vez", tp)
	}
}

func TestOperacoes_Protegido(t *testing.T) {
	prepararGravacao(t)
	arq := gravarArquivo(t, `{"versao":2,"padrao":["COMP"],"tipos":[]}`)
	antes, _ := os.ReadFile(arq)
	d, err := Carregar(arq)
	if !errors.Is(err, ErrVersaoNova) {
		t.Fatalf("Carregar = %v; want ErrVersaoNova", err)
	}
	c := novoSemGravador(t, d, Opcoes{Protegido: true})
	c.LigarGravador(NovoGravador(arq))
	ops := map[string]func() error{
		"SalvarPadrao":  func() error { return c.SalvarPadrao("EXTR") },
		"ExcluirPadrao": func() error { return c.ExcluirPadrao("COMP") },
		"Esquecer":      func() error { return c.Esquecer("COMP") },
	}
	for nome, op := range ops {
		if err := op(); !errors.Is(err, ErrProtegido) {
			t.Errorf("%s = %v; want ErrProtegido", nome, err)
		}
	}
	c.Registrar([]string{"EXTR"})
	time.Sleep(3 * atrasoTeste)
	if err := c.Fechar(); err != nil {
		t.Errorf("Fechar = %v", err)
	}
	if depois, _ := os.ReadFile(arq); !bytes.Equal(antes, depois) {
		t.Errorf("o arquivo protegido mudou: %s", depois)
	}
}

func TestOperacoes_SemGravador(t *testing.T) {
	prepararGravacao(t)
	conferir := func(t *testing.T, c *Catalogo) {
		t.Helper()
		ops := map[string]func() error{
			"SalvarPadrao":  func() error { return c.SalvarPadrao("EXTR") },
			"ExcluirPadrao": func() error { return c.ExcluirPadrao("COMP") },
			"Esquecer":      func() error { return c.Esquecer("COMP") },
		}
		for nome, op := range ops {
			if err := op(); !errors.Is(err, ErrSemGravador) {
				t.Errorf("%s = %v; want ErrSemGravador", nome, err)
			}
		}
		if err := c.SalvarPadrao("123"); !errors.Is(err, ErrCodigoInvalido) {
			t.Errorf("SalvarPadrao(123) = %v; want ErrCodigoInvalido", err)
		}
	}
	d := Dados{Padrao: []string{"COMP"}, Vistos: []Visto{{Codigo: "COMP", Vezes: 1, VistoEm: "2026-12-01"}}}
	t.Run("antes de ligar", func(t *testing.T) {
		conferir(t, novoSemGravador(t, d, Opcoes{}))
	})
	t.Run("depois de fechar", func(t *testing.T) {
		c, _ := novoComGravador(t, d, Opcoes{})
		if err := c.Fechar(); err != nil {
			t.Fatal(err)
		}
		conferir(t, c)
	})
}

func TestOperacoes_SoMemoria(t *testing.T) {
	ctl := prepararGravacao(t)
	pasta := t.TempDir()
	c := novoSemGravador(t, Dados{
		Padrao: []string{"COMP"},
		Vistos: []Visto{{Codigo: "INIC", Vezes: 1, VistoEm: "2026-12-01"}},
	}, Opcoes{SoMemoria: true})
	c.LigarGravador(NovoGravador(filepath.Join(pasta, "tipos.json")))
	if err := c.SalvarPadrao("EXTR"); err != nil {
		t.Errorf("SalvarPadrao = %v", err)
	}
	if err := c.ExcluirPadrao("COMP"); err != nil {
		t.Errorf("ExcluirPadrao = %v", err)
	}
	if err := c.Esquecer("INIC"); err != nil {
		t.Errorf("Esquecer = %v", err)
	}
	c.Registrar([]string{"PET"})
	v := c.Listar()
	if tp, ok := acharTipo(v, "EXTR"); !ok || !tp.Padrao {
		t.Errorf("EXTR = %+v, %v; want na lista padrão", tp, ok)
	}
	if tp, ok := acharTipo(v, "COMP"); ok {
		t.Errorf("COMP = %+v; want fora", tp)
	}
	if _, ok := acharTipo(v, "INIC"); ok {
		t.Error("INIC continua")
	}
	time.Sleep(3 * atrasoTeste)
	if err := c.Fechar(); err != nil {
		t.Errorf("Fechar = %v", err)
	}
	if ents, _ := os.ReadDir(pasta); len(ents) != 0 || ctl.escritas.Load() != 0 {
		t.Errorf("gravou em modo só memória: %v", ents)
	}
}

func TestGravador_RenameFalha(t *testing.T) {
	ctl := prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{Atraso: time.Minute})
	if err := c.SalvarPadrao("PET"); err != nil {
		t.Fatal(err)
	}
	antes, _ := os.ReadFile(arq)
	ctl.falhar.Store(-1)
	if err := c.SalvarPadrao("EXTR"); err == nil {
		t.Fatal("SalvarPadrao com rename falhando devolveu nil")
	}
	if _, ok := acharTipo(c.Listar(), "EXTR"); ok {
		t.Error("EXTR ficou no Listar depois da falha")
	}
	if depois, _ := os.ReadFile(arq); !bytes.Equal(antes, depois) {
		t.Errorf("o arquivo mudou: %s", depois)
	}
	if m := temporarios(t, filepath.Dir(arq)); len(m) != 0 {
		t.Errorf("sobraram temporários: %v", m)
	}
	ctl.falhar.Store(1)
	if err := c.SalvarPadrao("EXTR"); err != nil {
		t.Fatalf("SalvarPadrao com uma falha só = %v; want nil (nova tentativa)", err)
	}
	if d := carregarOK(t, arq); !slices.Contains(d.Padrao, "EXTR") {
		t.Errorf("padrao = %v; want com EXTR", d.Padrao)
	}
}

func TestEsquecer_FalhaDevolveVisto(t *testing.T) {
	ctl := prepararGravacao(t)
	c, _ := novoComGravador(t, Dados{
		Padrao: []string{},
		Vistos: []Visto{{Codigo: "EXTR", Vezes: 4, VistoEm: "2026-12-01"}},
	}, Opcoes{Atraso: time.Minute})
	ctl.falhar.Store(-1)
	if err := c.Esquecer("EXTR"); err == nil {
		t.Fatal("Esquecer com rename falhando devolveu nil")
	}
	tp, ok := acharTipo(c.Listar(), "EXTR")
	if !ok || tp.Vezes != 4 || tp.VistoEm != "2026-12-01" {
		t.Errorf("EXTR = %+v, %v; want 4 vezes em 2026-12-01", tp, ok)
	}
	ctl.falhar.Store(0)
}

func TestFalha_ReagendaDebounce(t *testing.T) {
	ctl := prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{})
	c.Registrar([]string{"PET"})
	ctl.falhar.Store(-1)
	if err := c.SalvarPadrao("EXTR"); err == nil {
		t.Fatal("SalvarPadrao com rename falhando devolveu nil")
	}
	ctl.falhar.Store(0)
	if !esperarAte(t, 3*atrasoTeste, func() bool { return existe(arq) }) {
		t.Fatal("a falha não reagendou o debounce")
	}
	d := carregarOK(t, arq)
	if _, ok := temVisto(d, "PET"); !ok {
		t.Error("PET não chegou ao arquivo")
	}
	if slices.Contains(d.Padrao, "EXTR") {
		t.Error("EXTR desfeito chegou ao arquivo")
	}
}

// guardaLog é um handler de slog que guarda as linhas, com os atributos.
type guardaLog struct {
	mu     sync.Mutex
	linhas []string
	niveis []slog.Level
}

func (g *guardaLog) Enabled(context.Context, slog.Level) bool { return true }
func (g *guardaLog) WithAttrs([]slog.Attr) slog.Handler       { return g }
func (g *guardaLog) WithGroup(string) slog.Handler            { return g }
func (g *guardaLog) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value.Any())
		return true
	})
	g.mu.Lock()
	g.linhas = append(g.linhas, b.String())
	g.niveis = append(g.niveis, r.Level)
	g.mu.Unlock()
	return nil
}

func (g *guardaLog) avisos() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for i, l := range g.linhas {
		if g.niveis[i] == slog.LevelWarn {
			out = append(out, l)
		}
	}
	return out
}

func capturarLog(t *testing.T) *guardaLog {
	t.Helper()
	velho, w, f := slog.Default(), log.Writer(), log.Flags()
	g := &guardaLog{}
	slog.SetDefault(slog.New(g))
	t.Cleanup(func() {
		slog.SetDefault(velho)
		log.SetOutput(w)
		log.SetFlags(f)
	})
	return g
}

func TestRegistrar_FalhaSoNoLog(t *testing.T) {
	ctl := prepararGravacao(t)
	g := capturarLog(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{})
	ctl.falhar.Store(-1)
	c.Registrar([]string{"EXTR"})
	if !esperarAte(t, 5*atrasoTeste, func() bool { return len(g.avisos()) > 0 }) {
		t.Fatal("a falha do debounce não foi ao log")
	}
	pasta := filepath.Dir(arq)
	for _, l := range g.avisos() {
		if strings.Contains(l, pasta) || strings.Contains(l, filepath.ToSlash(pasta)) {
			t.Errorf("a linha do log tem o caminho: %s", l)
		}
	}
	if !c.Registrar([]string{"PET"}) {
		t.Error("o catálogo travou depois da falha")
	}
	ctl.falhar.Store(0)
}

func TestFechar(t *testing.T) {
	t.Run("com gravador", func(t *testing.T) {
		ctl := prepararGravacao(t)
		c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{Atraso: time.Minute})
		c.Registrar([]string{"EXTR"})
		if err := c.Fechar(); err != nil {
			t.Fatalf("Fechar: %v", err)
		}
		if _, ok := temVisto(carregarOK(t, arq), "EXTR"); !ok {
			t.Fatal("Fechar não gravou o pendente")
		}
		c.Registrar([]string{"PET"})
		if err := c.SalvarPadrao("INIC"); !errors.Is(err, ErrSemGravador) {
			t.Errorf("SalvarPadrao depois de Fechar = %v; want ErrSemGravador", err)
		}
		n := ctl.escritas.Load()
		if err := c.Fechar(); err != nil {
			t.Errorf("segundo Fechar = %v; want nil", err)
		}
		if ctl.escritas.Load() != n {
			t.Error("o segundo Fechar gravou")
		}
		if _, ok := temVisto(carregarOK(t, arq), "PET"); ok {
			t.Error("Registrar com o catálogo fechado gravou")
		}
		if err := c.Reabrir(); err != nil {
			t.Fatalf("Reabrir: %v", err)
		}
		if err := c.SalvarPadrao("INIC"); err != nil {
			t.Errorf("SalvarPadrao depois de Reabrir = %v", err)
		}
		if _, ok := temVisto(carregarOK(t, arq), "PET"); !ok {
			t.Error("o Registrar feito com o catálogo fechado não foi gravado depois de Reabrir")
		}
	})
	t.Run("reabrir grava pelo debounce", func(t *testing.T) {
		prepararGravacao(t)
		c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{})
		if err := c.Fechar(); err != nil {
			t.Fatal(err)
		}
		c.Registrar([]string{"PET"})
		time.Sleep(3 * atrasoTeste)
		if existe(arq) {
			t.Fatal("gravou com o catálogo fechado")
		}
		if err := c.Reabrir(); err != nil {
			t.Fatal(err)
		}
		if !esperarAte(t, 3*atrasoTeste, func() bool { return existe(arq) }) {
			t.Fatal("Reabrir não gravou o pendente")
		}
	})
	t.Run("sem gravador", func(t *testing.T) {
		prepararGravacao(t)
		arq := filepath.Join(t.TempDir(), "tipos.json")
		c := novoSemGravador(t, Dados{Padrao: []string{}}, Opcoes{})
		c.Registrar([]string{"EXTR"})
		if err := c.Fechar(); err != nil {
			t.Errorf("Fechar sem gravador = %v; want nil", err)
		}
		if err := c.SalvarPadrao("PET"); !errors.Is(err, ErrSemGravador) {
			t.Errorf("SalvarPadrao = %v; want ErrSemGravador", err)
		}
		c.LigarGravador(NovoGravador(arq))
		time.Sleep(3 * atrasoTeste)
		if existe(arq) {
			t.Fatal("LigarGravador com o catálogo fechado gravou")
		}
		if err := c.Reabrir(); err != nil {
			t.Fatal(err)
		}
		if !esperarAte(t, 3*atrasoTeste, func() bool { return existe(arq) }) {
			t.Error("Reabrir não gravou o registro pendente")
		}
	})
}

func TestGravador_CriaPasta(t *testing.T) {
	prepararGravacao(t)
	arq := filepath.Join(t.TempDir(), "sub", "pasta", "tipos.json")
	c := novoSemGravador(t, Dados{Padrao: []string{}}, Opcoes{})
	c.LigarGravador(NovoGravador(arq))
	if err := c.SalvarPadrao("EXTR"); err != nil {
		t.Fatalf("SalvarPadrao: %v", err)
	}
	if !existe(arq) {
		t.Error("o arquivo não foi criado")
	}
}

func TestGravador_SemBOM(t *testing.T) {
	prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{})
	if err := c.SalvarPadrao("EXTR"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(arq)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(b, []byte("\xEF\xBB\xBF")) {
		t.Error("o arquivo começa com BOM")
	}
	if !bytes.Contains(b, []byte(`"versao": 1`)) {
		t.Errorf("sem \"versao\": 1 indentado: %s", b)
	}
}
