package ocr

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMain deixa o próprio binário de teste fazer o papel de um processo
// externo preso: com EPROCIA_TESTE_DORMIR definida, ele dorme 1 minuto e sai
// sem rodar teste nenhum.
func TestMain(m *testing.M) {
	if os.Getenv("EPROCIA_TESTE_DORMIR") != "" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	if os.Getenv("EPROCIA_TESTE_SENHA") != "" {
		fmt.Fprintln(os.Stderr, "Command Line Error: Incorrect password")
		os.Exit(1)
	}
	if os.Getenv("EPROCIA_TESTE_STDERR") != "" {
		fmt.Fprintln(os.Stderr, `erro de teste em C:\Users\fulano\x.png`)
		os.Exit(3)
	}
	if os.Getenv("EPROCIA_TESTE_STDERR_GRANDE") != "" {
		os.Stderr.Write(bytes.Repeat([]byte("e"), 4*1024))
		os.Exit(3)
	}
	if n := os.Getenv("EPROCIA_TESTE_JORRAR"); n != "" {
		q, err := strconv.Atoi(n)
		if err != nil {
			os.Exit(3)
		}
		os.Stdout.Write(bytes.Repeat([]byte("x"), q))
		os.Exit(0)
	}
	if modo := os.Getenv("EPROCIA_TESTE_TESS_CAIXAS"); modo != "" {
		os.Exit(tesseractComCaixasFalso(modo))
	}
	// Defesa contra cascata: um filho sem modo conhecido não roda a suíte
	// (que copiaria o binário de novo).
	if os.Getenv("EPROCIA_TESTE_FILHO") != "" {
		fmt.Fprintln(os.Stderr, "binário de teste chamado como filho sem modo")
		os.Exit(2)
	}
	os.Exit(m.Run())
}

// tesseractComCaixasFalso faz o papel do tesseract chamado por
// reconhecerComCaixas (`<entrada> saida ...`, na pasta do bloco): grava os
// argumentos em saida.args e os arquivos de saída que o modo pede. Devolve o
// código de saída.
func tesseractComCaixasFalso(modo string) int {
	if len(os.Args) < 3 {
		return 2
	}
	base := os.Args[2]
	if os.WriteFile(base+".args", []byte(strings.Join(os.Args[1:], "\n")), 0o644) != nil {
		return 3
	}
	tsv := cabecalhoTSV + "\n" +
		"1\t1\t0\t0\t0\t0\t0\t0\t1240\t1754\t-1\t\n" +
		"5\t1\t1\t1\t1\t1\t100\t200\t120\t40\t96.5\tlinha\n"
	gravar := func(ext, conteudo string) bool {
		return os.WriteFile(base+ext, []byte(conteudo), 0o644) == nil
	}
	ok := func() int {
		if !gravar(".txt", "linha um\n") || !gravar(".tsv", tsv) {
			return 3
		}
		return 0
	}
	switch modo {
	case "ok":
		return ok()
	case "sem_tsv":
		if !gravar(".txt", "linha um\n") {
			return 3
		}
		return 0
	case "tsv_ruim":
		if !gravar(".txt", "linha um\n") || !gravar(".tsv", "lixo\n") {
			return 3
		}
		return 0
	case "sem_txt":
		if !gravar(".tsv", tsv) {
			return 3
		}
		return 0
	case "por_falha":
		if slices.Contains(os.Args[1:], "-l") {
			gravar(".txt", "parcial")
			return 1
		}
		if _, err := os.Stat(base + ".txt"); err == nil {
			return 4
		}
		return ok()
	case "duas_partes_erradas":
		if !gravar(".txt", "um") || !gravar(".tsv", tsv) {
			return 3
		}
		return 0
	}
	fmt.Fprintln(os.Stderr, "modo desconhecido do tesseract falso:", modo)
	return 2
}
