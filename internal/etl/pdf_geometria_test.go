package etl

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"eprocia/internal/ocr"
)

// imagemDeFundo pinta /Im1 (objeto 6) na faixa de baixo da página: uma imagem
// útil, para a página ter geometria.
const imagemDeFundo = "q 595 0 0 500 0 0 cm /Im1 Do Q\n"

func paginaComImagemDeFundo(stream string) []string {
	return paginaComXObjects(imagemDeFundo+stream, "/Im1 6 0 R", imagemXObject(1240, 1040))
}

func TestGeometria_TresLinhas(t *testing.T) {
	objs := paginaComImagemDeFundo(tF(72, 700, "Linha um") + tF(100, 680, "Linha dois maior") + tF(72, 660, "Tres"))
	texto, m, _, err := extrairNativoContando(primeiraPagina(t, objs))
	if err != nil {
		t.Fatal(err)
	}
	if m.geo == nil {
		t.Fatal("geo nil numa página com imagem útil")
	}
	g := m.geo
	if g.caixaMedia != a4 || g.temCrop || g.rotacao != 0 || g.userUnit != 1 {
		t.Errorf("geo = media %v, crop %t, rotação %d, userUnit %g", g.caixaMedia, g.temCrop, g.rotacao, g.userUnit)
	}
	fimX := map[string]float64{}
	for _, tr := range passadaDe(t, objs).trechos {
		fimX[tr.texto] = tr.fimX
	}
	want := []struct {
		texto string
		x, y  float64
	}{{"Linha um", 72, 700}, {"Linha dois maior", 100, 680}, {"Tres", 72, 660}}
	if len(g.linhas) != len(want) {
		t.Fatalf("linhas = %+v, quero %d", g.linhas, len(want))
	}
	nativas := linhasNativas(texto)
	if len(nativas) != len(g.linhas) {
		t.Fatalf("linhasNativas = %q, geo tem %d linhas", nativas, len(g.linhas))
	}
	for i, w := range want {
		l := g.linhas[i]
		if l.x0 != w.x || l.y != w.y || l.tam != 12 || l.x1 != fimX[w.texto] || !l.elegivel {
			t.Errorf("linha %d = %+v, quero x0 %g, y %g, tam 12, x1 %g, elegível", i, l, w.x, w.y, fimX[w.texto])
		}
		if l.texto != nativas[i] {
			t.Errorf("linha %d: texto %q, linhasNativas %q", i, l.texto, nativas[i])
		}
	}
}

// geoDe devolve as linhas da geometria da página, indexadas pelo texto.
func geoDe(t *testing.T, objs []string) map[string]linhaNativaPos {
	t.Helper()
	_, m, _, err := extrairNativoContando(primeiraPagina(t, objs))
	if err != nil {
		t.Fatal(err)
	}
	if m.geo == nil {
		t.Fatal("geo nil")
	}
	linhas := map[string]linhaNativaPos{}
	for _, l := range m.geo.linhas {
		linhas[l.texto] = l
	}
	return linhas
}

func TestGeometria_NaoHorizontal(t *testing.T) {
	linhas := geoDe(t, paginaComImagemDeFundo(
		"BT /F1 12 Tf 0 1 -1 0 300 300 Tm (Girado) Tj ET\n"+
			"BT /F1 12 Tf -1 0 0 1 300 250 Tm (Espelhado) Tj ET\n"+
			"BT /F1 12 Tf 1 0 0.5 1 300 200 Tm (Inclinado) Tj ET\n"+
			"BT /F1 12 Tf 1 0 0 1 300 150 Tm (Reto) Tj ET\n"))
	for texto, eleg := range map[string]bool{"Girado": false, "Espelhado": false, "Inclinado": false, "Reto": true} {
		l, ok := linhas[texto]
		if !ok {
			t.Errorf("sem linha %q em %+v", texto, linhas)
			continue
		}
		if l.elegivel != eleg {
			t.Errorf("%s: elegível %t, quero %t", texto, l.elegivel, eleg)
		}
	}
}

// invisiveisDe devolve, por texto, se o trecho saiu invisível.
func invisiveisDe(t *testing.T, objs []string) map[string]bool {
	t.Helper()
	r := map[string]bool{}
	for _, tr := range passadaDe(t, objs).trechos {
		r[tr.texto] = tr.invisivel
	}
	return r
}

func conferirInvisiveis(t *testing.T, got, want map[string]bool) {
	t.Helper()
	for texto, inv := range want {
		g, ok := got[texto]
		if !ok {
			t.Errorf("sem trecho %q em %v", texto, got)
			continue
		}
		if g != inv {
			t.Errorf("%s: invisível %t, quero %t", texto, g, inv)
		}
	}
}

