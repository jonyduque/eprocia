package janela

// Retangulo é um retângulo em pixels físicos de tela.
type Retangulo struct {
	Esquerda, Topo, Direita, Base int
}

// Deslocado devolve o retângulo movido por (dx, dy).
func (r Retangulo) Deslocado(dx, dy int) Retangulo {
	return Retangulo{r.Esquerda + dx, r.Topo + dy, r.Direita + dx, r.Base + dy}
}

// Posicao é o que decide se a janela pode deslizar ao ir para a bandeja.
type Posicao struct {
	// Atual é o retângulo da janela agora (GetWindowRect).
	Atual Retangulo
	// Normal é o rcNormalPosition do GetWindowPlacement, já em coordenadas
	// de tela.
	Normal     Retangulo
	Maximizada bool
	// MonitorInicio e MonitorFim são o MonitorFromRect de Atual e de Atual
	// deslocado pelo deslize; zero quando nenhum monitor o cobre.
	MonitorInicio, MonitorFim uintptr
}

// PodeDeslizar diz se o deslize é seguro; quando não, fica só o desvanecer.
// Não desliza a janela maximizada, a encaixada pelo Snap (posição normal
// diferente da atual: mover a desencaixaria) nem a que, no fim do deslize,
// passaria a outro monitor (que pode ter outro DPI).
func PodeDeslizar(p Posicao) bool {
	if p.Maximizada {
		return false
	}
	if p.Normal != p.Atual {
		return false
	}
	return p.MonitorInicio != 0 && p.MonitorInicio == p.MonitorFim
}

// NormalEmTela passa o rcNormalPosition do espaço de trabalho para a tela:
// a origem do espaço de trabalho é o canto da área de trabalho do monitor,
// que anda quando a barra de tarefas fica à esquerda ou em cima.
func NormalEmTela(normal, monitor, trabalho Retangulo) Retangulo {
	return normal.Deslocado(trabalho.Esquerda-monitor.Esquerda, trabalho.Topo-monitor.Topo)
}
