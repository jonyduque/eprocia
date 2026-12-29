package main

import (
	"errors"
	"log/slog"
	"path/filepath"
	"slices"

	"eprocia/internal/atualizacao"
	"eprocia/internal/tipos"
)

// Textos fixos dos erros do catálogo de tipos que chegam à tela. O erro
// completo vai só ao slog.
const (
	msgTipoInvalido         = "Código de tipo inválido."
	msgPadraoCheio          = "A lista padrão já tem 100 tipos; exclua algum antes de salvar outro."
	msgCatalogoProtegido    = "O arquivo de tipos não pôde ser lido ou é de uma versão mais nova; o catálogo de tipos fica só de leitura nesta sessão."
	msgCatalogoIndisponivel = "O catálogo de tipos fica disponível depois que o eprocIA terminar de atualizar."
	msgCatalogoCarregando   = "O catálogo de tipos ainda está carregando; tente de novo em instantes."
	msgPadraoNaoGravado     = "Não foi possível salvar a lista padrão."
	msgTipoNaoEsquecido     = "Não foi possível esquecer o tipo."
)

// eventoTiposCatalogo avisa o frontend, sem dados, que apareceu um tipo novo;
// ele relê GetTiposConhecidos.
const eventoTiposCatalogo = "tipos:catalogo"

// arquivoTipos é o tipos.json na pasta de dados; "" sem pasta de dados.
func (a *App) arquivoTipos() string {
	if a.pastaDados == "" {
		return ""
	}
	return filepath.Join(a.pastaDados, "tipos.json")
}

// iniciarTipos carrega o catálogo e liga o gancho do pipeline. Roda no
// startup, antes do histórico e antes de a fila receber item. No processo
// novo da atualização (apos > 0) o gravador fica adiado: o registro vai à
// memória e ao disco só quando o antigo sair.
func (a *App) iniciarTipos() {
	arquivo := a.arquivoTipos()
	a.tiposArquivo = arquivo
	var cat *tipos.Catalogo
	if arquivo == "" {
		slog.Warn("catálogo de tipos só em memória: pasta de dados desconhecida")
		cat = tipos.NovoCatalogo(tipos.Dados{Padrao: slices.Clone(tipos.Semente)}, tipos.Opcoes{SoMemoria: true})
	} else {
		d, err := tipos.Carregar(arquivo)
		protegido := err != nil
		if protegido {
			slog.Warn("catálogo de tipos protegido nesta sessão", "erro", tipos.ErroSemCaminho(err))
		}
		cat = tipos.NovoCatalogo(d, tipos.Opcoes{Protegido: protegido})
	}
	// O Wails roda o startup numa goroutine enquanto a página carrega: os
	// bindings podem ler a.tipos agora mesmo, por isso ele é atômico. Num
	// início normal o gravador é ligado antes de publicar, ou um binding no
	// meio receberia ErrSemGravador (mensagem da atualização). tiposMu guarda
	// tiposAdiado e a ligação do gravador; o Store fica dentro dele para que
	// ligarTiposAdiado nunca veja tiposAdiado sem o catálogo.
	a.tiposMu.Lock()
	if arquivo != "" {
		if a.apos == 0 {
			cat.LigarGravador(tipos.NovoGravador(arquivo))
		} else {
			a.tiposAdiado = true
		}
	}
	publicarTipos(a, cat)
	a.tiposMu.Unlock()
	if a.pipeline != nil {
		a.pipeline.AoVerTipos = a.aoVerTipos
	}
}

// publicarTipos torna o catálogo visível aos bindings e ao gancho; os testes
// a trocam para chamar um binding logo depois.
var publicarTipos = func(a *App, cat *tipos.Catalogo) { a.tipos.Store(cat) }

// aoVerTipos é o gancho do pipeline: registra os códigos e, se algum é novo,
// emite o evento depois de Registrar voltar, sem lock do App nem do catálogo.
func (a *App) aoVerTipos(codigos []string) {
	cat := a.tipos.Load()
	if cat == nil {
		return
	}
	if cat.Registrar(codigos) {
		a.emitirEm(a.ctx, eventoTiposCatalogo)
	}
}

// GetTiposConhecidos devolve a lista padrão e os vistos; nunca erro. Antes do
// startup, a semente.
func (a *App) GetTiposConhecidos() tipos.Visao {
	cat := a.tipos.Load()
	if cat == nil {
		return visaoSemente()
	}
	return cat.Listar()
}

// semCatalogo é o erro dos bindings que gravam quando o catálogo ainda não
// existe: no processo novo da atualização, a mensagem da atualização; num
// início normal, a de carregamento.
func (a *App) semCatalogo() error {
	if a.apos > 0 {
		return errors.New(msgCatalogoIndisponivel)
	}
	return errors.New(msgCatalogoCarregando)
}

// visaoSemente é a Visao da semente sem montar um Catalogo: só a lista padrão,
// já em ordem alfabética (tipos.Semente é ordenada), sem vistos.
func visaoSemente() tipos.Visao {
	ts := make([]tipos.Tipo, len(tipos.Semente))
	for i, c := range tipos.Semente {
		ts[i] = tipos.Tipo{Codigo: c, Padrao: true}
	}
	return tipos.Visao{Tipos: ts}
}