func TestTr_Invisivel(t *testing.T) {
	got := invisiveisDe(t, paginaComXObjects(
		"BT /F1 12 Tf 72 700 Td 3 Tr (Modo3) Tj ET\n"+
			"BT /F1 12 Tf 72 680 Td 7 Tr (Modo7) Tj ET\n"+
			"BT /F1 12 Tf 72 660 Td 0 Tr (Modo0) Tj ET\n"+
			"BT /F1 12 Tf 72 640 Td 2 Tr (Modo2) Tj ET\n", ""))
	conferirInvisiveis(t, got, map[string]bool{"Modo3": true, "Modo7": true, "Modo0": false, "Modo2": false})

	got = invisiveisDe(t, paginaComXObjects("BT /F1 12 Tf 72 700 Td q 3 Tr (A) Tj Q (B) Tj ET", ""))
	conferirInvisiveis(t, got, map[string]bool{"A": true, "B": false})
}

// paginaTrForm é a página (b) de TestTr_Form: o modo vem de fora do Form.
func paginaTrForm() []string {
	return paginaComXObjects("3 Tr /Fm1 Do", "/Fm1 6 0 R", formXObject("BT /F1 12 Tf 72 700 Td (DoForm) Tj ET", ""))
}

func TestTr_Form(t *testing.T) {
	got := invisiveisDe(t, paginaComXObjects("/Fm1 Do BT /F1 12 Tf 72 600 Td (Depois) Tj ET", "/Fm1 6 0 R",
		formXObject("BT /F1 12 Tf 3 Tr 72 700 Td (DoForm) Tj ET", "")))
	conferirInvisiveis(t, got, map[string]bool{"DoForm": true, "Depois": false})

	conferirInvisiveis(t, invisiveisDe(t, paginaTrForm()), map[string]bool{"DoForm": true})
}

// Guarda de regressão (O2): o Tr só marca o trecho.
func TestTr_NaoMudaTextoNemMetricas(t *testing.T) {
	re := regexp.MustCompile(`\b[0-7] Tr\b`)
	// Troca cada Tr por espaços do mesmo tamanho, para o /Length continuar certo.
	semTr := func(objs []string) []string {
		out := slices.Clone(objs)
		for i, o := range out {
			out[i] = re.ReplaceAllStringFunc(o, func(s string) string { return strings.Repeat(" ", len(s)) })
		}
		return out
	}
	casos := map[string][]string{"form com 3 Tr de fora": paginaTrForm()}
	temTr := false
	for _, p := range paginasSinteticas() {
		casos[p.nome] = p.objetos
		temTr = temTr || re.MatchString(strings.Join(p.objetos, "\n"))
	}
	if !temTr {
		t.Fatal("nenhuma página sintética tem Tr: a guarda não guarda nada")
	}
	for nome, objs := range casos {
		texto, m, err := extrairNativoSeguro(primeiraPagina(t, objs))
		texto2, m2, err2 := extrairNativoSeguro(primeiraPagina(t, semTr(objs)))
		if (err == nil) != (err2 == nil) {
			t.Errorf("%s: erro %v sem tirar o Tr, %v tirando", nome, err, err2)
			continue
		}
		if texto != texto2 {
			t.Errorf("%s: o Tr mudou o texto:\n%q\n%q", nome, texto, texto2)
		}
		if m.valida != m2.valida || m.fImg != m2.fImg || m.fTxt != m2.fTxt || m.fDesc != m2.fDesc ||
			m.linhasAcima != m2.linhasAcima || m.formsIgnorados != m2.formsIgnorados {
			t.Errorf("%s: o Tr mudou as métricas: %+v contra %+v", nome, m, m2)
		}
	}
}

