package etl

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"

	"eprocia/internal/ocr"
)

// tarefaJuncao: a página pg da junção, com o nativo e a geometria do caso 02.
func tarefaJuncao(pg int) ocrTask {
	nativo, geo := geoT(natT{texto: "Assinado em 05/11/2025", x: 72, y: 100})
	return ocrTask{pageNum: pg, fallback: nativo, motivo: motivoImagemDescoberta, geo: geo}
}

// paginaJuncao: o OCR da página do caso 02, com caixas.
func paginaJuncao() ocr.PaginaOCR {
	txt, cx := paginaOCRT(imagemRBc, em(72, 100, "Assinado em 06/11/2025"))
	return ocr.PaginaOCR{Texto: txt, Caixas: cx}
}

const (
	saidaRBcCaso02   = "TEXTO DA IMAGEM\nAssinado em 05/11/2025"
	saidaR100mCaso02 = "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025"
)

// textoFalso: o que os OCR falsos devolvem para a página pg fora da junção.
func textoFalso(pg int) string { return fmt.Sprintf("ocr da página %d", pg) }

// falsosRBc registra as chamadas dos três OCR falsos e as páginas avisadas.
type falsosRBc struct {
	t  *testing.T
	mu sync.Mutex

	chamadasLote, chamadasCaixas [][]int
	chamadasRunner               []int
	avisadas                     []int

	// loteProibido e runnerProibido dão t.Error se chamados.
	loteProibido, runnerProibido bool
	// errCaixas, se não nil, decide o erro de cada chamada de loteCaixas
	// (depois de avisar a primeira página).
	errCaixas func(paginas []int) error
	// errRunner é o erro do runner.
	errRunner error
	// semCaixas: loteCaixas devolve Caixas nil (tsv ilegível).
	semCaixas bool
	// devolvidas: as fatias que loteCaixas devolveu, para conferir que o
	// despacho solta as caixas depois de registrar cada página.
	devolvidas [][]ocr.PaginaOCR
}

func (f *falsosRBc) lote(_ context.Context, _ string, paginas []int, aoConcluir func(int)) ([]string, error) {
	f.mu.Lock()
	f.chamadasLote = append(f.chamadasLote, slices.Clone(paginas))
	f.mu.Unlock()
	if f.loteProibido {
		f.t.Errorf("lote de hoje chamado com %v", paginas)
	}
	textos := make([]string, len(paginas))
	for i, pg := range paginas {
		if pg == 1 {
			textos[i] = paginaJuncao().Texto
		} else {
			textos[i] = textoFalso(pg)
		}
		aoConcluir(pg)
	}
	return textos, nil
}

func (f *falsosRBc) caixas(_ context.Context, _ string, paginas []int, aoConcluir func(int)) ([]ocr.PaginaOCR, error) {
	f.mu.Lock()
	f.chamadasCaixas = append(f.chamadasCaixas, slices.Clone(paginas))
	f.mu.Unlock()
	if f.errCaixas != nil {
		if err := f.errCaixas(paginas); err != nil {
			aoConcluir(paginas[0])
			return nil, err
		}
	}
	pgs := make([]ocr.PaginaOCR, len(paginas))
	for i, pg := range paginas {
		if pg == 1 {
			pgs[i] = paginaJuncao()
		} else {
			// Caixas de outra página: não podem chegar à junção.
			pgs[i] = ocr.PaginaOCR{Texto: textoFalso(pg), Caixas: paginaJuncao().Caixas}
		}
		if f.semCaixas {
			pgs[i].Caixas = nil
		}
		aoConcluir(pg)
	}
	f.mu.Lock()
	f.devolvidas = append(f.devolvidas, pgs)
	f.mu.Unlock()
	return pgs, nil
}

func (f *falsosRBc) runner(_ context.Context, _ string, pg int) (string, error) {
	f.mu.Lock()
	f.chamadasRunner = append(f.chamadasRunner, pg)
	f.mu.Unlock()
	if f.runnerProibido {
		f.t.Errorf("runner chamado para a página %d", pg)
	}
	if f.errRunner != nil {
		return "", f.errRunner
	}
	return textoFalso(pg), nil
}

func (f *falsosRBc) aoConcluir(pg int) {
	f.mu.Lock()
	f.avisadas = append(f.avisadas, pg)
	f.mu.Unlock()
}

// despacho monta o despacho de 3 páginas com os falsos; comCaixas false
// deixa o parser sem loteCaixas.
func (f *falsosRBc) despacho(t *testing.T, comCaixas bool) *despachoOCR {
	t.Helper()
	var lc ocrLoteCaixas
	if comCaixas {
		lc = f.caixas
	}
	return parserDeArquivo(t, pdfComPaginas(t, 3, nil)).comOCREmLote(f.lote, 1).comOCRComCaixas(lc).
		novoDespachoOCR(context.Background(), 3, f.runner, f.aoConcluir)
}

