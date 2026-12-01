package ocr

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"eprocia/internal/ocr/versao"
	"eprocia/internal/registro"
)

//go:generate go run ./versao/gerar

//go:embed embed
var EmbeddedFiles embed.FS

// arquivoVersao guarda, em cada diretório extraído, o versaoEmbutidos que o
// gravou. Com o carimbo igual basta comparar tamanhos, sem ler conteúdo.
const arquivoVersao = ".versao"

var (
	binDir       string
	popplerDir   string
	tessdataDirs = map[string]string{}
	initMu       sync.Mutex
)

// InitBinaries extracts poppler and tesseract to a temp directory; the
// tessdata of each mode is extracted on demand by tessdataDoModo.
// Success is cached for the process; a failure is not, so the next OCR call
// retries instead of failing until the app is restarted.
func InitBinaries() (string, error) {
	initMu.Lock()
	defer initMu.Unlock()
	if binDir != "" {
		return binDir, nil
	}

	tempDir, err := pastaBinarios()
	if err != nil {
		return "", err
	}
	if err := extrairBase(tempDir); err != nil {
		slog.Error("falha ao extrair os binários embutidos", "erro", err)
		return "", fmt.Errorf("falha ao extrair os binários embutidos: %w", err)
	}

	slog.Info("binários embutidos prontos")
	binDir = tempDir
	popplerDir = filepath.Join(tempDir, "poppler")
	return binDir, nil
}

// pastaBinarios cria a pasta de extração em %TEMP%.
func pastaBinarios() (string, error) {
	tempDir := filepath.Join(os.TempDir(), "eprocIA_bin")
	slog.Debug("verificando os binários embutidos", "pasta", tempDir)
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		slog.Error("falha ao criar a pasta dos binários", "erro", err)
		return "", fmt.Errorf("falha ao criar a pasta temporária dos binários: %w", err)
	}
	return tempDir, nil
}

// initPoppler extrai só o Poppler (sem tesseract nem tessdata) e devolve a
// pasta dele. É a base de InfoPDF e TextoPDF, que valem com o OCR desligado.
// Sucesso fica em cache; falha não.
func initPoppler() (string, error) {
	initMu.Lock()
	defer initMu.Unlock()
	if popplerDir != "" {
		return popplerDir, nil
	}
	tempDir, err := pastaBinarios()
	if err != nil {
		return "", err
	}
	if err := extrairSub(tempDir, "poppler"); err != nil {
		slog.Error("falha ao extrair o Poppler embutido", "erro", err)
		return "", fmt.Errorf("falha ao extrair o Poppler embutido: %w", err)
	}
	popplerDir = filepath.Join(tempDir, "poppler")
	return popplerDir, nil
}

// tessdataDoModo extrai, uma vez por processo, o tessdata do modo pedido.
func tessdataDoModo(base, modo string) (string, error) {
	initMu.Lock()
	defer initMu.Unlock()
	if dir, ok := tessdataDirs[modo]; ok {
		return dir, nil
	}
	dir, err := extrairTessdata(base, modo)
	if err != nil {
		return "", err
	}
	tessdataDirs[modo] = dir
	return dir, nil
}

// CalcularVersaoEmbutidos recalcula o carimbo de embed/; o teste o compara com
// a constante gerada para pegar um versao_embed.go esquecido.
func CalcularVersaoEmbutidos() (string, error) {
	return versao.Calcular(EmbeddedFiles, "embed")
}

func extrairBase(dest string) error {
	for _, sub := range []string{"poppler", "tesseract"} {
		if err := extrairSub(dest, sub); err != nil {
			return err
		}
	}
	return nil
}

// extrairSub sincroniza embed/<sub> com dest/<sub>.
func extrairSub(dest, sub string) error {
	fontes, err := arquivosDe("embed/" + sub)
	if err != nil {
		return err
	}
	return sincronizar(filepath.Join(dest, sub), fontes)
}

