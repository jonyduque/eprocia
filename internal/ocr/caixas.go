package ocr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"eprocia/internal/registro"
)

// PalavraOCR é uma palavra (nível 5) do tsv do tesseract.
type PalavraOCR struct {
	Bloco, Paragrafo, Linha int // block_num, par_num, line_num
	Esq, Topo, Larg, Alt    int // left, top, width, height, em pixels
	Texto                   string
}

// CaixasPagina são as palavras de uma página e o tamanho da imagem dela.
type CaixasPagina struct {
	Largura, Altura int          // do nível 1
	Palavras        []PalavraOCR // nível 5, na ordem do arquivo
}

// PaginaOCR é o texto de uma página e as caixas das palavras dela.
type PaginaOCR struct {
	Texto  string
	Caixas *CaixasPagina // nil: sem tsv utilizável
}

const (
	cabecalhoTSV = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext"
	// Limites do tsv por página do bloco. Uma página real dá cerca de 17 KB.
	tsvMaxBytesPorPagina    = 1 << 20
	tsvMaxPalavrasPorPagina = 20000
)

// RunOCRPaginasComCaixas faz o OCR de várias páginas distintas do mesmo PDF,
// como RunOCRPaginas, e devolve também as caixas das palavras de cada página,
// numa só execução do tesseract (texto e tsv gravados em arquivo). Sem saída
// padrão não há aviso por página em tempo real: aoConcluir, se não for nil,
// recebe cada página, na ordem, depois que o processo termina.
func RunOCRPaginasComCaixas(ctx context.Context, pdfPath string, paginas []int, mode string, aoConcluir func(pagina int)) ([]PaginaOCR, error) {
	if len(paginas) == 0 {
		return nil, nil
	}
	lg := registro.Logger(ctx)
	lg.Debug("OCR iniciado", "paginas", paginas, "modo", mode)
	f, err := prepararFerramentas(mode)
	if err != nil {
		return nil, err
	}
	tempDir, err := os.MkdirTemp("", "eprocia_ocr_run")
	if err != nil {
		return nil, fmt.Errorf("falha ao criar a pasta temporária do OCR: %w", err)
	}
	defer os.RemoveAll(tempDir)

	entrada, err := f.prepararEntrada(ctx, pdfPath, tempDir, paginas)
	if err != nil {
		return nil, err
	}
	res, err := f.reconhecerComCaixas(ctx, tempDir, entrada, len(paginas))
	if err != nil {
		return nil, err
	}
	if aoConcluir != nil {
		for _, p := range paginas {
			aoConcluir(p)
		}
	}
	return res, nil
}

// reconhecerComCaixas roda o tesseract em dir sobre entrada, com o texto e o
// tsv gravados em saida.txt e saida.tsv (nunca os nomes de config "txt tsv":
// o tessdata embutido não tem configs/, e o tesseract os ignora em silêncio).
// Ambiente, prazo e o fallback sem -l por são os de reconhecer. Sem saida.txt,
// ou com partes erradas, é erro; um tsv ausente ou ilegível só deixa as
// caixas nil.
func (f ferramentas) reconhecerComCaixas(ctx context.Context, dir, entrada string, paginas int) ([]PaginaOCR, error) {
	env := f.ambienteTesseract()
	rodar := func(args ...string) error {
		args = append(args, "-c", "tessedit_create_txt=1", "-c", "tessedit_create_tsv=1")
		return rodarComPrazo(ctx, prazoDe(prazoOCRBase, prazoOCRPorPagina, paginas), func(ctx context.Context) *exec.Cmd {
			cmd := exec.CommandContext(ctx, f.tess, append([]string{entrada, "saida"}, args...)...)
			cmd.Dir = dir
			prepareCmd(cmd)
			cmd.Env = env
			return cmd
		})
	}

	lg := registro.Logger(ctx)
	lg.Debug("tesseract", "idioma", "por", "paginas", paginas)
	err := rodar("--dpi", dpiRender, "-l", "por")
	if err != nil && (errors.Is(err, ErrPrazo) || ctx.Err() != nil) {
		lg.Debug("tesseract em português interrompido", "erro", err)
		return nil, fmt.Errorf("falha no tesseract embutido: %w", err)
	}
	if err != nil {
		avisarFalhaPortugues(lg, err)
		// Um resto da primeira tentativa não pode passar pela segunda.
		if velhos, errGlob := filepath.Glob(filepath.Join(dir, "saida.*")); errGlob == nil {
			for _, v := range velhos {
				os.Remove(v)
			}
		}
		if err = rodar("--dpi", dpiRender); err != nil {
			lg.Debug("tesseract com o modelo padrão falhou", "erro", err)
			return nil, fmt.Errorf("falha no tesseract embutido: %w", err)
		}
	}

	bruto, err := os.ReadFile(filepath.Join(dir, "saida.txt"))
	if err != nil {
		return nil, fmt.Errorf("falha ao ler o texto do tesseract: %w", err)
	}
	textos, err := separarPaginas(strings.ReplaceAll(string(bruto), "\r\n", "\n"), paginas)
	if err != nil {
		return nil, err
	}
	res := make([]PaginaOCR, paginas)
	for i, t := range textos {
		res[i].Texto = t
	}
	if arq, err := os.Open(filepath.Join(dir, "saida.tsv")); err == nil {
		caixas, err := lerTSV(arq, paginas)
		arq.Close()
		if err == nil {
			for i, c := range caixas {
				res[i].Caixas = c
			}
		}
	}
	lg.Debug("OCR concluído", "caracteres", len(bruto))
	return res, nil
}