func conteudoRBc(t *testing.T, d *despachoOCR, pg int) string {
	t.Helper()
	p, ok := d.paginasMap[strconv.Itoa(pg)].(map[string]any)
	if !ok {
		t.Fatalf("página %d ausente: %v", pg, d.paginasMap)
	}
	c, _ := p["content"].(string)
	return c
}

func (f *falsosRBc) conferirAvisadas(t *testing.T, quero []int) {
	t.Helper()
	got := slices.Sorted(slices.Values(f.avisadas))
	if !slices.Equal(got, quero) {
		t.Errorf("páginas avisadas = %v, quero %v, uma vez cada", got, quero)
	}
}

var tarefaPadrao2 = ocrTask{pageNum: 2, motivo: motivoPadrao}

func TestDespachoRBc_BlocoSemGeoUsaLoteDeHoje(t *testing.T) {
	f := &falsosRBc{t: t, runnerProibido: true}
	d := f.despacho(t, true)
	f.errCaixas = func(p []int) error { t.Errorf("loteCaixas chamado com %v", p); return nil }
	d.runOCRBloco([]ocrTask{tarefaPadrao2, {pageNum: 3, motivo: motivoPadrao}})
	if !reflect.DeepEqual(f.chamadasLote, [][]int{{2, 3}}) {
		t.Errorf("lote = %v, quero [[2 3]]", f.chamadasLote)
	}
	if got := conteudoRBc(t, d, 3); got != textoFalso(3) {
		t.Errorf("página 3 = %q", got)
	}
}

func TestDespachoRBc_BlocoComGeoUsaLoteCaixas(t *testing.T) {
	f := &falsosRBc{t: t, loteProibido: true, runnerProibido: true}
	d := f.despacho(t, true)
	d.runOCRBloco([]ocrTask{tarefaJuncao(1), tarefaPadrao2})
	if !reflect.DeepEqual(f.chamadasCaixas, [][]int{{1, 2}}) {
		t.Errorf("loteCaixas = %v, quero [[1 2]]", f.chamadasCaixas)
	}
	if got := conteudoRBc(t, d, 1); got != saidaRBcCaso02 {
		t.Errorf("página 1 = %q, quero %q", got, saidaRBcCaso02)
	}
	if got := conteudoRBc(t, d, 2); got != textoFalso(2) {
		t.Errorf("página 2 = %q", got)
	}
	f.conferirAvisadas(t, []int{1, 2})
	// Spec 5.2: as caixas de cada página são soltas depois de registrada.
	for _, pgs := range f.devolvidas {
		for i, pg := range pgs {
			if pg.Caixas != nil {
				t.Errorf("caixas da posição %d ainda presas depois do bloco", i)
			}
		}
	}
}

func TestDespachoRBc_BlocoDeUmaPaginaComGeo(t *testing.T) {
	f := &falsosRBc{t: t, loteProibido: true, runnerProibido: true}
	d := f.despacho(t, true)
	d.runOCRBloco([]ocrTask{tarefaJuncao(1)})
	if !reflect.DeepEqual(f.chamadasCaixas, [][]int{{1}}) {
		t.Errorf("loteCaixas = %v, quero [[1]]", f.chamadasCaixas)
	}
	if got := conteudoRBc(t, d, 1); got != saidaRBcCaso02 {
		t.Errorf("página 1 = %q, quero %q", got, saidaRBcCaso02)
	}
	f.conferirAvisadas(t, []int{1})
}

// O bloco de uma página que falha não é refeito (como o runOCRTask de hoje):
// refazer a mesma página dobraria o prazo.
func TestDespachoRBc_BlocoDeUmaPaginaFalhaSemRefazer(t *testing.T) {
	f := &falsosRBc{t: t, loteProibido: true, runnerProibido: true}
	d := f.despacho(t, true)
	med := &medidasOCR{}
	d.p.comMedidas(med)
	f.errCaixas = func([]int) error { return errors.New("tesseract caiu") }
	d.runOCRBloco([]ocrTask{tarefaJuncao(1)})
	if !reflect.DeepEqual(f.chamadasCaixas, [][]int{{1}}) {
		t.Errorf("loteCaixas = %v, quero [[1]]", f.chamadasCaixas)
	}
	if med.refacoes.Load() != 0 {
		t.Errorf("refações = %d, quero 0", med.refacoes.Load())
	}
	p := d.paginasMap["1"].(map[string]any)
	if p["content"] != tarefaJuncao(1).fallback || p["ocr_aviso"] != true {
		t.Errorf("página 1 = %v, quero a reserva com ocr_aviso", p)
	}
	f.conferirAvisadas(t, []int{1})
}

