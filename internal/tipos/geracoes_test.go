package tipos

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// prazoTeste é o limite de espera por algo que tem de acontecer; prazoCurto,
// o de "ainda não voltou".
const (
	prazoTeste = 5 * time.Second
	prazoCurto = 100 * time.Millisecond
)

// portaoEscrita troca antesDaEscrita: toda chamada avisa a geração em chegou;
// as n primeiras esperam, cada uma, o seu soltar.
type portaoEscrita struct {
	mu       sync.Mutex
	chamadas int
	chegou   chan uint64
	soltar   []chan struct{}
	soltas   []sync.Once
}

// segurarEscritas liga o portão. Chame depois de criar o catálogo: a limpeza
// solta as escritas presas antes do Fechar da limpeza do catálogo.
func segurarEscritas(t *testing.T, n int) *portaoEscrita {
	t.Helper()
	p := &portaoEscrita{
		chegou: make(chan uint64, 256),
		soltar: make([]chan struct{}, n),
		soltas: make([]sync.Once, n),
	}
	for i := range p.soltar {
		p.soltar[i] = make(chan struct{})
	}
	orig := antesDaEscrita
	antesDaEscrita = func(ger uint64) {
		p.mu.Lock()
		i := p.chamadas
		p.chamadas++
		p.mu.Unlock()
		select {
		case p.chegou <- ger:
		default:
		}
		if i < n {
			<-p.soltar[i]
		}
	}
	t.Cleanup(func() {
		for i := range p.soltar {
			p.liberar(i)
		}
		antesDaEscrita = orig
	})
	return p
}

func (p *portaoEscrita) liberar(i int) {
	p.soltas[i].Do(func() { close(p.soltar[i]) })
}

func (p *portaoEscrita) esperarChegada(t *testing.T) uint64 {
	t.Helper()
	select {
	case g := <-p.chegou:
		return g
	case <-time.After(prazoTeste):
		t.Fatal("a escrita não chegou ao antesDaEscrita")
		return 0
	}
}

// renamePreso faz a primeira chamada de renomear depois de ligado avisar em
// chegou e esperar soltar. Com falhar, ela falha, e a nova tentativa da mesma
// escrita também; sem falhar, segue o renomear de antes. As outras chamadas
// seguem o renomear de antes.
type renamePreso struct {
	chegou chan struct{}
	soltar chan struct{}
	uma    sync.Once
}

func prenderRename(t *testing.T, falhar bool) *renamePreso {
	t.Helper()
	r := &renamePreso{chegou: make(chan struct{}), soltar: make(chan struct{})}
	base := renomear
	var n atomic.Int32
	renomear = func(velho, novo string) error {
		switch n.Add(1) {
		case 1:
			close(r.chegou)
			<-r.soltar
			if falhar {
				return errors.New("acesso negado")
			}
		case 2:
			if falhar {
				return errors.New("acesso negado")
			}
		}
		return base(velho, novo)
	}
	t.Cleanup(func() {
		r.liberar()
		renomear = base
	})
	return r
}

func (r *renamePreso) liberar() { r.uma.Do(func() { close(r.soltar) }) }

func (r *renamePreso) esperarChegada(t *testing.T) {
	t.Helper()
	select {
	case <-r.chegou:
	case <-time.After(prazoTeste):
		t.Fatal("a escrita não chegou ao rename")
	}
}

func emGoroutine(f func() error) chan error {
	ch := make(chan error, 1)
	go func() { ch <- f() }()
	return ch
}

func receber(t *testing.T, ch chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(prazoTeste):
		t.Fatal("a operação não voltou")
		return nil
	}
}

func naoVoltou(t *testing.T, ch chan error, oque string) {
	t.Helper()
	select {
	case err := <-ch:
		t.Fatalf("%s voltou antes da hora (%v)", oque, err)
	case <-time.After(prazoCurto):
	}
}

// opCaso descreve uma operação imediata para os testes em tabela.
type opCaso struct {
	nome string
	// dados prepara o catálogo de modo que a operação mude cada código.
	dados func(cods ...string) Dados
	fazer func(c *Catalogo, cod string) error
	// feito diz se o efeito da operação está na memória; noArquivo, no disco.
	feito     func(v Visao, cod string) bool
	noArquivo func(d Dados, cod string) bool
}

