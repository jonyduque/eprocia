package etl

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"eprocia/internal/ocr"
	"eprocia/scripts/bench/pdfgen"
)

// pgmT: um PGM P5 de larg × alt, todo com o valor v, com um comentário no
// cabeçalho.
func pgmT(larg, alt int, v byte) []byte {
	b := fmt.Appendf(nil, "P5\n# comentario\n%d %d\n255\n", larg, alt)
	return append(b, bytes.Repeat([]byte{v}, larg*alt)...)
}

func TestLerPGM_EPintar(t *testing.T) {
	im, err := lerPGM(pgmT(10, 8, 0))
	if err != nil || im.larg != 10 || im.alt != 8 || im.maxval != 255 || len(im.pix) != 80 {
		t.Fatalf("lerPGM = %+v, %v", im, err)
	}
	im.pintar(retPx{2, 3, 5, 6})
	for y := range 8 {
		for x := range 10 {
			dentro := x >= 2 && x < 5 && y >= 3 && y < 6
			if got := im.pix[y*10+x]; (got == 255) != dentro {
				t.Fatalf("pixel (%d,%d) = %d, dentro = %v", x, y, got, dentro)
			}
		}
	}
	// A borda corta: nada sai do buffer e o canto é pintado.
	im2, _ := lerPGM(pgmT(10, 8, 0))
	im2.pintar(retPx{-3, -3, 2, 2})
	im2.pintar(retPx{8, 6, 20, 20})
	n := 0
	for _, b := range im2.pix {
		if b == 255 {
			n++
		}
	}
	if n != 4+4 || im2.pix[0] != 255 || im2.pix[79] != 255 || im2.pix[2] != 0 {
		t.Errorf("pintura na borda: %d pixels brancos, quero 8", n)
	}
	// O cabeçalho fica igual: dados é o arquivo inteiro.
	if !bytes.HasPrefix(im2.dados, []byte("P5\n# comentario\n10 8\n255\n")) {
		t.Error("o cabeçalho mudou")
	}
	for _, ruim := range [][]byte{
		[]byte("P6\n2 2\n255\n0000"),
		[]byte("P5\n2 2\n255\n000"),
		[]byte("P5\n2 2\n65535\n00000000"),
		[]byte("P5\n2"),
	} {
		if _, err := lerPGM(ruim); err == nil {
			t.Errorf("lerPGM(%q) sem erro", ruim)
		}
	}
}

func TestRetanguloDaLinha(t *testing.T) {
	// Página de 72 × 144 pt; a 150/72 px por pt, 150 × 300 px.
	b := caixa{0, 0, 72, 144}
	l := linhaNativaPos{x0: 10, x1: 20, y: 100, tam: 10, elegivel: true}
	casos := []struct {
		rot, larg, alt, folga int
		quero                 retPx
	}{
		{0, 150, 300, 0, retPx{20, 71, 42, 97}},
		{0, 150, 300, 2, retPx{18, 69, 44, 99}},
		{90, 300, 150, 0, retPx{203, 20, 229, 42}},
		{180, 150, 300, 0, retPx{108, 203, 130, 229}},
		{270, 300, 150, 0, retPx{71, 108, 97, 130}},
	}
	for _, c := range casos {
		got, ok := retanguloDaLinha(l, b, c.rot, c.larg, c.alt, c.folga)
		if !ok || got != c.quero {
			t.Errorf("rot %d folga %d: %+v, %v; quero %+v", c.rot, c.folga, got, ok, c.quero)
		}
	}
	// Na borda, corta (o topo, 149,5 pt, passa da página; a base, 137,5 pt,
	// fica em 13,5 px, mais 3 de folga); fora da imagem, sem tamanho ou não finita, nada.
	borda := linhaNativaPos{x0: 0, x1: 72, y: 140, tam: 10}
	if got, ok := retanguloDaLinha(borda, b, 0, 150, 300, 3); !ok || got != (retPx{0, 0, 150, 17}) {
		t.Errorf("borda: %+v, %v", got, ok)
	}
	for _, ruim := range []linhaNativaPos{
		{x0: 10, x1: 20, y: 400, tam: 10},
		{x0: 10, x1: 20, y: 100, tam: 0},
		{x0: 10, x1: math.NaN(), y: 100, tam: 10},
		{x0: 20, x1: 10, y: 100, tam: 10},
	} {
		if got, ok := retanguloDaLinha(ruim, b, 0, 150, 300, 2); ok {
			t.Errorf("%+v deu %+v", ruim, got)
		}
	}
}

// geoMascaraT: uma página A4 (1240 × 1754 px a 150 dpi) com as linhas dadas.
func geoMascaraT(linhas ...linhaNativaPos) (string, *geometriaNativa) {
	var sb strings.Builder
	for _, l := range linhas {
		sb.WriteString(l.texto + "\n")
	}
	return sb.String(), &geometriaNativa{caixaMedia: caixa{0, 0, 595, 842}, userUnit: 1, linhas: linhas}
}