// extrairTessdata grava em dest/tessdata/<modo> o por.traineddata do modo e o
// eng.traineddata compartilhado, que o fallback do tesseract procura no mesmo
// TESSDATA_PREFIX.
func extrairTessdata(dest, modo string) (string, error) {
	fontes, err := arquivosDe("embed/tessdata/" + modo)
	if err != nil {
		return "", err
	}
	fontes = append(fontes, "embed/tessdata/eng.traineddata")
	dir := filepath.Join(dest, "tessdata", modo)
	if err := sincronizar(dir, fontes); err != nil {
		return "", err
	}
	return dir, nil
}

func arquivosDe(dir string) ([]string, error) {
	entradas, err := fs.ReadDir(EmbeddedFiles, dir)
	if err != nil {
		return nil, err
	}
	var fontes []string
	for _, e := range entradas {
		if !e.IsDir() {
			fontes = append(fontes, path.Join(dir, e.Name()))
		}
	}
	return fontes, nil
}

// sincronizar copia as fontes embutidas para dir. Com o carimbo da versão atual
// só regrava arquivo de tamanho diferente (gravação interrompida, por exemplo);
// sem ele, regrava tudo e grava o carimbo por último.
func sincronizar(dir string, fontes []string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	carimbo := filepath.Join(dir, arquivoVersao)
	atual := false
	if b, err := os.ReadFile(carimbo); err == nil && string(b) == versaoEmbutidos {
		atual = true
	}

	var buf []byte
	for _, src := range fontes {
		info, err := fs.Stat(EmbeddedFiles, src)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, path.Base(src))
		if atual {
			if st, err := os.Stat(dst); err == nil && st.Size() == info.Size() {
				continue
			}
		}
		if buf == nil {
			buf = make([]byte, 256<<10)
		}
		if err := copiarEmbutido(src, dst, buf); err != nil {
			return fmt.Errorf("falha ao extrair %s: %w", src, err)
		}
	}
	if atual {
		return nil
	}
	return os.WriteFile(carimbo, []byte(versaoEmbutidos), 0644)
}

// copiarEmbutido grava src em um temporário ao lado de dst e renomeia, para que
// uma cópia interrompida nunca fique com o nome final.
func copiarEmbutido(src, dst string, buf []byte) error {
	in, err := EmbeddedFiles.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".extraindo-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	// Os wrappers escondem ReadFrom/WriteTo para que io.CopyBuffer use buf em
	// vez de alocar 32 KB por arquivo.
	_, err = io.CopyBuffer(struct{ io.Writer }{tmp}, struct{ io.Reader }{in}, buf)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmpName, 0755)
	}
	if err == nil {
		err = os.Rename(tmpName, dst)
	}
	if err != nil {
		os.Remove(tmpName)
	}
	return err
}

// ferramentas reúne os caminhos dos executáveis e do tessdata de um modo.
type ferramentas struct {
	tess, pdftoppm, tessDir, popplerDir, tessdata string
}

func prepararFerramentas(mode string) (ferramentas, error) {
	binDir, err := InitBinaries()
	if err != nil {
		return ferramentas{}, err
	}
	f := ferramentas{
		tessDir:    filepath.Join(binDir, "tesseract"),
		popplerDir: filepath.Join(binDir, "poppler"),
	}
	f.tess = filepath.Join(f.tessDir, "tesseract.exe")
	f.pdftoppm = filepath.Join(f.popplerDir, "pdftoppm.exe")

	if _, err := os.Stat(f.tess); err != nil {
		return ferramentas{}, fmt.Errorf("tesseract.exe embutido não encontrado em %s: %w", f.tess, err)
	}
	if _, err := os.Stat(f.pdftoppm); err != nil {
		return ferramentas{}, fmt.Errorf("pdftoppm.exe embutido não encontrado em %s: %w", f.pdftoppm, err)
	}

	if mode != "fast" && mode != "normal" && mode != "best" {
		mode = "normal"
	}
	f.tessdata, err = tessdataDoModo(binDir, mode)
	if err != nil {
		slog.Error("falha ao extrair o tessdata", "modo", mode, "erro", err)
		return ferramentas{}, err
	}
	return f, nil
}

