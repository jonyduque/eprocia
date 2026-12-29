// Package tipos guarda o catálogo de tipos de documento (lista padrão e tipos
// vistos nos processos) usado para escolher o que omitir. É um pacote folha:
// importa só a biblioteca padrão, nunca etl, config nem net.
package tipos

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// MaxCodigo é o tamanho máximo de um código, em runas.
const MaxCodigo = 255

// Semente é a lista padrão de quem nunca editou a sua, em ordem alfabética.
// Quem usa copia; nunca altere.
var Semente = []string{
	"ATOORD", "COMP", "CONTES", "CONTR", "CTPS", "DECL", "DESPADEC",
	"DOCUMENTACAO", "EMENDAINIC", "END", "INIC", "PET", "PROC", "REPLICA", "RG",
}

var (
	digitosFinais = regexp.MustCompile(`\d+$`)
	registravel   = regexp.MustCompile(`^[A-Z]{2,12}$`)
)

// NormalizarCodigo apara, põe em maiúsculas, corta os dígitos do fim e depois
// " -_." à direita. Segue a mesma regra de etl.tipoDocumento
// (internal/etl/formatter.go): "extr2" vira "EXTR".
func NormalizarCodigo(s string) string {
	c := strings.ToUpper(strings.TrimSpace(s))
	c = digitosFinais.ReplaceAllString(c, "")
	return strings.TrimRight(c, " -_.")
}

// CodigoValido diz se um código já normalizado pode ser escolhido: não vazio e
// com até MaxCodigo runas.
func CodigoValido(c string) bool {
	return c != "" && utf8.RuneCountInString(c) <= MaxCodigo
}

// CodigoRegistravel diz se um código normalizado entra nos tipos vistos: de 2
// a 12 letras A-Z, sem acento, dígito, espaço nem pontuação (um nome de pessoa
// ou de documento não vira tipo).
func CodigoRegistravel(c string) bool {
	return registravel.MatchString(c)
}