func TestPlanejarMascara(t *testing.T) {
	visivel := linhaNativaPos{texto: "visivel", x0: 50, x1: 200, y: 700, tam: 10, elegivel: true}
	invisivel := linhaNativaPos{texto: "invisivel", x0: 50, x1: 200, y: 600, tam: 10}
	girada := linhaNativaPos{texto: "girada", x0: 50, x1: 200, y: 500, tam: 10}
	semTam := linhaNativaPos{texto: "sem tamanho", x0: 50, x1: 200, y: 400, tam: 0, elegivel: true}
	nativo, geo := geoMascaraT(visivel, invisivel, girada, semTam)
	info := []infoLinhaNativa{{texto: "visivel"}, {texto: "invisivel", invisivel: true}, {texto: "girada", girada: true}, {texto: "sem tamanho"}}
	task := ocrTask{fallback: nativo, geo: geo, motivo: motivoImagemDescoberta}

	p := planejarMascara(task, info, 1240, 1754, 2)
	if p.semMascara != "" || p.pintadas != 1 || p.invisiveis != 1 || p.outras != 2 || len(p.rets) != 1 || p.semInfo {
		t.Fatalf("plano = %+v", p)
	}
	if quero, _ := retanguloDaLinha(visivel, geo.caixaMedia, 0, 1240, 1754, 2); p.rets[0] != quero {
		t.Errorf("caixa pintada %+v, quero %+v", p.rets[0], quero)
	}
	// Sem a informação dos trechos, a invisível conta como outra.
	if p := planejarMascara(task, nil, 1240, 1754, 2); p.pintadas != 1 || p.invisiveis != 0 || p.outras != 3 || !p.semInfo {
		t.Errorf("sem info: %+v", p)
	}
	// Girada de 90: a imagem sai de lado, e a caixa é reconhecida assim.
	g90 := *geo
	g90.rotacao = 90
	if p := planejarMascara(ocrTask{fallback: nativo, geo: &g90}, info, 1754, 1240, 2); p.semMascara != "" || p.pintadas != 1 {
		t.Errorf("rotação 90: %+v", p)
	}

	semMascara := []struct {
		nome      string
		task      ocrTask
		larg, alt int
		querRazao string
	}{
		{"sem geo", ocrTask{fallback: nativo}, 1240, 1754, "sem_geo"},
		{"user unit", ocrTask{fallback: nativo, geo: &geometriaNativa{caixaMedia: geo.caixaMedia, userUnit: 2, linhas: geo.linhas}}, 1240, 1754, "user_unit"},
		{"rotação", ocrTask{fallback: nativo, geo: &geometriaNativa{caixaMedia: geo.caixaMedia, userUnit: 1, rotacao: -1, linhas: geo.linhas}}, 1240, 1754, "rotacao"},
		{"caixa", task, 1000, 1754, "caixa_nao_reconhecida"},
		{"rotação 90 sem trocar a imagem", ocrTask{fallback: nativo, geo: &g90}, 1240, 1754, "caixa_nao_reconhecida"},
		{"desalinhadas", ocrTask{fallback: "outra\n" + nativo, geo: geo}, 1240, 1754, "nativas_desalinhadas"},
		{"texto diferente", ocrTask{fallback: strings.Replace(nativo, "girada", "virada", 1), geo: geo}, 1240, 1754, "nativas_desalinhadas"},
	}
	for _, c := range semMascara {
		if p := planejarMascara(c.task, info, c.larg, c.alt, 2); p.semMascara != c.querRazao || len(p.rets) != 0 {
			t.Errorf("%s: %+v, quero %s", c.nome, p, c.querRazao)
		}
	}
}

// palavraT: uma palavra do tsv numa linha (bloco 1, parágrafo 1).
func palavraT(linha, topo, alt int, texto string) ocr.PalavraOCR {
	return ocr.PalavraOCR{Bloco: 1, Paragrafo: 1, Linha: linha, Esq: 10, Topo: topo, Larg: 40, Alt: alt, Texto: texto}
}

func TestIntercalarMascara(t *testing.T) {
	nat := []string{"A1", "A2", "A3"}
	ks := []float64{10, 50, 90}
	txt := "X1\n\nX2\nX3\n"
	cx := &ocr.CaixasPagina{Largura: 100, Altura: 200, Palavras: []ocr.PalavraOCR{
		palavraT(1, 0, 20, "X1"),  // 10: empata com A1, o nativo vai antes
		palavraT(2, 60, 20, "X2"), // 70
		palavraT(3, 95, 10, "X3"), // 100
	}}
	if got, ok := intercalarMascara(nat, ks, txt, cx); !ok || got != "A1\nX1\nA2\n\nX2\nA3\nX3" {
		t.Errorf("intercalação = %q, %v", got, ok)
	}
	// A ordem de cada fonte não muda por dentro: o OCR de 100 antes do de 20.
	cx2 := &ocr.CaixasPagina{Largura: 100, Altura: 200, Palavras: []ocr.PalavraOCR{palavraT(1, 90, 20, "Y1"), palavraT(2, 10, 20, "Y2")}}
	if got, _ := intercalarMascara([]string{"B"}, []float64{50}, "Y1\nY2", cx2); got != "B\nY1\nY2" {
		t.Errorf("ordem interna: %q", got)
	}
	// Sem tsv, ou com tsv que não casa com o texto: o OCR vai depois.
	for _, c := range []*ocr.CaixasPagina{nil, {Palavras: []ocr.PalavraOCR{palavraT(1, 0, 20, "Z")}}} {
		if got, ok := intercalarMascara(nat, ks, txt, c); ok || got != "A1\nA2\nA3\nX1\n\nX2\nX3" {
			t.Errorf("sem posição: %q, %v", got, ok)
		}
	}
	// OCR em branco: só o nativo.
	if got, ok := intercalarMascara(nat, ks, " \n\f", nil); !ok || got != "A1\nA2\nA3" {
		t.Errorf("OCR em branco: %q, %v", got, ok)
	}
	// Sem nativo: só o OCR.
	if got, _ := intercalarMascara(nil, nil, txt, cx); got != "X1\n\nX2\nX3" {
		t.Errorf("sem nativo: %q", got)
	}
}

