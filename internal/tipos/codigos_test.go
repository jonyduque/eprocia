package tipos

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// casoCodigo é uma linha de testdata/codigos.json, a tabela comum aos testes
// Go (NormalizarCodigo) e JS (normalizarCodigo do frontend).
type casoCodigo struct {
	Entrada       string `json:"entrada"`
	Go            string `json:"go"`
	JS            string `json:"js"`
	Valido        bool   `json:"valido"`
	Registravel   bool   `json:"registravel"`
	CortouDigitos bool   `json:"cortou_digitos"`
	Diverge       bool   `json:"diverge"`
}

func lerTabelaCodigos(t *testing.T) []casoCodigo {
	t.Helper()
	dados, err := os.ReadFile(filepath.Join("testdata", "codigos.json"))
	if err != nil {
		t.Fatalf("lendo a tabela: %v", err)
	}
	var casos []casoCodigo
	if err := json.Unmarshal(dados, &casos); err != nil {
		t.Fatalf("tabela inválida: %v", err)
	}
	if len(casos) == 0 {
		t.Fatal("tabela vazia")
	}
	return casos
}

func TestCodigos_TabelaComum(t *testing.T) {
	for _, c := range lerTabelaCodigos(t) {
		nome := []rune(strconv.Quote(c.Entrada))
		if len(nome) > 40 {
			nome = nome[:40]
		}
		t.Run(string(nome), func(t *testing.T) {
			if got := NormalizarCodigo(c.Entrada); got != c.Go {
				t.Errorf("NormalizarCodigo(%q) = %q, quer %q", c.Entrada, got, c.Go)
			}
			if got := CodigoValido(c.Go); got != c.Valido {
				t.Errorf("CodigoValido(%q) = %v, quer %v", c.Go, got, c.Valido)
			}
			if got := CodigoRegistravel(c.Go); got != c.Registravel {
				t.Errorf("CodigoRegistravel(%q) = %v, quer %v", c.Go, got, c.Registravel)
			}
		})
	}
}

func TestCodigoRegistravel_Recusa(t *testing.T) {
	casos := []struct {
		codigo string
		quer   bool
	}{
		{"JOAO_SILVA", false},
		{"FULANO-TAL", false},
		{"PETIÇÃO", false},
		{"CONTRATO DE FULANO", false},
		{"A", false},
		{"ABCDEFGHIJKLM", false},
		{"XEXTR2", false},
		{"EXTR2", false},
		{"EXTR", true},
		{"ABCDEFGHIJKL", true},
	}
	for _, c := range casos {
		if got := CodigoRegistravel(c.codigo); got != c.quer {
			t.Errorf("CodigoRegistravel(%q) = %v, quer %v", c.codigo, got, c.quer)
		}
	}
}

func TestSemente(t *testing.T) {
	spec := []string{"COMP", "PET", "DOCUMENTACAO", "DESPADEC", "ATOORD", "PROC", "RG",
		"INIC", "CONTR", "DECL", "END", "REPLICA", "CTPS", "CONTES", "EMENDAINIC"}
	if len(Semente) != 15 {
		t.Fatalf("Semente tem %d códigos, quer 15", len(Semente))
	}
	if !slices.IsSorted(Semente) {
		t.Errorf("Semente fora de ordem alfabética: %v", Semente)
	}
	if len(slices.Compact(slices.Clone(Semente))) != len(Semente) {
		t.Errorf("Semente com repetição: %v", Semente)
	}
	ordenada := slices.Sorted(slices.Values(spec))
	if !slices.Equal(Semente, ordenada) {
		t.Errorf("Semente = %v, quer %v", Semente, ordenada)
	}
	for _, c := range Semente {
		if !CodigoRegistravel(c) {
			t.Errorf("código da semente %q não é registrável", c)
		}
	}
}

var (
	prefixoEventoLocal = regexp.MustCompile(`(?i)^evento\s+\d+\s*-\s*`)
	digitosFimLocal    = regexp.MustCompile(`\d+$`)
)

// tipoDocumentoLocal espelha a regra de tipoDocumento em
// internal/etl/formatter.go:55-60 (o pacote tipos não importa etl).
func tipoDocumentoLocal(docName string) string {
	base := strings.TrimSuffix(docName, filepath.Ext(docName))
	base = prefixoEventoLocal.ReplaceAllString(base, "")
	base = digitosFimLocal.ReplaceAllString(strings.TrimSpace(base), "")
	return strings.ToUpper(strings.TrimRight(base, " -_."))
}

func TestNormalizar_IgualTipoDocumento(t *testing.T) {
	for _, nome := range []string{
		"Evento 3 - EXTR2.pdf",
		"Evento 1 - EXTR2-.pdf",
		"Evento 4 - Contrato de Fulano.pdf",
	} {
		semExt := strings.TrimSuffix(nome, filepath.Ext(nome))
		semPrefixo := prefixoEventoLocal.ReplaceAllString(semExt, "")
		quer := tipoDocumentoLocal(nome)
		if got := NormalizarCodigo(semPrefixo); got != quer {
			t.Errorf("NormalizarCodigo(%q) = %q, tipoDocumento(%q) = %q", semPrefixo, got, nome, quer)
		}
	}
}

func TestTipos_SoStdlib(t *testing.T) {
	arquivos, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	lidos := 0
	for _, arq := range arquivos {
		if strings.HasSuffix(arq, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, arq, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s: %v", arq, err)
		}
		lidos++
		for _, imp := range f.Imports {
			caminho, _ := strconv.Unquote(imp.Path.Value)
			primeiro, _, _ := strings.Cut(caminho, "/")
			switch {
			case strings.HasPrefix(caminho, "eprocia/"):
				t.Errorf("%s importa %q: o pacote tipos não importa o projeto", arq, caminho)
			case caminho == "net" || strings.HasPrefix(caminho, "net/"):
				t.Errorf("%s importa %q: o pacote tipos não usa rede", arq, caminho)
			case strings.Contains(primeiro, "."):
				t.Errorf("%s importa %q: só a biblioteca padrão", arq, caminho)
			}
		}
	}
	if lidos == 0 {
		t.Fatal("nenhum arquivo do pacote lido")
	}
}
