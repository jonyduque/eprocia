package tipos

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Erros das operações que gravam. O texto é interno: o App os traduz para as
// mensagens fixas da tela.
var (
	ErrCodigoInvalido = errors.New("código de tipo inválido")
	ErrPadraoCheio    = errors.New("a lista padrão de tipos está cheia")
	ErrProtegido      = errors.New("catálogo de tipos protegido: não grava nesta sessão")
	ErrSemGravador    = errors.New("catálogo de tipos sem gravador aberto")
)

// renomear troca o temporário pelo arquivo final; variável para o teste
// simular a falha.
var renomear = os.Rename

// esperaRenomear é a espera antes da nova tentativa de rename.
var esperaRenomear = 200 * time.Millisecond

// aoGravarTeste, quando não nil, é chamado depois de cada rename que deu
// certo. Só para teste.
var aoGravarTeste func()

// Gravador escreve o tipos.json de forma atômica (temporário na mesma pasta,
// Sync, Close e rename por cima). Escritas não se sobrepõem: escritaMu.
type Gravador struct {
	arquivo   string
	escritaMu sync.Mutex
}

// arquivoGravado é o formato do tipos.json na escrita.
type arquivoGravado struct {
	Versao int      `json:"versao"`
	Padrao []string `json:"padrao"`
	Tipos  []Visto  `json:"tipos"`
}

// NovoGravador prepara a escrita em arquivo e apaga os tipos-*.tmp que uma
// escrita interrompida deixou na pasta. Falha ao apagar vai só ao log.
func NovoGravador(arquivo string) *Gravador {
	pasta := filepath.Dir(arquivo)
	ents, err := os.ReadDir(pasta)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("não foi possível listar os temporários do catálogo de tipos", "erro", erroSemCaminho(err))
	}
	for _, e := range ents {
		if ok, _ := filepath.Match("tipos-*.tmp", e.Name()); !ok || e.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(pasta, e.Name())); err != nil {
			slog.Warn("não foi possível apagar um temporário do catálogo de tipos", "erro", erroSemCaminho(err))
		}
	}
	return &Gravador{arquivo: arquivo}
}

// escrever grava a cópia. Falhando, apaga o temporário e devolve o erro.
func (g *Gravador) escrever(a arquivoGravado) error {
	g.escritaMu.Lock()
	defer g.escritaMu.Unlock()
	dados, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	pasta := filepath.Dir(g.arquivo)
	if err := os.MkdirAll(pasta, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(pasta, "tipos-*.tmp")
	if err != nil {
		return err
	}
	nomeTmp := tmp.Name()
	_, err = tmp.Write(dados)
	if err == nil {
		err = tmp.Sync()
	}
	if errFechar := tmp.Close(); err == nil {
		err = errFechar
	}
	if err == nil {
		if err = renomear(nomeTmp, g.arquivo); err != nil {
			time.Sleep(esperaRenomear)
			err = renomear(nomeTmp, g.arquivo)
		}
	}
	if err != nil {
		_ = os.Remove(nomeTmp)
		return err
	}
	if aoGravarTeste != nil {
		aoGravarTeste()
	}
	return nil
}

// erroSemCaminho tira os caminhos de um erro de arquivo antes do log: a pasta
// de dados tem o nome do usuário do Windows.
func erroSemCaminho(err error) error {
	var le *os.LinkError
	if errors.As(err, &le) {
		return fmt.Errorf("%s: %w", le.Op, le.Err)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("%s: %w", pe.Op, pe.Err)
	}
	return err
}

// LigarGravador passa a gravar no gravador g. Se a memória tem mudança ainda
// não gravada (registro feito antes), agenda o debounce. Com o catálogo
// fechado, só guarda g: grava depois do Reabrir.
func (c *Catalogo) LigarGravador(g *Gravador) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gravador = g
	if c.sujo {
		c.agendarLocked()
	}
}

// podeGravarLocked diz se as mudanças vão ao disco. Chamar com c.mu.
func (c *Catalogo) podeGravarLocked() bool {
	return c.gravador != nil && !c.fechado && !c.protegido && !c.soMemoria
}

// agendarLocked (re)inicia o debounce. Chamar com c.mu.
func (c *Catalogo) agendarLocked() {
	if !c.podeGravarLocked() {
		return
	}
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer = time.AfterFunc(c.atraso, c.disparar)
}

