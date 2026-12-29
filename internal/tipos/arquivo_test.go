package tipos

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// codigoTeste gera um código registrável (só letras A-Z) a partir de um
// prefixo e de um número: codigoTeste("V", 0) = "VAAA".
func codigoTeste(prefixo string, i int) string {
	b := []byte{byte('A' + i/676%26), byte('A' + i/26%26), byte('A' + i%26)}
	return prefixo + string(b)
}

func gravarArquivo(t *testing.T, conteudo string) string {
	t.Helper()
	arq := filepath.Join(t.TempDir(), "tipos.json")
	if err := os.WriteFile(arq, []byte(conteudo), 0o644); err != nil {
		t.Fatal(err)
	}
	return arq
}

func conferirSemente(t *testing.T, d Dados) {
	t.Helper()
	if !slices.Equal(d.Padrao, Semente) {
		t.Errorf("Padrao = %v; want a semente %v", d.Padrao, Semente)
	}
	if len(d.Vistos) != 0 {
		t.Errorf("Vistos = %v; want nenhum", d.Vistos)
	}
}

func TestCarregar_SemArquivo(t *testing.T) {
	d, err := Carregar(filepath.Join(t.TempDir(), "tipos.json"))
	if err != nil {
		t.Fatalf("err = %v; want nil", err)
	}
	conferirSemente(t, d)
	original := Semente[0]
	d.Padrao[0] = "MUDOU"
	if Semente[0] != original {
		t.Fatalf("mudar o Padrao devolvido mudou a Semente: %q", Semente[0])
	}
}

func TestCarregar_Valido(t *testing.T) {
	arq := gravarArquivo(t, `{"versao":1,"padrao":["COMP","PET"],"tipos":[{"codigo":"EXTR","vezes":3,"visto_em":"2026-12-28"}]}`)
	d, err := Carregar(arq)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	want := Dados{
		Padrao: []string{"COMP", "PET"},
		Vistos: []Visto{{Codigo: "EXTR", Vezes: 3, VistoEm: "2026-12-28"}},
	}
	if !reflect.DeepEqual(d, want) {
		t.Fatalf("Dados = %+v; want %+v", d, want)
	}
}

func TestCarregar_PadraoVazio(t *testing.T) {
	arq := gravarArquivo(t, `{"versao":1,"padrao":[],"tipos":[]}`)
	d, err := Carregar(arq)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if d.Padrao == nil {
		t.Fatal("Padrao = nil; want vazio e não nil")
	}
	if len(d.Padrao) != 0 {
		t.Fatalf("Padrao = %v; want vazio (a semente não volta)", d.Padrao)
	}
}

func TestCarregar_SemCampoPadrao(t *testing.T) {
	arq := gravarArquivo(t, `{"versao":1,"tipos":[{"codigo":"EXTR","vezes":1,"visto_em":"2026-12-28"}]}`)
	d, err := Carregar(arq)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if !slices.Equal(d.Padrao, Semente) {
		t.Fatalf("Padrao = %v; want a semente", d.Padrao)
	}
	if len(d.Vistos) != 1 || d.Vistos[0].Codigo != "EXTR" {
		t.Fatalf("Vistos = %v; want EXTR", d.Vistos)
	}
}

func TestCarregar_Corrompido(t *testing.T) {
	casos := map[string]string{
		"json truncado":  `{"versao":1,"tipos":[`,
		"zero bytes":     ``,
		"versao ausente": `{"padrao":["COMP"],"tipos":[]}`,
		"versao zero":    `{"versao":0,"padrao":["COMP"],"tipos":[]}`,
	}
	for nome, conteudo := range casos {
		t.Run(nome, func(t *testing.T) {
			arq := gravarArquivo(t, conteudo)
			d, err := Carregar(arq)
			if err != nil {
				t.Fatalf("err = %v; want nil", err)
			}
			conferirSemente(t, d)
			if _, err := os.Stat(arq); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("tipos.json continua na pasta (stat: %v)", err)
			}
			achados, _ := filepath.Glob(filepath.Join(filepath.Dir(arq), "tipos.json.corrompido-????????-??????"))
			if len(achados) != 1 {
				t.Fatalf("arquivos .corrompido-*: %v; want 1", achados)
			}
			got, _ := os.ReadFile(achados[0])
			if string(got) != conteudo {
				t.Fatalf("conteúdo renomeado = %q; want %q", got, conteudo)
			}
		})
	}
}

func TestCarregar_ComBOM(t *testing.T) {
	arq := gravarArquivo(t, "\xEF\xBB\xBF"+`{"versao":1,"padrao":["COMP"],"tipos":[]}`)
	d, err := Carregar(arq)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if !slices.Equal(d.Padrao, []string{"COMP"}) {
		t.Fatalf("Padrao = %v; want [COMP]", d.Padrao)
	}
}

func TestCarregar_VersaoNova(t *testing.T) {
	conteudo := `{"versao":2,"padrao":["COMP"],"tipos":[{"codigo":"EXTR","vezes":3,"visto_em":"2026-12-28"}],"novo":true}`
	arq := gravarArquivo(t, conteudo)
	d, err := Carregar(arq)
	if !errors.Is(err, ErrVersaoNova) {
		t.Fatalf("err = %v; want ErrVersaoNova", err)
	}
	conferirSemente(t, d)
	got, _ := os.ReadFile(arq)
	if !bytes.Equal(got, []byte(conteudo)) {
		t.Fatalf("o arquivo mudou: %q", got)
	}
}

