// Package janela anima a janela principal ao ir para a bandeja: desvanece o
// alfa da janela em camadas e a desliza um pouco para o canto inferior
// direito, depois a oculta e repõe alfa, posição e estilo.
package janela

import (
	"math"
	"sync"
	"time"
)

// Padrões da animação de ocultar (DESIGN.md, seção 7).
const (
	DuracaoPadrao = 160 * time.Millisecond
	PassoPadrao   = 10 * time.Millisecond
	// DeslizePadrao é o deslocamento em cada eixo a 96 dpi.
	DeslizePadrao = 16
)

// Quadro é o estado da janela num instante da animação.
type Quadro struct {
	Alfa   uint8
	DX, DY int
}

// QuadroOcultar devolve o quadro em decorrido: o deslocamento vai de (0,0) a
// (dx,dy) na curva --ease-out do app, e o alfa cai de 255 a 0 em linha reta
// (na ease-out ele passava de 90% transparente no primeiro terço e o fade
// parecia um corte).
func QuadroOcultar(decorrido, duracao time.Duration, dx, dy int) Quadro {
	t := 1.0
	if duracao > 0 {
		t = min(max(float64(decorrido)/float64(duracao), 0), 1)
	}
	p := suavizar(t)
	return Quadro{
		Alfa: uint8(math.Round(255 * (1 - t))),
		DX:   int(math.Round(float64(dx) * p)),
		DY:   int(math.Round(float64(dy) * p)),
	}
}

// suavizar resolve cubic-bezier(.2,.8,.2,1), o --ease-out de style.css,
// para t em [0,1].
func suavizar(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	const x1, y1, x2, y2 = 0.2, 0.8, 0.2, 1.0
	bez := func(s, a, b float64) float64 {
		u := 1 - s
		return 3*u*u*s*a + 3*u*s*s*b + s*s*s
	}
	// x(s) é monotônica em [0,1]: bisseção basta e não diverge.
	lo, hi := 0.0, 1.0
	for range 40 {
		m := (lo + hi) / 2
		if bez(m, x1, x2) < t {
			lo = m
		} else {
			hi = m
		}
	}
	return bez((lo+hi)/2, y1, y2)
}

// Estado guarda o que Preparar mudou na janela, para Repor desfazer.
type Estado struct {
	X, Y    int // posição original, em pixels físicos
	DX, DY  int // deslize total; zero sem deslize (PodeDeslizar)
	ExStyle uintptr
}

// Janela é o que a animação precisa da janela nativa.
type Janela interface {
	Visivel() bool
	// EfeitosAtivos lê a opção "Efeitos de animação" do Windows.
	EfeitosAtivos() bool
	// Preparar guarda posição e estilo e liga a transparência; ok=false
	// pula a animação (janela minimizada, não encontrada).
	Preparar() (e Estado, ok bool)
	Aplicar(e Estado, q Quadro)
	Ocultar()
	// Repor devolve alfa, posição e estilo originais.
	Repor(e Estado)
}

// Animador serializa a animação de ocultar: um segundo Ocultar durante a
// rampa volta na hora e Cancelar (vindo de Show ou Quit) interrompe a rampa
// e repõe a janela antes de devolver.
//
// Nenhuma chamada à Janela roda com mu preso: Visivel, EfeitosAtivos e
// Preparar podem esperar a thread da janela (SetWindowLongPtrW é síncrono),
// e Cancelar não pode ficar preso atrás delas. Por isso Ocultar reserva a
// animação sob mu, solta o lock e só então chama o Win32. Show, Quit e
// Cancelar nunca rodam na thread da janela (bandeja.go e antesDeFechar
// despacham em goroutines); se rodassem, a espera por fim travaria a rampa.
type Animador struct {
	j       Janela
	Duracao time.Duration
	Passo   time.Duration

	mu       sync.Mutex
	fim      chan struct{} // nil sem animação; fechado ao terminar
	cancelar chan struct{}
	// esperar diz se Cancelar espera fim: só a partir da rampa ou do ocultar
	// direto. Antes disso (Visivel, EfeitosAtivos, Preparar) Cancelar volta
	// logo e Ocultar, ao sair da chamada, vê o cancelamento e não segue.
	esperar bool
	// fechado é marcado por Encerrar (Quit): daí em diante Ocultar não faz
	// nada, porque a janela está sendo destruída.
	fechado bool
}

