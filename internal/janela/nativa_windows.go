package janela

import (
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                         = windows.NewLazySystemDLL("user32.dll")
	procFindWindowExW              = user32.NewProc("FindWindowExW")
	procGetWindowLongPtrW          = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW          = user32.NewProc("SetWindowLongPtrW")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procSetWindowPos               = user32.NewProc("SetWindowPos")
	procIsIconic                   = user32.NewProc("IsIconic")
	procIsZoomed                   = user32.NewProc("IsZoomed")
	procSystemParametersInfoW      = user32.NewProc("SystemParametersInfoW")
	procGetDpiForWindow            = user32.NewProc("GetDpiForWindow")
	procGetWindowRect              = user32.NewProc("GetWindowRect")
	procGetWindowPlacement         = user32.NewProc("GetWindowPlacement")
	procMonitorFromRect            = user32.NewProc("MonitorFromRect")
	procMonitorFromWindow          = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
)

const (
	wsExLayered            = 0x00080000
	lwaAlpha               = 0x2
	swpNoSize              = 0x0001
	swpNoZOrder            = 0x0004
	swpNoActivate          = 0x0010
	swpAsyncWindowPos      = 0x4000
	spiGetClientAreaAnimat = 0x1042
	monitorDefaultToNull   = 0
	// classeWails é a classe da janela principal do Wails v2 no Windows.
	classeWails = "wailsWindow"
)

// gwlExStyle é -20; variável para a conversão a uintptr estender o sinal.
var gwlExStyle = -20

type nativa struct {
	ocultar func()

	mu   sync.Mutex // guarda hwnd; só um resultado encontrado fica em cache
	hwnd windows.HWND
}

// Nativa devolve a janela principal deste processo. ocultar é o
// runtime.WindowHide do Wails, para o estado interno dele seguir certo.
func Nativa(ocultar func()) Janela {
	return &nativa{ocultar: ocultar}
}

// janelaPrincipal acha a janela do Wails deste processo (pode haver outra
// cópia do app rodando de outra pasta).
func (n *nativa) janelaPrincipal() windows.HWND {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hwnd != 0 {
		return n.hwnd
	}
	classe, _ := windows.UTF16PtrFromString(classeWails)
	pid := uint32(os.Getpid())
	var h uintptr
	for {
		h, _, _ = procFindWindowExW.Call(0, h, uintptr(unsafe.Pointer(classe)), 0)
		if h == 0 {
			return 0 // não achou ainda: tenta de novo na próxima chamada
		}
		var dono uint32
		if _, err := windows.GetWindowThreadProcessId(windows.HWND(h), &dono); err == nil && dono == pid {
			n.hwnd = windows.HWND(h)
			return n.hwnd
		}
	}
}

func (n *nativa) Visivel() bool {
	h := n.janelaPrincipal()
	return h == 0 || windows.IsWindowVisible(h)
}

func (n *nativa) EfeitosAtivos() bool {
	var ativo int32
	r, _, _ := procSystemParametersInfoW.Call(spiGetClientAreaAnimat, 0, uintptr(unsafe.Pointer(&ativo)), 0)
	return r != 0 && ativo != 0
}

func (n *nativa) Preparar() (Estado, bool) {
	h := n.janelaPrincipal()
	if h == 0 {
		return Estado{}, false
	}
	if r, _, _ := procIsIconic.Call(uintptr(h)); r != 0 {
		return Estado{}, false
	}
	var ret windows.Rect
	if r, _, _ := procGetWindowRect.Call(uintptr(h), uintptr(unsafe.Pointer(&ret))); r == 0 {
		return Estado{}, false
	}
	e := Estado{X: int(ret.Left), Y: int(ret.Top)}
	d := DeslizePadrao * dpi(h) / 96
	if PodeDeslizar(posicao(h, ret, d)) {
		e.DX, e.DY = d, d
	}
	ex, _, _ := procGetWindowLongPtrW.Call(uintptr(h), uintptr(gwlExStyle))
	e.ExStyle = ex
	if ex&wsExLayered == 0 {
		procSetWindowLongPtrW.Call(uintptr(h), uintptr(gwlExStyle), ex|wsExLayered)
	}
	// Uma janela que acabou de virar camada some até receber o alfa.
	if r, _, _ := procSetLayeredWindowAttributes.Call(uintptr(h), 0, 255, lwaAlpha); r == 0 {
		procSetWindowLongPtrW.Call(uintptr(h), uintptr(gwlExStyle), ex)
		return Estado{}, false
	}
	return e, true
}