func TestChavesNativas(t *testing.T) {
	g := &geometriaNativa{linhas: []linhaNativaPos{
		{x0: math.NaN()},                 // sem posição, a primeira: -Inf
		{x0: 0, x1: 72, y: 100, tam: 10}, // centro em y 103,5: v = 40,5 pt
		{x0: 0, x1: 72, y: 50, tam: 0},   // sem tamanho: herda
	}}
	ks := chavesNativas(g, caixa{0, 0, 72, 144}, 150, 300)
	quero := 40.5 * 300 / 144
	if !math.IsInf(ks[0], -1) || math.Abs(ks[1]-quero) > 1e-9 || ks[2] != ks[1] {
		t.Errorf("chaves = %v, quero [-Inf %v %v]", ks, quero, quero)
	}
}

func TestOcrCheioPerdidas(t *testing.T) {
	// carimbo: 2 no OCR, 1 na saída; 12345 some; processo está nos três.
	total, dig := ocrCheioPerdidas("carimbo carimbo 12345 processo", "processo", "processo carimbo")
	if total != 2 || dig != 1 {
		t.Errorf("perdidas = %d, %d; quero 2, 1", total, dig)
	}
	// O que está no nativo não conta, mesmo fora da saída.
	if total, _ := ocrCheioPerdidas("fulano fulano", "fulano fulano", ""); total != 0 {
		t.Errorf("ficha do nativo contou: %d", total)
	}
	if total, _ := ocrCheioPerdidas("tal tal tal", "tal", "tal tal"); total != 1 {
		t.Errorf("multiconjunto: %d, quero 1", total)
	}
	// Três ocorrências no OCR e uma na saída: faltam duas, não uma.
	if total, dig := ocrCheioPerdidas("tal tal tal 2025 2025", "", "tal"); total != 4 || dig != 2 {
		t.Errorf("multiconjunto: %d, %d; quero 4, 2", total, dig)
	}
}

func TestLerConfigMascara(t *testing.T) {
	t.Setenv("EPROCIA_RBC_MASCARA", "")
	if c := lerConfigMascara(); c != nil {
		t.Errorf("sem a variável: %+v", c)
	}
	t.Setenv("EPROCIA_RBC_MASCARA", "sim")
	if c := lerConfigMascara(); c != nil {
		t.Errorf("com outro valor: %+v", c)
	}
	t.Setenv("EPROCIA_RBC_MASCARA", "1")
	for v, quero := range map[string]int{"": 2, "5": 5, "0": 0, "x": 2, "-1": 2, "51": 2} {
		t.Setenv("EPROCIA_RBC_MASCARA_FOLGA_PX", v)
		if c := lerConfigMascara(); c == nil || c.folgaPx != quero {
			t.Errorf("folga %q: %+v, quero %d", v, c, quero)
		}
	}
}

func TestLerTSVMascara(t *testing.T) {
	tsv := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"1\t1\t0\t0\t0\t0\t0\t0\t100\t200\t-1\t\n" +
		"5\t1\t1\t1\t1\t1\t3\t4\t5\t6\t90\tola\n" +
		"5\t1\t1\t1\t1\t2\t3\t4\t5\t6\t90\t \n" +
		"5\t2\t1\t1\t1\t1\t3\t4\t5\t6\t90\tantes\n"
	cx, err := lerTSVMascara(tsv, 2)
	if err != nil || cx[0] == nil || cx[0].Largura != 100 || len(cx[0].Palavras) != 1 || cx[0].Palavras[0].Texto != "ola" || cx[1] != nil {
		t.Fatalf("lerTSVMascara = %+v, %v", cx, err)
	}
	if _, err := lerTSVMascara("x\n", 1); err == nil {
		t.Error("tsv sem cabeçalho passou")
	}
}

// largurasHelvetica: as larguras da Helvetica (AFM), de 32 a 126. Com elas o
// x1 da linha nativa sai certo; sem /Widths o leitor estima larguraGlifoEm por
// glifo, e a caixa pode ficar curta (no relatório).
var largurasHelvetica = []int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, // espaço a /
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, // 0 a 9
	278, 278, 584, 584, 584, 556, 1015, // : a @
	667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, // A a Z
	278, 278, 278, 469, 556, 333, // [ a `
	556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, // a a z
	334, 260, 334, 584, // { a ~
}

// pdfHelveticaT: uma página A4 com /Rotate rot, o conteúdo dado, a Helvetica
// com /Widths como /F1 e, se img não for nil, a imagem como /Im1.
func pdfHelveticaT(conteudo string, img *image.Gray, rot int) []byte {
	ws := make([]string, len(largurasHelvetica))
	for i, w := range largurasHelvetica {
		ws[i] = strconv.Itoa(w)
	}
	res := "/Font << /F1 3 0 R >>"
	objs := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj",
		"2 0 obj\n<< /Type /Pages /Kids [4 0 R] /Count 1 >>\nendobj",
		fmt.Sprintf("3 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /FirstChar 32 /LastChar 126 /Widths [%s] >>\nendobj", strings.Join(ws, " ")),
		"", // a página, depois dos recursos
		fmt.Sprintf("5 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj", len(conteudo), conteudo),
	}
	if img != nil {
		res += " /XObject << /Im1 6 0 R >>"
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		w.Write(img.Pix)
		w.Close()
		b := img.Bounds()
		objs = append(objs, fmt.Sprintf("6 0 obj\n<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream\nendobj",
			b.Dx(), b.Dy(), z.Len(), z.Bytes()))
	}
	objs[3] = fmt.Sprintf("4 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Rotate %d /Resources << %s >> /Contents 5 0 R >>\nendobj", rot, res)
	return pdfgen.Build(objs)
}

