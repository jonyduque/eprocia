package tipos

import (
	"cmp"
	"slices"
	"sync"
	"time"
)

// Tipo é uma linha da Visao: um código da lista padrão ou visto. Vezes 0 e
// VistoEm vazio para um código da lista padrão que nunca apareceu.
type Tipo struct {
	Codigo  string `json:"codigo"`
	Padrao  bool   `json:"padrao"`
	Vezes   int    `json:"vezes"`
	VistoEm string `json:"visto_em"`
}

// Visao é o que a tela recebe: a lista padrão em ordem alfabética e depois os
// vistos fora dela, por vezes decrescente e alfabética. Protegido desliga as
// operações que gravam.
type Visao struct {
	Tipos     []Tipo `json:"tipos"`
	Protegido bool   `json:"protegido"`
}

// Opcoes do catálogo. Agora nil usa time.Now; Atraso zero usa 1 s.
type Opcoes struct {
	Protegido bool
	SoMemoria bool
	Agora     func() time.Time
	Atraso    time.Duration
}

const atrasoPadrao = time.Second

// Catalogo guarda em memória a lista padrão e os tipos vistos. Seguro para
// uso concorrente; nenhuma chamada espera disco.
type Catalogo struct {
	mu        sync.Mutex
	padrao    map[string]bool
	vistos    map[string]*Visto
	protegido bool
	soMemoria bool
	agora     func() time.Time
	atraso    time.Duration

	// Gravação (gravador.go). sujo: a memória tem mudança que não foi ao
	// disco. escrevendo conta as escritas em curso, sob mu, e o Fechar espera
	// chegar a zero em fimEscrita. Contador e não WaitGroup: um Reabrir
	// durante o Fechar pode começar escrita nova com o Fechar ainda
	// esperando, o que no WaitGroup é Add concorrente com Wait.
	gravador   *Gravador
	fechado    bool
	sujo       bool
	timer      *time.Timer
	escrevendo int
	fimEscrita *sync.Cond

	// Gerações (gravador.go). geracao sobe a cada mudança de memória;
	// mudPadrao e mudVisto guardam, por código, a geração da última operação
	// que o pôs ou tirou da lista padrão e do último Registrar ou Esquecer
	// dele. O desfazer de uma operação que falhou só age se ela ainda é a
	// última a ter mexido no código.
	//
	// Limite conhecido: SalvarPadrao(X) na geração g1 e ExcluirPadrao(X) em
	// g2, as duas com gravação que falha, deixam X na lista em memória (o
	// desfazer de g2 põe X de volta; o de g1 já não é o último e não age),
	// embora as duas devolvam erro. Não há conserto simples; na tela isso não
	// acontece, porque a etiqueta fica travada (aria-disabled) do clique ao
	// retorno do binding (spec §5.2), e não sai a segunda operação no mesmo
	// código antes de a primeira voltar.
	geracao   uint64
	mudPadrao map[string]uint64
	mudVisto  map[string]uint64
}

// NovoCatalogo cria o catálogo a partir do que a carga devolveu. Copia os
// dados: mudar d depois não muda o catálogo.
func NovoCatalogo(d Dados, o Opcoes) *Catalogo {
	c := &Catalogo{
		padrao:    make(map[string]bool, len(d.Padrao)),
		vistos:    make(map[string]*Visto, len(d.Vistos)),
		protegido: o.Protegido,
		soMemoria: o.SoMemoria,
		agora:     o.Agora,
		atraso:    o.Atraso,
		mudPadrao: map[string]uint64{},
		mudVisto:  map[string]uint64{},
	}
	c.fimEscrita = sync.NewCond(&c.mu)
	if c.agora == nil {
		c.agora = time.Now
	}
	if c.atraso <= 0 {
		c.atraso = atrasoPadrao
	}
	for _, p := range d.Padrao {
		c.padrao[p] = true
	}
	for _, v := range d.Vistos {
		c.vistos[v.Codigo] = &Visto{Codigo: v.Codigo, Vezes: v.Vezes, VistoEm: v.VistoEm}
	}
	return c
}

// Registrar conta uma execução para cada código distinto que passa em
// CodigoRegistravel (os outros são ignorados) e marca a data de hoje. Devolve
// novo true quando algum código não estava na lista padrão nem nos vistos.
// Não espera disco: a gravação vai pelo debounce.
func (c *Catalogo) Registrar(codigos []string) (novo bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	hoje := c.agora().Format("2006-01-02")
	ger := c.geracao + 1
	contado := map[string]bool{}
	for _, cod := range codigos {
		if !CodigoRegistravel(cod) || contado[cod] {
			continue
		}
		contado[cod] = true
		v, ok := c.vistos[cod]
		if !ok {
			if !c.padrao[cod] {
				novo = true
			}
			v = &Visto{Codigo: cod}
			c.vistos[cod] = v
		}
		v.Vezes++
		v.VistoEm = hoje
		c.mudVisto[cod] = ger
	}
	if len(contado) == 0 {
		return false
	}
	c.geracao = ger
	c.cortarLocked()
	c.sujo = true
	c.agendarLocked()
	return novo
}

// cortarLocked tira os vistos que passam de MaxVistos, pela ordem de corte.
// Não toca a lista padrão. Chamar com c.mu travado.
func (c *Catalogo) cortarLocked() {
	excesso := len(c.vistos) - MaxVistos
	if excesso <= 0 {
		return
	}
	vs := make([]Visto, 0, len(c.vistos))
	for _, v := range c.vistos {
		vs = append(vs, *v)
	}
	for _, v := range ordemDeCorte(vs)[:excesso] {
		delete(c.vistos, v.Codigo)
	}
}

// Listar devolve uma cópia do catálogo, na ordem da Visao.
func (c *Catalogo) Listar() Visao {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Visao{Tipos: c.listarLocked(), Protegido: c.protegido}
}

// listarLocked monta os tipos na ordem da Visao. Chamar com c.mu.
func (c *Catalogo) listarLocked() []Tipo {
	tipos := make([]Tipo, 0, len(c.padrao)+len(c.vistos))
	for p := range c.padrao {
		t := Tipo{Codigo: p, Padrao: true}
		if v, ok := c.vistos[p]; ok {
			t.Vezes, t.VistoEm = v.Vezes, v.VistoEm
		}
		tipos = append(tipos, t)
	}
	slices.SortFunc(tipos, func(a, b Tipo) int { return cmp.Compare(a.Codigo, b.Codigo) })
	inicioVistos := len(tipos)
	for cod, v := range c.vistos {
		if !c.padrao[cod] {
			tipos = append(tipos, Tipo{Codigo: cod, Vezes: v.Vezes, VistoEm: v.VistoEm})
		}
	}
	slices.SortFunc(tipos[inicioVistos:], func(a, b Tipo) int {
		return cmp.Or(cmp.Compare(b.Vezes, a.Vezes), cmp.Compare(a.Codigo, b.Codigo))
	})
	return tipos
}
