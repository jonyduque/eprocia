package etl

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	stdRuntime "runtime"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"eprocia/internal/models"
	"eprocia/internal/ocr"
	"eprocia/internal/registro"
	"eprocia/internal/saida"

	"github.com/dslipak/pdf"
)

// contarPaginasPDF é uma variável para que os testes simulem um panic da biblioteca de PDF.
var contarPaginasPDF = func(r io.ReaderAt, size int64) (*pdf.Reader, int, error) {
	reader, err := pdf.NewReader(r, size)
	if err != nil {
		return nil, 0, err
	}
	return reader, reader.NumPage(), nil
}

// aoFimDaPreContagem deixa os testes inspecionarem a memória de PDFs retida
// entre a pré-contagem e o processamento.
var aoFimDaPreContagem func(mem *memoriaPDF)

// Tetos para manter PDFs extraídos do ZIP em memória. Acima deles o PDF vai
// para um temporário em disco.
const (
	maxPDFEmMemoria      = 32 << 20
	maxTotalPDFEmMemoria = 256 << 20
)

// fontePDF é um PDF extraído do ZIP uma única vez: em memória até o teto, ou
// num temporário cujo handle fica aberto. Reabrir um arquivo recém-gravado
// custa dezenas de ms no Windows (antivírus), e PDFs sem OCR nem precisam de
// disco: o temporário só é gravado quando alguma página vai ao OCR.
type fontePDF struct {
	mu        sync.Mutex
	dados     []byte
	arq       *os.File
	caminho   string
	tamanho   int64
	reservado int64
	mem       *memoriaPDF

	leitor  *pdf.Reader
	paginas int
}

func (f *fontePDF) readerAt() io.ReaderAt {
	if f.arq != nil {
		return f.arq
	}
	return bytes.NewReader(f.dados)
}

// materializar devolve um caminho em disco para o OCR, gravando o temporário
// na primeira chamada.
func (f *fontePDF) materializar() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.caminho != "" {
		return f.caminho, nil
	}
	tmp, err := os.CreateTemp("", "eprocia_pdf_*.pdf")
	if err != nil {
		return "", err
	}
	_, err = tmp.Write(f.dados)
	if errClose := tmp.Close(); err == nil {
		err = errClose
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	f.caminho = tmp.Name()
	return f.caminho, nil
}

// memoriaPDF limita os bytes de PDF em memória num ZIP e reaproveita os
// buffers entre a pré-contagem e o processamento, que extraem o mesmo PDF duas
// vezes. Vive só durante um ProcessZip: um pool global retinha os buffers entre
// ZIPs e elevava o pico de memória. Canal nil (valor zero) desliga o reuso.
type memoriaPDF struct {
	disponivel atomic.Int64
	bufs       chan []byte
}

func (m *memoriaPDF) buffer(tamanho int64) []byte {
	select {
	case b := <-m.bufs:
		if int64(cap(b)) >= tamanho {
			return b[:tamanho]
		}
	default:
	}
	return make([]byte, tamanho)
}

func (m *memoriaPDF) devolver(b []byte) {
	select {
	case m.bufs <- b[:0]:
	default:
	}
}

// flateReciclavel devolve o descompressor a uma lista livre ao fechar. O pool
// do archive/zip é esvaziado a cada GC e, com cada PDF lido duas vezes, a
// janela de 32 KB realocada por entrada pesava no B/op.
type flateReciclavel struct {
	io.ReadCloser
	livres chan io.ReadCloser
}

func (f *flateReciclavel) Close() error {
	if f.ReadCloser == nil {
		return nil
	}
	err := f.ReadCloser.Close()
	select {
	case f.livres <- f.ReadCloser:
	default:
	}
	f.ReadCloser = nil
	return err
}

func descompressorReciclavel(livres chan io.ReadCloser) zip.Decompressor {
	return func(r io.Reader) io.ReadCloser {
		select {
		case fr := <-livres:
			if err := fr.(flate.Resetter).Reset(r, nil); err == nil {
				return &flateReciclavel{fr, livres}
			}
		default:
		}
		return &flateReciclavel{flate.NewReader(r), livres}
	}
}

// liberar fecha o handle antes de remover o temporário (no Windows, os.Remove
// falha com o arquivo aberto) e devolve a memória reservada ao orçamento.
func (f *fontePDF) liberar() {
	f.liberarBuffer(true)
}

// liberarBuffer com reusar=false não devolve o buffer ao pool: depois de um
// panic, goroutines de OCR do documento ainda podem lê-lo.
func (f *fontePDF) liberarBuffer(reusar bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.arq != nil {
		f.arq.Close()
		f.arq = nil
	}
	if f.caminho != "" {
		os.Remove(f.caminho)
		f.caminho = ""
	}
	if f.reservado > 0 {
		f.mem.disponivel.Add(f.reservado)
		f.reservado = 0
	}
	if reusar && f.dados != nil {
		f.mem.devolver(f.dados)
	}
	f.dados = nil
	f.leitor = nil
}