// pdfRotacionadoT: uma página A4 com /Rotate rot e linhas de texto nativo
// visível de tamanhos diferentes, sem imagem.
func pdfRotacionadoT(rot int) []byte {
	conteudo := opsTexto([]string{"Agjpqy QUINTAL 4471", "MARMORE VERDADEIRO"}, 60, 700, 18, 26, "") +
		opsTexto([]string{"linha menor com descendentes gjpqy"}, 300, 300, 9, 12, "")
	return pdfHelveticaT(conteudo, nil, rot)
}

// As caixas calculadas cobrem o texto que o pdftoppm desenha, nas quatro
// rotações: depois de pintar, nenhum pixel escuro sobra, e a área pintada é
// pequena.
func TestMascara_CaixasCobremORenderReal(t *testing.T) {
	if testing.Short() {
		t.Skip("roda o pdftoppm real")
	}
	f, err := prepararFerramentasMascara(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, rot := range []int{0, 90, 180, 270} {
		dados := pdfRotacionadoT(rot)
		leitor, n, err := abrirLeitorPDF(bytes.NewReader(dados), int64(len(dados)), 0)
		if err != nil {
			t.Fatal(err)
		}
		pags, _, err := listarPaginas(leitor, n)
		if err != nil {
			t.Fatal(err)
		}
		p, err := interpretarPagina(pags[0])
		if err != nil {
			t.Fatal(err)
		}
		texto, _, linhas := montarComPosicao(p.trechos, math.Inf(1))
		geo := novaGeometria(pags[0], p.mediaBox, linhas)
		if geo.rotacao != rot || len(linhas) != 3 {
			t.Fatalf("rot %d: geometria com rotação %d e %d linhas", rot, geo.rotacao, len(linhas))
		}
		dir := t.TempDir()
		caminho := filepath.Join(dir, "r.pdf")
		if err := os.WriteFile(caminho, dados, 0o644); err != nil {
			t.Fatal(err)
		}
		nomes, err := f.renderizar(context.Background(), caminho, dir, []int{1})
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, nomes[1]))
		if err != nil {
			t.Fatal(err)
		}
		im, err := lerPGM(b)
		if err != nil {
			t.Fatal(err)
		}
		antes := contarEscuros(im)
		plano := planejarMascara(ocrTask{fallback: texto, geo: geo}, nil, im.larg, im.alt, folgaMascaraPadrao)
		if plano.semMascara != "" || plano.pintadas != 3 {
			t.Fatalf("rot %d: plano %+v (imagem %d × %d)", rot, plano, im.larg, im.alt)
		}
		area := 0
		for _, r := range plano.rets {
			im.pintar(r)
			area += (r.x1 - r.x0) * (r.y1 - r.y0)
		}
		if depois := contarEscuros(im); antes == 0 || depois != 0 {
			t.Errorf("rot %d: %d pixels escuros antes, %d depois de pintar; quero >0 e 0", rot, antes, depois)
		}
		if area > im.larg*im.alt/20 {
			t.Errorf("rot %d: área pintada %d de %d", rot, area, im.larg*im.alt)
		}
	}
}

// pdfMascaraSintetico: a página da junção do medidor (imagem de texto no
// alto) com duas linhas nativas visíveis embaixo, que o pdftoppm desenha e o
// OCR cheio lê, uma linha invisível (Tr 3) sobre a primeira linha da imagem e
// a legenda do medidor (texto nativo longo, para a página não ir ao OCR pela
// regra do texto curto). A Helvetica tem /Widths.
func pdfMascaraSintetico() []byte {
	p := pdfgen.ScannedPage(pdfgen.Text(30, 0))
	conteudo := p.Content + "\n" + opsTexto([]string{"MARMORE QUINTAL VERDADEIRO 4471", "ABACATE LARANJEIRA 9083"}, 50, 200, 14, 22, "") +
		// q/Q: o modo Tr é do estado gráfico e passaria do ET para a legenda.
		"q BT 3 Tr /F1 12 Tf 30 815 Td (OCULTOINVISIVEL) Tj ET Q\n" + legendaEmbaixo()
	return pdfHelveticaT(conteudo, p.Image, 0)
}