var opCasos = []opCaso{
	{
		nome:  "SalvarPadrao",
		dados: func(...string) Dados { return Dados{Padrao: []string{}} },
		fazer: (*Catalogo).SalvarPadrao,
		feito: func(v Visao, cod string) bool {
			tp, ok := acharTipo(v, cod)
			return ok && tp.Padrao
		},
		noArquivo: func(d Dados, cod string) bool { return slices.Contains(d.Padrao, cod) },
	},
	{
		nome:  "ExcluirPadrao",
		dados: func(cods ...string) Dados { return Dados{Padrao: slices.Clone(cods)} },
		fazer: (*Catalogo).ExcluirPadrao,
		feito: func(v Visao, cod string) bool {
			tp, ok := acharTipo(v, cod)
			return !ok || !tp.Padrao
		},
		noArquivo: func(d Dados, cod string) bool { return !slices.Contains(d.Padrao, cod) },
	},
	{
		nome: "Esquecer",
		dados: func(cods ...string) Dados {
			d := Dados{Padrao: []string{}}
			for _, c := range cods {
				d.Vistos = append(d.Vistos, Visto{Codigo: c, Vezes: 3, VistoEm: "2026-12-01"})
			}
			return d
		},
		fazer: (*Catalogo).Esquecer,
		feito: func(v Visao, cod string) bool {
			_, ok := acharTipo(v, cod)
			return !ok
		},
		noArquivo: func(d Dados, cod string) bool {
			_, ok := temVisto(d, cod)
			return !ok
		},
	},
}

func opPorNome(t *testing.T, nome string) opCaso {
	t.Helper()
	for _, o := range opCasos {
		if o.nome == nome {
			return o
		}
	}
	t.Fatalf("operação %s não existe", nome)
	return opCaso{}
}

// conferirDesfeito confere que a mudança de cod foi desfeita; no esquecer, que
// o visto voltou com as vezes e a data de antes.
func conferirDesfeito(t *testing.T, op opCaso, v Visao, cod string) {
	t.Helper()
	if op.feito(v, cod) {
		t.Errorf("%s(%s) não foi desfeito: %v", op.nome, cod, v.Tipos)
		return
	}
	if op.nome == "Esquecer" {
		if tp, _ := acharTipo(v, cod); tp.Vezes != 3 || tp.VistoEm != "2026-12-01" {
			t.Errorf("%s voltou como %+v; want 3 vezes em 2026-12-01", cod, tp)
		}
	}
}

func TestTipos_RegistrarEListarNaoEsperamDisco(t *testing.T) {
	prepararGravacao(t)
	c, _ := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{Atraso: time.Minute})
	r := prenderRename(t, false)
	salvar := emGoroutine(func() error { return c.SalvarPadrao("EXTR") })
	r.esperarChegada(t)

	feito := make(chan struct{})
	go func() {
		c.Registrar([]string{"PET"})
		_ = c.Listar()
		close(feito)
	}()
	select {
	case <-feito:
	case <-time.After(prazoCurto):
		t.Error("Registrar e Listar esperaram a escrita presa no disco")
	}
	r.liberar()
	if err := receber(t, salvar); err != nil {
		t.Fatalf("SalvarPadrao = %v; want nil", err)
	}
	<-feito
}

func TestTipos_CopiaVelhaNaoSobrescreve(t *testing.T) {
	ctl := prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{Atraso: time.Minute})
	p := segurarEscritas(t, 1)
	aaa := emGoroutine(func() error { return c.SalvarPadrao("AAA") })
	p.esperarChegada(t)
	if err := c.SalvarPadrao("BBB"); err != nil {
		t.Fatalf("SalvarPadrao(BBB) = %v", err)
	}
	p.liberar(0)
	if err := receber(t, aaa); err != nil {
		t.Fatalf("SalvarPadrao(AAA) = %v", err)
	}
	d := carregarOK(t, arq)
	if !slices.Contains(d.Padrao, "AAA") || !slices.Contains(d.Padrao, "BBB") {
		t.Errorf("padrao = %v; want com AAA e BBB (a cópia velha sobrescreveu)", d.Padrao)
	}
	if n := ctl.escritas.Load(); n != 1 {
		t.Errorf("escritas = %d; want 1 (a cópia velha devia ser descartada)", n)
	}
}

