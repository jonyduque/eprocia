package tipos

import (
	"slices"
	"sync"
	"testing"
	"time"
)

var hojeTeste = time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local)

func opcoesTeste() Opcoes {
	return Opcoes{Agora: func() time.Time { return hojeTeste }}
}

func acharTipo(v Visao, codigo string) (Tipo, bool) {
	for _, t := range v.Tipos {
		if t.Codigo == codigo {
			return t, true
		}
	}
	return Tipo{}, false
}

func codigosDe(v Visao) []string {
	var out []string
	for _, t := range v.Tipos {
		out = append(out, t.Codigo)
	}
	return out
}

func TestRegistrar_Novo(t *testing.T) {
	c := NovoCatalogo(Dados{
		Padrao: []string{"COMP"},
		Vistos: []Visto{{Codigo: "EXTR", Vezes: 1, VistoEm: "2026-12-01"}},
	}, opcoesTeste())
	if c.Registrar([]string{"COMP"}) {
		t.Error("primeiro registro de código da lista padrão deu novo = true")
	}
	if c.Registrar([]string{"EXTR"}) {
		t.Error("contagem nova de um visto deu novo = true")
	}
	if !c.Registrar([]string{"PET"}) {
		t.Error("código fora do catálogo deu novo = false")
	}
	if c.Registrar([]string{"JOAO_SILVA", "CONTRATO DE FULANO"}) {
		t.Error("códigos não registráveis deram novo = true")
	}
	v := c.Listar()
	for _, cod := range []string{"JOAO_SILVA", "CONTRATO DE FULANO"} {
		if _, ok := acharTipo(v, cod); ok {
			t.Errorf("%q entrou no catálogo", cod)
		}
	}
	if comp, _ := acharTipo(v, "COMP"); comp.Vezes != 1 || !comp.Padrao {
		t.Errorf("COMP = %+v; want padrão com vezes 1", comp)
	}
}

func TestRegistrar_SomaEData(t *testing.T) {
	c := NovoCatalogo(Dados{
		Padrao: []string{},
		Vistos: []Visto{{Codigo: "EXTR", Vezes: 3, VistoEm: "2026-12-01"}},
	}, opcoesTeste())
	c.Registrar([]string{"EXTR"})
	c.Registrar([]string{"EXTR"})
	extr, _ := acharTipo(c.Listar(), "EXTR")
	if extr.Vezes != 5 || extr.VistoEm != "2026-12-29" {
		t.Errorf("EXTR = %+v; want vezes 5 e visto_em 2026-12-29", extr)
	}
	c.Registrar([]string{"PET", "PET"})
	pet, _ := acharTipo(c.Listar(), "PET")
	if pet.Vezes != 1 {
		t.Errorf("PET repetido na mesma chamada: vezes = %d; want 1", pet.Vezes)
	}
}

func TestRegistrar_Corte300(t *testing.T) {
	// base devolve 300 vistos com visto_em crescente a partir de 2026-01-01.
	base := func() []Visto {
		dia := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
		var vs []Visto
		for i := range MaxVistos {
			vs = append(vs, Visto{Codigo: codigoTeste("V", i), Vezes: 5, VistoEm: dia.AddDate(0, 0, i).Format("2006-01-02")})
		}
		return vs
	}
	conferir := func(t *testing.T, vs []Visto, sai string) {
		t.Helper()
		c := NovoCatalogo(Dados{Padrao: []string{"AAAA"}, Vistos: vs}, opcoesTeste())
		if !c.Registrar([]string{"NOVO"}) {
			t.Fatal("NOVO deu novo = false")
		}
		v := c.Listar()
		vistos := 0
		for _, tp := range v.Tipos {
			if tp.Vezes > 0 {
				vistos++
			}
		}
		if vistos != MaxVistos {
			t.Fatalf("vistos = %d; want %d", vistos, MaxVistos)
		}
		if _, ok := acharTipo(v, sai); ok {
			t.Errorf("%s continua; want cortado", sai)
		}
		if _, ok := acharTipo(v, "NOVO"); !ok {
			t.Error("NOVO foi cortado")
		}
		if aaaa, ok := acharTipo(v, "AAAA"); !ok || !aaaa.Padrao {
			t.Error("AAAA saiu da lista padrão")
		}
	}
	t.Run("mais antigo", func(t *testing.T) {
		conferir(t, base(), codigoTeste("V", 0))
	})
	t.Run("empate na data: menor vezes", func(t *testing.T) {
		vs := base()
		vs[1].VistoEm = vs[0].VistoEm
		vs[1].Vezes = 2
		conferir(t, vs, codigoTeste("V", 1))
	})
	t.Run("empate na data e nas vezes: alfabética", func(t *testing.T) {
		vs := base()
		// VAAB e VAAA empatam em data e vezes; sai VAAA, o menor.
		vs[1].VistoEm = vs[0].VistoEm
		vs[0], vs[1] = vs[1], vs[0]
		conferir(t, vs, codigoTeste("V", 0))
	})
}