// Ponta a ponta com o OCR real: o texto nativo pintado some do OCR mascarado,
// o texto só da imagem continua (debaixo da linha invisível, que não é
// pintada), as chaves antigas não mudam com a etapa 2 ligada, o cache atual
// não é tocado e a segunda rodada sai do cache próprio.
func TestMascara_PontaAPontaOCRReal(t *testing.T) {
	if testing.Short() {
		t.Skip("roda o OCR real")
	}
	dir := t.TempDir()
	copia := filepath.Join(dir, "zip-1.zip")
	pdfDados := pdfMascaraSintetico()
	if err := os.WriteFile(copia, pdfgen.Zip([]pdfgen.Entry{{Name: "Evento 1 - DOC1.pdf", Data: pdfDados}}), 0o644); err != nil {
		t.Fatal(err)
	}
	saida := t.TempDir()
	descarte := slog.New(slog.DiscardHandler)
	ctx := context.Background()
	soma := sha256.Sum256(pdfDados)
	hash := hex.EncodeToString(soma[:])

	// Sem a etapa 2.
	r1 := novoRelatorioMedicao()
	medirZip(t, ctx, &r1, descarte, saida, dir, copia, 1, &temposMedidor{soContagem: true})
	if r1.valores["paginas_juncao"] != 1 || r1.valores["ocr.blocos_erro"] != 0 {
		t.Fatalf("paginas_juncao = %v, blocos_erro = %v; quero 1 e 0", r1.valores["paginas_juncao"], r1.valores["ocr.blocos_erro"])
	}
	for k := range r1.valores {
		if strings.Contains(k, "mascara") {
			t.Errorf("sem a etapa 2 saiu a chave %s", k)
		}
	}
	cacheAntes, err := os.ReadFile(caminhoCacheOCR(saida, hash))
	if err != nil {
		t.Fatal(err)
	}
	cheio := lerCacheOCR(saida, hash)[1]
	if !strings.Contains(cheio.TextoTxt, "MARMORE") || !strings.Contains(cheio.TextoTxt, "PROCESSO") {
		t.Fatalf("o OCR cheio não leu a linha nativa e a imagem (pré-condição do teste): %q", cheio.TextoTxt)
	}

	// Com a etapa 2.
	c := &configMascara{folgaPx: folgaMascaraPadrao}
	r2 := novoRelatorioMedicao()
	iniciarChavesMascara(&r2, c)
	medirZip(t, ctx, &r2, descarte, saida, dir, copia, 1, &temposMedidor{soContagem: true, mascara: c})
	for k, v := range r1.valores {
		if r2.valores[k] != v {
			t.Errorf("chave antiga %s: %v sem a etapa 2, %v com ela", k, v, r2.valores[k])
		}
	}
	for k := range r2.valores {
		if _, antiga := r1.valores[k]; !antiga && !strings.HasPrefix(k, "mascara.") && !strings.HasPrefix(k, "mascara_com_sobra.") && !strings.HasPrefix(k, "info.mascara.") {
			t.Errorf("chave nova fora dos prefixos da etapa 2: %s", k)
		}
	}
	if depois, _ := os.ReadFile(caminhoCacheOCR(saida, hash)); !bytes.Equal(cacheAntes, depois) {
		t.Error("a etapa 2 alterou o cache do OCR cheio")
	}
	v := r2.valores
	if v["mascara.paginas"] != 1 || v["mascara.paginas_sem_mascara"] != 0 || v["mascara.blocos_erro"] != 0 || v["mascara.paginas_erro"] != 0 {
		t.Fatalf("etapa 2 não mediu a página: %v", v)
	}
	// Todas as linhas nativas são pintadas, menos a invisível.
	if v["mascara.linhas_nativas_pintadas"] != v["linhas_nativas"]-1 || v["linhas_nativas"] < 4 || v["mascara.linhas_nao_pintadas_invisiveis"] != 1 || v["mascara.linhas_nao_pintadas_outras"] != 0 {
		t.Errorf("linhas: %v nativas; pintadas %v, invisíveis %v, outras %v; quero nativas-1, 1, 0", v["linhas_nativas"],
			v["mascara.linhas_nativas_pintadas"], v["mascara.linhas_nao_pintadas_invisiveis"], v["mascara.linhas_nao_pintadas_outras"])
	}
	// As perdas separadas somam o teto, e a página pintada tem o tsv do OCR cheio.
	if soma := v["mascara.ocr_cheio_perdidas_sob_mascara"] + v["mascara.ocr_cheio_perdidas_fora_mascara"] +
		v["mascara.ocr_cheio_descontadas_par_sob_mascara"] + v["mascara.ocr_cheio_descontadas_par_fora_mascara"] +
		v["mascara.ocr_cheio_perdidas_sem_mascara"] + v["mascara.ocr_cheio_perdidas_erro_bloco"]; soma != v["mascara.ocr_cheio_perdidas"] || v["mascara.ocr_cheio_paginas_sem_tsv"] != 0 {
		t.Errorf("perdas separadas somam %v, teto %v, sem tsv %v", soma, v["mascara.ocr_cheio_perdidas"], v["mascara.ocr_cheio_paginas_sem_tsv"])
	}
	if v["mascara.fichas_nativas_perdidas"] != 0 || v["mascara.paginas_ocr_sem_posicao"] != 0 || v["mascara.bytes"] == 0 {
		t.Errorf("saída: %v", v)
	}
	if v["info.mascara.ocr_ms_total"] <= 0 || v["info.mascara.ocr_normal_ms_total"] <= 0 || v["info.mascara.folga_px"] != folgaMascaraPadrao {
		t.Errorf("tempos e folga: %v", v)
	}
	for _, k := range chavesMedidorMascara {
		t.Logf("%s = %v", k, v[k])
	}
	t.Logf("rbc.palavras_repetidas = %v, r100m.palavras_repetidas = %v, rbc.bytes = %v", v["rbc.palavras_repetidas"], v["r100m.palavras_repetidas"], v["rbc.bytes"])
	em := lerCacheMascara(saida, hash, c.folgaPx)[1]
	if em.Versao != versaoCacheMascara || em.TSV == nil {
		t.Fatalf("cache da etapa 2 = %+v", em)
	}
	for _, sumiu := range []string{"MARMORE", "QUINTAL", "LARANJEIRA"} {
		if strings.Contains(em.Texto, sumiu) {
			t.Errorf("o OCR mascarado ainda lê %s: %q", sumiu, em.Texto)
		}
	}
	if !strings.Contains(em.Texto, "PROCESSO") || !strings.Contains(em.Texto, "JUDICIARIO") {
		t.Errorf("o OCR mascarado perdeu o texto da imagem: %q", em.Texto)
	}

	// Segunda rodada: tudo do cache próprio, sem OCR nenhum.
	antigoPrep, antigoNormal := prepararFerramentasMascaraMedidor, ocrNormalMascara
	t.Cleanup(func() { prepararFerramentasMascaraMedidor, ocrNormalMascara = antigoPrep, antigoNormal })
	prepararFerramentasMascaraMedidor = func(string) (ferramentasMascara, error) {
		t.Error("a segunda rodada preparou o OCR mascarado")
		return ferramentasMascara{}, errors.New("cache")
	}
	r3 := novoRelatorioMedicao()
	iniciarChavesMascara(&r3, c)
	medirZip(t, ctx, &r3, descarte, saida, dir, copia, 1, &temposMedidor{soContagem: true, mascara: c})
	for k, x := range r2.valores {
		if r3.valores[k] != x {
			t.Errorf("%s: %v na primeira rodada, %v na segunda", k, x, r3.valores[k])
		}
	}
}