// manterSoDisco devolve a memória de um PDF já gravado em disco e fica só com o
// temporário, que liberar remove depois. Serve ao PDF aberto pelo Poppler, que
// só o lê do disco: guardá-lo assim entre a pré-contagem e o worker não pesa
// no teto de memória nem grava o temporário duas vezes.
func (f *fontePDF) manterSoDisco() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reservado > 0 {
		f.mem.disponivel.Add(f.reservado)
		f.reservado = 0
	}
	if f.dados != nil {
		f.mem.devolver(f.dados)
	}
	f.dados = nil
	f.leitor = nil
}

// errAvulsoNaoConferido é a leitura de um PDF avulso que não passou em
// LerEntrada (Tamanho 0) e ainda assim trouxe bytes: o estado do arquivo não é
// o conferido. Vai ao TXT como falha de disco (textoErroSaida), nunca como
// arquivo trocado.
var errAvulsoNaoConferido = &fs.PathError{Op: "read", Err: errors.New("PDF avulso não passou na conferência de LerEntrada")}

// errArquivoMudou é a leitura de um PDF avulso cujo tamanho não é mais o
// conferido por LerEntrada (maior, menor ou zerado): o arquivo foi trocado
// entre a conferência e a leitura. É a única linha a trocar se a frase mudar.
var errArquivoMudou = errors.New("o arquivo mudou durante a leitura")

// errAvulsoMudou escolhe o erro de um PDF avulso lido com tamanho diferente
// do declarado: sem conferência (Tamanho 0), falha de disco; senão, arquivo
// trocado.
func errAvulsoMudou(tamanho int64) error {
	if tamanho == 0 {
		return errAvulsoNaoConferido
	}
	return errArquivoMudou
}

// extrairPDF lê o documento (entrada do ZIP ou PDF avulso, por f.Abrir) para
// memória, se couber no orçamento, ou para um temporário próprio em disco
// mantido aberto. O caminho de um PDF avulso nunca vira fontePDF.caminho: só o
// temporário é apagado em liberar.
func extrairPDF(f models.ProcessFile, mem *memoriaPDF) (*fontePDF, error) {
	zr, err := f.Abrir()
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	tamanho := f.Tamanho
	if tamanho <= maxPDFEmMemoria {
		if mem.disponivel.Add(-tamanho) >= 0 {
			dados := mem.buffer(tamanho)
			_, err := io.ReadFull(zr, dados)
			if err == nil {
				// Lê até o EOF para o archive/zip conferir o CRC e para não
				// truncar calado uma entrada maior que o tamanho declarado.
				var extra [1]byte
				if n, errEOF := zr.Read(extra[:]); n > 0 && f.Avulso {
					err = errAvulsoMudou(tamanho)
				} else if n > 0 {
					err = fmt.Errorf("entrada do ZIP maior que o tamanho declarado")
				} else if errEOF != io.EOF {
					err = errEOF
				}
			} else if f.Avulso && (errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)) {
				// O PDF encolheu (ou zerou) depois da conferência.
				err = errAvulsoMudou(tamanho)
			}
			if err != nil {
				mem.disponivel.Add(tamanho)
				return nil, err
			}
			return &fontePDF{dados: dados, tamanho: tamanho, reservado: tamanho, mem: mem}, nil
		}
		mem.disponivel.Add(tamanho)
	}

	tmp, err := os.CreateTemp("", "eprocia_pdf_*.pdf")
	if err != nil {
		return nil, err
	}
	n, err := io.Copy(tmp, zr)
	if err == nil && f.Avulso && n != tamanho {
		err = errAvulsoMudou(tamanho)
	}
	if err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, err
	}
	return &fontePDF{arq: tmp, caminho: tmp.Name(), tamanho: n, mem: mem}, nil
}

// tipoOmitido devolve o tipo do documento quando ele está em cfg.OmitirTipos,
// ou "" quando o documento é lido.
func tipoOmitido(cfg *models.Config, docName string) string {
	if tipo := tipoDocumento(docName); tipo != "" && slices.Contains(cfg.OmitirTipos, tipo) {
		return tipo
	}
	return ""
}

// contarPaginas abre o leitor do PDF uma vez; ele é reaproveitado por
// ParsePages. A biblioteca pode entrar em panic com arquivo malformado.
func (f *fontePDF) contarPaginas() (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			n, err = 0, fmt.Errorf("panic ao ler PDF: %v", r)
		}
	}()
	reader, n, err := contarPaginasPDF(f.readerAt(), f.tamanho)
	if err != nil {
		return 0, err
	}
	f.leitor, f.paginas = reader, n
	return n, nil
}