func TestTipos_CopiaDescartadaEsperaAGravacaoQueACobriu(t *testing.T) {
	for _, op := range opCasos {
		t.Run(op.nome, func(t *testing.T) {
			t.Run("gravação boa", func(t *testing.T) {
				ctl := prepararGravacao(t)
				c, arq := novoComGravador(t, op.dados("AAA", "BBB"), Opcoes{Atraso: time.Minute})
				p := segurarEscritas(t, 1)
				x := emGoroutine(func() error { return op.fazer(c, "AAA") })
				p.esperarChegada(t)
				if err := op.fazer(c, "BBB"); err != nil {
					t.Fatalf("segunda operação = %v; want nil", err)
				}
				naoVoltou(t, x, "a primeira operação, presa,")
				p.liberar(0)
				if err := receber(t, x); err != nil {
					t.Fatalf("primeira operação = %v; want nil", err)
				}
				d := carregarOK(t, arq)
				for _, cod := range []string{"AAA", "BBB"} {
					if !op.noArquivo(d, cod) {
						t.Errorf("%s(%s) não está no arquivo: %+v", op.nome, cod, d)
					}
				}
				if n := ctl.escritas.Load(); n != 1 {
					t.Errorf("escritas = %d; want 1", n)
				}
			})
			t.Run("gravação mais nova falha", func(t *testing.T) {
				ctl := prepararGravacao(t)
				c, _ := novoComGravador(t, op.dados("AAA", "BBB"), Opcoes{Atraso: time.Minute})
				p := segurarEscritas(t, 1)
				x := emGoroutine(func() error { return op.fazer(c, "AAA") })
				p.esperarChegada(t)
				ctl.falhar.Store(2)
				if err := op.fazer(c, "BBB"); err == nil {
					t.Fatal("segunda operação com rename falhando devolveu nil")
				}
				p.liberar(0)
				if err := receber(t, x); err == nil {
					t.Fatal("primeira operação devolveu nil; a gravação que a cobriu falhou")
				}
				v := c.Listar()
				conferirDesfeito(t, op, v, "AAA")
				conferirDesfeito(t, op, v, "BBB")
			})
			t.Run("cadeia de 3, a do meio descartada", func(t *testing.T) {
				ctl := prepararGravacao(t)
				c, arq := novoComGravador(t, op.dados("AAA", "BBB", "CCC"), Opcoes{Atraso: time.Minute})
				p := segurarEscritas(t, 2)
				g1 := emGoroutine(func() error { return op.fazer(c, "AAA") })
				p.esperarChegada(t)
				g2 := emGoroutine(func() error { return op.fazer(c, "BBB") })
				p.esperarChegada(t)
				if err := op.fazer(c, "CCC"); err != nil {
					t.Fatalf("terceira operação = %v; want nil", err)
				}
				p.liberar(0)
				p.liberar(1)
				for i, ch := range []chan error{g1, g2} {
					if err := receber(t, ch); err != nil {
						t.Errorf("operação %d = %v; want nil", i+1, err)
					}
				}
				d := carregarOK(t, arq)
				for _, cod := range []string{"AAA", "BBB", "CCC"} {
					if !op.noArquivo(d, cod) {
						t.Errorf("%s(%s) não está no arquivo: %+v", op.nome, cod, d)
					}
				}
				if n := ctl.escritas.Load(); n != 1 {
					t.Errorf("escritas = %d; want 1", n)
				}
			})
			t.Run("cadeia de 3, g1 descartada, g2 falha, g3 grava", func(t *testing.T) {
				ctl := prepararGravacao(t)
				c, arq := novoComGravador(t, op.dados("AAA", "BBB", "CCC"), Opcoes{Atraso: time.Minute})
				p := segurarEscritas(t, 1)
				g1 := emGoroutine(func() error { return op.fazer(c, "AAA") })
				p.esperarChegada(t)
				ctl.falhar.Store(2)
				if err := op.fazer(c, "BBB"); err == nil {
					t.Fatal("g2 com rename falhando devolveu nil")
				}
				if err := op.fazer(c, "CCC"); err != nil {
					t.Fatalf("g3 = %v; want nil", err)
				}
				if !op.noArquivo(carregarOK(t, arq), "CCC") {
					t.Errorf("o efeito de g3 não está no arquivo")
				}
				p.liberar(0)
				if err := receber(t, g1); err == nil {
					t.Fatal("g1 devolveu nil; want o erro de g2, a primeira gravação que a cobriu")
				}
				v := c.Listar()
				conferirDesfeito(t, op, v, "AAA")
				conferirDesfeito(t, op, v, "BBB")
				if !op.feito(v, "CCC") {
					t.Errorf("g3 foi desfeito: %v", v.Tipos)
				}
				// O que ficou pendente vai ao disco no Fechar: o arquivo passa a
				// bater com a memória.
				if err := c.Fechar(); err != nil {
					t.Fatalf("Fechar = %v", err)
				}
				d := carregarOK(t, arq)
				if op.noArquivo(d, "AAA") || op.noArquivo(d, "BBB") || !op.noArquivo(d, "CCC") {
					t.Errorf("arquivo depois do Fechar = %+v; want só o efeito de g3", d)
				}
			})
		})
	}
}

