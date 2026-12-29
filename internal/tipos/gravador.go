package tipos

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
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

// antesDaEscrita, quando não nil, é chamado com a geração da cópia depois de
// tirá-la e antes de travar escritaMu. Só para teste.
var antesDaEscrita func(ger uint64)

// resultado de uma gravação terminada.
type resultado struct {
	ger uint64
	err error
}

// Gravador escreve o tipos.json de forma atômica (temporário na mesma pasta,
// Sync, Close e rename por cima). Escritas não se sobrepõem: escritaMu.
//
// Cada cópia leva a geração do catálogo em que foi tirada. Uma cópia de
// geração menor que terminada não é escrita: a operação dela recebe o
// resultado da primeira gravação terminada de geração maior ou igual.
//
// Ordem dos locks: Catalogo.mu antes de pendMu, escritaMu antes de pendMu;
// nunca escritaMu com Catalogo.mu travado, nem outro lock com pendMu travado.
type Gravador struct {
	arquivo   string
	escritaMu sync.Mutex
	// Sob escritaMu: a maior geração cuja gravação terminou (bem ou com erro)
	// e os resultados das gravações, na ordem em que terminaram.
	terminada  uint64
	resultados []resultado
	// Sob pendMu: quantas operações ainda vão ler o resultado de cada
	// geração. A operação se registra sob Catalogo.mu, ao tirar a cópia.
	pendMu    sync.Mutex
	pendentes map[uint64]int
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
	return &Gravador{arquivo: arquivo, pendentes: map[uint64]int{}}
}

// errResultadoPerdido não deve acontecer: a poda guarda os resultados de que
// uma operação pendente precisa. Erro, e não nil, para a tela nunca mostrar
// "Salvo" sem saber.
var errResultadoPerdido = errors.New("resultado da gravação do catálogo de tipos não encontrado")

// marcarPendente registra que a operação da geração ger vai ler o resultado.
// Chamar com Catalogo.mu travado, no trecho que tira a cópia.
func (g *Gravador) marcarPendente(ger uint64) {
	g.pendMu.Lock()
	g.pendentes[ger]++
	g.pendMu.Unlock()
}

// gravar escreve a cópia da geração ger pela regra das gerações e devolve o
// resultado. pendente: a geração foi registrada por marcarPendente e é lida
// aqui. Não chamar com Catalogo.mu travado.
func (g *Gravador) gravar(a arquivoGravado, ger uint64, pendente bool) error {
	if antesDaEscrita != nil {
		antesDaEscrita(ger)
	}
	g.escritaMu.Lock()
	defer g.escritaMu.Unlock()
	var err error
	if ger < g.terminada {
		// Sem pendente (debounce, Fechar) ninguém lê o resultado, e a poda
		// pode já ter apagado o da gravação que cobriu a cópia: nil, sem
		// aviso falso no log. Quem gravou e falhou já reagendou.
		if pendente {
			err = g.resultadoDeLocked(ger)
		}
	} else {
		err = g.escreverLocked(a)
		g.terminada = ger
		g.resultados = append(g.resultados, resultado{ger: ger, err: err})
	}
	g.pendMu.Lock()
	if pendente {
		if g.pendentes[ger]--; g.pendentes[ger] <= 0 {
			delete(g.pendentes, ger)
		}
	}
	g.podarLocked()
	g.pendMu.Unlock()
	return err
}

// resultadoDeLocked devolve o resultado da primeira gravação terminada, na
// ordem de término, de geração maior ou igual a ger. Chamar com escritaMu.
func (g *Gravador) resultadoDeLocked(ger uint64) error {
	for _, r := range g.resultados {
		if r.ger >= ger {
			return r.err
		}
	}
	return errResultadoPerdido
}