// lerTSV lê o tsv do tesseract de um bloco de paginas imagens. Erro quer dizer
// tsv ilegível: o bloco inteiro fica sem caixas. Sem erro, há um elemento por
// página, nil na página com problema só dela (sem nível 1, nível 1 repetido,
// nível 5 antes do nível 1, palavras demais).
func lerTSV(r io.Reader, paginas int) ([]*CaixasPagina, error) {
	if paginas <= 0 {
		return nil, errors.New("tsv sem páginas")
	}
	limite := int64(paginas) * tsvMaxBytesPorPagina
	dados, err := io.ReadAll(io.LimitReader(r, limite+1))
	if err != nil {
		return nil, fmt.Errorf("falha ao ler o tsv: %w", err)
	}
	if int64(len(dados)) > limite {
		return nil, errors.New("tsv grande demais")
	}

	type estado struct {
		caixas   CaixasPagina
		temNivel bool // já leu o nível 1
		ruim     bool
	}
	pags := make([]estado, paginas)
	cabecalho := false
	for linha := range strings.Lines(string(dados)) {
		linha = strings.TrimRight(linha, "\r\n")
		if strings.TrimSpace(linha) == "" {
			continue
		}
		if !cabecalho {
			if linha != cabecalhoTSV {
				return nil, errors.New("tsv sem o cabeçalho esperado")
			}
			cabecalho = true
			continue
		}
		cols := strings.Split(linha, "\t")
		if len(cols) < 12 {
			return nil, errors.New("tsv com colunas faltando")
		}
		// level, page_num, block_num, par_num, line_num, word_num, left,
		// top, width, height; conf (coluna 11) não é lida.
		var n [10]int
		for i := range n {
			v, err := strconv.Atoi(cols[i])
			if err != nil || v < 0 {
				return nil, fmt.Errorf("tsv com a coluna %d inválida", i+1)
			}
			n[i] = v
		}
		if n[1] < 1 || n[1] > paginas {
			return nil, fmt.Errorf("tsv com page_num %d fora de 1..%d", n[1], paginas)
		}
		p := &pags[n[1]-1]
		if p.ruim {
			continue
		}
		switch n[0] {
		case 1:
			if p.temNivel {
				p.ruim = true
				continue
			}
			p.temNivel = true
			p.caixas.Largura, p.caixas.Altura = n[8], n[9]
		case 5:
			if !p.temNivel {
				p.ruim = true
				continue
			}
			texto := strings.Join(cols[11:], "\t")
			if strings.TrimSpace(texto) == "" {
				continue
			}
			if len(p.caixas.Palavras) >= tsvMaxPalavrasPorPagina {
				p.ruim = true
				continue
			}
			p.caixas.Palavras = append(p.caixas.Palavras, PalavraOCR{
				Bloco: n[2], Paragrafo: n[3], Linha: n[4],
				Esq: n[6], Topo: n[7], Larg: n[8], Alt: n[9],
				Texto: texto,
			})
		}
	}
	if !cabecalho {
		return nil, errors.New("tsv vazio")
	}
	res := make([]*CaixasPagina, paginas)
	for i := range pags {
		if pags[i].temNivel && !pags[i].ruim {
			res[i] = &pags[i].caixas
		}
	}
	return res, nil
}