// executarOCR e executarOCRPaginas são o OCR real; os testes os trocam para
// simular falhas sem rodar o tesseract.
var (
	executarOCR        = ocr.RunOCR
	executarOCRPaginas = ocr.RunOCRPaginas
)

// forcarOCREfetivo diz se o Forçar OCR vale neste ZIP: com ocr_mode "none" o
// valor salvo é preservado, mas não tem efeito.
func forcarOCREfetivo(cfg *models.Config) bool {
	return cfg.ForcarOCR && cfg.OcrMode != "none"
}

// gerarSaida monta o .txt a partir do mapa de eventos; os testes a trocam para
// ver o mapa que o pipeline montou.
var gerarSaida = GerarSaida

// Pipeline orchestrates the entire extraction process. It emits no Wails
// events: progress reaches the frontend through the Queue.
type Pipeline struct {
	// AoVerTipos recebe os códigos de tipo dos documentos do item, distintos e
	// em ordem alfabética, inclusive os omitidos. É chamado na goroutine do
	// item, uma vez por execução e só quando há algum código, antes da
	// pré-contagem. PDF avulso e nome sem "Evento N - " não entram. O App o
	// define antes de a fila processar; nil não registra nada.
	AoVerTipos func(codigos []string)
}

// NewPipeline creates a new Pipeline instance.
func NewPipeline() *Pipeline {
	return &Pipeline{}
}

// Entrada é o que um item da fila manda processar: um ZIP só (Kind "zip") ou
// uma lista de PDFs avulsos (Kind "pdf"); Kind vazio aceita o que LerEntrada
// reconhecer. SaidaAnterior é o TXT que o item gerou antes (reprocessamento de
// item de PDF), regravado se ainda pertencer ao item e existir.
type Entrada struct {
	Kind          string
	Caminhos      []string
	SaidaAnterior string
}

// ProcessarEntrada processa uma Entrada e grava o TXT pela regra de
// internal/saida.
func (p *Pipeline) ProcessarEntrada(ctx context.Context, e Entrada, cfg *models.Config, onProgress func(progress float64, message string, processedDocs, totalDocs, processedPages, totalPages int), atv *Atividade) (string, int, int, int, error) {
	// O logger do ctx já traz o item_id (Queue.processItem); as linhas de ZIP
	// e de documento são INFO, as por página ficam em Debug.
	lg := registro.Logger(ctx)
	inicio := time.Now()
	var bytesTxt int
	var rel *models.RelatorioZip
	out, docs, paginas, tokens, err := p.processarEntrada(ctx, lg, e, cfg, onProgress, atv, &bytesTxt, &rel)
	duracao := time.Since(inicio)
	attrs := []any{"zip", nomeDaEntrada(e), "duracao_ms", duracao.Milliseconds(),
		"bytes_txt", bytesTxt, "tokens", tokens}
	switch {
	case err == nil:
		if rel != nil {
			rel.Tempo.TotalMs = duracao.Milliseconds()
			atv.definirRelatorio(rel)
			attrs = append(attrs, slog.Any("relatorio", rel))
		}
		lg.Info("zip concluído", attrs...)
	case ctx.Err() != nil && errors.Is(err, ctx.Err()):
		lg.Info("zip cancelado", attrs...)
	default:
		lg.Warn("zip com erro", append(attrs, atributosErro(err)...)...)
	}
	return out, docs, paginas, tokens, err
}

// nomeDaEntrada é o atributo "zip" das linhas de log: o nome do ZIP ou do
// primeiro PDF recebido.
func nomeDaEntrada(e Entrada) string {
	if len(e.Caminhos) == 0 {
		return ""
	}
	return filepath.Base(e.Caminhos[0])
}

// ProcessZip extracts, parses, OCRs (if needed), sorts, and formats a ZIP file.
// It returns the output path, document and page counts and the estimated tokens.
func (p *Pipeline) ProcessZip(ctx context.Context, zipPath string, cfg *models.Config, onProgress func(progress float64, message string, processedDocs, totalDocs, processedPages, totalPages int)) (string, int, int, int, error) {
	return p.ProcessarEntrada(ctx, Entrada{Kind: "zip", Caminhos: []string{zipPath}}, cfg, onProgress, nil)
}

// ProcessZipComAtividade é ProcessZip registrando em atv o estado de cada
// documento e dos processos de OCR. atv pode ser nil.
func (p *Pipeline) ProcessZipComAtividade(ctx context.Context, zipPath string, cfg *models.Config, onProgress func(progress float64, message string, processedDocs, totalDocs, processedPages, totalPages int), atv *Atividade) (string, int, int, int, error) {
	return p.ProcessarEntrada(ctx, Entrada{Kind: "zip", Caminhos: []string{zipPath}}, cfg, onProgress, atv)
}

