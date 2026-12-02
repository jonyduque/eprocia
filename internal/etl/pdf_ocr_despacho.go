package etl

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"

	"eprocia/internal/ocr"
)

// despachoOCR carrega o que ParsePages precisa para mandar páginas ao OCR e
// juntar os resultados: o mapa de páginas (sob mutex), o WaitGroup dos blocos em
// andamento, o aviso de progresso sem repetição e o contador de falhas. Quem o
// usa é só ParsePages, que o cria com novoDespachoOCR, entrega cada página por
// paginaPronta (não vai ao OCR) ou agendar (vai ao OCR) e fecha com esperar.
//
// A concorrência é limitada pelo semáforo de OCR que vem em ocrRunner (ver
// Pipeline.ProcessZip), então cada tarefa só bloqueia nele em vez de passar por
// um segundo pool aqui.
type despachoOCR struct {
	p              *PDFParser
	ctx            context.Context
	numPages       int
	ocrRunner      func(context.Context, string, int) (string, error)
	onPageComplete func(pageNum int)
	lg             *slog.Logger // o do contexto, com o documento

	paginasMap map[string]any
	mapMu      sync.Mutex
	wg         sync.WaitGroup
	falhas     atomic.Int32
	// primeiroErro: o erro da primeira página com OCR falho, para a linha
	// Warn do documento (página a página, o erro só sai em Debug).
	primeiroErro atomic.Pointer[error]

	// O OCR em lote avisa cada página assim que o texto dela sai do tesseract;
	// se o bloco cair depois e for refeito página a página, a página não pode
	// contar duas vezes no progresso.
	reportadas []atomic.Bool

	// Um bloco vai ao OCR assim que junta tamBloco páginas, enquanto o texto
	// nativo das seguintes ainda é lido. tamBloco é o bloco que sairia se todas
	// as páginas fossem ao OCR, então um documento todo escaneado ainda dá um
	// bloco por worker; o que sobrar no fim se divide pelos blocos restantes.
	pendentes   []ocrTask
	tamBloco    int
	despachados int
}

func (p *PDFParser) novoDespachoOCR(ctx context.Context, numPages int,
	ocrRunner func(context.Context, string, int) (string, error),
	onPageComplete func(pageNum int)) *despachoOCR {
	return &despachoOCR{
		p:              p,
		ctx:            ctx,
		numPages:       numPages,
		ocrRunner:      ocrRunner,
		onPageComplete: onPageComplete,
		lg:             p.logger(ctx),
		paginasMap:     make(map[string]any),
		reportadas:     make([]atomic.Bool, numPages+1),
		tamBloco:       min((numPages+p.blocosOCR-1)/max(p.blocosOCR, 1), maxPaginasBlocoOCR),
	}
}

func (d *despachoOCR) concluir(pageNum int) {
	if d.onPageComplete == nil || pageNum < 1 || pageNum > d.numPages {
		return
	}
	if !d.reportadas[pageNum].Swap(true) {
		d.onPageComplete(pageNum)
	}
}

// paginaPronta grava uma página que não vai ao OCR e a dá como concluída.
func (d *despachoOCR) paginaPronta(pageNum int, pagina map[string]any) {
	d.mapMu.Lock()
	d.paginasMap[fmt.Sprintf("%d", pageNum)] = pagina
	d.mapMu.Unlock()
	d.concluir(pageNum)
}

// agendar põe a página na fila do OCR: em lote, junta até tamBloco páginas
// antes de despachar; sem lote, despacha uma a uma.
func (d *despachoOCR) agendar(task ocrTask) {
	if d.p.lote == nil {
		d.wg.Go(func() { d.runOCRBloco([]ocrTask{task}) })
		return
	}
	d.pendentes = append(d.pendentes, task)
	if len(d.pendentes) == d.tamBloco {
		d.despachar(d.pendentes)
		d.pendentes = nil
	}
}

func (d *despachoOCR) despachar(bloco []ocrTask) {
	d.despachados++
	d.wg.Go(func() { d.runOCRBloco(bloco) })
}

// erroOCR devolve o erro da primeira página com OCR falho, ou nil.
func (d *despachoOCR) erroOCR() error {
	if e := d.primeiroErro.Load(); e != nil {
		return *e
	}
	return nil
}

// esperarDespachados espera os blocos já despachados, sem despachar o que
// sobrou. Só o cancelamento a usa.
func (d *despachoOCR) esperarDespachados() { d.wg.Wait() }

// esperar despacha o que sobrou (uma vez: zera os pendentes), espera todos os
// blocos e devolve o mapa de páginas.
func (d *despachoOCR) esperar() map[string]any {
	if len(d.pendentes) > 0 {
		restantes := max(d.p.blocosOCR-d.despachados, 1)
		k := min((len(d.pendentes)+restantes-1)/restantes, maxPaginasBlocoOCR)
		for bloco := range slices.Chunk(d.pendentes, k) {
			d.despachar(bloco)
		}
		d.pendentes = nil
	}
	d.wg.Wait()
	return d.paginasMap
}

