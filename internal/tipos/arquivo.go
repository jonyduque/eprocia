package tipos

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"time"
)

const (
	// VersaoFormato é a versão do formato do tipos.json que este código grava.
	VersaoFormato = 1
	// MaxVistos é o número máximo de tipos vistos guardados.
	MaxVistos = 300
	// MaxPadrao é o número máximo de códigos na lista padrão.
	MaxPadrao = 100
)

// Visto é um tipo que apareceu em algum processo: quantas execuções o tinham
// e a data local da última, sem hora (formato 2006-01-02).
type Visto struct {
	Codigo  string `json:"codigo"`
	Vezes   int    `json:"vezes"`
	VistoEm string `json:"visto_em"`
}

// Dados é o que a carga devolve. Padrao nunca é nil depois de Carregar.
type Dados struct {
	Padrao []string
	Vistos []Visto
}

// ErrVersaoNova diz que o arquivo é de uma versão do formato mais nova que
// VersaoFormato: o catálogo carrega a semente e não deve gravar por cima.
var ErrVersaoNova = errors.New("catálogo de tipos gravado por uma versão mais nova do eprocIA")

// arquivoLido é o formato do tipos.json na leitura. Padrao é ponteiro para
// distinguir o campo ausente (vale a semente) do vazio (vale como está).
type arquivoLido struct {
	Versao int       `json:"versao"`
	Padrao *[]string `json:"padrao"`
	Tipos  []Visto   `json:"tipos"`
}

// Carregar lê o catálogo de tipos. Sem arquivo, devolve a semente sem erro.
// Conteúdo corrompido (JSON inválido, vazio, versao menor que 1) é renomeado
// para <arquivo>.corrompido-AAAAMMDD-HHMMSS e volta a semente, sem erro.
// versao acima de VersaoFormato devolve a semente e ErrVersaoNova, sem tocar
// no arquivo; outro erro de leitura, ou o corrompido que não pôde ser
// renomeado (ErrCorrompidoNaoSeparado), devolve a semente e o erro. Em todos os
// casos de erro quem chama deve deixar o catálogo protegido.
func Carregar(arquivo string) (Dados, error) {
	b, err := os.ReadFile(arquivo)
	if errors.Is(err, fs.ErrNotExist) {
		return dadosSemente(), nil
	}
	if err != nil {
		return dadosSemente(), err
	}
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	var lido arquivoLido
	if err := json.Unmarshal(b, &lido); err != nil || lido.Versao < 1 {
		if err := separarCorrompido(arquivo); err != nil {
			return dadosSemente(), err
		}
		return dadosSemente(), nil
	}
	if lido.Versao > VersaoFormato {
		return dadosSemente(), ErrVersaoNova
	}
	d := Dados{Vistos: vistosValidos(lido.Tipos)}
	if lido.Padrao == nil {
		d.Padrao = slices.Clone(Semente)
	} else {
		d.Padrao = padraoValido(*lido.Padrao)
	}
	return d, nil
}

func dadosSemente() Dados {
	return Dados{Padrao: slices.Clone(Semente)}
}

// ErrCorrompidoNaoSeparado diz que o arquivo corrompido não pôde ser
// renomeado: quem chama deixa o catálogo protegido, para não gravar por cima
// do que o usuário possa querer recuperar.
var ErrCorrompidoNaoSeparado = errors.New("catálogo de tipos corrompido e não renomeado")

// renomearCorrompido é os.Rename; variável para o teste simular a falha.
var renomearCorrompido = os.Rename

// separarCorrompido tira o arquivo do caminho, para o catálogo abrir com a
// semente sem apagar o que o usuário possa querer recuperar. O log só leva
// textos fixos: o erro do rename (*os.LinkError) tem os dois caminhos, e a
// pasta de dados tem o nome do usuário do Windows.
func separarCorrompido(arquivo string) error {
	novo := arquivo + ".corrompido-" + time.Now().Format("20060102-150405")
	if err := renomearCorrompido(arquivo, novo); err != nil {
		slog.Warn("catálogo de tipos corrompido e não renomeado; fica só de leitura nesta sessão")
		return ErrCorrompidoNaoSeparado
	}
	slog.Warn("catálogo de tipos corrompido; recomeça com a lista padrão inicial")
	return nil
}

// padraoValido normaliza cada código (NormalizarCodigo), descarta os que não
// passam em CodigoValido e os repetidos, e fica com os MaxPadrao primeiros.
// Nunca devolve nil.
func padraoValido(codigos []string) []string {
	out := []string{}
	visto := map[string]bool{}
	for _, c := range codigos {
		c = NormalizarCodigo(c)
		if !CodigoValido(c) || visto[c] {
			continue
		}
		visto[c] = true
		out = append(out, c)
		if len(out) == MaxPadrao {
			break
		}
	}
	return out
}

// vistosValidos descarta os vistos que não passam em CodigoRegistravel e os
// repetidos (fica o primeiro) e aplica o corte de MaxVistos.
func vistosValidos(vs []Visto) []Visto {
	var out []Visto
	visto := map[string]bool{}
	for _, v := range vs {
		if !CodigoRegistravel(v.Codigo) || visto[v.Codigo] {
			continue
		}
		visto[v.Codigo] = true
		out = append(out, v)
	}
	if len(out) <= MaxVistos {
		return out
	}
	sair := map[string]bool{}
	for _, v := range ordemDeCorte(out)[:len(out)-MaxVistos] {
		sair[v.Codigo] = true
	}
	return slices.DeleteFunc(out, func(v Visto) bool { return sair[v.Codigo] })
}

// ordemDeCorte devolve uma cópia dos vistos na ordem em que saem quando o
// limite estoura: visto_em mais antigo, depois menor vezes, depois o código
// alfabeticamente menor. visto_em no formato 2006-01-02 compara como texto.
func ordemDeCorte(vs []Visto) []Visto {
	out := slices.Clone(vs)
	slices.SortFunc(out, func(a, b Visto) int {
		return cmp.Or(
			cmp.Compare(a.VistoEm, b.VistoEm),
			cmp.Compare(a.Vezes, b.Vezes),
			cmp.Compare(a.Codigo, b.Codigo),
		)
	})
	return out
}