func TestCarregar_Ilegivel(t *testing.T) {
	arq := filepath.Join(t.TempDir(), "tipos.json")
	if err := os.Mkdir(arq, 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := Carregar(arq)
	if err == nil || errors.Is(err, ErrVersaoNova) || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v; want erro de leitura que não seja ErrVersaoNova nem ErrNotExist", err)
	}
	conferirSemente(t, d)
	if fi, err := os.Stat(arq); err != nil || !fi.IsDir() {
		t.Fatalf("a pasta tipos.json não está mais lá (stat: %v)", err)
	}
}

func TestCarregar_Descarta(t *testing.T) {
	longo := strings.Repeat("A", 256)
	conteudo := fmt.Sprintf(`{"versao":1,"padrao":["","%s","PETIÇÃO","COMP","COMP"],"tipos":[`+
		`{"codigo":"JOAO_SILVA","vezes":2,"visto_em":"2026-12-01"},`+
		`{"codigo":"A","vezes":1,"visto_em":"2026-12-01"},`+
		`{"codigo":"EXTR","vezes":3,"visto_em":"2026-12-02"},`+
		`{"codigo":"EXTR","vezes":9,"visto_em":"2026-12-03"}]}`, longo)
	d, err := Carregar(gravarArquivo(t, conteudo))
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if !slices.Equal(d.Padrao, []string{"PETIÇÃO", "COMP"}) {
		t.Errorf("Padrao = %v; want [PETIÇÃO COMP]", d.Padrao)
	}
	want := []Visto{{Codigo: "EXTR", Vezes: 3, VistoEm: "2026-12-02"}}
	if !reflect.DeepEqual(d.Vistos, want) {
		t.Errorf("Vistos = %+v; want %+v", d.Vistos, want)
	}
}

func TestCarregar_Limites(t *testing.T) {
	var vistos, padrao []string
	for i := range MaxVistos + 1 {
		// Datas crescentes: o de i = 0 é o mais antigo e é o que sai.
		data := fmt.Sprintf("2026-%02d-%02d", 1+i/28%12, 1+i%28)
		if i >= 28*12 {
			t.Fatal("datas do teste estouraram o ano")
		}
		vistos = append(vistos, fmt.Sprintf(`{"codigo":"%s","vezes":1,"visto_em":"%s"}`, codigoTeste("V", i), data))
	}
	for i := range MaxPadrao + 1 {
		padrao = append(padrao, `"`+codigoTeste("P", i)+`"`)
	}
	conteudo := `{"versao":1,"padrao":[` + strings.Join(padrao, ",") + `],"tipos":[` + strings.Join(vistos, ",") + `]}`
	d, err := Carregar(gravarArquivo(t, conteudo))
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(d.Vistos) != MaxVistos {
		t.Fatalf("len(Vistos) = %d; want %d", len(d.Vistos), MaxVistos)
	}
	for _, v := range d.Vistos {
		if v.Codigo == codigoTeste("V", 0) {
			t.Fatalf("o visto mais antigo (%s) não foi cortado", v.Codigo)
		}
	}
	if len(d.Padrao) != MaxPadrao {
		t.Fatalf("len(Padrao) = %d; want %d", len(d.Padrao), MaxPadrao)
	}
	for i, c := range d.Padrao {
		if c != codigoTeste("P", i) {
			t.Fatalf("Padrao[%d] = %s; want %s (os 100 primeiros)", i, c, codigoTeste("P", i))
		}
	}
}

func TestCarregar_NormalizaPadrao(t *testing.T) {
	arq := gravarArquivo(t, `{"versao":1,"padrao":["comp"," pet2 ","COMP","123"],"tipos":[{"codigo":"COMP","vezes":4,"visto_em":"2026-12-28"}]}`)
	d, err := Carregar(arq)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if !slices.Equal(d.Padrao, []string{"COMP", "PET"}) {
		t.Fatalf("Padrao = %v; want [COMP PET]", d.Padrao)
	}
	comp, _ := acharTipo(NovoCatalogo(d, opcoesTeste()).Listar(), "COMP")
	if !comp.Padrao || comp.Vezes != 4 {
		t.Fatalf("COMP = %+v; want padrão casado com o visto (vezes 4)", comp)
	}
}

func TestCarregar_CorrompidoSemRename(t *testing.T) {
	g := capturarLog(t)
	orig := renomearCorrompido
	t.Cleanup(func() { renomearCorrompido = orig })
	renomearCorrompido = func(velho, novo string) error {
		return &os.LinkError{Op: "rename", Old: velho, New: novo, Err: errors.New("acesso negado")}
	}
	conteudo := `{"versao":1,"tipos":[`
	arq := gravarArquivo(t, conteudo)
	d, err := Carregar(arq)
	if !errors.Is(err, ErrCorrompidoNaoSeparado) {
		t.Fatalf("err = %v; want ErrCorrompidoNaoSeparado", err)
	}
	if strings.Contains(err.Error(), filepath.Dir(arq)) {
		t.Errorf("o erro tem o caminho: %v", err)
	}
	conferirSemente(t, d)
	if got, _ := os.ReadFile(arq); string(got) != conteudo {
		t.Fatalf("o arquivo corrompido mudou: %q", got)
	}
	avisos := g.avisos()
	if len(avisos) == 0 {
		t.Fatal("a falha do rename não foi ao log")
	}
	pasta := filepath.Dir(arq)
	for _, l := range avisos {
		if strings.Contains(l, pasta) || strings.Contains(l, filepath.ToSlash(pasta)) {
			t.Errorf("a linha do log tem o caminho: %s", l)
		}
	}
}