// aoRegistrarPagina, quando não nil, recebe cada página cujo OCR terminou sem
// erro, com o conteúdo já decidido. É nil em produção; só o medidor o liga.
var aoRegistrarPagina func(task ocrTask, content string)

// registrarOCR grava a página que voltou do OCR. caixas são as do tsv da
// página da junção (caixasParaJuncao); nil fora dela.
func (d *despachoOCR) registrarOCR(task ocrTask, ocrText string, caixas *ocr.CaixasPagina, err error) {
	var pageData map[string]any
	if err == nil {
		d.lg.Debug("OCR concluído", "pag", task.pageNum, "bytes", len(ocrText))
		// Um OCR em branco ou ilegível não apaga a reserva; com imagem
		// descoberta, o texto nativo que o OCR não trouxe entra junto.
		content, comOCR := conteudoAposOCRComCaixas(task, ocrText, caixas)
		if aoRegistrarPagina != nil {
			aoRegistrarPagina(task, content)
		}
		pageData = map[string]any{
			"index":   task.pageNum,
			"ocr":     comOCR,
			"content": content,
		}
		// O OCR rodou sem erro, mas a página ficou com a reserva.
		if !comOCR {
			pageData["ocr_sem_ganho"] = true
		}
	} else {
		// O erro do OCR pode trazer o caminho de %TEMP% (com o nome de usuário)
		// e o stderr: a página e ocr_erro recebem só a frase fixa da classe, e
		// o erro inteiro fica no log.
		frase := fraseOCR(err)
		// Forçar OCR nunca piora a página: ela fica com o nativo, mesmo vazio.
		forcado := task.motivo == motivoForcado
		content := task.fallback
		if content == "" && !forcado {
			content = marcadorErroOCR(frase)
		}
		d.lg.Debug("falha no OCR; fica o texto de reserva", "pag", task.pageNum, "erro", err, "bytes_reserva", len(task.fallback))
		d.falhas.Add(1)
		d.primeiroErro.CompareAndSwap(nil, &err)
		pageData = map[string]any{
			"index":   task.pageNum,
			"ocr":     false,
			"content": content,
		}
		// Com texto de reserva, em qualquer regra, a página leva ocr_aviso: o
		// formatter põe antes do texto o aviso de que o OCR falhou. A forçada
		// leva o aviso mesmo com o nativo vazio, e por isso conta como reserva
		// no relatório (ocr_falhou_com_reserva e a lista de Atencao) também
		// quando é uma página em branco.
		if task.fallback != "" || forcado {
			pageData["ocr_aviso"] = true
		}
		// Nas regras novas (imagem descoberta, isca) a reserva é o texto
		// nativo que a v0.4.1 gravaria, e no Forçar OCR é o que a página teria
		// sem forçar (mesmo vazio): a página fica sem ocr_erro nem ocr_prazo,
		// para a falha não tirar o documento de lido.
		regraNovaComReserva := forcado || (task.fallback != "" &&
			(task.motivo == motivoImagemDescoberta || task.motivo == motivoIsca))
		if !regraNovaComReserva {
			pageData["ocr_erro"] = frase
			if errors.Is(err, ocr.ErrPrazo) {
				pageData["ocr_prazo"] = true
			}
		}
	}
	pageData["motivo_ocr"] = task.motivo.String()

	d.mapMu.Lock()
	d.paginasMap[fmt.Sprintf("%d", task.pageNum)] = pageData
	d.mapMu.Unlock()
	d.concluir(task.pageNum)
}

func (d *despachoOCR) runOCRTask(task ocrTask) error {
	if err := d.ctx.Err(); err != nil {
		return err
	}
	d.lg.Debug("iniciando o OCR", "pag", task.pageNum)
	caminho, err := d.p.caminhoParaOCR()
	var ocrText string
	if err == nil {
		ocrText, err = d.ocrRunner(d.ctx, caminho, task.pageNum)
	}
	d.registrarOCR(task, ocrText, nil, err)
	return err
}

// runOCRTaskCaixas é runOCRTask pelo lote com caixas, com uma página só: a da
// junção, que precisa das caixas do tsv.
func (d *despachoOCR) runOCRTaskCaixas(task ocrTask) error {
	if err := d.ctx.Err(); err != nil {
		return err
	}
	d.lg.Debug("iniciando o OCR", "pag", task.pageNum)
	pgs, err := d.ocrComCaixas([]int{task.pageNum})
	var ocrText string
	var caixas *ocr.CaixasPagina
	if err == nil {
		ocrText, caixas = pgs[0].Texto, caixasParaJuncao(task, pgs[0].Caixas)
	}
	d.registrarOCR(task, ocrText, caixas, err)
	return err
}