// dpiRender é a resolução das imagens do pdftoppm. O PGM não guarda a
// resolução, então o tesseract a recebe por --dpi.
const dpiRender = "150"

// renderizar grava em dir as páginas primeira..ultima como p-<n>.pgm. O PGM
// sai sem compressão: o PNG gastava cerca de 0,5 s por página só para
// codificar o que o tesseract decodifica em seguida.
func (f ferramentas) renderizar(ctx context.Context, pdfPath, dir string, primeira, ultima int) error {
	lg := registro.Logger(ctx)
	lg.Debug("pdftoppm", "primeira", primeira, "ultima", ultima)
	prazo := prazoDe(prazoRenderBase, prazoRenderPorPagina, ultima-primeira+1)
	err := rodarComPrazo(ctx, prazo, func(ctx context.Context) *exec.Cmd {
		cmd := exec.CommandContext(ctx, f.pdftoppm,
			"-f", strconv.Itoa(primeira),
			"-l", strconv.Itoa(ultima),
			"-gray",
			"-r", dpiRender,
			pdfPath,
			filepath.Join(dir, "p"),
		)
		prepareCmd(cmd)
		// As DLLs do Poppler são achadas pelo PATH.
		cmd.Env = append(os.Environ(), "PATH="+f.popplerDir+";"+os.Getenv("PATH"))
		return cmd
	})
	if err != nil {
		lg.Debug("pdftoppm falhou", "erro", err)
		return fmt.Errorf("falha no pdftoppm embutido: %w", err)
	}
	return nil
}

// separadorPaginas acumula a saída do tesseract e chama aoConcluir(i) quando
// chega o \f que separa a imagem i da seguinte. O tesseract escreve o separador
// antes do texto da próxima imagem, então a última só se conclui quando o
// processo termina.
type separadorPaginas struct {
	buf        []byte
	lidos      int
	concluidas int
	aoConcluir func(i int)
}

func (s *separadorPaginas) Write(p []byte) (int, error) {
	s.buf = append(s.buf, p...)
	s.separar()
	return len(p), nil
}

