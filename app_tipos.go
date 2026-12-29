package main

import (
	"errors"
	"log/slog"
	"path/filepath"
	"slices"

	"eprocia/internal/tipos"
)

// Textos fixos dos erros do catálogo de tipos que chegam à tela. O erro
// completo vai só ao slog.
const (
	msgTipoInvalido         = "Código de tipo inválido."
	msgPadraoCheio          = "A lista padrão já tem 100 tipos; exclua algum antes de salvar outro."
	msgCatalogoProtegido    = "O arquivo de tipos não pôde ser lido ou é de uma versão mais nova; o catálogo de tipos fica só de leitura nesta sessão."
	msgCatalogoIndisponivel = "O catálogo de tipos fica disponível depois que o eprocIA terminar de atualizar."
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
			slog.Warn("catálogo de tipos protegido nesta sessão", "erro", err)
		}
		cat = tipos.NovoCatalogo(d, tipos.Opcoes{Protegido: protegido})
	}
	a.tiposMu.Lock()
	a.tipos = cat
	if arquivo != "" {
		if a.apos == 0 {
			cat.LigarGravador(tipos.NovoGravador(arquivo))
		} else {
			a.tiposAdiado = true
		}
	}
	a.tiposMu.Unlock()
	if a.pipeline != nil {
		a.pipeline.AoVerTipos = a.aoVerTipos
	}
}

// aoVerTipos é o gancho do pipeline: registra os códigos e, se algum é novo,
// emite o evento depois de Registrar voltar, sem lock do App nem do catálogo.
func (a *App) aoVerTipos(codigos []string) {
	if a.tipos == nil {
		return
	}
	if a.tipos.Registrar(codigos) {
		a.emitirEm(a.ctx, eventoTiposCatalogo)
	}
}

// GetTiposConhecidos devolve a lista padrão e os vistos; nunca erro. Antes do
// startup, a semente.
func (a *App) GetTiposConhecidos() tipos.Visao {
	if a.tipos == nil {
		return tipos.NovoCatalogo(tipos.Dados{Padrao: slices.Clone(tipos.Semente)}, tipos.Opcoes{SoMemoria: true}).Listar()
	}
	return a.tipos.Listar()
}

// SalvarTipoPadrao põe o código na lista padrão e grava na hora.
func (a *App) SalvarTipoPadrao(codigo string) error {
	if a.tipos == nil {
		return errors.New(msgCatalogoIndisponivel)
	}
	return traduzirErroTipos(a.tipos.SalvarPadrao(codigo), "salvar na lista padrão", msgPadraoNaoGravado)
}

// ExcluirTipoPadrao tira o código da lista padrão e grava na hora; não mexe em
// OmitirTipos nem nos vistos.
func (a *App) ExcluirTipoPadrao(codigo string) error {
	if a.tipos == nil {
		return errors.New(msgCatalogoIndisponivel)
	}
	return traduzirErroTipos(a.tipos.ExcluirPadrao(codigo), "excluir da lista padrão", msgPadraoNaoGravado)
}

// EsquecerTipo tira o código dos vistos e grava na hora; na lista padrão ele
// continua, e OmitirTipos não muda.
func (a *App) EsquecerTipo(codigo string) error {
	if a.tipos == nil {
		return errors.New(msgCatalogoIndisponivel)
	}
	return traduzirErroTipos(a.tipos.Esquecer(codigo), "esquecer", msgTipoNaoEsquecido)
}

// traduzirErroTipos troca o erro do pacote tipos pelo texto fixo da tela;
// qualquer erro que não seja de recusa conhecida vira outro. O original vai
// ao slog.
func traduzirErroTipos(err error, operacao, outro string) error {
	if err == nil {
		return nil
	}
	slog.Warn("catálogo de tipos: operação recusada ou não gravada", "operacao", operacao, "erro", err)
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