func TestDespachoRBc_SemLoteCaixas(t *testing.T) {
	f := &falsosRBc{t: t, runnerProibido: true}
	d := f.despacho(t, false)
	d.runOCRBloco([]ocrTask{tarefaJuncao(1), tarefaPadrao2})
	if !reflect.DeepEqual(f.chamadasLote, [][]int{{1, 2}}) {
		t.Errorf("lote = %v, quero [[1 2]]", f.chamadasLote)
	}
	if got := conteudoRBc(t, d, 1); got != saidaR100mCaso02 {
		t.Errorf("página 1 = %q, quero %q", got, saidaR100mCaso02)
	}
}

func TestDespachoRBc_FalhaRefazPaginaAPagina(t *testing.T) {
	f := &falsosRBc{t: t, loteProibido: true}
	d := f.despacho(t, true)
	med := &medidasOCR{}
	d.p.comMedidas(med)
	f.errCaixas = func(p []int) error {
		if len(p) > 1 {
			return errors.New("tesseract caiu")
		}
		return nil
	}
	d.runOCRBloco([]ocrTask{tarefaJuncao(1), tarefaPadrao2})
	if !reflect.DeepEqual(f.chamadasCaixas, [][]int{{1, 2}, {1}}) {
		t.Errorf("loteCaixas = %v, quero [[1 2] [1]]", f.chamadasCaixas)
	}
	if !slices.Equal(f.chamadasRunner, []int{2}) {
		t.Errorf("runner = %v, quero [2]", f.chamadasRunner)
	}
	if got := conteudoRBc(t, d, 1); got != saidaRBcCaso02 {
		t.Errorf("página 1 = %q, quero %q", got, saidaRBcCaso02)
	}
	if got := conteudoRBc(t, d, 2); got != textoFalso(2) {
		t.Errorf("página 2 = %q", got)
	}
	if med.refacoes.Load() != 1 {
		t.Errorf("refações = %d, quero 1", med.refacoes.Load())
	}
	f.conferirAvisadas(t, []int{1, 2})
}

// Na refação, as páginas seguidas que estouram o prazo contam igual: depois
// de maxPrazosSeguidos, as outras nem rodam, e a da junção conta.
func TestDespachoRBc_RefacaoContaPrazosSeguidos(t *testing.T) {
	f := &falsosRBc{t: t, loteProibido: true, errRunner: ocr.ErrPrazo}
	d := f.despacho(t, true)
	f.errCaixas = func([]int) error { return ocr.ErrPrazo }
	d.runOCRBloco([]ocrTask{tarefaJuncao(1), tarefaPadrao2, {pageNum: 3, motivo: motivoPadrao}})
	if !reflect.DeepEqual(f.chamadasCaixas, [][]int{{1, 2, 3}, {1}}) {
		t.Errorf("loteCaixas = %v, quero [[1 2 3] [1]]", f.chamadasCaixas)
	}
	if !slices.Equal(f.chamadasRunner, []int{2}) {
		t.Errorf("runner = %v, quero [2] (a 3 não roda depois de 2 prazos)", f.chamadasRunner)
	}
	if p := d.paginasMap["3"].(map[string]any); p["ocr_prazo"] != true {
		t.Errorf("página 3 = %v, quero ocr_prazo", p)
	}
	f.conferirAvisadas(t, []int{1, 2, 3})
}

// Número de páginas devolvidas diferente do pedido é erro do lote: refeito.
func TestDespachoRBc_LoteCaixasComPaginasAMenos(t *testing.T) {
	f := &falsosRBc{t: t, loteProibido: true}
	d := f.despacho(t, true)
	curto := func(ctx context.Context, c string, paginas []int, aoConcluir func(int)) ([]ocr.PaginaOCR, error) {
		pgs, err := f.caixas(ctx, c, paginas, aoConcluir)
		if len(pgs) > 1 {
			pgs = pgs[:1]
		}
		return pgs, err
	}
	d.p.comOCRComCaixas(curto)
	d.runOCRBloco([]ocrTask{tarefaJuncao(1), tarefaPadrao2})
	if !reflect.DeepEqual(f.chamadasCaixas, [][]int{{1, 2}, {1}}) {
		t.Errorf("loteCaixas = %v, quero [[1 2] [1]]", f.chamadasCaixas)
	}
	if got := conteudoRBc(t, d, 1); got != saidaRBcCaso02 {
		t.Errorf("página 1 = %q, quero %q", got, saidaRBcCaso02)
	}
}