func (p *Pipeline) processarEntrada(ctx context.Context, lg *slog.Logger, e Entrada, cfg *models.Config, onProgress func(progress float64, message string, processedDocs, totalDocs, processedPages, totalPages int), atv *Atividade, bytesTxt *int, rel **models.RelatorioZip) (string, int, int, int, error) {
	var fases fasesZip
	// 1. Lê a entrada: um ZIP ou uma lista de PDFs avulsos. Os workers só
	// chamam f.Abrir dentro deste escopo, antes do rc.Close.
	inicioFase := time.Now()
	files, rc, err := LerEntrada(e.Caminhos)
	fases.abrir = time.Since(inicioFase)
	if err != nil {
		return "", 0, 0, 0, comEtapa(EtapaAbrirZip, err)
	}
	defer rc.Close()
	zr, ehZip := rc.(*zip.ReadCloser)
	tipo := "pdf"
	if ehZip {
		tipo = "zip"
	}
	if e.Kind != "" && e.Kind != tipo {
		return "", 0, 0, 0, comEtapa(EtapaAbrirZip, ErrTipoNaoSuportado)
	}

	if len(files) == 0 && ehZip {
		errNoFiles := fmt.Errorf("no PDF or HTML documents found in ZIP")
		return "", 0, 0, 0, comEtapa(EtapaAbrirZip, errNoFiles)
	}

	var bytesZip int64
	if ehZip {
		if st, errStat := os.Stat(e.Caminhos[0]); errStat == nil {
			bytesZip = st.Size()
		}
	} else {
		for _, f := range files {
			bytesZip += f.Tamanho
		}
	}
	nPDF, nHTML := 0, 0
	for _, f := range files {
		if f.Extension == ".pdf" {
			nPDF++
		} else {
			nHTML++
		}
	}
	lg.Info("zip iniciado", "zip", nomeDaEntrada(e), "bytes", bytesZip, "pdf", nPDF, "html", nHTML,
		slog.Group("config", "ocr_mode", cfg.OcrMode, "cleaning_level", cfg.CleaningLevel,
			"forcar_ocr", forcarOCREfetivo(cfg), "forcar_ocr_pedido", cfg.ForcarOCR))

	// 2. Sort documents chronologically and naturally
	SortProcessFiles(files)

	// Define active worker limits based on CPU count
	numWorkers := max(stdRuntime.NumCPU()-1, 1)

	// Pré-contagem das páginas para o progresso, sem tocar o disco para PDFs que
	// cabem em memória. É serial e não retém os PDFs para o processamento: com
	// cada um em memória, extrair de novo custa pouco, e reter todos (ou contar
	// em paralelo) elevava o pico de memória.
	totalFiles := len(files)
	fontes := make([]*fontePDF, totalFiles)
	contagens := make([]int, totalFiles)
	contados := make([]bool, totalFiles)
	// Preenchidas só aqui, em thread única; os workers só as leem.
	viaPoppler := make([]bool, totalFiles)
	errosAbertura := make([]error, totalFiles)
	// Listas livres pequenas: reaproveitam buffers e descompressores entre as
	// duas extrações de cada PDF sem segurar memória de todos os workers.
	mem := &memoriaPDF{bufs: make(chan []byte, 2)}
	mem.disponivel.Store(maxTotalPDFEmMemoria)
	if ehZip {
		zr.RegisterDecompressor(zip.Deflate, descompressorReciclavel(make(chan io.ReadCloser, 2)))
	}
	// Libera os PDFs extraídos em qualquer saída, inclusive por panic.
	defer func() {
		for _, fonte := range fontes {
			if fonte != nil {
				fonte.liberar()
			}
		}
	}()

	// O tipo omitido (H10) é decidido antes da pré-contagem: o documento
	// omitido só tem as páginas contadas pela biblioteca, como antes do segundo
	// leitor, e nunca vai ao Poppler. Não vale para o PDF avulso: quem o soltou
	// quer aquele PDF.
	tiposOmitidos := make([]string, totalFiles)
	for i, f := range files {
		if !f.Avulso {
			tiposOmitidos[i] = tipoOmitido(cfg, f.DocName)
		}
	}
	// O catálogo de tipos registra os códigos do item, omitidos inclusive, uma
	// vez por execução e antes da pré-contagem.
	if p.AoVerTipos != nil {
		if c := codigosVistos(files); len(c) > 0 {
			p.AoVerTipos(c)
		}
	}

	inicioFase = time.Now()
	for i, f := range files {
		contagens[i] = 1
		if f.Extension != ".pdf" {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		fonte, err := extrairPDF(f, mem)
		if err == nil && tiposOmitidos[i] != "" {
			var n int
			if n, err = fonte.contarPaginas(); err == nil {
				contagens[i], contados[i] = n, true
			}
			// O worker do omitido não lê a fonte: nem o temporário em disco
			// (PDF acima do teto) fica aberto até o fim do ZIP.
			fonte.liberar()
		} else if err == nil {
			var ab aberturaPDF
			// As linhas da abertura (segundo leitor) levam o documento.
			ctxAb := registro.ComLogger(ctx, lg.With("doc_id", i, "doc", f.DocName))
			if ab, err = abrirPDF(ctxAb, fonte); err == nil {
				contagens[i], contados[i], viaPoppler[i] = ab.paginas, true, ab.poppler
			} else if ctx.Err() == nil {
				// Os dois leitores falharam (ou senha): decidido aqui, o worker
				// não tenta de novo.
				errosAbertura[i] = err
			}
			switch {
			case err == nil && fonte.arq != nil:
				// O temporário em disco (PDF acima do teto) fica aberto para não
				// ser gravado duas vezes.
				fontes[i] = fonte
			case err == nil && ab.poppler:
				// O Poppler só lê do disco: fica o temporário, sai a memória.
				fonte.manterSoDisco()
				fontes[i] = fonte
			default:
				fonte.liberar()
			}
		}
		// O erro de abertura volta na linha "documento concluído"; aqui só sai
		// em Warn o que ela não traz (contagem do omitido, extração do ZIP).
		if err != nil && ctx.Err() == nil && errosAbertura[i] == nil {
			lg.Warn("falha na pré-contagem de páginas", append([]any{"doc_id", i, "doc", f.DocName}, atributosErro(err)...)...)
		}
	}
	fases.preContagem = time.Since(inicioFase)
	if aoFimDaPreContagem != nil {
		aoFimDaPreContagem(mem)
	}
	if err := ctx.Err(); err != nil {
		lg.Debug("cancelado durante a pré-contagem de páginas")
		return "", 0, 0, 0, err
	}

	totalPagesAll := 0
	for i := range files {
		totalPagesAll += contagens[i]
	}
	lg.Debug("pré-contagem concluída", "documentos", totalFiles, "paginas", totalPagesAll)

	eventos := make(map[string]any)

	// Group files by EventNum to pre-populate map
	eventsMap := make(map[int][]int)
	var eventNums []int
	for i, f := range files {
		if _, exists := eventsMap[f.EventNum]; !exists {
			eventNums = append(eventNums, f.EventNum)
		}
		eventsMap[f.EventNum] = append(eventsMap[f.EventNum], i)
	}

	// Initialize the events map structure. Cada goroutine recebe o mapa de
	// páginas do seu documento por índice: a chave do documento leva o índice
	// porque o ZIP aceita duas entradas com o mesmo caminho, e elas não podem
	// dividir o mesmo mapa.
	paginasDoc := make([]map[string]any, totalFiles)
	docsMap := make([]map[string]any, totalFiles)
	omitidos := make([]bool, totalFiles)
	for _, eventNum := range eventNums {
		eventKey := fmt.Sprintf("%d", eventNum)
		documentosMap := make(map[string]any)
		eventos[eventKey] = map[string]any{
			"index":      eventNum,
			"documentos": documentosMap,
		}

		for index, i := range eventsMap[eventNum] {
			paginasDoc[i] = make(map[string]any)
			doc := map[string]any{
				"index":   index + 1,
				"nome":    files[i].DocName,
				"paginas": paginasDoc[i],
			}
			// As chaves novas entram só aqui, antes das goroutines.
			if tipo := tiposOmitidos[i]; tipo != "" {
				doc["omitido"] = tipo
				doc["total_paginas"] = contagens[i]
				omitidos[i] = true
			}
			docsMap[i] = doc
			documentosMap[fmt.Sprintf("%d:%s", i, files[i].Name)] = doc
		}
	}

	docsAtv := make([]AtividadeDoc, totalFiles)
	for i, f := range files {
		docsAtv[i] = AtividadeDoc{Nome: f.DocName, Evento: f.EventNum, Estado: DocAguardando, Paginas: contagens[i]}
	}
	atv.iniciar(docsAtv, numWorkers, numWorkers)

	// O OCR de todo o ZIP divide um semáforo de numWorkers vagas. Cada documento
	// recebe os seus executores, que marcam na atividade as páginas em OCR só
	// depois de conseguir a vaga.
	medidas := &medidasOCR{}
	ocrZip := &ocrDoZip{sem: make(chan struct{}, numWorkers), atv: atv, modo: cfg.OcrMode, medidas: medidas}
	// Cada documento escreve só o seu estatDoc; a soma vem depois de wg.Wait().
	estats := make([]estatDoc, totalFiles)

	var processedDocsVal atomic.Int32
	var processedPagesVal atomic.Int32

	// Progress reporting helper. Os contadores são lidos fora de qualquer trava,
	// então dois documentos podem entregar valores fora de ordem: a fila só
	// aceita avanço (ver Queue.processItem).
	reportProgress := func(msg string) {
		pDocs := int(processedDocsVal.Load())
		pPages := int(processedPagesVal.Load())

		progress := 0.0
		if totalPagesAll > 0 {
			progress = min(float64(pPages)/float64(totalPagesAll), 1)
		}

		if onProgress != nil {
			onProgress(progress, msg, pDocs, totalFiles, pPages, totalPagesAll)
		}
	}

	// 3. Process documents concurrently, bounded by docSem to prevent file descriptor/memory exhaustion
	var wg sync.WaitGroup
	var errParseFirst error
	var errMu sync.Mutex

	docSem := make(chan struct{}, numWorkers)

	inicioFase = time.Now()
	for i, f := range files {
		wg.Go(func() {
			paginasMap, docMap := paginasDoc[i], docsMap[i]
			// O logger do documento leva doc_id (o índice no ZIP, que distingue
			// entradas de mesmo nome) e vai no ctx para o leitor de PDF.
			lgDoc := lg.With("doc_id", i)
			ctxDoc := registro.ComLogger(ctx, lgDoc)
			inicioDoc := time.Now()
			// inicioVaga: quando o documento conseguiu a vaga em docSem.
			var inicioVaga time.Time
			// Leitura, detalhe e erro do documento, para a linha final.
			var leituraDoc Leitura
			var detalheDoc string
			var errDoc error
			// Páginas deste documento já contadas no progresso. O OCR em lote
			// avisa páginas de outras goroutines, por isso o contador é atômico.
			var feitas atomic.Int32
			contarPagina := func() {
				feitas.Add(1)
				processedPagesVal.Add(1)
				atv.docPagina(i)
			}
			// encerrar fecha o documento em qualquer saída que não seja
			// cancelamento: conta o documento e completa as páginas que a
			// pré-contagem previa e não foram avisadas (um PDF que falhou ao
			// abrir), para os contadores chegarem ao total.
			var encerrado bool
			encerrar := func(msgErro, msgProgresso string) {
				if encerrado {
					return
				}
				encerrado = true
				attrs := []any{"doc", f.DocName, "evento", f.EventNum, "extensao", f.Extension,
					"bytes", f.Tamanho, "paginas", contagens[i]}
				leitura := string(leituraDoc)
				switch {
				case omitidos[i]:
					// Omitido por tipo: o arquivo nem é aberto, não há leitor.
					leitura = "omitido"
					attrs = append(attrs, "omitido", tiposOmitidos[i])
				case f.Extension == ".pdf":
					leitor := "biblioteca"
					if viaPoppler[i] {
						leitor = "poppler"
					}
					attrs = append(attrs, "leitor", leitor)
				}
				estado := DocConcluido
				if msgErro != "" {
					estado = DocErro
				}
				var est estatDoc
				switch {
				case omitidos[i]:
					est.estado = estatOmitido
				case leituraDoc.NaoLido():
					est.estado, est.leitura = estatNaoLido, leituraDoc
					est.paginas = len(paginasMap)
				default:
					est = estatDeLido(paginasMap)
					est.leitura = leituraDoc
				}
				if !inicioVaga.IsZero() {
					est.duracao = time.Since(inicioVaga)
				}
				estats[i] = est
				attrs = append(attrs, "estado", estado, "leitura", leitura, "detalhe", detalheDoc,
					"duracao_ms", time.Since(inicioDoc).Milliseconds())
				if est.estado == estatLido {
					attrs = append(attrs, "categorias", est.categorias)
				}
				// Com erro, WARN; concluído, não lido sem erro e omitido, INFO.
				nivel := slog.LevelInfo
				if errDoc != nil {
					nivel = slog.LevelWarn
				}
				lgDoc.Log(ctxDoc, nivel, "documento concluído", append(attrs, atributosErro(errDoc)...)...)
				if falta := contagens[i] - int(feitas.Load()); falta > 0 {
					processedPagesVal.Add(int32(falta))
				}
				processedDocsVal.Add(1)
				atv.docFim(i, msgErro)
				reportProgress(msgProgresso)
			}
			marcarErro := func(conteudo string) {
				for k := range paginasMap {
					delete(paginasMap, k)
				}
				paginasMap["1"] = map[string]any{
					"index":   1,
					"ocr":     false,
					"content": conteudo,
				}
			}
			// naoLido encerra um documento sem texto: o marcador (se houver)
			// continua no .txt, o painel recebe a frase e o texto técnico fica
			// no detalhe. Sem marcador, as páginas já lidas ficam como estão.
			naoLido := func(l Leitura, marcador, detalhe, msgProgresso string) {
				if marcador != "" {
					marcarErro(marcador)
				}
				docMap["nao_lido"] = l.Frase()
				leituraDoc, detalheDoc = l, detalhe
				atv.docLeitura(i, l, detalhe)
				encerrar(l.Frase(), msgProgresso)
			}

			// Um panic não recuperado neste goroutine derruba o app inteiro; o
			// documento é marcado com erro e os demais seguem.
			var fonteDoc *fontePDF
			defer func() {
				r := recover()
				if r == nil {
					return
				}
				lgDoc.Error("pânico ao processar o documento", "doc", f.DocName, "erro", fmt.Sprint(r),
					"pilha", string(debug.Stack()))
				// Um panic depois de encerrar (no onProgress, por exemplo) não
				// reescreve um documento que já terminou.
				if encerrado {
					return
				}
				if fonteDoc != nil {
					fonteDoc.liberarBuffer(false)
				}
				errDoc = fmt.Errorf("panic: %v", r)
				texto := textoErroSaida(fmt.Errorf("%v", r))
				naoLido(LeituraIlegivel, fmt.Sprintf("[ERRO ao processar documento: %s]", texto),
					texto, fmt.Sprintf("Erro ao processar %s", f.DocName))
			}()

			// Acquire slot for document processing
			select {
			case docSem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-docSem }()
			inicioVaga = time.Now()

			// Check for context cancellation before starting
			if err := ctx.Err(); err != nil {
				return
			}
			// Tipo omitido: o arquivo não é aberto nem passa por OCR; encerrar
			// completa as páginas pré-contadas.
			if omitidos[i] {
				atv.mudar(i, func(d *AtividadeDoc) { d.Feitas = d.Paginas })
				encerrar("", fmt.Sprintf("Omitido %d/%d: %s", int(processedDocsVal.Load())+1, totalFiles, f.DocName))
				return
			}
			atv.docLendo(i)

			if f.Extension == ".pdf" {
				if e := errosAbertura[i]; e != nil {
					// abrirPDF já monta o erro com o resumo da biblioteca e a
					// frase fixa do segundo leitor; vetarCaminho é a rede de
					// segurança. A linha "documento concluído" leva o erro
					// inteiro, para o "detalhe no log" valer quando ela dispara.
					errDoc = comEtapa(EtapaLerPDF, e)
					texto := vetarCaminho(e.Error())
					naoLido(classificarErro(e), fmt.Sprintf("[ERRO ao analisar PDF: %s]", texto),
						texto, fmt.Sprintf("Erro ao analisar %s", f.DocName))
					return
				}
				fonte := fontes[i]
				if fonte == nil {
					var err error
					fonte, err = extrairPDF(f, mem)
					if err != nil {
						errDoc = comEtapa(EtapaLerPDF, err)
						texto := textoErroSaida(err)
						formato := "[ERRO ao extrair PDF do ZIP: %s]"
						if f.Avulso {
							formato = "[ERRO ao abrir PDF: %s]"
						}
						naoLido(classificarErro(err), fmt.Sprintf(formato, texto),
							texto, fmt.Sprintf("Erro ao abrir %s", f.DocName))
						return
					}
					fontes[i] = fonte
				}
				fonteDoc = fonte

				ocrRunner, ocrEmLote := ocrZip.doDoc(i)
				parser := NewPDFParserDeLeitor(fonte.readerAt(), fonte.tamanho, f.DocName, fonte.materializar).
					comOCREmLote(ocrEmLote, numWorkers).comMedidas(medidas).
					comForcarOCR(forcarOCREfetivo(cfg))
				if viaPoppler[i] {
					parser.comPoppler(contagens[i])
				} else if fonte.leitor != nil {
					parser.comLeitor(fonte.leitor, fonte.paginas)
				} else if contados[i] {
					parser.comPaginas(contagens[i])
				}
				pdfPages, errParse := parser.ParsePages(ctxDoc, cfg.OcrMode != "none", ocrRunner, func(pageNum int) {
					contarPagina()
					pDocs := int(processedDocsVal.Load())
					reportProgress(fmt.Sprintf("Processando %s (pág. %d/%d) [Docs: %d/%d]", f.DocName, pageNum, contagens[i], pDocs, totalFiles))
				})
				fonte.liberar()

				if errParse != nil {
					if ctx.Err() != nil {
						lgDoc.Debug("cancelado durante a leitura do PDF")
						errMu.Lock()
						if errParseFirst == nil {
							errParseFirst = ctx.Err()
						}
						errMu.Unlock()
						return
					}
					errDoc = comEtapa(EtapaLerPDF, errParse)
					texto := textoErroSaida(errParse)
					naoLido(classificarErro(errParse), fmt.Sprintf("[ERRO ao analisar PDF: %s]", texto),
						texto, fmt.Sprintf("Erro ao analisar %s", f.DocName))
					return
				}

				// Copy the pages map returned by ParsePages into the document's paginas map
				maps.Copy(paginasMap, pdfPages)
			} else if f.Extension == ".html" || f.Extension == ".htm" {
				zipReader, err := f.Abrir()
				if err != nil {
					errDoc = comEtapa(EtapaHTML, err)
					texto := textoErroSaida(err)
					naoLido(classificarErro(err), fmt.Sprintf("[ERRO ao abrir arquivo no ZIP: %s]", texto),
						texto, fmt.Sprintf("Erro ao abrir %s", f.DocName))
					return
				}

				htmlText, errParse := ExtractTextFromHTML(zipReader)
				zipReader.Close()
				if errParse != nil {
					errDoc = comEtapa(EtapaHTML, errParse)
					texto := textoErroSaida(errParse)
					naoLido(classificarErro(errParse), fmt.Sprintf("[ERRO ao analisar HTML: %s]", texto),
						texto, fmt.Sprintf("Erro ao analisar HTML %s", f.DocName))
					return
				}
				paginasMap["1"] = map[string]any{
					"index":   1,
					"ocr":     false,
					"content": htmlText,
				}
				contarPagina()
			}

			l := classificarPaginas(paginasMap, viaPoppler[i])
			if l.NaoLido() {
				naoLido(l, "", "", fmt.Sprintf("Concluído %d/%d: %s", int(processedDocsVal.Load())+1, totalFiles, f.DocName))
				return
			}
			leituraDoc = l
			classificarCategorias(ctxDoc, lgDoc.With("doc", f.DocName), paginasMap)
			atv.docLeitura(i, l, "")
			encerrar("", fmt.Sprintf("Concluído %d/%d: %s", int(processedDocsVal.Load())+1, totalFiles, f.DocName))
		})
	}

	wg.Wait()
	fases.leituraParede = time.Since(inicioFase)

	if errParseFirst != nil {
		return "", 0, 0, 0, errParseFirst
	}

	// Double check for context cancellation before generating/writing the file
	if err := ctx.Err(); err != nil {
		lg.Debug("cancelado antes de gravar o arquivo de saída")
		return "", 0, 0, 0, err
	}

	// 4. Format consolidated output into XML
	// O N do cabeçalho conta só as páginas sem_ocr dos documentos lidos: o
	// documento inteiro sem OCR já está em "Documentos não lidos".
	inicioFase = time.Now()
	s := gerarSaida(eventos, cfg.CleaningLevel, semOCRDosLidos(estats))
	fases.formatacao = time.Since(inicioFase)
	outputText, tokens := s.Texto, s.Tokens

	// 5. Grava a saída pela regra de internal/saida.
	inicioFase = time.Now()
	outputPath, err := gravarSaidaEntrada(e, ehZip, outputText)
	if err != nil {
		return "", 0, 0, 0, comEtapa(EtapaGravar, err)
	}
	*bytesTxt = len(outputText)
	fases.gravacao = time.Since(inicioFase)
	*rel = montarRelatorio(files, contagens, tiposOmitidos, estats, s, medidas, fases)

	// Count total pages
	totalPages := 0
	for _, val := range eventos {
		evData := val.(map[string]any)
		documentosMap := evData["documentos"].(map[string]any)
		for _, dVal := range documentosMap {
			dData := dVal.(map[string]any)
			paginasMap := dData["paginas"].(map[string]any)
			if _, omitido := dData["omitido"].(string); omitido {
				// Igual ao resumo do <contexto>: conta as páginas da origem.
				totalPages += dData["total_paginas"].(int)
				continue
			}
			totalPages += len(paginasMap)
		}
	}

	return outputPath, totalFiles, totalPages, tokens, nil
}

// gravarSaidaEntrada grava o TXT: o ZIP sempre em saida.Base, por cima do
// próprio TXT; o item de PDF por cima de SaidaAnterior quando ela ainda
// pertence ao item e existe (reprocessamento, e1), senão no primeiro nome livre
// a partir de saida.NomeLote, sem sobrescrever nada.
func gravarSaidaEntrada(e Entrada, ehZip bool, texto string) (string, error) {
	if ehZip {
		caminho := saida.Base(e.Caminhos[0])
		return caminho, saida.Gravar(caminho, texto)
	}
	ordenados := ordenarPorEvento(e.Caminhos)
	if e.SaidaAnterior != "" && saida.SaidaDoItem("pdf", ordenados[0], ordenados, e.SaidaAnterior) {
		if info, err := os.Stat(e.SaidaAnterior); err == nil && info.Mode().IsRegular() {
			return e.SaidaAnterior, saida.Gravar(e.SaidaAnterior, texto)
		}
	}
	return saida.GravarSemSobrescrever(saida.NomeLote(ordenados), texto)
}