// ReadFrom lê direto para buf; sem ele o exec copiaria a saída por um buffer
// intermediário de 32 KB a cada processo.
func (s *separadorPaginas) ReadFrom(r io.Reader) (int64, error) {
	var total int64
	for {
		if cap(s.buf)-len(s.buf) < 512 {
			s.buf = slices.Grow(s.buf, max(4096, cap(s.buf)))
		}
		n, err := r.Read(s.buf[len(s.buf):cap(s.buf)])
		s.buf = s.buf[:len(s.buf)+n]
		total += int64(n)
		s.separar()
		if err == io.EOF {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
}

func (s *separadorPaginas) separar() {
	for {
		i := bytes.IndexByte(s.buf[s.lidos:], '\f')
		if i < 0 {
			break
		}
		s.lidos += i + 1
		if s.aoConcluir != nil {
			s.aoConcluir(s.concluidas)
		}
		s.concluidas++
	}
	s.lidos = len(s.buf)
}

// String devolve a saída com \n: no Windows o tesseract escreve a saída padrão
// em modo texto (\r\n), ao contrário do arquivo que gravava antes. O \r sai
// no próprio buf, para não copiar a saída duas vezes.
func (s *separadorPaginas) String() string {
	out := s.buf[:0]
	for i, b := range s.buf {
		if b == '\r' && i+1 < len(s.buf) && s.buf[i+1] == '\n' {
			continue
		}
		out = append(out, b)
	}
	s.buf, s.lidos = out, len(out)
	return string(out)
}

// reconhecer roda o tesseract em dir sobre entrada (uma imagem ou um arquivo
// com uma imagem por linha) e devolve o texto que ele escreve na saída padrão.
// Os caminhos são relativos a dir, para que um %TEMP% com acentos não dependa
// de como o tesseract decodifica o arquivo de lista. aoConcluir(i) é chamado
// uma vez por imagem, assim que o texto dela termina de chegar. paginas é o
// número de imagens, que define o prazo de cada execução do tesseract.
func (f ferramentas) reconhecer(ctx context.Context, dir, entrada string, paginas int, aoConcluir func(i int)) (string, error) {
	env := f.ambienteTesseract()
	// O fallback refaz as imagens que a primeira tentativa já avisou.
	avisadas := 0
	avisar := func(i int) {
		if i >= avisadas {
			avisadas = i + 1
			if aoConcluir != nil {
				aoConcluir(i)
			}
		}
	}
	rodar := func(args ...string) (string, error) {
		saida := &separadorPaginas{aoConcluir: avisar}
		err := rodarComPrazo(ctx, prazoDe(prazoOCRBase, prazoOCRPorPagina, paginas), func(ctx context.Context) *exec.Cmd {
			cmd := exec.CommandContext(ctx, f.tess, append([]string{entrada, "stdout"}, args...)...)
			cmd.Dir = dir
			cmd.Stdout = saida
			prepareCmd(cmd)
			cmd.Env = env
			return cmd
		})
		if err != nil {
			return "", err
		}
		avisar(saida.concluidas)
		return saida.String(), nil
	}

	lg := registro.Logger(ctx)
	lg.Debug("tesseract", "idioma", "por", "paginas", paginas)
	texto, err := rodar("--dpi", dpiRender, "-l", "por")
	if err != nil && (errors.Is(err, ErrPrazo) || ctx.Err() != nil) {
		// O fallback esgotaria o prazo de novo, ou já não tem para quem voltar.
		lg.Debug("tesseract em português interrompido", "erro", err)
		return "", fmt.Errorf("falha no tesseract embutido: %w", err)
	}
	if err != nil {
		avisarFalhaPortugues(lg, err)
		texto, err = rodar("--dpi", dpiRender)
		if err != nil {
			lg.Debug("tesseract com o modelo padrão falhou", "erro", err)
			return "", fmt.Errorf("falha no tesseract embutido: %w", err)
		}
	}
	return texto, nil
}

// ambienteTesseract é o ambiente de toda execução do tesseract: as DLLs pelo
// PATH, o tessdata do modo e uma thread só (o paralelismo é por processo).
func (f ferramentas) ambienteTesseract() []string {
	return append(os.Environ(),
		"PATH="+f.tessDir+";"+os.Getenv("PATH"),
		"TESSDATA_PREFIX="+f.tessdata,
		"OMP_NUM_THREADS=1",
		"OMP_THREAD_LIMIT=1",
	)
}

// avisarFalhaPortugues registra a falha do modelo português antes da tentativa
// com o modelo padrão. Este erro não sobe ao etl (o fallback o substitui): o
// código de saída e o stderr só chegam ao log por esta linha.
func avisarFalhaPortugues(lg *slog.Logger, err error) {
	attrs := []any{"erro", err}
	if ep, ok := errors.AsType[*ErroProcesso](err); ok {
		attrs = append(attrs, "codigo_saida", ep.Codigo)
		if ep.Stderr != "" {
			attrs = append(attrs, "stderr", ep.Stderr)
		}
	}
	lg.Warn("tesseract em português falhou; tentando o modelo padrão", attrs...)
}

// RunOCR faz o OCR de uma página do PDF no modo pedido (fast, normal ou best).
func RunOCR(ctx context.Context, pdfPath string, pageNum int, mode string) (string, error) {
	textos, err := ocrPaginas(ctx, pdfPath, []int{pageNum}, mode, nil)
	if err != nil {
		return "", err
	}
	return textos[0], nil
}

// RunOCRPaginas faz o OCR de várias páginas distintas do mesmo PDF e devolve os
// textos na ordem de paginas. Abre um pdftoppm por trecho contíguo e um único
// tesseract, que carrega o modelo uma vez para todas as páginas. aoConcluir,
// se não for nil, recebe cada número de página assim que o texto dela sai do
// tesseract, antes do fim do bloco.
func RunOCRPaginas(ctx context.Context, pdfPath string, paginas []int, mode string, aoConcluir func(pagina int)) ([]string, error) {
	return ocrPaginas(ctx, pdfPath, paginas, mode, aoConcluir)
}

func ocrPaginas(ctx context.Context, pdfPath string, paginas []int, mode string, aoConcluir func(pagina int)) ([]string, error) {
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
	defer func() {
		os.RemoveAll(tempDir)
	}()

	entrada, err := f.prepararEntrada(ctx, pdfPath, tempDir, paginas)
	if err != nil {
		return nil, err
	}
	var avisar func(i int)
	if aoConcluir != nil {
		avisar = func(i int) {
			if i < len(paginas) {
				aoConcluir(paginas[i])
			}
		}
	}
	texto, err := f.reconhecer(ctx, tempDir, entrada, len(paginas), avisar)
	if err != nil {
		return nil, err
	}
	lg.Debug("OCR concluído", "caracteres", len(texto))
	return separarPaginas(texto, len(paginas))
}

// separarPaginas corta o texto do tesseract numa parte por imagem. O tesseract
// separa o texto de cada imagem da lista com \f, sem separador depois da
// última, como na saída de uma imagem só.
func separarPaginas(texto string, imagens int) ([]string, error) {
	if imagens == 1 {
		return []string{texto}, nil
	}
	partes := strings.Split(texto, "\f")
	if len(partes) != imagens {
		return nil, fmt.Errorf("o tesseract devolveu %d páginas para %d imagens", len(partes), imagens)
	}
	return partes, nil
}

// prepararEntrada renderiza em dir as páginas pedidas e devolve a entrada do
// tesseract, relativa a dir: a imagem, com uma página, ou lista.txt, com uma
// imagem por linha na ordem de paginas.
func (f ferramentas) prepararEntrada(ctx context.Context, pdfPath, dir string, paginas []int) (string, error) {
	ordenadas := slices.Clone(paginas)
	slices.Sort(ordenadas)
	if len(slices.Compact(ordenadas)) != len(paginas) {
		return "", fmt.Errorf("páginas repetidas no pedido de OCR: %v", paginas)
	}
	for i := 0; i < len(ordenadas); {
		j := i
		for j+1 < len(ordenadas) && ordenadas[j+1] == ordenadas[j]+1 {
			j++
		}
		if err := f.renderizar(ctx, pdfPath, dir, ordenadas[i], ordenadas[j]); err != nil {
			return "", err
		}
		i = j + 1
	}

	// O pdftoppm completa o número com zeros conforme o total de páginas do
	// PDF (p-1.pgm, p-01.pgm...), então o nome é lido de volta do diretório.
	entradas, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("falha ao ler a pasta temporária do OCR: %w", err)
	}
	porPagina := make(map[int]string, len(entradas))
	for _, e := range entradas {
		num, ok := strings.CutPrefix(e.Name(), "p-")
		if num, ok2 := strings.CutSuffix(num, ".pgm"); ok && ok2 {
			if n, err := strconv.Atoi(num); err == nil {
				porPagina[n] = e.Name()
			}
		}
	}
	nomes := make([]string, len(paginas))
	for i, p := range paginas {
		nome, ok := porPagina[p]
		if !ok {
			return "", fmt.Errorf("imagem da página %d não encontrada na pasta temporária do OCR", p)
		}
		nomes[i] = nome
	}

	if len(nomes) == 1 {
		return nomes[0], nil
	}
	entrada := "lista.txt"
	if err := os.WriteFile(filepath.Join(dir, entrada), []byte(strings.Join(nomes, "\n")+"\n"), 0644); err != nil {
		return "", fmt.Errorf("falha ao gravar a lista de imagens do OCR: %w", err)
	}
	return entrada, nil
}