// Cancelado, o bloco com caixas sai sem gravar nem refazer.
func TestDespachoRBc_Cancelado(t *testing.T) {
	f := &falsosRBc{t: t, loteProibido: true, runnerProibido: true}
	ctx, cancelar := context.WithCancel(context.Background())
	d := parserDeArquivo(t, pdfComPaginas(t, 3, nil)).comOCREmLote(f.lote, 1).comOCRComCaixas(f.caixas).
		novoDespachoOCR(ctx, 3, f.runner, f.aoConcluir)
	med := &medidasOCR{}
	d.p.comMedidas(med)
	f.errCaixas = func([]int) error { cancelar(); return context.Canceled }
	d.runOCRBloco([]ocrTask{tarefaJuncao(1), tarefaPadrao2})
	if len(f.chamadasCaixas) != 1 || len(d.paginasMap) != 0 {
		t.Errorf("loteCaixas = %v, mapa = %v; quero uma chamada e nada gravado", f.chamadasCaixas, d.paginasMap)
	}
	if n := med.refacoes.Load(); n != 0 {
		t.Errorf("refações = %d, quero 0: o bloco cancelado não é refeito", n)
	}
}

func TestDespachoRBc_TSVIlegivel(t *testing.T) {
	f := &falsosRBc{t: t, loteProibido: true, runnerProibido: true, semCaixas: true}
	d := f.despacho(t, true)
	d.runOCRBloco([]ocrTask{tarefaJuncao(1), tarefaPadrao2})
	if !reflect.DeepEqual(f.chamadasCaixas, [][]int{{1, 2}}) {
		t.Errorf("loteCaixas = %v, quero [[1 2]] (sem refazer)", f.chamadasCaixas)
	}
	if got := conteudoRBc(t, d, 1); got != saidaR100mCaso02 {
		t.Errorf("página 1 = %q, quero %q", got, saidaR100mCaso02)
	}
	if got := conteudoRBc(t, d, 2); got != textoFalso(2) {
		t.Errorf("página 2 = %q", got)
	}
}

func TestRegistrarOCR_Gancho(t *testing.T) {
	type chamada struct {
		pg      int
		content string
	}
	var mu sync.Mutex
	var chamadas []chamada
	aoRegistrarPagina = func(task ocrTask, content string) {
		mu.Lock()
		chamadas = append(chamadas, chamada{task.pageNum, content})
		mu.Unlock()
	}
	t.Cleanup(func() { aoRegistrarPagina = nil })

	f := &falsosRBc{t: t, loteProibido: true, runnerProibido: true}
	f.despacho(t, true).runOCRBloco([]ocrTask{tarefaJuncao(1)})
	if !slices.Equal(chamadas, []chamada{{1, saidaRBcCaso02}}) {
		t.Errorf("gancho = %v, quero uma chamada com a página 1 e a saída da RBc", chamadas)
	}

	chamadas = nil
	falha := errors.New("tesseract caiu")
	f = &falsosRBc{t: t, loteProibido: true, errRunner: falha}
	f.errCaixas = func([]int) error { return falha }
	f.despacho(t, true).runOCRBloco([]ocrTask{tarefaJuncao(1), tarefaPadrao2})
	if len(chamadas) != 0 {
		t.Errorf("gancho chamado com OCR falho: %v", chamadas)
	}
}

func TestCaixasParaJuncao(t *testing.T) {
	_, g := geoT(natT{texto: "Assinado em 05/11/2025", x: 72, y: 100})
	cx := paginaJuncao().Caixas
	if got := caixasParaJuncao(ocrTask{motivo: motivoImagemDescoberta}, cx); got != nil {
		t.Errorf("sem geo = %v, quero nil", got)
	}
	if got := caixasParaJuncao(ocrTask{motivo: motivoPadrao, geo: g}, cx); got != nil {
		t.Errorf("motivoPadrao com geo = %v, quero nil", got)
	}
	if got := caixasParaJuncao(tarefaJuncao(1), cx); got != cx {
		t.Errorf("tarefa da junção = %v, quero as caixas", got)
	}
}

func TestConteudoAposOCRComCaixas_ReservaAntes(t *testing.T) {
	task := tarefaJuncao(1)
	pj := paginaJuncao()
	ilegivel := "@@##$$%%^^&&**!!@@##$$%%^^&&"
	if !textoIlegivel(ilegivel) {
		t.Fatalf("premissa: %q devia ser ilegível", ilegivel)
	}
	for _, ocrText := range []string{"   \n", ilegivel} {
		c, ok := conteudoAposOCRComCaixas(task, ocrText, pj.Caixas)
		if c != task.fallback || ok {
			t.Errorf("OCR %q = (%q, %v), quero a reserva e false", ocrText, c, ok)
		}
	}
	if c, ok := conteudoAposOCRComCaixas(task, pj.Texto, pj.Caixas); c != saidaRBcCaso02 || !ok {
		t.Errorf("caso 02 = (%q, %v), quero (%q, true)", c, ok, saidaRBcCaso02)
	}
}