// paginaCaso02Mascara: a página do caso 02 (data lida errada) como página da
// junção medida, com o OCR cheio dela.
func paginaCaso02Mascara() paginaParaMascara {
	pag := paginaJuncao()
	e := entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: pag.Texto, TextoTxt: pag.Texto, TSV: pag.Caixas}
	return paginaParaMascara{p: paginaMedida{pg: 1, tarefa: tarefaJuncao(1)}, e: e}
}

// ferramentasQueFalham: o pdftoppm não existe, então todo bloco falha.
func ferramentasQueFalham(t *testing.T) {
	antigo := prepararFerramentasMascaraMedidor
	t.Cleanup(func() { prepararFerramentasMascaraMedidor = antigo })
	prepararFerramentasMascaraMedidor = func(string) (ferramentasMascara, error) {
		return ferramentasMascara{pdftoppm: filepath.Join(t.TempDir(), "nao-existe.exe")}, nil
	}
}

// Um bloco que falha conta em blocos_erro e paginas_erro, e a página dele
// entra nas chaves de saída com a saída da RBc (não em sem_mascara).
func TestMedirMascaraPDF_BlocoComErro(t *testing.T) {
	ferramentasQueFalham(t)
	r := novoRelatorioMedicao()
	c := &configMascara{folgaPx: 2}
	iniciarChavesMascara(&r, c)
	medirMascaraPDF(t, context.Background(), &r, t.TempDir(), "h", filepath.Join(t.TempDir(), "x.pdf"), []paginaParaMascara{paginaCaso02Mascara()}, c)
	v := r.valores
	if v["mascara.blocos_erro"] != 1 || v["mascara.paginas_erro"] != 1 || v["mascara.paginas"] != 1 || v["mascara.paginas_sem_mascara"] != 0 {
		t.Errorf("blocos_erro %v, paginas_erro %v, paginas %v, sem_mascara %v; quero 1, 1, 1, 0",
			v["mascara.blocos_erro"], v["mascara.paginas_erro"], v["mascara.paginas"], v["mascara.paginas_sem_mascara"])
	}
	if v["mascara.bytes"] != float64(len(saidaRBcCaso02)) {
		t.Errorf("mascara.bytes = %v, quero o da RBc (%d)", v["mascara.bytes"], len(saidaRBcCaso02))
	}
	// O 06 do OCR cheio não está na saída da RBc (05) nem no nativo.
	// As perdas da página de bloco com erro têm chave própria.
	if v["mascara.ocr_cheio_perdidas_erro_bloco"] != 1 || v["mascara.ocr_cheio_perdidas_erro_bloco_digito"] != 1 ||
		v["mascara.ocr_cheio_perdidas_erro_bloco_paginas"] != 1 || v["mascara.ocr_cheio_perdidas_sem_mascara"] != 0 ||
		v["mascara.ocr_cheio_perdidas_sob_mascara"] != 0 {
		t.Errorf("perdas: %v", v)
	}
}

// Uma entrada do cache próprio feita com outras caixas, sem hash ou de outra
// versão é refeita; com o hash do plano de hoje, não.
func TestMedirMascaraPDF_CacheComOutrasCaixasRefeito(t *testing.T) {
	p := paginaCaso02Mascara()
	const larg, alt = 1240, 1754
	certo := hashPlano(planejarMascara(p.p.tarefa, nil, larg, alt, 2), larg, alt, 2)
	outro := hashPlano(planoMascara{rets: []retPx{{0, 0, 10, 10}}}, larg, alt, 2)
	// O hash muda com cada parte, mesmo com as mesmas caixas.
	base := planoMascara{rets: []retPx{{1, 2, 3, 4}}}
	h := hashPlano(base, larg, alt, 2)
	for nome, x := range map[string]string{
		"folga":   hashPlano(base, larg, alt, 3),
		"largura": hashPlano(base, larg+1, alt, 2),
		"altura":  hashPlano(base, larg, alt+1, 2),
		"razão":   hashPlano(planoMascara{semMascara: "rotacao", rets: base.rets}, larg, alt, 2),
		"caixas":  hashPlano(planoMascara{rets: []retPx{{1, 2, 3, 5}}}, larg, alt, 2),
	} {
		if x == h {
			t.Errorf("hashPlano não muda com %s", nome)
		}
	}
	casos := []struct {
		nome    string
		e       entradaMascara
		refazer bool
	}{
		{"outras caixas", entradaMascara{Versao: versaoCacheMascara, Larg: larg, Alt: alt, Plano: outro}, true},
		{"outra folga", entradaMascara{Versao: versaoCacheMascara, Larg: larg, Alt: alt, Plano: hashPlano(planejarMascara(p.p.tarefa, nil, larg, alt, 3), larg, alt, 3)}, true},
		{"sem hash", entradaMascara{Versao: versaoCacheMascara, Larg: larg, Alt: alt}, true},
		{"outra versão", entradaMascara{Versao: 1, Larg: larg, Alt: alt, Plano: certo}, true},
		{"mesmo plano", entradaMascara{Versao: versaoCacheMascara, Larg: larg, Alt: alt, Plano: certo}, false},
	}
	for _, c := range casos {
		saida := t.TempDir()
		if err := gravarCacheMascara(saida, "h", 2, map[int]entradaMascara{1: c.e}); err != nil {
			t.Fatal(err)
		}
		preparou := false
		antigo := prepararFerramentasMascaraMedidor
		prepararFerramentasMascaraMedidor = func(string) (ferramentasMascara, error) {
			preparou = true
			return ferramentasMascara{pdftoppm: filepath.Join(t.TempDir(), "nao-existe.exe")}, nil
		}
		r := novoRelatorioMedicao()
		cfg := &configMascara{folgaPx: 2}
		iniciarChavesMascara(&r, cfg)
		medirMascaraPDF(t, context.Background(), &r, saida, "h", filepath.Join(t.TempDir(), "x.pdf"), []paginaParaMascara{p}, cfg)
		prepararFerramentasMascaraMedidor = antigo
		if preparou != c.refazer || (r.valores["mascara.paginas_erro"] == 1) != c.refazer {
			t.Errorf("%s: refez %v (paginas_erro %v), quero %v", c.nome, preparou, r.valores["mascara.paginas_erro"], c.refazer)
		}
	}
}