func TestTipos_DesfazerPorCodigo(t *testing.T) {
	for _, nome := range []string{"SalvarPadrao", "ExcluirPadrao"} {
		op := opPorNome(t, nome)
		t.Run("dois "+nome+" na mesma gravação que falha", func(t *testing.T) {
			ctl := prepararGravacao(t)
			c, _ := novoComGravador(t, op.dados("AAA", "BBB"), Opcoes{Atraso: time.Minute})
			p := segurarEscritas(t, 1)
			x := emGoroutine(func() error { return op.fazer(c, "AAA") })
			p.esperarChegada(t)
			ctl.falhar.Store(2)
			if err := op.fazer(c, "BBB"); err == nil {
				t.Fatal("a operação que gravou com falha devolveu nil")
			}
			p.liberar(0)
			if err := receber(t, x); err == nil {
				t.Fatal("a operação coberta pela gravação que falhou devolveu nil")
			}
			v := c.Listar()
			conferirDesfeito(t, op, v, "AAA")
			conferirDesfeito(t, op, v, "BBB")
		})
	}

	t.Run("excluir e salvar no meio de um salvar que falha", func(t *testing.T) {
		prepararGravacao(t)
		c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{Atraso: time.Minute})
		r := prenderRename(t, true)
		p := segurarEscritas(t, 0)
		s1 := emGoroutine(func() error { return c.SalvarPadrao("EXTR") })
		p.esperarChegada(t)
		r.esperarChegada(t)
		ex := emGoroutine(func() error { return c.ExcluirPadrao("EXTR") })
		p.esperarChegada(t)
		s2 := emGoroutine(func() error { return c.SalvarPadrao("EXTR") })
		p.esperarChegada(t)
		r.liberar()
		if err := receber(t, s1); err == nil {
			t.Fatal("o salvar da escrita que falhou devolveu nil")
		}
		if err := receber(t, ex); err != nil {
			t.Errorf("ExcluirPadrao = %v; want nil", err)
		}
		if err := receber(t, s2); err != nil {
			t.Errorf("segundo SalvarPadrao = %v; want nil", err)
		}
		if tp, ok := acharTipo(c.Listar(), "EXTR"); !ok || !tp.Padrao {
			t.Errorf("EXTR saiu da lista padrão; o último salvar gravou bem")
		}
		if d := carregarOK(t, arq); !slices.Contains(d.Padrao, "EXTR") {
			t.Errorf("padrao no arquivo = %v; want com EXTR", d.Padrao)
		}
	})
}

func TestTipos_EsquecerFalhaComRegistrarNoMeio(t *testing.T) {
	dados := func() Dados {
		return Dados{Padrao: []string{}, Vistos: []Visto{{Codigo: "EXTR", Vezes: 7, VistoEm: "2026-12-01"}}}
	}
	t.Run("registrar no meio", func(t *testing.T) {
		prepararGravacao(t)
		c, _ := novoComGravador(t, dados(), Opcoes{Atraso: time.Minute})
		r := prenderRename(t, true)
		esq := emGoroutine(func() error { return c.Esquecer("EXTR") })
		r.esperarChegada(t)
		c.Registrar([]string{"EXTR"})
		r.liberar()
		if err := receber(t, esq); err == nil {
			t.Fatal("Esquecer com a escrita falhando devolveu nil")
		}
		tp, ok := acharTipo(c.Listar(), "EXTR")
		if !ok || tp.Vezes != 1 || tp.VistoEm != "2026-12-29" {
			t.Errorf("EXTR = %+v, %v; want 1 vez em 2026-12-29 (o registro do meio), não 7", tp, ok)
		}
	})
	t.Run("registrar e esquecer no meio", func(t *testing.T) {
		prepararGravacao(t)
		c, arq := novoComGravador(t, dados(), Opcoes{Atraso: time.Minute})
		r := prenderRename(t, true)
		p := segurarEscritas(t, 0)
		esq1 := emGoroutine(func() error { return c.Esquecer("EXTR") })
		p.esperarChegada(t)
		r.esperarChegada(t)
		c.Registrar([]string{"EXTR"})
		esq2 := emGoroutine(func() error { return c.Esquecer("EXTR") })
		p.esperarChegada(t)
		r.liberar()
		if err := receber(t, esq1); err == nil {
			t.Fatal("o Esquecer da escrita que falhou devolveu nil")
		}
		if err := receber(t, esq2); err != nil {
			t.Fatalf("segundo Esquecer = %v; want nil", err)
		}
		if tp, ok := acharTipo(c.Listar(), "EXTR"); ok {
			t.Errorf("EXTR voltou como %+v; o último esquecer gravou bem", tp)
		}
		if _, ok := temVisto(carregarOK(t, arq), "EXTR"); ok {
			t.Error("EXTR está nos vistos do arquivo")
		}
	})
}

