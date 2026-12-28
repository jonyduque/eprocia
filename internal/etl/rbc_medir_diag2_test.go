package etl

import (
	"fmt"
	"strings"

	"github.com/dslipak/pdf"
)

// Diagnósticos baratos da etapa 1 da RBc (chaves diag2.*). Só contagens.
//
// 1. diag2.inelegivel.<classe> separa as linhas de diag.ins_r100m.inelegivel.
// A geometria da produção junta tudo em linhaNativaPos.elegivel (pdf_texto.go,
// montar: horizontal e não invisível); o modo de renderização (Tr 3 ou 7) e o
// giro estão em cada trecho (trecho.invisivel, trecho.horizontal). O medidor
// os relê com uma segunda interpretarPagina da página (só no medidor, sem OCR)
// e agrupa os trechos em linhas como montar faz (paraCadaLinha, linhas em
// branco fora), sem mudar código de produção.
//
// 2. diag2.ocr_fichas_fora_do_nativo.*: páginas da junção cujo OCR (o .txt, a
// entrada da RBc) tem ficha que não aparece nenhuma vez no nativo da página.
// Limite: só as páginas da junção (motivoImagemDescoberta), as únicas que o
// medidor manda ao OCR e guarda no cache. As outras páginas que vão ao OCR no
// pipeline (texto curto, ilegível, isca) não entram: cobri-las pediria OCR
// novo delas, fora do custo desta etapa.

const (
	diag2Invisivel  = "invisivel"   // algum trecho em modo de renderização 3 ou 7
	diag2Girada     = "girada"      // algum trecho girado, espelhado ou inclinado
	diag2SemTamanho = "sem_tamanho" // caixa não finita ou tamanho ≤ 0
	diag2Outro      = "outro"       // nenhuma das anteriores; sem a informação dos trechos, a linha com caixa válida e tamanho > 0 (sem ela, ou sem geo, cai em sem_tamanho)
)

var diag2ClassesInelegivel = []string{diag2Invisivel, diag2Girada, diag2SemTamanho, diag2Outro}

// chavesMedidorDiag2: todas as chaves diag2.*, gravadas com 0 quando nada foi
// somado.
var chavesMedidorDiag2 = func() []string {
	var ks []string
	for _, c := range diag2ClassesInelegivel {
		ks = append(ks, "diag2.inelegivel."+c)
	}
	return append(ks, "diag2.inelegivel_sem_info_linha",
		"diag2.ocr_fichas_fora_do_nativo.paginas", "diag2.ocr_fichas_fora_do_nativo.fichas",
		"diag2.ocr_fichas_fora_do_nativo.distintas", "diag2.paginas_sem_info_linhas")
}()

// infoLinhaNativa: o que a geometria não guarda de uma linha nativa.
type infoLinhaNativa struct {
	texto     string
	invisivel bool // algum trecho com modo de renderização 3 ou 7
	girada    bool // algum trecho não horizontal
}

// infoLinhasDaPagina relê os trechos da página e devolve, por linha emitida
// (na ordem de montar), o texto e os motivos de inelegibilidade. nil se a
// leitura falha (erro ou pânico) ou se a página não emite linha nenhuma.
func infoLinhasDaPagina(page pdf.Page) (out []infoLinhaNativa) {
	defer func() {
		if rec := recover(); rec != nil {
			out = nil
		}
	}()
	p, err := interpretarPagina(page)
	if err != nil {
		return nil
	}
	paraCadaLinha(p.trechos, func(_ float64, linha string, trs []trecho) {
		if strings.TrimSpace(linha) == "" {
			return
		}
		l := infoLinhaNativa{texto: linha}
		for _, tr := range trs {
			l.invisivel = l.invisivel || tr.invisivel
			l.girada = l.girada || !tr.horizontal
		}
		out = append(out, l)
	})
	return out
}

// alinharInfoLinhas devolve info quando ela tem as mesmas linhas da geometria
// (quantidade e texto); senão nil.
func alinharInfoLinhas(info []infoLinhaNativa, geo *geometriaNativa) []infoLinhaNativa {
	if geo == nil || len(info) != len(geo.linhas) {
		return nil
	}
	for i, l := range geo.linhas {
		if info[i].texto != l.texto {
			return nil
		}
	}
	return info
}

// classeInelegivel: por que a linha nativa é inelegível (3.4). info nil: sem a
// informação dos trechos.
func classeInelegivel(pos linhaNativaPos, info *infoLinhaNativa) string {
	switch {
	case info != nil && info.invisivel:
		return diag2Invisivel
	case info != nil && info.girada:
		return diag2Girada
	case !finito(pos.x0, pos.x1, pos.y, pos.tam) || pos.tam <= 0:
		return diag2SemTamanho
	}
	return diag2Outro
}

// somarDiag2Inelegivel soma a classe da linha i, que diag.ins_r100m conta como
// inelegível.
func somarDiag2Inelegivel(r *relatorioMedicao, p diagPagina, i int) {
	var info *infoLinhaNativa
	if i < len(p.linhasInfo) {
		info = &p.linhasInfo[i]
	} else {
		r.somar("diag2.inelegivel_sem_info_linha", 1)
	}
	var pos linhaNativaPos
	if p.tarefa.geo != nil && i < len(p.tarefa.geo.linhas) {
		pos = p.tarefa.geo.linhas[i]
	}
	r.somar("diag2.inelegivel."+classeInelegivel(pos, info), 1)
}

// somarDiag2Fichas conta a página da junção se o OCR tem ficha que não aparece
// no nativo, e quantas são: com repetição (fichas) e distintas na página
// (distintas; somadas entre páginas, então a mesma ficha em duas páginas
// conta duas vezes).
func somarDiag2Fichas(r *relatorioMedicao, nativo, ocrText string) {
	noNat := contarFichas(fichasDoTexto(emNFC(nativo)))
	fora, distintas := 0, 0
	for f, v := range contarFichas(fichasDoTexto(emNFC(ocrText))) {
		if noNat[f] == 0 {
			fora += v
			distintas++
		}
	}
	if fora == 0 {
		return
	}
	r.somar("diag2.ocr_fichas_fora_do_nativo.paginas", 1)
	r.somar("diag2.ocr_fichas_fora_do_nativo.fichas", float64(fora))
	r.somar("diag2.ocr_fichas_fora_do_nativo.distintas", float64(distintas))
}

// String de infoLinhaNativa sem o texto, para mensagens de teste.
func (l infoLinhaNativa) String() string {
	return fmt.Sprintf("{invisivel:%t girada:%t}", l.invisivel, l.girada)
}