// As perdas do OCR cheio, separadas: sob a máscara, fora dela, e descontadas
// por par com o nativo da faixa (2O25 contra 2025).
func TestSepararPerdasOCRCheio(t *testing.T) {
	// Página de 72 × 144 pt em 150 × 300 px; a faixa da linha nativa (y 100,
	// tamanho 10) vai de 74 a 97 px na vertical.
	b := caixa{0, 0, 72, 144}
	geo := &geometriaNativa{caixaMedia: b, userUnit: 1, linhas: []linhaNativaPos{{texto: "Data 2025", x0: 10, x1: 60, y: 100, tam: 10, elegivel: true}}}
	plano := planoMascara{b: b, rets: []retPx{{0, 200, 150, 250}}}
	cx := &ocr.CaixasPagina{Largura: 150, Altura: 300, Palavras: []ocr.PalavraOCR{
		{Bloco: 1, Paragrafo: 1, Linha: 1, Esq: 30, Topo: 78, Larg: 40, Alt: 16, Texto: "2O25"},      // na faixa: par por dígito
		{Bloco: 1, Paragrafo: 1, Linha: 2, Esq: 10, Topo: 150, Larg: 50, Alt: 20, Texto: "fantasma"}, // fora
		{Bloco: 1, Paragrafo: 1, Linha: 3, Esq: 10, Topo: 210, Larg: 50, Alt: 20, Texto: "carimbo"},  // sob a máscara
		{Bloco: 1, Paragrafo: 1, Linha: 4, Esq: 10, Topo: 215, Larg: 50, Alt: 20, Texto: "4471"},     // sob a máscara, com dígito
		{Bloco: 1, Paragrafo: 1, Linha: 5, Esq: 10, Topo: 160, Larg: 50, Alt: 20, Texto: "processo"}, // fora, mas está na saída
	}}
	ocrCheio := "2O25\nfantasma\ncarimbo\n4471\nprocesso"
	got := separarPerdasOCRCheio(ocrCheio, cx, "Data 2025", "Data 2025\nprocesso", plano, geo, 150, 300)
	quero := perdasOCRCheio{sob: 2, sobDig: 1, fora: 1, foraDig: 0, descFora: 1, descForaDig: 1}
	if got != quero {
		t.Errorf("perdas = %+v, quero %+v", got, quero)
	}
	// O total bate com o teto.
	if total, _ := ocrCheioPerdidas(ocrCheio, "Data 2025", "Data 2025\nprocesso"); total != got.sob+got.fora+got.descSob+got.descFora {
		t.Errorf("teto %d, soma %d", total, got.sob+got.fora+got.descSob+got.descFora)
	}
	// Girada: sem dono, nada descontado.
	g90 := *geo
	g90.rotacao = 90
	if got := separarPerdasOCRCheio(ocrCheio, cx, "Data 2025", "Data 2025\nprocesso", plano, &g90, 150, 300); got.descFora != 0 || got.fora != 2 || !got.semDescontoRotacao {
		t.Errorf("girada: %+v", got)
	}
	// Sem tsv ou com tsv de outro tamanho: tudo fora.
	for _, c := range []*ocr.CaixasPagina{nil, {Largura: 100, Altura: 300, Palavras: cx.Palavras}} {
		if got := separarPerdasOCRCheio(ocrCheio, c, "Data 2025", "Data 2025\nprocesso", plano, geo, 150, 300); !got.semTSV || got.fora != 4 || got.sob != 0 || got.descFora != 0 || got.semDescontoRotacao {
			t.Errorf("sem tsv: %+v", got)
		}
	}
	// A ficha perdida vai primeiro à ocorrência sob a máscara.
	cx2 := &ocr.CaixasPagina{Largura: 150, Altura: 300, Palavras: []ocr.PalavraOCR{
		{Bloco: 1, Paragrafo: 1, Linha: 1, Esq: 10, Topo: 150, Larg: 50, Alt: 20, Texto: "selo"},
		{Bloco: 1, Paragrafo: 1, Linha: 2, Esq: 10, Topo: 210, Larg: 50, Alt: 20, Texto: "selo"},
	}}
	if got := separarPerdasOCRCheio("selo\nselo", cx2, "", "selo", plano, geo, 150, 300); got.sob != 1 || got.fora != 0 {
		t.Errorf("ordem sob primeiro: %+v", got)
	}
	// Cada pedaço nativo desconta uma ocorrência só: o 2025 lido certo gasta o
	// 2025 nativo, e o 2024 da imagem na mesma faixa (sob a máscara) é perda.
	faixa := func(topo int, texto string) ocr.PalavraOCR {
		return ocr.PalavraOCR{Bloco: 1, Paragrafo: 1, Linha: 1, Esq: 30, Topo: topo, Larg: 40, Alt: 16, Texto: texto}
	}
	planoFaixa := planoMascara{b: b, rets: []retPx{{0, 70, 150, 100}}}
	cx3 := &ocr.CaixasPagina{Largura: 150, Altura: 300, Palavras: []ocr.PalavraOCR{faixa(78, "2025"), faixa(80, "2024")}}
	if got := separarPerdasOCRCheio("2025 2024", cx3, "Data 2025", "Data 2025", planoFaixa, geo, 150, 300); got.sob != 1 || got.sobDig != 1 || got.descSob != 0 {
		t.Errorf("pedaço gasto pela ocorrência certa: %+v", got)
	}
	// Duas leituras erradas do mesmo 2025: uma descontada, a outra perda.
	cx4 := &ocr.CaixasPagina{Largura: 150, Altura: 300, Palavras: []ocr.PalavraOCR{faixa(78, "2O25"), faixa(80, "2O25")}}
	if got := separarPerdasOCRCheio("2O25 2O25", cx4, "Data 2025", "Data 2025", planoFaixa, geo, 150, 300); got.descSob != 1 || got.descSobDig != 1 || got.sob != 1 {
		t.Errorf("um pedaço, duas ocorrências: %+v", got)
	}
}