func TestTipos_ResultadosNaoVazam(t *testing.T) {
	ctl := prepararGravacao(t)
	var d Dados
	for i := range 20 {
		d.Padrao = append(d.Padrao, codigoTeste("P", i))
		d.Vistos = append(d.Vistos, Visto{Codigo: codigoTeste("V", i), Vezes: 1, VistoEm: "2026-12-01"})
	}
	c, _ := novoComGravador(t, d, Opcoes{Atraso: time.Minute})
	ctl.falhar.Store(5)
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			switch i % 4 {
			case 0:
				_ = c.SalvarPadrao(codigoTeste("S", i))
			case 1:
				_ = c.ExcluirPadrao(codigoTeste("P", i%20))
			case 2:
				_ = c.Esquecer(codigoTeste("V", i%20))
			default:
				c.Registrar([]string{codigoTeste("R", i)})
			}
		})
	}
	wg.Wait()
	g := c.gravador
	g.escritaMu.Lock()
	g.pendMu.Lock()
	nr, np := len(g.resultados), len(g.pendentes)
	g.pendMu.Unlock()
	g.escritaMu.Unlock()
	if nr != 0 || np != 0 {
		t.Errorf("resultados = %d, pendentes = %d; want 0 e 0", nr, np)
	}
}

// TestTipos_FecharEsperaEscritaEmCurso: o Fechar não volta enquanto uma
// escrita tirada antes dele não terminou, e o que ela leva chega ao disco.
func TestTipos_FecharEsperaEscritaEmCurso(t *testing.T) {
	prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{Atraso: time.Minute})
	p := segurarEscritas(t, 1)
	salvar := emGoroutine(func() error { return c.SalvarPadrao("EXTR") })
	p.esperarChegada(t)
	fechar := emGoroutine(c.Fechar)
	naoVoltou(t, fechar, "Fechar, com uma escrita em curso,")
	p.liberar(0)
	if err := receber(t, salvar); err != nil {
		t.Fatalf("SalvarPadrao = %v; want nil", err)
	}
	if err := receber(t, fechar); err != nil {
		t.Fatalf("Fechar = %v; want nil", err)
	}
	if d := carregarOK(t, arq); !slices.Contains(d.Padrao, "EXTR") {
		t.Errorf("padrao = %v; want com EXTR", d.Padrao)
	}
	if err := c.SalvarPadrao("PET"); !errors.Is(err, ErrSemGravador) {
		t.Errorf("SalvarPadrao depois do Fechar = %v; want ErrSemGravador", err)
	}
}

// TestTipos_FecharEsperaRenamePreso: o mesmo, com a escrita presa no rename,
// já dentro de escritaMu.
func TestTipos_FecharEsperaRenamePreso(t *testing.T) {
	prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{Atraso: time.Minute})
	r := prenderRename(t, false)
	salvar := emGoroutine(func() error { return c.SalvarPadrao("EXTR") })
	r.esperarChegada(t)
	fechar := emGoroutine(c.Fechar)
	naoVoltou(t, fechar, "Fechar, com o rename preso,")
	r.liberar()
	if err := receber(t, salvar); err != nil {
		t.Fatalf("SalvarPadrao = %v; want nil", err)
	}
	if err := receber(t, fechar); err != nil {
		t.Fatalf("Fechar = %v; want nil", err)
	}
	if d := carregarOK(t, arq); !slices.Contains(d.Padrao, "EXTR") {
		t.Errorf("padrao = %v; want com EXTR", d.Padrao)
	}
}

