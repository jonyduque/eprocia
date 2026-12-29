package etl

import (
	"slices"
	"strings"
	"testing"
)

// Regra combinada da RBc (adendo de 2026-12-28, seção 11 da spec): campo pela
// geometria, par aproximado e troca com sobra. Tudo fictício.

// rodarCombinada roda a RBc de produção na página sintética e confere a
// preservação (P1 e P4) em todo caso.
func rodarCombinada(t *testing.T, ocrL [][]palT, natL []natT) resultadoRBc {
	t.Helper()
	txt, cx := paginaOCRT(ocrL...)
	nativo, geo := geoT(natL...)
	res := juntarPosicionalDetalhado(txt, nativo, 0, geo, cx)
	if err := conferirP1(nativo, res.saida); err != nil {
		t.Errorf("ficha nativa perdida: %v (saída %q)", err, res.saida)
	}
	if err := conferirP4(txt, linhasNativas(nativo), res); err != nil {
		t.Errorf("garantia por linha: %v (saída %q)", err, res.saida)
	}
	if err := conferirP2(txt, linhasNativas(nativo), res); err != nil {
		t.Errorf("pedaço do OCR tirado sem par: %v (saída %q)", err, res.saida)
	}
	return res
}

func tiposDosPares(ps []parRBc) []tipoPar {
	var ts []tipoPar
	for _, p := range ps {
		ts = append(ts, p.tipo)
	}
	return ts
}

// O pedaço do OCR sem par fica logo depois da linha nativa, na mesma linha.
func TestCombinada_SobraDepoisDaLinha(t *testing.T) {
	res := rodarCombinada(t, [][]palT{imagemRBc, em(72, 100, "Assinado xm 06/11/2025")},
		[]natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025 xm"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if !slices.Equal(res.trocadas, []int{0}) || len(res.inseridas) != 0 {
		t.Errorf("trocadas %v, inseridas %v; quero [0] e nada", res.trocadas, res.inseridas)
	}
	if res.pedacosMantidos != 1 {
		t.Errorf("pedaços mantidos = %d, quero 1", res.pedacosMantidos)
	}
}

// Campo sem nenhum par também troca: a linha nativa entra e o OCR fica.
func TestCombinada_CampoSemNenhumPar(t *testing.T) {
	res := rodarCombinada(t, [][]palT{em(72, 100, "RECEBIDO")}, []natT{{texto: "Protocolo 2024", x: 72, y: 100}})
	if want := "Protocolo 2024 RECEBIDO"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if len(res.pares) != 0 || res.pedacosMantidos != 1 {
		t.Errorf("pares %+v, mantidos %d; quero nenhum e 1", res.pares, res.pedacosMantidos)
	}
}

// Letra trocada numa palavra de 4+ letras: par aproximado, o nativo prevalece.
func TestCombinada_ParAproximadoLetraTrocada(t *testing.T) {
	res := rodarCombinada(t, [][]palT{imagemRBc, em(72, 100, "Assinadu em 05/11/2025")},
		[]natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	want := []parRBc{
		{tipo: parAproximado, ocr: "assinadu", nat: "assinado"},
		{tipo: parIgual, ocr: "em", nat: "em"},
		{tipo: parIgual, ocr: "05", nat: "05", digito: true},
		{tipo: parIgual, ocr: "11", nat: "11", digito: true},
		{tipo: parIgual, ocr: "2025", nat: "2025", digito: true},
	}
	if !slices.Equal(res.pares, want) {
		t.Errorf("pares = %+v, quero %+v", res.pares, want)
	}
	if res.pedacosMantidos != 0 {
		t.Errorf("pedaços mantidos = %d, quero 0", res.pedacosMantidos)
	}
}

// Dígito exige igualdade (ou as etapas de 3.7): 50012345 contra 5001234 não
// faz par aproximado e fica como sobra.
func TestCombinada_AproximadoRecusaDigito(t *testing.T) {
	res := rodarCombinada(t, [][]palT{imagemRBc, em(72, 100, "Processo 50012345")},
		[]natT{{texto: "Processo 5001234", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nProcesso 5001234 50012345"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if slices.Contains(tiposDosPares(res.pares), parAproximado) {
		t.Errorf("par aproximado com dígito: %+v", res.pares)
	}
	// Dígito só no nativo também não.
	res = rodarCombinada(t, [][]palT{imagemRBc, em(72, 100, "Anexo itemk")}, []natT{{texto: "Anexo item7", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nAnexo item7 itemk"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
}

// Pedaço do OCR de 3 letras não faz par aproximado, nem a distância 1.
func TestCombinada_AproximadoRecusaTresLetras(t *testing.T) {
	res := rodarCombinada(t, [][]palT{imagemRBc, em(72, 100, "lei 2025")}, []natT{{texto: "leis 2025", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nleis 2025 lei"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if slices.Contains(tiposDosPares(res.pares), parAproximado) {
		t.Errorf("par aproximado com 3 letras: %+v", res.pares)
	}
}

// Campo com palavra de outra linha nativa no meio (não contíguo): troca, e a
// palavra alheia fica onde estava.
func TestCombinada_CampoNaoContiguo(t *testing.T) {
	linha := []palT{{"Assinado", 72, 100, tamRBc}, {"em", 123, 100, tamRBc}, {"QQQQ", 300, 400, tamRBc}, {"06/11/2025", 138, 100, tamRBc}}
	res := rodarCombinada(t, [][]palT{imagemRBc, linha}, []natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025 QQQQ"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if !slices.Equal(res.trocadas, []int{0}) {
		t.Errorf("trocadas = %v, quero [0]", res.trocadas)
	}
}

// Campo em duas linhas do tsv: troca no lugar da primeira palavra, e a linha
// do OCR que fica vazia sai do texto.
func TestCombinada_CampoEmDuasLinhasTSV(t *testing.T) {
	res := rodarCombinada(t, [][]palT{imagemRBc, em(72, 100, "Assinado em"), em(138, 100, "06/11/2025"), em(72, 300, "Outra linha")},
		[]natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025\nOutra linha"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	// Com palavra alheia na segunda linha do tsv, ela fica.
	res = rodarCombinada(t, [][]palT{imagemRBc, em(72, 100, "Assinado em"), slices.Concat(em(138, 100, "06/11/2025"), em(72, 300, "Folha"))},
		[]natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nAssinado em 05/11/2025\nFolha"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
}

// A sobra é o pedaço como estava no OCR (em NFC), sem a pontuação.
func TestCombinada_SobraSemPontuacao(t *testing.T) {
	res := rodarCombinada(t, [][]palT{imagemRBc, em(72, 100, "Prazo: 2025 (XPTO)")}, []natT{{texto: "Prazo 2025 do anexo", x: 72, y: 100}})
	if want := "TEXTO DA IMAGEM\nPrazo 2025 do anexo XPTO"; res.saida != want {
		t.Errorf("saída = %q, quero %q", res.saida, want)
	}
	if strings.Contains(res.saida, "(") {
		t.Errorf("pontuação do campo ficou: %q", res.saida)
	}
}