// pararTimerLocked cancela o debounce. Chamar com c.mu.
func (c *Catalogo) pararTimerLocked() {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

// copiaLocked tira a cópia que vai ao disco: padrao em ordem alfabética,
// vistos na ordem de Listar. Chamar com c.mu.
func (c *Catalogo) copiaLocked() arquivoGravado {
	a := arquivoGravado{Versao: VersaoFormato, Padrao: []string{}, Tipos: []Visto{}}
	for _, t := range c.listarLocked() {
		if t.Padrao {
			a.Padrao = append(a.Padrao, t.Codigo)
		}
		if v, ok := c.vistos[t.Codigo]; ok {
			a.Tipos = append(a.Tipos, *v)
		}
	}
	return a
}

// disparar é o fim do debounce: grava tudo. A falha vai só ao log e deixa a
// memória marcada como não gravada (a próxima mudança grava de novo).
func (c *Catalogo) disparar() {
	c.mu.Lock()
	if !c.podeGravarLocked() || !c.sujo {
		c.mu.Unlock()
		return
	}
	copia, g := c.copiaLocked(), c.gravador
	c.sujo = false
	c.escrevendo.Add(1)
	c.mu.Unlock()
	defer c.escrevendo.Done()
	if err := g.escrever(copia); err != nil {
		slog.Warn("não foi possível gravar o catálogo de tipos", "erro", erroSemCaminho(err))
		c.mu.Lock()
		c.sujo = true
		c.mu.Unlock()
	}
}

// verificarLocked aplica as recusas comuns às operações que gravam, na ordem
// protegido, gravador. Chamar com c.mu.
func (c *Catalogo) verificarLocked() error {
	if c.protegido {
		return ErrProtegido
	}
	if !c.soMemoria && (c.gravador == nil || c.fechado) {
		return ErrSemGravador
	}
	return nil
}

// gravarAgora termina uma operação imediata cuja mudança já está na memória
// (c.mu travado ao entrar, solto ao sair): cancela o debounce, grava tudo fora
// do mutex e, na falha, chama desfazer sob o mutex, reagenda o debounce e
// devolve o erro. Em modo só memória não grava.
func (c *Catalogo) gravarAgora(desfazer func()) error {
	if c.soMemoria {
		c.mu.Unlock()
		return nil
	}
	c.pararTimerLocked()
	copia, g := c.copiaLocked(), c.gravador
	c.sujo = false
	c.escrevendo.Add(1)
	c.mu.Unlock()
	defer c.escrevendo.Done()
	err := g.escrever(copia)
	if err != nil {
		c.mu.Lock()
		desfazer()
		c.sujo = true
		c.agendarLocked()
		c.mu.Unlock()
	}
	return err
}

// SalvarPadrao normaliza o código e o põe na lista padrão, gravando na hora.
// Já na lista: nil, sem gravar. Recusa, nesta ordem: código inválido,
// protegido, sem gravador, lista cheia.
func (c *Catalogo) SalvarPadrao(codigo string) error {
	cod := NormalizarCodigo(codigo)
	if !CodigoValido(cod) {
		return ErrCodigoInvalido
	}
	c.mu.Lock()
	if err := c.verificarLocked(); err != nil {
		c.mu.Unlock()
		return err
	}
	if c.padrao[cod] {
		c.mu.Unlock()
		return nil
	}
	if len(c.padrao) >= MaxPadrao {
		c.mu.Unlock()
		return ErrPadraoCheio
	}
	c.padrao[cod] = true
	return c.gravarAgora(func() { delete(c.padrao, cod) })
}

// ExcluirPadrao tira o código da lista padrão, gravando na hora. Não toca os
// vistos. Fora da lista: nil, sem gravar.
func (c *Catalogo) ExcluirPadrao(codigo string) error {
	cod := NormalizarCodigo(codigo)
	if !CodigoValido(cod) {
		return ErrCodigoInvalido
	}
	c.mu.Lock()
	if err := c.verificarLocked(); err != nil {
		c.mu.Unlock()
		return err
	}
	if !c.padrao[cod] {
		c.mu.Unlock()
		return nil
	}
	delete(c.padrao, cod)
	return c.gravarAgora(func() { c.padrao[cod] = true })
}

// Esquecer tira o código dos vistos, gravando na hora; na lista padrão ele
// continua. Fora dos vistos: nil, sem gravar. O código só é normalizado.
func (c *Catalogo) Esquecer(codigo string) error {
	cod := NormalizarCodigo(codigo)
	c.mu.Lock()
	if err := c.verificarLocked(); err != nil {
		c.mu.Unlock()
		return err
	}
	v, ok := c.vistos[cod]
	if !ok {
		c.mu.Unlock()
		return nil
	}
	delete(c.vistos, cod)
	guardado := *v
	return c.gravarAgora(func() { c.vistos[cod] = &guardado })
}

// Fechar grava o que está pendente e passa a recusar as operações que gravam;
// Registrar continua, só em memória. Marca fechado mesmo com erro, que
// devolve. Espera as escritas em curso: depois de Fechar nada mais grava até
// Reabrir. Um segundo Fechar devolve nil sem gravar.
func (c *Catalogo) Fechar() error {
	c.mu.Lock()
	if c.fechado {
		c.mu.Unlock()
		return nil
	}
	c.fechado = true
	c.pararTimerLocked()
	c.mu.Unlock()
	c.escrevendo.Wait()

	c.mu.Lock()
	if c.gravador == nil || c.protegido || c.soMemoria || !c.sujo {
		c.mu.Unlock()
		return nil
	}
	copia, g := c.copiaLocked(), c.gravador
	c.sujo = false
	c.mu.Unlock()
	err := g.escrever(copia)
	if err != nil {
		c.mu.Lock()
		c.sujo = true
		c.mu.Unlock()
	}
	return err
}

// Reabrir desfaz o Fechar: volta a aceitar as operações e agenda a gravação
// do que mudou enquanto o catálogo estava fechado.
func (c *Catalogo) Reabrir() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fechado = false
	if c.sujo {
		c.agendarLocked()
	}
	return nil
}