// ocrComCaixas roda o lote com caixas sobre paginas; uma resposta com outro
// número de páginas é erro do lote.
func (d *despachoOCR) ocrComCaixas(paginas []int) ([]ocr.PaginaOCR, error) {
	caminho, err := d.p.caminhoParaOCR()
	if err != nil {
		return nil, err
	}
	pgs, err := d.p.loteCaixas(d.ctx, caminho, paginas, d.concluir)
	if err == nil && len(pgs) != len(paginas) {
		err = fmt.Errorf("OCR em bloco devolveu %d textos para %d páginas", len(pgs), len(paginas))
	}
	return pgs, err
}

// runOCRBloco faz o OCR de um bloco. Com o lote com caixas e alguma página da
// junção (com geo), o bloco inteiro vai por ele (runOCRBlocoCaixas); senão, o
// caminho sem tsv.
func (d *despachoOCR) runOCRBloco(tasks []ocrTask) {
	if d.p.loteCaixas != nil && slices.ContainsFunc(tasks, func(t ocrTask) bool { return t.geo != nil }) {
		d.runOCRBlocoCaixas(tasks)
		return
	}
	if len(tasks) == 1 {
		_ = d.runOCRTask(tasks[0])
		return
	}
	paginas := paginasDasTarefas(tasks)
	d.lg.Debug("iniciando o OCR em bloco", "paginas", paginas)
	caminho, err := d.p.caminhoParaOCR()
	var textos []string
	if err == nil {
		textos, err = d.p.lote(d.ctx, caminho, paginas, d.concluir)
	}
	if err == nil && len(textos) != len(tasks) {
		err = fmt.Errorf("OCR em bloco devolveu %d textos para %d páginas", len(textos), len(tasks))
	}
	if err != nil && d.ctx.Err() != nil {
		d.lg.Debug("OCR em bloco cancelado", "paginas", paginas, "erro", d.ctx.Err())
		return
	}
	if err != nil {
		d.refazerPaginaAPagina(tasks, paginas, err)
		return
	}
	for i, task := range tasks {
		d.registrarOCR(task, textos[i], nil, nil)
	}
}

// runOCRBlocoCaixas é runOCRBloco pelo lote com caixas. O bloco de uma página
// vai como runOCRTask: sem refação, que repetiria a mesma página (e o prazo).
// Só a página da junção recebe as caixas (caixasParaJuncao).
func (d *despachoOCR) runOCRBlocoCaixas(tasks []ocrTask) {
	if len(tasks) == 1 {
		_ = d.runOCRTaskCaixas(tasks[0])
		return
	}
	paginas := paginasDasTarefas(tasks)
	d.lg.Debug("iniciando o OCR em bloco", "paginas", paginas)
	pgs, err := d.ocrComCaixas(paginas)
	if err != nil && d.ctx.Err() != nil {
		d.lg.Debug("OCR em bloco cancelado", "paginas", paginas, "erro", d.ctx.Err())
		return
	}
	if err != nil {
		d.refazerPaginaAPagina(tasks, paginas, err)
		return
	}
	for i, task := range tasks {
		d.registrarOCR(task, pgs[i].Texto, caixasParaJuncao(task, pgs[i].Caixas), nil)
		// Solta as caixas da página já registrada (e as de página sem geo,
		// que nunca serviram), em vez de prendê-las até o fim do bloco.
		pgs[i].Caixas = nil
	}
}

// refazerPaginaAPagina refaz, uma a uma, as páginas de um bloco cujo OCR
// falhou com err. A página da junção, com o lote com caixas, vai por ele com
// uma página; as outras pelo runner.
func (d *despachoOCR) refazerPaginaAPagina(tasks []ocrTask, paginas []int, err error) {
	// Uma página ruim derruba o tesseract do bloco inteiro; sozinhas,
	// as outras ainda saem.
	d.p.medidas.refacao(len(tasks))
	d.lg.Warn("OCR em bloco falhou; refazendo página a página", append([]any{"paginas", paginas}, atributosErro(comEtapa(EtapaOCR, err))...)...)
	// Cada página que estoura o prazo custa o prazo inteiro: depois de
	// maxPrazosSeguidos seguidas, as outras do bloco nem rodam.
	seguidas := 0
	for _, task := range tasks {
		if seguidas >= maxPrazosSeguidos {
			d.registrarOCR(task, "", nil, fmt.Errorf("%w: página não tentada depois de %d páginas seguidas sem resposta", ocr.ErrPrazo, seguidas))
			continue
		}
		run := d.runOCRTask
		if task.geo != nil && d.p.loteCaixas != nil {
			run = d.runOCRTaskCaixas
		}
		if errors.Is(run(task), ocr.ErrPrazo) {
			seguidas++
		} else {
			seguidas = 0
		}
	}
}

func paginasDasTarefas(tasks []ocrTask) []int {
	paginas := make([]int, len(tasks))
	for i, task := range tasks {
		paginas[i] = task.pageNum
	}
	return paginas
}