func TestListar_Ordem(t *testing.T) {
	c := NovoCatalogo(Dados{
		Padrao: []string{"PET", "COMP"},
		Vistos: []Visto{
			{Codigo: "EXTR", Vezes: 2, VistoEm: "2026-12-01"},
			{Codigo: "INIC", Vezes: 5, VistoEm: "2026-12-02"},
			{Codigo: "COMP", Vezes: 9, VistoEm: "2026-12-03"},
			{Codigo: "ATOORD", Vezes: 2, VistoEm: "2026-12-04"},
		},
	}, opcoesTeste())
	want := []Tipo{
		{Codigo: "COMP", Padrao: true, Vezes: 9, VistoEm: "2026-12-03"},
		{Codigo: "PET", Padrao: true},
		{Codigo: "INIC", Vezes: 5, VistoEm: "2026-12-02"},
		{Codigo: "ATOORD", Vezes: 2, VistoEm: "2026-12-04"},
		{Codigo: "EXTR", Vezes: 2, VistoEm: "2026-12-01"},
	}
	if got := c.Listar().Tipos; !slices.Equal(got, want) {
		t.Fatalf("Listar = %+v; want %+v", got, want)
	}
}

func TestListar_Copia(t *testing.T) {
	c := NovoCatalogo(Dados{Padrao: []string{"COMP"}}, opcoesTeste())
	v := c.Listar()
	v.Tipos[0].Codigo = "MUDOU"
	v.Tipos[0].Vezes = 99
	if got := codigosDe(c.Listar()); !slices.Equal(got, []string{"COMP"}) {
		t.Fatalf("Listar depois de mudar a cópia = %v; want [COMP]", got)
	}
}

func TestListar_Protegido(t *testing.T) {
	if NovoCatalogo(Dados{Padrao: []string{}}, opcoesTeste()).Listar().Protegido {
		t.Error("catálogo comum com Protegido = true")
	}
	o := opcoesTeste()
	o.Protegido = true
	if !NovoCatalogo(Dados{Padrao: []string{}}, o).Listar().Protegido {
		t.Error("Opcoes{Protegido: true} deu Visao.Protegido = false")
	}
}

func TestNovoCatalogo_CopiaDados(t *testing.T) {
	d := Dados{Padrao: []string{"COMP"}, Vistos: []Visto{{Codigo: "EXTR", Vezes: 1, VistoEm: "2026-12-01"}}}
	c := NovoCatalogo(d, opcoesTeste())
	d.Padrao[0] = "MUDOU"
	d.Vistos[0].Vezes = 99
	v := c.Listar()
	if _, ok := acharTipo(v, "COMP"); !ok {
		t.Error("mudar Dados depois de NovoCatalogo mudou a lista padrão")
	}
	if extr, _ := acharTipo(v, "EXTR"); extr.Vezes != 1 {
		t.Errorf("mudar Dados depois de NovoCatalogo mudou o visto: %+v", extr)
	}
}

func TestCatalogo_Concorrente(t *testing.T) {
	c := NovoCatalogo(Dados{Padrao: []string{}}, opcoesTeste())
	const goroutines, chamadas = 8, 100
	fim := make(chan struct{})
	var wg, leitores sync.WaitGroup
	inicio := time.Now()
	for range 2 {
		leitores.Go(func() {
			for {
				select {
				case <-fim:
					return
				default:
					_ = c.Listar()
				}
			}
		})
	}
	for g := range goroutines {
		wg.Go(func() {
			cod := codigoTeste("G", g)
			for range chamadas {
				c.Registrar([]string{cod})
			}
		})
	}
	wg.Wait()
	time.Sleep(200*time.Millisecond - time.Since(inicio))
	close(fim)
	leitores.Wait()
	total := 0
	for _, tp := range c.Listar().Tipos {
		total += tp.Vezes
	}
	if total != goroutines*chamadas {
		t.Fatalf("total de vezes = %d; want %d", total, goroutines*chamadas)
	}
}