// podarLocked apaga os resultados que nenhuma operação pendente vai ler: os
// de geração menor que a menor pendente, ou todos sem pendente. Chamar com
// escritaMu e pendMu.
func (g *Gravador) podarLocked() {
	if len(g.pendentes) == 0 {
		g.resultados = nil
		return
	}
	menor := uint64(1<<64 - 1)
	for ger := range g.pendentes {
		menor = min(menor, ger)
	}
	g.resultados = slices.DeleteFunc(g.resultados, func(r resultado) bool { return r.ger < menor })
}

// escreverLocked grava a cópia. Falhando, apaga o temporário e devolve o
// erro. Chamar com escritaMu.
func (g *Gravador) escreverLocked(a arquivoGravado) error {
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

// terminarEscrita desconta uma escrita em curso e acorda o Fechar quando não
// sobra nenhuma. Chamar sem c.mu.
func (c *Catalogo) terminarEscrita() {
	c.mu.Lock()
	c.escrevendo--
	if c.escrevendo == 0 {
		c.fimEscrita.Broadcast()
	}
	c.mu.Unlock()
}

// erroSemCaminho tira os caminhos de um erro de arquivo antes do log: a pasta
// de dados tem o nome do usuário do Windows.
func erroSemCaminho(err error) error {
	if le, ok := errors.AsType[*os.LinkError](err); ok {
		return fmt.Errorf("%s: %w", le.Op, le.Err)
	}
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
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
	copia, ger, g := c.copiaLocked(), c.geracao, c.gravador
	c.sujo = false
	c.escrevendo++
	c.mu.Unlock()
	defer c.terminarEscrita()
	if err := g.gravar(copia, ger, false); err != nil {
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

// mudarLocked conta uma mudança de memória e devolve a geração dela. Chamar
// com c.mu.
func (c *Catalogo) mudarLocked() uint64 {
	c.geracao++
	return c.geracao
}

// gravarAgora termina uma operação imediata cuja mudança já está na memória
// na geração atual (c.mu travado ao entrar, solto ao sair): cancela o
// debounce, tira a cópia e registra o pendente, grava fora do mutex e, com
// erro, chama desfazer sob o mutex, reagenda o debounce e devolve o erro.
// desfazer devolve true quando mudou a memória. Em modo só memória não grava.
func (c *Catalogo) gravarAgora(desfazer func() bool) error {
	if c.soMemoria {
		c.mu.Unlock()
		return nil
	}
	c.pararTimerLocked()
	copia, ger, g := c.copiaLocked(), c.geracao, c.gravador
	c.sujo = false
	g.marcarPendente(ger)
	c.escrevendo++
	c.mu.Unlock()
	defer c.terminarEscrita()
	err := g.gravar(copia, ger, true)
	if err != nil {
		c.mu.Lock()
		if desfazer() {
			c.mudarLocked()
		}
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
	ger := c.mudarLocked()
	c.padrao[cod] = true
	c.mudPadrao[cod] = ger
	return c.gravarAgora(func() bool {
		if !c.padrao[cod] || c.mudPadrao[cod] != ger {
			return false
		}
		delete(c.padrao, cod)
		return true
	})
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
	ger := c.mudarLocked()
	delete(c.padrao, cod)
	c.mudPadrao[cod] = ger
	return c.gravarAgora(func() bool {
		if c.padrao[cod] || c.mudPadrao[cod] != ger {
			return false
		}
		c.padrao[cod] = true
		return true
	})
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
	ger := c.mudarLocked()
	delete(c.vistos, cod)
	c.mudVisto[cod] = ger
	guardado := *v
	return c.gravarAgora(func() bool {
		if _, ok := c.vistos[cod]; ok || c.mudVisto[cod] != ger {
			return false
		}
		c.vistos[cod] = &guardado
		c.cortarLocked()
		return true
	})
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
	for c.escrevendo > 0 {
		c.fimEscrita.Wait()
	}
	if c.gravador == nil || c.protegido || c.soMemoria || !c.sujo {
		c.mu.Unlock()
		return nil
	}
	copia, ger, g := c.copiaLocked(), c.geracao, c.gravador
	c.sujo = false
	c.mu.Unlock()
	err := g.gravar(copia, ger, false)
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