func NovoAnimador(j Janela) *Animador {
	return &Animador{j: j, Duracao: DuracaoPadrao, Passo: PassoPadrao}
}

// Ocultar anima e oculta a janela; bloqueia até o fim da rampa (~Duracao).
func (a *Animador) Ocultar() {
	a.mu.Lock()
	if a.fechado || a.fim != nil {
		a.mu.Unlock()
		return
	}
	fim, cancelar := make(chan struct{}), make(chan struct{})
	a.fim, a.cancelar, a.esperar = fim, cancelar, false
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.fim, a.cancelar, a.esperar = nil, nil, false
		a.mu.Unlock()
		close(fim)
	}()

	if !a.j.Visivel() || !a.j.EfeitosAtivos() {
		if a.seguir(cancelar) {
			a.j.Ocultar()
		}
		return
	}
	e, ok := a.j.Preparar()
	if !ok {
		if a.seguir(cancelar) {
			a.j.Ocultar()
		}
		return
	}
	if !a.seguir(cancelar) {
		a.j.Repor(e)
		return
	}

	inicio := time.Now()
	for {
		d := time.Since(inicio)
		a.j.Aplicar(e, QuadroOcultar(d, a.Duracao, e.DX, e.DY))
		if d >= a.Duracao {
			break
		}
		select {
		case <-cancelar:
			a.j.Repor(e)
			return
		case <-time.After(a.Passo):
		}
	}
	select {
	case <-cancelar:
		a.j.Repor(e)
		return
	default:
	}
	a.j.Ocultar()
	a.j.Repor(e)
}

// seguir passa a animação reservada para a fase em que Cancelar espera o
// fim; devolve false se ela foi cancelada antes. A troca é feita sob mu,
// para um Cancelar não cair entre a conferência e a chamada à janela.
func (a *Animador) seguir(cancelar chan struct{}) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	select {
	case <-cancelar:
		return false
	default:
	}
	a.esperar = true
	return true
}

// Cancelar interrompe a animação em curso e espera a janela ser reposta.
// Sem animação, volta na hora; com Ocultar ainda antes da rampa (numa
// chamada Win32 que pode estar travada), marca o cancelamento e volta sem
// esperar: Ocultar repõe a janela sozinho quando a chamada voltar. Nesse
// caso o Repor roda depois que Cancelar voltou, junto do WindowShow de Show.
// Esse caminho só repõe: nunca pode chamar Ocultar (WindowHide), ou a
// janela que Show acabou de abrir sumiria.
func (a *Animador) Cancelar() { a.parar(false) }

// Encerrar marca o Animador como fechado e cancela o que estiver rodando.
// App.Quit chama antes do runtime.Quit: um Hide que passou da conferência
// de saindo não começa rampa nem oculta a janela que está sendo destruída.
// Como em Cancelar, com Ocultar antes da rampa o Repor pode rodar depois
// que Encerrar voltou, já depois do runtime.Quit; esse caminho nunca pode
// chamar Ocultar (WindowHide).
func (a *Animador) Encerrar() { a.parar(true) }

func (a *Animador) parar(fechar bool) {
	a.mu.Lock()
	if fechar {
		a.fechado = true
	}
	fim, cancelar, esperar := a.fim, a.cancelar, a.esperar
	if fim == nil {
		a.mu.Unlock()
		return
	}
	select {
	case <-cancelar:
	default:
		close(cancelar)
	}
	a.mu.Unlock()
	if esperar {
		<-fim
	}
}
