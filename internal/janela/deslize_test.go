package janela

import "testing"

func TestPodeDeslizar(t *testing.T) {
	atual := Retangulo{Esquerda: 100, Topo: 80, Direita: 1100, Base: 780}
	casos := []struct {
		nome string
		p    Posicao
		quer bool
	}{
		{"normal desliza", Posicao{Atual: atual, Normal: atual, MonitorInicio: 1, MonitorFim: 1}, true},
		{"maximizada não desliza", Posicao{Atual: atual, Normal: atual, Maximizada: true, MonitorInicio: 1, MonitorFim: 1}, false},
		{"encaixada à esquerda (Snap) não desliza", Posicao{
			Atual:  Retangulo{Esquerda: 0, Topo: 0, Direita: 960, Base: 1040},
			Normal: atual, MonitorInicio: 1, MonitorFim: 1}, false},
		{"encaixada com o mesmo tamanho noutro lugar não desliza", Posicao{
			Atual:  Retangulo{Esquerda: 0, Topo: 0, Direita: 1000, Base: 700},
			Normal: atual, MonitorInicio: 1, MonitorFim: 1}, false},
		{"o fim cai noutro monitor não desliza", Posicao{Atual: atual, Normal: atual, MonitorInicio: 1, MonitorFim: 2}, false},
		{"sem monitor não desliza", Posicao{Atual: atual, Normal: atual}, false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := PodeDeslizar(c.p); got != c.quer {
				t.Fatalf("PodeDeslizar(%+v) = %v, esperado %v", c.p, got, c.quer)
			}
		})
	}
}

func TestRetangulo_Deslocado(t *testing.T) {
	r := Retangulo{Esquerda: 10, Topo: 20, Direita: 110, Base: 220}
	if got, want := r.Deslocado(16, 24), (Retangulo{26, 44, 126, 244}); got != want {
		t.Fatalf("Deslocado = %+v, esperado %+v", got, want)
	}
}

// rcNormalPosition vem em coordenadas do espaço de trabalho: com a barra de
// tarefas à esquerda ou em cima, a origem anda junto com a área de trabalho.
func TestNormalEmTela(t *testing.T) {
	normal := Retangulo{Esquerda: 52, Topo: 32, Direita: 1052, Base: 732}
	monitor := Retangulo{Esquerda: 1920, Topo: 0, Direita: 3840, Base: 1080}
	trabalho := Retangulo{Esquerda: 1968, Topo: 0, Direita: 3840, Base: 1080} // barra de 48 px à esquerda
	if got, want := NormalEmTela(normal, monitor, trabalho), (Retangulo{100, 32, 1100, 732}); got != want {
		t.Fatalf("NormalEmTela = %+v, esperado %+v", got, want)
	}
	// Barra de 48 px em cima: o Topo anda 48.
	emCima := Retangulo{Esquerda: 1920, Topo: 48, Direita: 3840, Base: 1080}
	if got, want := NormalEmTela(normal, monitor, emCima), (Retangulo{52, 80, 1052, 780}); got != want {
		t.Fatalf("barra em cima: NormalEmTela = %+v, esperado %+v", got, want)
	}
	// Barra embaixo: nada muda.
	if got := NormalEmTela(normal, monitor, Retangulo{1920, 0, 3840, 1040}); got != normal {
		t.Fatalf("barra embaixo mudou o retângulo: %+v", got)
	}
}