// TestTipos_ReabrirDuranteFechar: com o Fechar esperando uma escrita em
// curso, um Reabrir deixa começar escrita nova, e o Fechar só volta depois de
// ela também terminar.
func TestTipos_ReabrirDuranteFechar(t *testing.T) {
	prepararGravacao(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{Atraso: time.Minute})
	p := segurarEscritas(t, 2)
	s1 := emGoroutine(func() error { return c.SalvarPadrao("AAA") })
	p.esperarChegada(t)
	fechar := emGoroutine(c.Fechar)
	if !esperarAte(t, prazoTeste, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.fechado
	}) {
		t.Fatal("o catálogo não fechou")
	}
	if err := c.Reabrir(); err != nil {
		t.Fatal(err)
	}
	s2 := emGoroutine(func() error { return c.SalvarPadrao("BBB") })
	p.esperarChegada(t)
	p.liberar(0)
	if err := receber(t, s1); err != nil {
		t.Fatalf("primeiro SalvarPadrao = %v; want nil", err)
	}
	naoVoltou(t, fechar, "Fechar, com a escrita começada depois do Reabrir,")
	p.liberar(1)
	if err := receber(t, s2); err != nil {
		t.Fatalf("segundo SalvarPadrao = %v; want nil", err)
	}
	if err := receber(t, fechar); err != nil {
		t.Fatalf("Fechar = %v; want nil", err)
	}
	d := carregarOK(t, arq)
	if !slices.Contains(d.Padrao, "AAA") || !slices.Contains(d.Padrao, "BBB") {
		t.Errorf("padrao = %v; want com AAA e BBB", d.Padrao)
	}
}

// TestTipos_DebounceDescartadoSemAvisoFalso: um disparo do debounce cuja cópia
// é descartada depois de uma gravação mais nova (que podou os resultados) não
// loga aviso nem deixa a memória como não gravada.
func TestTipos_DebounceDescartadoSemAvisoFalso(t *testing.T) {
	prepararGravacao(t)
	lg := capturarLog(t)
	c, arq := novoComGravador(t, Dados{Padrao: []string{}}, Opcoes{})
	p := segurarEscritas(t, 1)
	c.Registrar([]string{"PET"})
	p.esperarChegada(t) // o disparo do debounce, preso
	if err := c.SalvarPadrao("EXTR"); err != nil {
		t.Fatalf("SalvarPadrao = %v; want nil", err)
	}
	p.liberar(0)
	if !esperarAte(t, prazoTeste, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.escrevendo == 0
	}) {
		t.Fatal("o disparo do debounce não terminou")
	}
	if av := lg.avisos(); len(av) != 0 {
		t.Errorf("avisos = %v; want nenhum", av)
	}
	c.mu.Lock()
	sujo := c.sujo
	c.mu.Unlock()
	if sujo {
		t.Error("memória ficou como não gravada; a gravação mais nova a cobriu")
	}
	d := carregarOK(t, arq)
	if _, ok := temVisto(d, "PET"); !ok || !slices.Contains(d.Padrao, "EXTR") {
		t.Errorf("arquivo = %+v; want PET nos vistos e EXTR no padrão", d)
	}
}

// TestTipos_EsquecerDesfeitoRespeitaLimite: o visto devolvido pelo desfazer
// do Esquecer passa pelo corte de MaxVistos.
func TestTipos_EsquecerDesfeitoRespeitaLimite(t *testing.T) {
	prepararGravacao(t)
	d := Dados{Padrao: []string{}}
	for i := range MaxVistos {
		d.Vistos = append(d.Vistos, Visto{Codigo: codigoTeste("V", i), Vezes: 1, VistoEm: "2026-12-01"})
	}
	c, _ := novoComGravador(t, d, Opcoes{Atraso: time.Minute})
	r := prenderRename(t, true)
	esq := emGoroutine(func() error { return c.Esquecer(codigoTeste("V", 0)) })
	r.esperarChegada(t)
	c.Registrar([]string{"NOVO"})
	r.liberar()
	if err := receber(t, esq); err == nil {
		t.Fatal("Esquecer com a escrita falhando devolveu nil")
	}
	if n := len(c.Listar().Tipos); n != MaxVistos {
		t.Errorf("vistos = %d; want %d", n, MaxVistos)
	}
}