func TestGeometria_CaixasDaPagina(t *testing.T) {
	stream := imagemDeFundo + tF(72, 700, "Texto")
	propria := func(chave string) []string {
		return paginaComXObjectsMB(stream, "/Im1 6 0 R", "/MediaBox [0 0 595 842] "+chave, imagemXObject(1240, 1040))
	}
	herdada := func(chave string) []string {
		objs := propria("")
		objs[1] = strings.Replace(objs[1], "/Count 1", "/Count 1 "+chave, 1)
		return objs
	}
	geo := func(objs []string) *geometriaNativa {
		t.Helper()
		_, m, _, err := extrairNativoContando(primeiraPagina(t, objs))
		if err != nil || m.geo == nil {
			t.Fatalf("erro %v, geo %v", err, m.geo)
		}
		return m.geo
	}

	for nome, objs := range map[string][]string{"própria": propria("/CropBox [10 20 500 800]"), "herdada": herdada("/CropBox [10 20 500 800]")} {
		if g := geo(objs); !g.temCrop || g.caixaCrop != (caixa{10, 20, 500, 800}) {
			t.Errorf("CropBox %s: crop %v, temCrop %t", nome, g.caixaCrop, g.temCrop)
		}
	}
	if g := geo(propria("/CropBox [-10 -10 700 900]")); !g.temCrop || g.caixaCrop != a4 {
		t.Errorf("CropBox maior que a MediaBox: crop %v, temCrop %t, quero a A4", g.caixaCrop, g.temCrop)
	}
	if g := geo(propria("")); g.temCrop {
		t.Errorf("sem CropBox: temCrop, crop %v", g.caixaCrop)
	}

	rotacoes := []struct {
		objs []string
		want int
	}{
		{herdada("/Rotate 90"), 90},
		{propria("/Rotate 450"), 90},
		{propria("/Rotate -90"), 270},
		{propria("/Rotate 45"), -1},
		{propria("/Rotate 90.5"), -1},
		{propria(""), 0},
	}
	for i, r := range rotacoes {
		if g := geo(r.objs); g.rotacao != r.want {
			t.Errorf("rotação %d: %d, quero %d", i, g.rotacao, r.want)
		}
	}
	if g := geo(propria("/UserUnit 2")); g.userUnit != 2 {
		t.Errorf("/UserUnit 2: %g", g.userUnit)
	}
	if g := geo(propria("")); g.userUnit != 1 {
		t.Errorf("sem /UserUnit: %g", g.userUnit)
	}
}

func TestGeometria_SemImagemUtil(t *testing.T) {
	_, m, _, err := extrairNativoContando(primeiraPagina(t, paginaComXObjects(tF(72, 700, "So texto"), "")))
	if err != nil {
		t.Fatal(err)
	}
	if m.geo != nil {
		t.Errorf("geo = %+v numa página sem imagem útil", m.geo)
	}
}

func TestCaixaRenderizada(t *testing.T) {
	g := &geometriaNativa{caixaMedia: a4}
	for _, px := range [][2]int{{1240, 1754}, {1241, 1756}} {
		if c, ok := caixaRenderizada(g, px[0], px[1]); !ok || c != a4 {
			t.Errorf("%v: %v, %t; quero a A4", px, c, ok)
		}
	}
	for _, px := range [][2]int{{1243, 1754}, {1240, 1757}} {
		if c, ok := caixaRenderizada(g, px[0], px[1]); ok {
			t.Errorf("%v: %v, quero nenhuma", px, c)
		}
	}
	crop := caixa{0, 0, 500, 700}
	g = &geometriaNativa{caixaMedia: a4, caixaCrop: crop, temCrop: true}
	if c, ok := caixaRenderizada(g, 1042, 1458); !ok || c != crop {
		t.Errorf("crop: %v, %t; quero %v", c, ok, crop)
	}
	mesma := caixa{100, 100, 695, 942}
	g = &geometriaNativa{caixaMedia: a4, caixaCrop: mesma, temCrop: true}
	if c, ok := caixaRenderizada(g, 1240, 1754); !ok || c != a4 {
		t.Errorf("MediaBox e CropBox do mesmo tamanho: %v, %t; quero a MediaBox", c, ok)
	}
}

// Real: o pdftoppm renderiza a MediaBox, não a CropBox.
func TestCaixaRenderizada_PdftoppmUsaMediaBox(t *testing.T) {
	if testing.Short() {
		t.Skip("roda o OCR real")
	}
	caminho := filepath.Join(t.TempDir(), "crop.pdf")
	objs := paginaComXObjectsMB(tF(72, 700, "FULANO DE TAL"), "", "/MediaBox [0 0 595 842] /CropBox [50 50 545 792]")
	if err := os.WriteFile(caminho, buildPDF(objs), 0o644); err != nil {
		t.Fatal(err)
	}
	pags, err := ocr.RunOCRPaginasComCaixas(context.Background(), caminho, []int{1}, "normal", nil)
	if err != nil {
		t.Fatal(err)
	}
	cx := pags[0].Caixas
	if cx == nil {
		t.Fatal("sem caixas")
	}
	g := &geometriaNativa{caixaMedia: a4, caixaCrop: caixa{50, 50, 545, 792}, temCrop: true}
	if c, ok := caixaRenderizada(g, cx.Largura, cx.Altura); !ok || c != a4 {
		t.Errorf("imagem %dx%d: caixa %v, %t; quero a MediaBox", cx.Largura, cx.Altura, c, ok)
	}
}