// SalvarTipoPadrao põe o código na lista padrão e grava na hora.
func (a *App) SalvarTipoPadrao(codigo string) error {
	cat := a.tipos.Load()
	if cat == nil {
		return a.semCatalogo()
	}
	return traduzirErroTipos(cat.SalvarPadrao(codigo), "salvar na lista padrão", msgPadraoNaoGravado)
}

// ExcluirTipoPadrao tira o código da lista padrão e grava na hora; não mexe em
// OmitirTipos nem nos vistos.
func (a *App) ExcluirTipoPadrao(codigo string) error {
	cat := a.tipos.Load()
	if cat == nil {
		return a.semCatalogo()
	}
	return traduzirErroTipos(cat.ExcluirPadrao(codigo), "excluir da lista padrão", msgPadraoNaoGravado)
}

// EsquecerTipo tira o código dos vistos e grava na hora; na lista padrão ele
// continua, e OmitirTipos não muda.
func (a *App) EsquecerTipo(codigo string) error {
	cat := a.tipos.Load()
	if cat == nil {
		return a.semCatalogo()
	}
	return traduzirErroTipos(cat.Esquecer(codigo), "esquecer", msgTipoNaoEsquecido)
}

// ligarTiposAdiado cria, no processo novo da atualização, o gravador que
// iniciarTipos adiou. Roda em arranqueApos, depois de o antigo sair: o
// gravador novo apaga os tipos-*.tmp que o antigo deixou, e o registro feito
// na espera vai ao disco. Sem pasta de dados (só memória), nada.
func (a *App) ligarTiposAdiado() {
	a.tiposMu.Lock()
	defer a.tiposMu.Unlock()
	cat := a.tipos.Load()
	if !a.tiposAdiado || cat == nil {
		return
	}
	a.tiposAdiado = false
	cat.LigarGravador(tipos.NovoGravador(a.tiposArquivo))
}

// tiposAtualizacao entrega o catálogo de tipos ao atualizacao.Ambiente:
// fecha antes do reinício e reabre se o reinício falhar. Uma falha de
// escrita não impede a troca: vai ao log e devolve nil.
type tiposAtualizacao struct{ a *App }

func (t tiposAtualizacao) Fechar() error {
	cat := t.a.tipos.Load()
	if cat == nil {
		return nil
	}
	if err := cat.Fechar(); err != nil {
		slog.Warn("atualização: o catálogo de tipos não foi gravado", "erro", tipos.ErroSemCaminho(err))
	}
	return nil
}

func (t tiposAtualizacao) Reabrir() error {
	cat := t.a.tipos.Load()
	if cat == nil {
		return nil
	}
	if err := cat.Reabrir(); err != nil {
		slog.Warn("atualização: o catálogo de tipos não foi reaberto", "erro", tipos.ErroSemCaminho(err))
	}
	return nil
}

// gravadoresTroca é o Ambiente.Gravador da atualização: fecha o histórico e
// depois o catálogo de tipos, e no rollback reabre os dois na mesma ordem.
type gravadoresTroca struct{ a *App }

func (g gravadoresTroca) partes() []atualizacao.Gravador {
	return []atualizacao.Gravador{historicoAtualizacao{g.a}, tiposAtualizacao{g.a}}
}

func (g gravadoresTroca) Fechar() error  { return fecharTodos(g.partes()) }
func (g gravadoresTroca) Reabrir() error { return reabrirTodos(g.partes()) }

// fecharTodos chama Fechar de cada um, na ordem, mesmo que um anterior
// devolva erro; o erro vai ao log e a troca segue (nil). Os adaptadores de
// hoje (historicoAtualizacao, tiposAtualizacao) já registram a falha no log e
// devolvem nil: o laço de erro serve para um gravador futuro que devolva erro.
func fecharTodos(gs []atualizacao.Gravador) error {
	for _, g := range gs {
		if err := g.Fechar(); err != nil {
			slog.Warn("atualização: um gravador não fechou", "erro", err)
		}
	}
	return nil
}

// reabrirTodos é fecharTodos para o Reabrir do rollback.
func reabrirTodos(gs []atualizacao.Gravador) error {
	for _, g := range gs {
		if err := g.Reabrir(); err != nil {
			slog.Warn("atualização: um gravador não reabriu", "erro", err)
		}
	}
	return nil
}

// traduzirErroTipos troca o erro do pacote tipos pelo texto fixo da tela;
// qualquer erro que não seja de recusa conhecida vira outro. O original vai
// ao slog.
func traduzirErroTipos(err error, operacao, outro string) error {
	if err == nil {
		return nil
	}
	slog.Warn("catálogo de tipos: operação recusada ou não gravada", "operacao", operacao, "erro", tipos.ErroSemCaminho(err))
	switch {
	case errors.Is(err, tipos.ErrCodigoInvalido):
		return errors.New(msgTipoInvalido)
	case errors.Is(err, tipos.ErrPadraoCheio):
		return errors.New(msgPadraoCheio)
	case errors.Is(err, tipos.ErrProtegido):
		return errors.New(msgCatalogoProtegido)
	case errors.Is(err, tipos.ErrSemGravador):
		return errors.New(msgCatalogoIndisponivel)
	default:
		return errors.New(outro)
	}
}