// Com o OCR normal em falha, os dois tempos da página ficam fora e a falha
// conta numa chave info.
func TestSomarMascaraPagina_OCRNormalFalhou(t *testing.T) {
	p := paginaCaso02Mascara()
	const larg, alt = 1240, 1754
	r := novoRelatorioMedicao()
	iniciarChavesMascara(&r, &configMascara{folgaPx: 2})
	somarMascaraPagina(&r, p, entradaMascara{Versao: versaoCacheMascara, Larg: larg, Alt: alt, MsMascara: 7, MsNormal: 0, NormalFalhou: true}, 2)
	somarMascaraPagina(&r, p, entradaMascara{Versao: versaoCacheMascara, Larg: larg, Alt: alt, MsMascara: 3, MsNormal: 4}, 2)
	if r.valores["info.mascara.ocr_normal_falhou"] != 1 || r.valores["info.mascara.ocr_ms_total"] != 3 || r.valores["info.mascara.ocr_normal_ms_total"] != 4 {
		t.Errorf("falhou %v, ms %v, normal %v; quero 1, 3, 4", r.valores["info.mascara.ocr_normal_falhou"],
			r.valores["info.mascara.ocr_ms_total"], r.valores["info.mascara.ocr_normal_ms_total"])
	}
}

// Página sem máscara sai com a saída da RBc nas chaves de saída.
func TestSomarMascaraPagina_SemMascaraUsaRBc(t *testing.T) {
	pag := paginaJuncao()
	r := novoRelatorioMedicao()
	c := &configMascara{folgaPx: 2}
	iniciarChavesMascara(&r, c)
	e := entradaCacheOCR{Versao: versaoCacheRBc, TextoStdout: pag.Texto, TextoTxt: pag.Texto, TSV: pag.Caixas}
	p := paginaParaMascara{p: paginaMedida{pg: 1, tarefa: tarefaJuncao(1)}, e: e}
	somarMascaraPagina(&r, p, entradaMascara{Versao: versaoCacheMascara, SemMascara: "rotacao"}, 2)
	if r.valores["mascara.bytes"] != float64(len(saidaRBcCaso02)) {
		t.Errorf("mascara.bytes = %v, quero o tamanho da saída da RBc (%d)", r.valores["mascara.bytes"], len(saidaRBcCaso02))
	}
	quero := saidaRBcCaso02
	if r.valores["mascara.bytes"] != float64(len(quero)) || r.valores["mascara.sem_mascara.rotacao"] != 1 || r.valores["mascara.paginas_sem_mascara"] != 1 {
		t.Errorf("bytes %v (quero %d), rotacao %v", r.valores["mascara.bytes"], len(quero), r.valores["mascara.sem_mascara.rotacao"])
	}
	if r.valores["info.mascara.ocr_ms_total"] != 0 || r.valores["mascara.linhas_nativas_pintadas"] != 0 {
		t.Errorf("página sem máscara somou tempo ou linhas: %v", r.valores)
	}
}

// A página pintada com /Rotate 90 conta em paginas_sem_desconto_rotacao; a sem
// rotação, não.
func TestSomarMascaraPagina_SemDescontoRotacao(t *testing.T) {
	nativo, geo := geoMascaraT(linhaNativaPos{texto: "visivel", x0: 50, x1: 200, y: 700, tam: 10, elegivel: true})
	g90 := *geo
	g90.rotacao = 90
	r := novoRelatorioMedicao()
	iniciarChavesMascara(&r, &configMascara{folgaPx: 2})
	for _, c := range []struct {
		g         *geometriaNativa
		larg, alt int
	}{{&g90, 1754, 1240}, {geo, 1240, 1754}} {
		p := paginaParaMascara{p: paginaMedida{pg: 1, tarefa: ocrTask{pageNum: 1, fallback: nativo, geo: c.g, motivo: motivoImagemDescoberta}}}
		somarMascaraPagina(&r, p, entradaMascara{Versao: versaoCacheMascara, Larg: c.larg, Alt: c.alt}, 2)
	}
	if got := r.valores["mascara.ocr_cheio_paginas_sem_desconto_rotacao"]; got != 1 {
		t.Errorf("paginas_sem_desconto_rotacao = %v, quero 1", got)
	}
}