// ponto é o POINT do Win32.
type ponto struct{ x, y int32 }

// windowPlacement é o WINDOWPLACEMENT do Win32.
type windowPlacement struct {
	length           uint32
	flags            uint32
	showCmd          uint32
	ptMinPosition    ponto
	ptMaxPosition    ponto
	rcNormalPosition windows.Rect
}

// monitorInfo é o MONITORINFO do Win32.
type monitorInfo struct {
	cbSize    uint32
	rcMonitor windows.Rect
	rcWork    windows.Rect
	dwFlags   uint32
}

func retangulo(r windows.Rect) Retangulo {
	return Retangulo{int(r.Left), int(r.Top), int(r.Right), int(r.Bottom)}
}

func rect(r Retangulo) windows.Rect {
	return windows.Rect{Left: int32(r.Esquerda), Top: int32(r.Topo), Right: int32(r.Direita), Bottom: int32(r.Base)}
}

func monitorDe(r Retangulo) uintptr {
	w := rect(r)
	m, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&w)), monitorDefaultToNull)
	return m
}

// posicao junta o que PodeDeslizar precisa. Uma chamada que falha deixa a
// posição normal zerada, e a janela só desvanece.
func posicao(h windows.HWND, ret windows.Rect, d int) Posicao {
	atual := retangulo(ret)
	p := Posicao{Atual: atual, MonitorInicio: monitorDe(atual), MonitorFim: monitorDe(atual.Deslocado(d, d))}
	if r, _, _ := procIsZoomed.Call(uintptr(h)); r != 0 {
		p.Maximizada = true
		return p
	}
	wp := windowPlacement{length: uint32(unsafe.Sizeof(windowPlacement{}))}
	if r, _, _ := procGetWindowPlacement.Call(uintptr(h), uintptr(unsafe.Pointer(&wp))); r == 0 {
		return p
	}
	m, _, _ := procMonitorFromWindow.Call(uintptr(h), monitorDefaultToNull)
	if m == 0 {
		return p
	}
	mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	if r, _, _ := procGetMonitorInfoW.Call(m, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return p
	}
	p.Normal = NormalEmTela(retangulo(wp.rcNormalPosition), retangulo(mi.rcMonitor), retangulo(mi.rcWork))
	return p
}

func dpi(h windows.HWND) int {
	if procGetDpiForWindow.Find() != nil {
		return 96
	}
	r, _, _ := procGetDpiForWindow.Call(uintptr(h))
	if r == 0 {
		return 96
	}
	return int(r)
}

func (n *nativa) Aplicar(e Estado, q Quadro) {
	h := n.janelaPrincipal()
	procSetLayeredWindowAttributes.Call(uintptr(h), 0, uintptr(q.Alfa), lwaAlpha)
	if e.DX != 0 || e.DY != 0 {
		mover(h, e.X+q.DX, e.Y+q.DY)
	}
}

func (n *nativa) Ocultar() { n.ocultar() }

func (n *nativa) Repor(e Estado) {
	h := n.janelaPrincipal()
	if h == 0 {
		return
	}
	if e.DX != 0 || e.DY != 0 {
		mover(h, e.X, e.Y)
	}
	procSetLayeredWindowAttributes.Call(uintptr(h), 0, 255, lwaAlpha)
	if e.ExStyle&wsExLayered == 0 {
		// Só tira o bit que a animação pôs: outro bit mudado durante a rampa
		// (TOPMOST, ACCEPTFILES) fica como está.
		atual, _, _ := procGetWindowLongPtrW.Call(uintptr(h), uintptr(gwlExStyle))
		procSetWindowLongPtrW.Call(uintptr(h), uintptr(gwlExStyle), atual&^wsExLayered)
	}
}

// mover não espera a thread da janela (SWP_ASYNCWINDOWPOS): a animação roda
// fora dela e não pode travar se a thread principal estiver ocupada.
func mover(h windows.HWND, x, y int) {
	procSetWindowPos.Call(uintptr(h), 0, uintptr(x), uintptr(y), 0, 0,
		swpNoSize|swpNoZOrder|swpNoActivate|swpAsyncWindowPos)
}
