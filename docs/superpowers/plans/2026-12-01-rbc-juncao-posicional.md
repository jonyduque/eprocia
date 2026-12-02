# RBc: junção posicional do OCR com o nativo Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Nas páginas da junção (`motivoImagemDescoberta`), trocar o trecho do OCR que tem par em cada pedaço por a linha nativa da mesma posição, sem perder linha nem ficha nativa que a R100m preserva, e cair na R100m, byte a byte, sempre que faltar uma pré-condição.

**Architecture:** `internal/ocr` ganha `RunOCRPaginasComCaixas`, que roda o tesseract uma vez por bloco com `.txt` e `.tsv` em arquivo e lê as caixas das palavras (`lerTSV`). `internal/etl` guarda a posição de cada linha nativa (`geometriaNativa`, em `metricasPagina.geo`), e `juntarPosicional` (`pdf_juncao_rbc.go`) confere as pré-condições, atribui as palavras do OCR às faixas das linhas nativas, pareia os pedaços (`pdf_juncao_pares.go`), troca os campos e passa o texto trocado pela R100m com a regra de 3.9.2 (`juntarComTrocadas`). O despacho só usa o caminho com tsv nos blocos que têm página da junção. Um medidor versionado (`rbc_medir_test.go`, com a tag `medir`; os auxiliares, sem tag, em `rbc_medir_aux_test.go`), ligado só pela tag e por variável de ambiente, dá a linha de base e o aceite, que a sessão principal mede nos ZIPs reais.

**Tech Stack:** Go 1.27, `github.com/dslipak/pdf` v0.0.2, `golang.org/x/text/unicode/norm`, tesseract e Poppler embutidos.

**Spec:** `docs/superpowers/specs/2026-12-01-rbc-juncao-posicional-design.md` (commit d81ce8d). Cada tarefa cita a seção que implementa.

**Regras do implementador:** `docs/superpowers/plans/2026-12-01-rbc-juncao-posicional-regras.md` (worktree `C:\Users\jonyd\Projetos\eprocia\.worktrees\rbc`, branch `specs/rbc`).

## Global Constraints

- Decisões do dono, ao pé da letra (2026-12-01): Q2 "Sim, o nativo prevalece" (no par por dígito trocado); Q4 "Repetidas ≥10% abaixo e bytes abaixo"; d2 "Por linha + fichas zero": toda linha que a R100m insere sai inteira na RBc, e nenhuma ficha nativa se perde. A contagem por pedaço curto é só informativa.
- Sem pré-condição (3.2), a saída é exatamente `juntarOCRComNativo(ocrText, fallback, linhasAcima)`, byte a byte.
- A R100m não muda: `juntarOCRComNativo` dá a mesma saída de hoje; `casosJuntar`, `TestJuntar_NuncaPerdeLinhaNativa` e `TestJuntar_EntradaHostil` passam sem mudança em todas as tarefas.
- Constantes (3.3, 3.4): 150 dpi (`150.0/72` pixels por ponto), tolerância de 2 px na caixa renderizada; `rbcFaixaAbaixo = 0.25`, `rbcFaixaAcima = 0.85`, `rbcFolgaX = 0.5`, `rbcAlturaMax = 2.5`, num bloco só, comentadas.
- Pares (3.7): pedaços de qualquer tamanho, em NFC e por `normalizarPalavra`; dobra `o→0`, `i→1`, `l→1`, `s→5`, `b→8`, `z→2` nos dois lados; dobra e dígito trocado só quando o pedaço do OCR tem dígito; limite `max(1, ⌊D/2⌋)` contado depois da dobra; ordem fixa igual, dobra, dígito trocado.
- Comando do tesseract (5.1): `tesseract <entrada> saida --dpi 150 -l por -c tessedit_create_txt=1 -c tessedit_create_tsv=1`, saída em arquivo. Nunca os nomes `txt tsv` no fim do comando.
- Limites do tsv (5.2): 1 MiB por página do bloco (`io.LimitReader`), 20.000 palavras por página.
- Nada muda fora da junção (seção 6): formato do `.txt`, categorias, `Leitura`, marcadores, relatório, telemetria, histórico, logs, regras de envio ao OCR, Forçar OCR, segundo leitor, `go.mod`, `internal/ocr/embed/`, `frontend/`.
- `RunOCRPaginas` e `RunOCR` não mudam. Só os blocos com página da junção usam o caminho novo.

## Review Focus

1. Duas linhas nativas com faixas que se cruzam (espaçamento apertado): a palavra vai para a linha de base mais próxima do centro dela, e a troca acontece na linha certa (Task 6, `TestJuntarPosicional_LinhaDeBaseMaisProxima`).
2. Linha do OCR com espaços repetidos ou tab entre palavras: não é queda (a pré-condição 6 compara `strings.Fields`), e a linha remontada sai com espaço simples (Task 7, `TestJuntarPosicional_EspacosNoOCR`).
3. Página enorme ou com números absurdos (20.000 palavras, 500 linhas nativas, `tam` 0 ou NaN, `x1` infinito, imagem de 0×0 px): nada de pânico nem de demora (Task 7, `TestJuntarPosicional_EntradaHostil`).
4. Tesseract que grava o `.txt` diferente do `stdout` (outra versão, `\f` no fim): o teste real exige textos iguais (Task 3, `TestRunOCRPaginasComCaixas_Real`), e o medidor conta os blocos diferentes (Task 10; critério 3 de 8.3).
5. Página da junção com caixas, mas OCR em branco ou ilegível: a reserva volta antes de qualquer junção, como hoje (Task 9, `TestConteudoAposOCRComCaixas_ReservaAntes`).

## Divergências e escolhas do plano

- **Medidor versionado.** A spec (8.1) previa `zz_rbc_medir_test.go` fora do git; o brief do plano (sessão principal, 2026-12-01) pede o medidor versionado, ligado só por variável de ambiente e com a saída fora do repositório. Ele fica em `internal/etl/rbc_medir_test.go` (sem o prefixo `zz_`, que as regras reservam a arquivos que não entram em commit), com `//go:build medir` só nesse arquivo; os auxiliares e os testes deles ficam em `rbc_medir_aux_test.go`, sem tag, para o gate compilá-los. A spec 8.1 foi atualizada no mesmo commit do plano. O arquivo não contém dado real; o cache com texto real vai para a pasta de saída, fora do repositório, e a sessão principal o apaga no fim (8.1).
- **`juntarComTrocadas`** recebe também o vetor de presença da R100m e devolve a presença final: `juntarComTrocadas(ocrText, nativo string, linhasAcima int, trocada, presencaOriginal []bool) (string, []bool)`. A spec (5.3) lista quatro argumentos; o quinto é o vetor que 3.9.2 já manda calcular antes, e o retorno dá as linhas inseridas sem recalcular.
- **A geometria viaja em `metricasPagina.geo`** (`*geometriaNativa`). Assim ela zera junto com as métricas quando o texto vem do `GetTextByRow` (`pdf_parser.go:621`) e chega a `analisarPagina` sem mudar a assinatura de `extrairNativoContando` e dos seus quatro chamadores.
- **P2 (7.3)** é conferida pela união das linhas trocadas da página: os pedaços tirados (contagem no OCR menos o que a saída tem além das linhas trocadas e inseridas) precisam de par distinto nos pedaços dessas linhas, por busca exata (caminhos aumentantes, não força bruta, que é exponencial quando falha). Além disso, os pares que a RBc declara (`resultadoRBc.pares`) têm de ser exatamente os pedaços tirados, cada um servido pelo seu pedaço nativo segundo o oráculo; cada par traz `linha`, que precisa estar entre as trocadas, e consome dos pedaços de `nat[linha]` (sem passar da contagem dessa linha). A ligação de cada campo à sua linha fica presa também pelos casos 4, 8 e 15b e por `TestJuntarPosicional_ParesDoCampo`.
- **"tsv ilegível" e "sem caixas"** saem num contador só no medidor (`queda.sem_caixas`): `PaginaOCR` (5.1) não diz por que `Caixas` é nil, e o plano não acrescenta campo nem exportação só para isso.
- **7.1.2 com duas páginas:** a fixture `escaneado.pdf` tem uma página; o bloco de duas usa um PDF gerado no teste com `scripts/bench/pdfgen` (duas `ScannedPage`).
- **Gancho `aoRegistrarPagina`** (Task 9): uma variável de pacote, nil em produção, chamada por `registrarOCR` com a tarefa e o conteúdo final da página. Serve só ao medidor, para conferir que o conteúdo das páginas da junção que sai de `ProcessarEntrada` é o mesmo que ele calcula (correção R7 da revisão do plano). A spec não prevê o gancho; ele não muda log, mapa da página nem saída.
- **`executarOCRComCaixas` nil desliga a RBc.** O `TestMain` de `internal/etl` o deixa nil, para os testes de pipeline que trocam `executarOCRPaginas` por falsos continuarem sem tesseract; o medidor usa nil para medir "sem a RBc".

## Ordem e dependências

As tarefas são sequenciais: cada uma usa os nomes que a anterior produz (bloco **Interfaces**). A Task 1 é refatoração pura, num commit próprio. A Task 2 entrega o medidor da linha de base; a sessão principal o roda nos ZIPs reais logo depois dela, sobre a R100m. O aceite (8.3) entra depois da Task 10 (seção final).

---

### Task 1: Extrair a presença da R100m num auxiliar

Spec: 7.3, P4(a). Refatoração pura: nenhuma saída muda.

**Files:**
- Modify: `internal/etl/pdf_juncao.go:160-180` (primeiro laço de `juntarOCRComNativo`)
- Create: `internal/etl/pdf_juncao_presenca_test.go`

**Interfaces:**
- Produces: `func presencaR100m(natNFC []string, ocrNFC string) []bool`. Recebe as linhas nativas já em NFC (`emNFC` de cada `linhasNativas`) e o texto do OCR em NFC; devolve, na ordem, se cada linha conta como presente pela R100m (`linhaNativaPresente`, com `noOCR` e `consumido` próprios, consumindo na ordem das linhas). `juntarOCRComNativo` passa a chamá-la; o `faltando` vira `slices.Contains(presente, false)`.

- [ ] **Step 1: Write the failing test** `internal/etl/pdf_juncao_presenca_test.go`:

```go
package etl

import (
	"slices"
	"strings"
	"testing"
)

// presencaR100m é o primeiro laço de juntarOCRComNativo; a P4 da RBc a usa
// para recalcular a presença na R100m.
func TestPresencaR100m(t *testing.T) {
	// Nenhuma linha falta: juntarOCRComNativo volta antes, e o auxiliar
	// devolve o vetor mesmo assim.
	if got := presencaR100m([]string{"alfa beta gama", "Página 12"}, "alfa beta gama\nPágina 12 de 40"); !slices.Equal(got, []bool{true, true}) {
		t.Errorf("presencaR100m = %v, quero [true true]", got)
	}
	// Consumo em ordem: a segunda linha não reaproveita o único 2025.
	if got := presencaR100m([]string{"Processo 2025", "Ano 2025 de"}, "Processo 2O25\nAno 2025"); !slices.Equal(got, []bool{true, false}) {
		t.Errorf("presencaR100m = %v, quero [true false]", got)
	}
	// Toda linha que ele marca false aparece inteira na saída da R100m.
	for _, c := range casosJuntar {
		nat := linhasNativas(c.nativo)
		natNFC := make([]string, len(nat))
		for i, l := range nat {
			natNFC[i] = emNFC(l)
		}
		pres := presencaR100m(natNFC, emNFC(c.ocr))
		if len(pres) != len(nat) {
			t.Fatalf("caso %q/%q: %d presenças para %d linhas", c.ocr, c.nativo, len(pres), len(nat))
		}
		saida := strings.Split(juntarOCRComNativo(c.ocr, c.nativo, c.acima), "\n")
		for i, p := range pres {
			if !p && !slices.Contains(saida, nat[i]) {
				t.Errorf("caso %q/%q: linha ausente %q fora da saída %q", c.ocr, c.nativo, nat[i], saida)
			}
		}
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/etl -run TestPresencaR100m -v`
Expected: FAIL de asserção depois do esqueleto `func presencaR100m(natNFC []string, ocrNFC string) []bool { return nil }`.

- [ ] **Step 3: Implement** `presencaR100m` com o corpo do laço de `pdf_juncao.go:172-177` (sem `palavrasNat`, que continua em `juntarOCRComNativo`) e troque o laço por uma chamada. Nada mais muda em `pdf_juncao.go`.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/etl -run "TestPresencaR100m|TestJuntar|TestConteudoAposOCR|TestProximasPresentes" -v`, depois o gate.
Expected: PASS; `TestJuntar`, `TestJuntar_NuncaPerdeLinhaNativa` e `TestJuntar_EntradaHostil` passam sem nenhuma mudança nos testes.

- [ ] **Step 5: Commit** (só esta refatoração)

```bash
git add internal/etl/pdf_juncao.go internal/etl/pdf_juncao_presenca_test.go
git commit -F <mensagem>   # refactor(etl): presença da R100m num auxiliar
```

### Task 2: Medidor da junção (linha de base da R100m)

Spec: 8.1 e 8.2, na parte que o código atual já mede. A Task 10 completa o medidor com a RBc.

**Files:**
- Create: `internal/etl/rbc_medir_test.go` (só `TestMedirRBc`, com `//go:build medir`)
- Create: `internal/etl/rbc_medir_aux_test.go` (os auxiliares e os testes deles, sem tag, para o gate compilá-los e rodá-los)

**Interfaces:**
- Produces (pacote `etl`):
  - Em `rbc_medir_test.go`, com `//go:build medir` na primeira linha: `func TestMedirRBc(t *testing.T)`. Roda só com a tag e a variável: `t.Skip` com `-short` e quando `EPROCIA_RBC_DIR` está vazia. Comando: `go test -tags medir ./internal/etl -run TestMedirRBc -v -timeout 0`. O gate não usa a tag, então nunca o roda.
  - Em `rbc_medir_aux_test.go`, sem tag:
    - `func pastaSaidaMedidor(pedida string) (string, error)`: `pedida` vem de `EPROCIA_RBC_SAIDA`; vazia vira `filepath.Join(os.TempDir(), "eprocia-rbc-medicao")`. Caminho relativo é erro (o `TestMedirRBc` faz `t.Fatal`). Com `filepath.Abs` e `filepath.Clean`, sobe da própria pasta até a raiz do volume; se a pasta ou qualquer ancestral tem `.git` (arquivo ou pasta) ou `go.mod`, é erro. Assim nenhuma saída cai num checkout ou numa worktree.
    - `func pedacosMedidor(s string) []string`: sequências de letras e dígitos de qualquer tamanho, em NFC (`emNFC`), por `normalizarPalavra` (a "palavra nativa" de 8.2). As fichas são as de `fichasDoTexto(emNFC(s))`.
    - `func perdidos(nativo, saida []string) int`: soma, por item, de `max(0, ocorrências em nativo − ocorrências em saida)`.
    - `func repetidas(nativo, ocr, saida []string) int`: soma, por item, de `max(0, saida − max(nativo, ocr))`.
    - `type relatorioMedicao struct{ valores map[string]float64 }` com `func (r *relatorioMedicao) somar(chave string, v float64)` e `func (r *relatorioMedicao) escrever(w io.Writer) error`: uma linha `chave\tvalor` por chave, em ordem alfabética, valor com `strconv.FormatFloat(v, 'f', -1, 64)`. É a única saída do medidor: só contagens, tempos e nomes de regra. Nunca texto, nome de arquivo, caminho nem nome de documento.
    - `func tarefaDaAnalise(pg int, an analisePagina) ocrTask`: a `ocrTask` que o `ParsePages` agendaria para a página (`pageNum`, `fallback: an.texto`, `motivo: an.motivo`, `linhasAcima: an.linhasAcima`; a Task 9 acrescenta `geo`). O medidor monta as tarefas por ela, para passar pelo mesmo caminho da produção.
    - Cache: `type entradaCacheOCR struct{ Versao int; TextoStdout string }` (a Task 10 acrescenta campos), em `<saída>/cache/<sha256 do PDF em hex>.json` como `map[int]entradaCacheOCR` (chave: página). `const versaoCacheRBc = 1`; entrada de outra versão é refeita.

- [ ] **Step 1: Write the failing tests** em `rbc_medir_aux_test.go` (dados sintéticos):
  - `TestPastaSaidaMedidor`: `pastaSaidaMedidor("x")` dá erro (relativo); com `raiz := t.TempDir()` e `os.Mkdir(filepath.Join(raiz, ".git"), 0o755)`, `pastaSaidaMedidor(filepath.Join(raiz, "a", "b"))` dá erro; o mesmo com um arquivo `.git` (como numa worktree) e com um `go.mod` no lugar da pasta `.git`; uma pasta dentro do checkout em que o teste roda (a pasta do `go.mod`, achada subindo de `os.Getwd()`, mais `"saida-medidor"`) dá erro; `outra := t.TempDir()` devolve `outra` (se o `%TEMP%` da máquina tiver um ancestral com `.git` ou `go.mod`, `t.Skip` com o motivo); `pastaSaidaMedidor("")` devolve `filepath.Join(os.TempDir(), "eprocia-rbc-medicao")` (mesma ressalva).
  - `TestMedidor_Contagens`: `pedacosMedidor("Fls. 12, Petição de 2O25")` = `["fls" "12" "peticao" "de" "2o25"]`; `perdidos(pedacosMedidor("a b b c"), pedacosMedidor("b c d"))` = 2; `repetidas(pedacosMedidor("a b"), pedacosMedidor("a a"), pedacosMedidor("a a a b b"))` = 2.
  - `TestRelatorioMedicao_SoNumeros`: preencha `somar("r100m.bytes", 1234)`, `somar("paginas_juncao", 3)`, `somar("ocr.stdout_ms_mediana_por_pagina", 812.5)`; `escrever` gera exatamente `"ocr.stdout_ms_mediana_por_pagina\t812.5\npaginas_juncao\t3\nr100m.bytes\t1234\n"`, e toda linha casa com `^[a-z0-9_.]+\t-?[0-9]+(\.[0-9]+)?$`.
  - `TestTarefaDaAnalise`: `tarefaDaAnalise(3, analisePagina{texto: "nativo", motivo: motivoImagemDescoberta, linhasAcima: 2})` dá `ocrTask{pageNum: 3, fallback: "nativo", motivo: motivoImagemDescoberta, linhasAcima: 2}`.

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./internal/etl -run "TestPastaSaidaMedidor|TestMedidor_Contagens|TestRelatorioMedicao_SoNumeros|TestTarefaDaAnalise" -v`
Expected: FAIL de asserção (esqueletos antes).

- [ ] **Step 3: Implement** os auxiliares e `TestMedirRBc`, sem `t.Parallel()`, que faz:
  1. `pastaSaidaMedidor(os.Getenv("EPROCIA_RBC_SAIDA"))`; erro é `t.Fatal`.
  2. Descarta o log durante a medição: guarda `slog.Default()`, `log.Writer()` e `log.Flags()`, faz `slog.SetDefault(slog.New(slog.DiscardHandler))` e restaura os três no `t.Cleanup` (`slog.SetDefault`, depois `log.SetOutput` e `log.SetFlags`, nessa ordem), como manda o `CLAUDE.md`.
  3. `trocarPoppler(t, ocr.InfoPDF, ocr.TextoPDF)` (o `TestMain` deixa o segundo leitor falso).
  4. Para cada `*.zip` de `EPROCIA_RBC_DIR` (sem descer em subpastas): copia o ZIP para `<saída>/trabalho/` (o `ProcessarEntrada` grava o `.txt` ao lado do ZIP: nada pode ser gravado na pasta do dono) e lê os PDFs com `LerEntrada([]string{copia})`, só as entradas `.pdf`.
  5. Para cada PDF: bytes em memória, hash, cópia em `<saída>/trabalho/` para o OCR; `abrirLeitorPDF`, `listarPaginas` e `analisarPagina(pg, n, true, slog.New(slog.DiscardHandler))`; ficam as páginas com `precisaOcr` e `motivo == motivoImagemDescoberta`, cada uma com `tarefaDaAnalise`. PDF que a biblioteca recusa fica fora (conta em `pdfs_recusados`).
  6. Blocos de até `maxPaginasBlocoOCR` dessas páginas por PDF. Texto do OCR do cache ou de `ocr.RunOCRPaginas(ctx, caminho, bloco, "normal", nil)`; o tempo de cada bloco, 3 repetições (com o cache cheio, só o tempo é refeito).
  7. Por página: a saída da R100m é `conteudoAposOCR(tarefa, texto)`, o mesmo caminho do despacho (com a reserva quando o OCR vem em branco ou ilegível; conta em `paginas_reserva`); o tempo de `juntarOCRComNativo` (20 repetições, mediana); e as contagens de 8.2 que não dependem da RBc.
  8. Tempo do ZIP: `NewPipeline().ProcessarEntrada(ctx, Entrada{Kind: "zip", Caminhos: []string{copia}}, &models.Config{OcrMode: "normal", CleaningLevel: "standard"}, nil, nil)`, 3 repetições, mediana.
  9. Grava o relatório em `<saída>/rbc-medicao-<AAAAMMDD-HHMMSS>.txt` e faz `t.Log` só das linhas do relatório.

  Chaves desta tarefa: `zips`, `pdfs`, `pdfs_recusados`, `paginas_juncao`, `paginas_reserva`, `linhas_nativas`, `palavras_nativas`, `fichas_nativas`, `fichas_nativas_digito`, e, com o prefixo `r100m.`: `palavras_perdidas`, `fichas_perdidas`, `fichas_digito_perdidas`, `linhas_inseridas`, `palavras_repetidas`, `bytes`, `juncao_ns_mediana_por_pagina`; `ocr.stdout_ms_total`, `ocr.stdout_ms_mediana_por_pagina`; `zip.sem_rbc_ms_total` (soma das medianas por ZIP). Perda e repetição se contam por página e se somam (8.2). Linhas inseridas pela R100m: as de `presencaR100m` falsas.

- [ ] **Step 4: Run to verify they pass**

Run: os quatro testes acima com `-v`; `go test -tags medir ./internal/etl -run TestMedirRBc -v` (sem a variável) termina em `SKIP`; `go vet -tags medir ./internal/etl`; depois o gate.
Expected: PASS e SKIP. **Não** defina `EPROCIA_RBC_DIR`.

- [ ] **Step 5: Commit**

```bash
git add internal/etl/rbc_medir_test.go internal/etl/rbc_medir_aux_test.go
git commit -F <mensagem>   # test(etl): medidor da junção, linha de base da R100m
```

Depois desta tarefa, a sessão principal roda o medidor nos ZIPs reais para a linha de base.

### Task 3: `RunOCRPaginasComCaixas`: txt e tsv numa execução do tesseract

Spec: 5.1, 5.2, 7.1.

**Files:**
- Create: `internal/ocr/caixas.go`, `internal/ocr/caixas_test.go`
- Modify: `internal/ocr/tesseract.go:459-524` (a preparação das imagens de `ocrPaginas` vira um método compartilhado), `internal/ocr/main_test.go` (modo do tesseract falso)

**Interfaces:**
- Produces (pacote `ocr`):
  - `PalavraOCR`, `CaixasPagina`, `PaginaOCR` e `RunOCRPaginasComCaixas(ctx context.Context, pdfPath string, paginas []int, mode string, aoConcluir func(pagina int)) ([]PaginaOCR, error)`, exatamente como em 5.1.
  - `const cabecalhoTSV = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext"`, `const tsvMaxBytesPorPagina = 1 << 20`, `const tsvMaxPalavrasPorPagina = 20000`.
  - `func lerTSV(r io.Reader, paginas int) ([]*CaixasPagina, error)`: erro = tsv ilegível (o bloco inteiro sem caixas); senão um elemento por página, nil na página com problema próprio (5.2). Lê com `io.LimitReader(r, paginas*tsvMaxBytesPorPagina+1)`; passou do limite, erro. Linhas em branco e `\r` no fim são ignorados.
  - `func (f ferramentas) prepararEntrada(ctx context.Context, pdfPath, dir string, paginas []int) (string, error)`: renderiza em `dir` e devolve a entrada do tesseract (a imagem, ou `lista.txt` com várias). `ocrPaginas` passa a usá-la sem mudar de comportamento.
  - `func (f ferramentas) reconhecerComCaixas(ctx context.Context, dir, entrada string, paginas int) ([]PaginaOCR, error)`: roda o comando de 5.1 com `cmd.Dir = dir`, o mesmo ambiente, `prepareCmd` e prazo (`prazoOCRBase` + `prazoOCRPorPagina` por página) de `reconhecer`; falha em português sem ser prazo nem cancelamento: apaga `saida.*` em `dir` e tenta sem `-l por` (com log `Warn` como hoje). Lê `saida.txt` (`\r\n` vira `\n`; com mais de uma página, `strings.Split` em `\f` precisa dar `paginas` partes, senão erro); arquivo ausente é erro. Lê `saida.tsv` por `lerTSV`; ausente ou ilegível deixa `Caixas` nil em todas as páginas, sem erro.
  - `RunOCRPaginasComCaixas` = `prepararFerramentas`, pasta temporária (apagada no fim), `prepararEntrada`, `reconhecerComCaixas` e, só depois que o processo termina, `aoConcluir` para cada página, na ordem (Q1).

- [ ] **Step 1: Write the failing tests** em `internal/ocr/caixas_test.go`:

```go
package ocr

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// linhaTSV monta uma linha do tsv do tesseract; conf vem como o tesseract a
// grava: -1 nos níveis 1 a 4 e decimal no nível 5.
func linhaTSV(nivel, pagina, bloco, par, linha, palavra, esq, topo, larg, alt int, texto string) string {
	conf := "-1"
	if nivel == 5 {
		conf = "96.123456"
	}
	return fmt.Sprintf("%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%s\t%s", nivel, pagina, bloco, par, linha, palavra, esq, topo, larg, alt, conf, texto)
}

// tsvDuasPaginas: duas páginas, \r\n, um texto com tab e um nível 5 em branco.
func tsvDuasPaginas() []string {
	return []string{
		cabecalhoTSV,
		linhaTSV(1, 1, 0, 0, 0, 0, 0, 0, 1240, 1754, ""),
		linhaTSV(2, 1, 1, 0, 0, 0, 100, 200, 500, 40, ""),
		linhaTSV(3, 1, 1, 1, 0, 0, 100, 200, 500, 40, ""),
		linhaTSV(4, 1, 1, 1, 1, 0, 100, 200, 500, 40, ""),
		linhaTSV(5, 1, 1, 1, 1, 1, 100, 200, 120, 40, "Assinado"),
		linhaTSV(5, 1, 1, 1, 1, 2, 230, 200, 40, 40, "em\tx"),
		linhaTSV(5, 1, 1, 1, 1, 3, 280, 200, 40, 40, " "),
		linhaTSV(1, 2, 0, 0, 0, 0, 0, 0, 1240, 1754, ""),
		linhaTSV(5, 2, 2, 1, 3, 1, 10, 20, 30, 40, "FULANO"),
	}
}

func TestLerTSV_Valido(t *testing.T) {
	cx, err := lerTSV(strings.NewReader(strings.Join(tsvDuasPaginas(), "\r\n")+"\r\n"), 2)
	if err != nil {
		t.Fatal(err)
	}
	want1 := CaixasPagina{Largura: 1240, Altura: 1754, Palavras: []PalavraOCR{
		{Bloco: 1, Paragrafo: 1, Linha: 1, Esq: 100, Topo: 200, Larg: 120, Alt: 40, Texto: "Assinado"},
		{Bloco: 1, Paragrafo: 1, Linha: 1, Esq: 230, Topo: 200, Larg: 40, Alt: 40, Texto: "em\tx"},
	}}
	want2 := CaixasPagina{Largura: 1240, Altura: 1754, Palavras: []PalavraOCR{
		{Bloco: 2, Paragrafo: 1, Linha: 3, Esq: 10, Topo: 20, Larg: 30, Alt: 40, Texto: "FULANO"},
	}}
	if len(cx) != 2 || cx[0] == nil || cx[1] == nil {
		t.Fatalf("caixas = %v, quero duas páginas", cx)
	}
	for i, w := range []CaixasPagina{want1, want2} {
		if cx[i].Largura != w.Largura || cx[i].Altura != w.Altura || !slices.Equal(cx[i].Palavras, w.Palavras) {
			t.Errorf("página %d = %+v, quero %+v", i+1, *cx[i], w)
		}
	}
}

// Problema no arquivo inteiro: erro, e nenhuma página tem caixas.
func TestLerTSV_IlegivelNoBloco(t *testing.T) {
	trocar := func(i int, l string) string {
		ls := tsvDuasPaginas()
		ls[i] = l
		return strings.Join(ls, "\n")
	}
	casos := map[string]string{
		"sem cabeçalho":          strings.Join(tsvDuasPaginas()[1:], "\n"),
		"cabeçalho trocado":      trocar(0, strings.Replace(cabecalhoTSV, "conf", "confianca", 1)),
		"coluna não numérica":    trocar(5, strings.Replace(linhaTSV(5, 1, 1, 1, 1, 1, 100, 200, 120, 40, "Assinado"), "\t100\t", "\tx\t", 1)),
		"coluna negativa":        trocar(5, linhaTSV(5, 1, 1, 1, 1, 1, -100, 200, 120, 40, "Assinado")),
		"poucas colunas":         trocar(5, "5\t1\t1\t1\t1\t1\t100\t200\t120\t40\t96.1"),
		"page_num fora da faixa": trocar(9, linhaTSV(5, 3, 2, 1, 3, 1, 10, 20, 30, 40, "FULANO")),
		"page_num zero":          trocar(9, linhaTSV(5, 0, 2, 1, 3, 1, 10, 20, 30, 40, "FULANO")),
		"mais de 1 MiB por página": strings.Join(tsvDuasPaginas(), "\n") + "\n" +
			strings.Repeat(linhaTSV(5, 2, 2, 1, 3, 1, 10, 20, 30, 40, "FULANO")+"\n", 2*tsvMaxBytesPorPagina/40),
	}
	for nome, tsv := range casos {
		if cx, err := lerTSV(strings.NewReader(tsv), 2); err == nil {
			t.Errorf("%s: sem erro, caixas %v", nome, cx)
		}
	}
}

// Problema numa página só: ela fica nil, a outra segue.
func TestLerTSV_PaginaSemCaixas(t *testing.T) {
	semLinha := func(i int) []string { return slices.Delete(tsvDuasPaginas(), i, i+1) }
	muitas := tsvDuasPaginas()
	for range tsvMaxPalavrasPorPagina {
		muitas = append(muitas, linhaTSV(5, 2, 2, 1, 3, 2, 10, 20, 30, 40, "x"))
	}
	casos := []struct {
		nome   string
		linhas []string
		nil1   bool // a página 1 fica sem caixas; senão a 2
	}{
		{"sem nível 1", semLinha(1), true},
		{"nível 1 repetido", slices.Insert(tsvDuasPaginas(), 9, linhaTSV(1, 2, 0, 0, 0, 0, 0, 0, 1240, 1754, "")), false},
		{"nível 5 antes do nível 1", slices.Insert(semLinha(8), 8, linhaTSV(5, 2, 2, 1, 3, 1, 10, 20, 30, 40, "antes"), linhaTSV(1, 2, 0, 0, 0, 0, 0, 0, 1240, 1754, "")), false},
		{"mais de 20.000 palavras", muitas, false},
	}
	for _, c := range casos {
		cx, err := lerTSV(strings.NewReader(strings.Join(c.linhas, "\n")), 2)
		if err != nil || len(cx) != 2 {
			t.Errorf("%s: erro %v, %d páginas", c.nome, err, len(cx))
			continue
		}
		ruim, boa := cx[1], cx[0]
		if c.nil1 {
			ruim, boa = cx[0], cx[1]
		}
		if ruim != nil || boa == nil {
			t.Errorf("%s: caixas = %v, quero só a página %d sem caixas", c.nome, cx, map[bool]int{true: 1, false: 2}[c.nil1])
		}
	}
}
```

e, no mesmo arquivo, os testes do tesseract falso. Em `main_test.go`, acrescente o modo `EPROCIA_TESTE_TESS_CAIXAS` antes da defesa contra cascata. O filho lê `base := os.Args[2]` (o comando é `<entrada> saida ...`), grava `base+".args"` com `strings.Join(os.Args[1:], "\n")` e se comporta assim:

| valor | o filho faz | o teste exige de `f.reconhecerComCaixas(ctx, dir, "p-1.pgm", 1)` |
|---|---|---|
| `ok` | `saida.txt` = `"linha um\n"`, `saida.tsv` = cabeçalho + nível 1 `1240×1754` + nível 5 `linha` | `Texto == "linha um\n"`, `Caixas.Largura == 1240`, uma palavra `linha`; o `.args` é `p-1.pgm`, `saida`, `--dpi`, `150`, `-l`, `por`, `-c`, `tessedit_create_txt=1`, `-c`, `tessedit_create_tsv=1` |
| `sem_tsv` | só `saida.txt` | `Texto == "linha um\n"`, `Caixas == nil`, sem erro |
| `tsv_ruim` | `saida.txt` e `saida.tsv` = `"lixo\n"` | `Caixas == nil`, sem erro |
| `sem_txt` | só `saida.tsv` | erro |
| `por_falha` | com `-l` nos args: grava `saida.txt` = `"parcial"` e sai com 1; sem `-l`: se `saida.txt` já existe, sai com 4; senão age como `ok` | `Texto == "linha um\n"`, sem erro (prova a segunda tentativa e a limpeza de `saida.*`) |
| `duas_partes_erradas` | `saida.txt` = `"um"`, tsv de `ok` | com `paginas = 2` (entrada `lista.txt`), erro |

Cada teste define `EPROCIA_TESTE_FILHO=1` e o modo com `t.Setenv`, e usa `ferramentas{tess: os.Args[0], pdftoppm: os.Args[0], tessDir: dir, popplerDir: dir, tessdata: dir}` como `presos` em `prazo_test.go`.

Teste real `TestRunOCRPaginasComCaixas_Real` (pulado com `-short`): bloco de 1 página em `scripts/bench/fixtures/escaneado.pdf` (caminho a partir de `internal/ocr`: `../../scripts/bench/fixtures/escaneado.pdf`) e bloco de 2 páginas num PDF gerado em `t.TempDir()` com `pdfgen.Document([]pdfgen.Page{pdfgen.ScannedPage(pdfgen.Text(20, 0)), pdfgen.ScannedPage(pdfgen.Text(20, 3))})`. Para cada bloco, exige: textos iguais, página a página, aos de `RunOCRPaginas` com o mesmo modo `normal`; `Caixas != nil` em todas (pega o `txt tsv` ignorado); `Largura` e `Altura` a até 2 px de `595·150/72` e `842·150/72`; e as linhas não vazias do texto batem uma a uma com as linhas do tsv (chave `Bloco, Paragrafo, Linha`, na ordem das palavras), com `strings.Fields(linha) ==` os textos das palavras da linha.

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./internal/ocr -run "TestLerTSV|TestReconhecerComCaixas|TestRunOCRPaginasComCaixas" -v`
Expected: FAIL de asserção (esqueletos antes).

- [ ] **Step 3: Implement** `caixas.go` e a extração de `prepararEntrada`. `RunOCRPaginas`, `RunOCR`, `reconhecer` e `separadorPaginas` não mudam de comportamento.

- [ ] **Step 4: Run to verify they pass**

Run: os testes acima com `-v` (o real sem `-short`), `go test -race ./internal/ocr` e o gate.
Expected: PASS, com `--- PASS: TestRunOCRPaginasComCaixas_Real` citado no relatório.

- [ ] **Step 5: Commit**

```bash
git add internal/ocr/caixas.go internal/ocr/caixas_test.go internal/ocr/tesseract.go internal/ocr/main_test.go
git commit -F <mensagem>   # feat(ocr): txt e tsv do tesseract numa execução, com as caixas das palavras
```

### Task 4: Geometria nativa e modo de renderização do texto

Spec: 3.3 (caixa renderizada), 4, 7.2.

**Files:**
- Create: `internal/etl/pdf_geometria.go`, `internal/etl/pdf_geometria_test.go`
- Modify: `internal/etl/pdf_texto.go` (`trecho` :183-189, `estadoForm` :243-253, `mostrar` :296-307, `q`/`Q` :317-323, `rodarForm` :494-525, `extrairNativoContando` :623-636, `montarEContar` :647-660, `paraCadaLinha` :666-692), `internal/etl/pdf_estrutura.go:73-80` (campo `geo` em `metricasPagina`; `linhasAcimaDasImagens` segue usando `montarEContar`)

**Interfaces:**
- Produces:
  - Em `pdf_geometria.go`:

```go
// linhaNativaPos é uma linha emitida por montarEContar, com a posição.
type linhaNativaPos struct {
	texto          string  // a linha montada, como sai no texto nativo
	x0, x1, y, tam float64 // menor x, maior fimX, linha de base, maior tamanho
	elegivel       bool    // todos os trechos horizontais e visíveis
}

// geometriaNativa: o que a RBc precisa da página. Só existe com imagem útil e
// métricas válidas.
type geometriaNativa struct {
	caixaMedia, caixaCrop caixa
	temCrop               bool    // há /CropBox e a interseção com a MediaBox não é vazia
	rotacao               int     // /Rotate módulo 360, em [0, 360); -1 se não inteiro ou não múltiplo de 90
	userUnit              float64 // 1 sem /UserUnit; 0 se ilegível
	linhas                []linhaNativaPos
}

const (
	rbcPxPorPonto   = 150.0 / 72 // pdftoppm -r 150 (dpiRender)
	rbcToleranciaPx = 2.0
)

func caixaRenderizada(g *geometriaNativa, largPx, altPx int) (caixa, bool)
func cropBoxDe(page pdf.Page) (caixa, bool)   // própria ou herdada por /Parent, até 32 níveis; pânico = não há
func rotacaoDe(page pdf.Page) int             // idem; ausente = 0
func userUnitDe(page pdf.Page) float64        // idem; ausente = 1
```

  `caixaRenderizada`: candidatas, nesta ordem, `caixaMedia` e (com `temCrop`) `caixaCrop`; a primeira com `|larg·rbcPxPorPonto − largPx| ≤ 2` e o mesmo na altura.
  - `metricasPagina.geo *geometriaNativa`: preenchida por `extrairNativoContando` só quando `topoImagens` acha imagem útil e `m.valida` (o mesmo caso em que `topo` é finito hoje); senão nil. Com geo, o texto vem de `montarComPosicao(trechos []trecho, topo float64) (string, int, []linhaNativaPos)`, que monta o mesmo texto e a mesma contagem de `montarEContar` e uma entrada por linha emitida (as linhas em branco, que `montarEContar` pula, também não entram).
  - `trecho` ganha `horizontal, invisivel bool`. Em `mostrar`, com `m = tm × ctm`: horizontal quando `m[0] > 0`, `m[3] > 0`, `|m[1]| ≤ 0,001·|m[0]|` e `|m[2]| ≤ 0,001·|m[3]|`; invisível quando o modo de renderização é 3 ou 7.
  - O modo (`modoTexto int`, começa em 0 na página) fica em `estadoForm`, salvo e restaurado em torno de cada Form pelo `rodarForm` como o resto do estado. A pilha de `q`/`Q` passa a guardar a CTM e o modo (`pilhaCTM []matriz` vira `pilha []estadoGrafico{ctm matriz; modoTexto int}`). O operador `Tr` com um argumento inteiro troca o modo; o `Tr` não muda texto, `metricasPagina` nem `linhasAcima`.
  - `paraCadaLinha(trechos []trecho, f func(y float64, linha string, trechos []trecho))`.

- [ ] **Step 1: Write the failing tests** em `pdf_geometria_test.go`, com `paginaComXObjects`, `paginaComXObjectsMB`, `formXObject`, `imagemXObject`, `primeiraPagina` e `passadaDe` (já existem nos testes do pacote):
  - `TestGeometria_TresLinhas`: stream `"q 595 0 0 500 0 0 cm /Im1 Do Q\n" + tF(72, 700, "Linha um") + tF(100, 680, "Linha dois maior") + tF(72, 660, "Tres")` com `imagemXObject(1240, 1040)`. `_, m, _, err := extrairNativoContando(primeiraPagina(t, objs))`: `m.geo != nil`; três linhas; para cada uma, `x0` e `y` iguais a `(72,700)`, `(100,680)`, `(72,660)`, `tam == 12`, `x1` igual ao `fimX` do trecho correspondente em `passadaDe(t, objs).trechos`, `elegivel`; e `texto` das linhas igual, uma a uma, a `linhasNativas` do texto devolvido. `m.geo.caixaMedia == a4`, `temCrop == false`, `rotacao == 0`, `userUnit == 1`.
  - `TestGeometria_NaoHorizontal`: com a mesma imagem, `BT /F1 12 Tf 0 1 -1 0 300 300 Tm (Girado) Tj ET`, `BT /F1 12 Tf -1 0 0 1 300 250 Tm (Espelhado) Tj ET` e `BT /F1 12 Tf 1 0 0.5 1 300 200 Tm (Inclinado) Tj ET`: a linha de cada um tem `elegivel == false`; `BT /F1 12 Tf 1 0 0 1 300 150 Tm (Reto) Tj ET`, `elegivel == true`.
  - `TestTr_Invisivel` (sobre `passadaDe(...).trechos`, por texto): `3 Tr` e `7 Tr` dão `invisivel`; `0 Tr` e `2 Tr`, não; `BT /F1 12 Tf 72 700 Td q 3 Tr (A) Tj Q (B) Tj ET`: só `A` invisível.
  - `TestTr_Form`: (a) Form `"BT /F1 12 Tf 3 Tr 72 700 Td (DoForm) Tj ET"` chamado por `"/Fm1 Do BT /F1 12 Tf 72 600 Td (Depois) Tj ET"`: `DoForm` invisível, `Depois` visível; (b) Form `"BT /F1 12 Tf 72 700 Td (DoForm) Tj ET"` chamado por `"3 Tr /Fm1 Do"`: `DoForm` invisível.
  - `TestTr_NaoMudaTextoNemMetricas` (**guarda de regressão**, O2): para cada página de `paginasSinteticas()` (`pdf_sinteticos_test.go`, que inclui `digitalizado-camada-ocr` com `3 Tr`) e para a página do `TestTr_Form` (b), `extrairNativoSeguro` da página e da mesma página com todo `[0-7] Tr` tirado do stream (regex `\b[0-7] Tr\b`) dão o mesmo texto e as mesmas `valida`, `fImg`, `fTxt`, `fDesc`, `linhasAcima` e `formsIgnorados`.
  - `TestGeometria_CaixasDaPagina` (com `paginaComXObjectsMB` e, para herança, trocando `/Count 1` em `objs[1]` por `/Count 1 <chave>`): `/CropBox [10 20 500 800]` própria dá `caixaCrop == caixa{10, 20, 500, 800}` e `temCrop`; a mesma herdada do `/Pages`, igual; `/CropBox [-10 -10 700 900]` dá a A4 (recortada); `/Rotate 90` herdado dá 90; `/Rotate 450` dá 90; `/Rotate -90` dá 270; `/Rotate 45` e `/Rotate 90.5` dão -1; sem `/Rotate`, 0; `/UserUnit 2` dá 2; sem, 1.
  - `TestGeometria_SemImagemUtil`: `paginaComXObjects(tF(72, 700, "So texto"), "")` dá `m.geo == nil`.
  - `TestCaixaRenderizada`: `g := &geometriaNativa{caixaMedia: a4}`; `(1240, 1754)` e `(1241, 1756)` dão `a4, true` (o esperado é `595·150/72 = 1239,58` por `842·150/72 = 1754,17`); `(1243, 1754)` e `(1240, 1757)` dão false; com `caixaCrop: caixa{0, 0, 500, 700}, temCrop: true`, `(1042, 1458)` dá a crop; com MediaBox e CropBox de mesmo tamanho, vence a MediaBox.
  - `TestCaixaRenderizada_PdftoppmUsaMediaBox` (real, pulado com `-short`): PDF de uma página com `/MediaBox [0 0 595 842] /CropBox [50 50 545 792]` e uma linha Helvetica; `ocr.RunOCRPaginasComCaixas(ctx, caminho, []int{1}, "normal", nil)`; `Caixas != nil` e `caixaRenderizada(&geometriaNativa{caixaMedia: a4, caixaCrop: caixa{50, 50, 545, 792}, temCrop: true}, cx.Largura, cx.Altura)` devolve a4. Fixa que o `pdftoppm` usa a MediaBox.

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./internal/etl -run "TestGeometria|TestTr_|TestCaixaRenderizada" -v`
Expected: FAIL de asserção, menos `TestTr_NaoMudaTextoNemMetricas` (guarda: siga a exceção do arquivo de regras).

- [ ] **Step 3: Implement** o descrito em Interfaces. `cropBoxDe`, `rotacaoDe` e `userUnitDe` seguem `mediaBoxDe` (`pdf_estrutura.go:14`) com um `recover` como `mediaBoxSeguro`. `/Rotate` inteiro (`pdf.Integer`) múltiplo de 90 vira `((r % 360) + 360) % 360`; real ou outro tipo, -1. `/UserUnit` número vira o valor; outro tipo, 0.

- [ ] **Step 4: Run to verify they pass**

Run: os testes acima com `-v` (o real sem `-short`), `go test -race ./internal/etl` e o gate.
Expected: PASS; os testes de `pdf_texto_test.go`, `pdf_texto_form_test.go`, `pdf_estrutura_test.go` e `pdf_sinteticos_test.go` passam sem mudança.

- [ ] **Step 5: Commit**

```bash
git add internal/etl/pdf_geometria.go internal/etl/pdf_geometria_test.go internal/etl/pdf_texto.go internal/etl/pdf_estrutura.go
git commit -F <mensagem>   # feat(etl): posição das linhas nativas e modo de renderização do texto
```

### Task 5: Pares de pedaços (igual, dobra, dígito trocado)

Spec: 3.7.

**Files:**
- Create: `internal/etl/pdf_juncao_pares.go`, `internal/etl/pdf_juncao_pares_test.go`

**Interfaces:**
- Produces:

```go
type tipoPar int

const (
	parIgual tipoPar = iota + 1
	parDobra
	parDigito
)

// parRBc: um pedaço do OCR tirado e o pedaço nativo que o explica.
type parRBc struct {
	tipo     tipoPar
	ocr, nat string // pedaços normalizados
	digito   bool   // o pedaço do OCR tem dígito
	difs     int    // posições que diferem (só parDigito; 0 nos outros)
	linha    int    // índice da linha nativa (em linhasNativas) do campo; parear deixa 0, juntarPosicionalDetalhado preenche
}

func pedacosRBc(s string) []string                       // emNFC, sequências de letras e dígitos de qualquer tamanho, normalizarPalavra
func dobrar(p string) string                            // o→0, i→1, l→1, s→5, b→8, z→2
func temDigito(p string) bool
func casaPedaco(o, n string, tipo tipoPar) (bool, int)  // regra de um tipo de par; o int é difs
func parear(ocr, nat []string) ([]parRBc, bool)          // pares na ordem de ocr; false se sobra pedaço do OCR
```

  `parear`: três etapas, `parIgual`, `parDobra`, `parDigito`; em cada uma, os pedaços do OCR ainda sem par, na ordem, cada um com o primeiro pedaço nativo livre que `casaPedaco` aceita. `parDigito` conta tudo depois da dobra dos dois lados: mesmo número de runas, cada lado com ao menos um dígito, cada posição igual ou com dígito nos dois lados, e diferenças `≤ max(1, D/2)`, `D` = posições com dígito nos dois lados.

- [ ] **Step 1: Write the failing test** `internal/etl/pdf_juncao_pares_test.go`:

```go
package etl

import (
	"slices"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestPedacosRBc(t *testing.T) {
	got := pedacosRBc("Fls. 12, " + norm.NFD.String("Petição") + " de 2O25/x")
	want := []string{"fls", "12", "peticao", "de", "2o25", "x"}
	if !slices.Equal(got, want) {
		t.Fatalf("pedacosRBc = %q, quero %q", got, want)
	}
	if got := pedacosRBc(" -- / "); len(got) != 0 {
		t.Fatalf("pedacosRBc só de pontuação = %q, quero nada", got)
	}
}

func TestDobrar(t *testing.T) {
	if got := dobrar("oilsbz2x"); got != "0115822x" {
		t.Fatalf("dobrar = %q", got)
	}
}

func TestCasaPedaco(t *testing.T) {
	casos := []struct {
		o, n string
		tipo tipoPar
		ok   bool
		difs int
	}{
		{"05", "05", parIgual, true, 0},
		{"o5", "05", parIgual, false, 0},
		{"o5", "05", parDobra, true, 0},
		{"l2", "12", parDobra, true, 0},
		{"s0", "50", parDobra, true, 0},
		// Pedaço do OCR sem dígito só faz par por igualdade (3.7).
		{"lo", "10", parDobra, false, 0},
		{"o", "0", parDobra, false, 0},
		{"sol", "501", parDobra, false, 0},
		{"obs", "085", parDobra, false, 0},
		{"lo", "10", parDigito, false, 0},
		{"obs", "085", parDigito, false, 0},
		// Dígito trocado: limite max(1, D/2), contado depois da dobra.
		{"06", "05", parDigito, true, 1},
		{"2025", "2026", parDigito, true, 1},
		{"2o25", "2026", parDigito, true, 1},
		{"2025", "2099", parDigito, true, 2},
		{"2025", "2199", parDigito, false, 0},
		{"2025", "1999", parDigito, false, 0},
		{"5", "6", parDigito, true, 1},
		{"12", "123", parDigito, false, 0},
		{"a1", "b1", parDigito, false, 0},
		{"1a", "2a", parDigito, true, 1},
	}
	for _, c := range casos {
		ok, difs := casaPedaco(c.o, c.n, c.tipo)
		if ok != c.ok || (ok && difs != c.difs) {
			t.Errorf("casaPedaco(%q, %q, %d) = %t, %d; quero %t, %d", c.o, c.n, c.tipo, ok, difs, c.ok, c.difs)
		}
	}
}

func TestParear(t *testing.T) {
	// Ordem fixa: primeiro os iguais, depois a dobra, depois o dígito trocado.
	pares, ok := parear([]string{"2o25", "2025"}, []string{"2025", "2026"})
	want := []parRBc{
		{tipo: parDigito, ocr: "2o25", nat: "2026", digito: true, difs: 1},
		{tipo: parIgual, ocr: "2025", nat: "2025", digito: true},
	}
	if !ok || !slices.Equal(pares, want) {
		t.Errorf("parear ordem = %+v, %t; quero %+v", pares, ok, want)
	}
	// O pareamento consome: um pedaço nativo serve a um só do OCR.
	if _, ok := parear([]string{"de", "de"}, []string{"de"}); ok {
		t.Error("dois 'de' do OCR pareados com um só nativo")
	}
	// Sobrar pedaço nativo não impede.
	if _, ok := parear([]string{"assinado"}, []string{"assinado", "em"}); !ok {
		t.Error("nativo sobrando impediu o par")
	}
	pares, ok = parear(pedacosRBc("Folhas O5 l2 S0"), pedacosRBc("Folhas 05 12 50"))
	var tipos []tipoPar
	for _, p := range pares {
		tipos = append(tipos, p.tipo)
	}
	if !ok || !slices.Equal(tipos, []tipoPar{parIgual, parDobra, parDobra, parDobra}) {
		t.Errorf("caso 3 = %v, %t", tipos, ok)
	}
	for _, c := range [][2]string{{"Item lo", "Item 10"}, {"Item o", "Item 0"}, {"Item sol", "Item 501"}, {"Item obs", "Item 085"}, {"Ano 1999", "Ano 2025"}} {
		if _, ok := parear(pedacosRBc(c[0]), pedacosRBc(c[1])); ok {
			t.Errorf("parear(%q, %q) fez par", c[0], c[1])
		}
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/etl -run "TestPedacosRBc|TestDobrar|TestCasaPedaco|TestParear" -v`
Expected: FAIL de asserção (esqueletos antes).

- [ ] **Step 3: Implement** `pdf_juncao_pares.go`.

- [ ] **Step 4: Run to verify it passes**

Run: o mesmo comando e o gate. Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/etl/pdf_juncao_pares.go internal/etl/pdf_juncao_pares_test.go
git commit -F <mensagem>   # feat(etl): pares de pedaços da junção posicional
```

### Task 6: A troca do campo e a presença condicionada (3.9.2)

Spec: 3.3 a 3.6, 3.8, 3.9; casos 1 a 10 e 12 a 18 de 7.3.

**Files:**
- Create: `internal/etl/pdf_juncao_rbc.go`, `internal/etl/pdf_juncao_rbc_test.go`
- Modify: `internal/etl/pdf_juncao.go` (`juntarOCRComNativo` passa a ser `s, _ := juntarComTrocadas(ocrText, nativo, linhasAcima, nil, nil)`)

**Interfaces:**
- Consumes: `presencaR100m` (Task 1); `ocr.CaixasPagina`, `ocr.PalavraOCR` (Task 3); `geometriaNativa`, `linhaNativaPos`, `caixaRenderizada` (Task 4); `pedacosRBc`, `parear`, `parRBc` (Task 5).
- Produces:

```go
// Faixa de cada linha nativa (3.4); só mudam com nova medição.
const (
	rbcFaixaAbaixo = 0.25 // abaixo da linha de base, em tamanhos de fonte
	rbcFaixaAcima  = 0.85 // acima da linha de base
	rbcFolgaX      = 0.5  // antes de x0 e depois de x1
	rbcAlturaMax   = 2.5  // altura máxima da caixa da palavra
)

type razaoQueda int

const (
	quedaNenhuma razaoQueda = iota // a RBc avaliou a página (trocou ou não)
	quedaSemCaixas
	quedaSemGeo
	quedaRotacao
	quedaUserUnit
	quedaCaixaNaoReconhecida
	quedaNativasDesalinhadas
	quedaOCRDesalinhado
)

type resultadoRBc struct {
	saida         string
	queda         razaoQueda
	trocadas      []int  // índices em linhasNativas(nativo), crescentes; nil sem troca
	inseridas     []int  // índices das linhas inseridas na saída, crescentes
	presenteR100m []bool // presencaR100m sobre o texto original do OCR
	pares         []parRBc // um por pedaço do OCR tirado; nil sem troca
}

func juntarPosicional(ocrText, nativo string, linhasAcima int, geo *geometriaNativa, caixas *ocr.CaixasPagina) string
func juntarPosicionalDetalhado(ocrText, nativo string, linhasAcima int, geo *geometriaNativa, caixas *ocr.CaixasPagina) resultadoRBc
func juntarComTrocadas(ocrText, nativo string, linhasAcima int, trocada, presencaOriginal []bool) (string, []bool)
```

  `juntarComTrocadas` (em `pdf_juncao.go`) é o corpo de hoje de `juntarOCRComNativo` com a presença de 3.9.2: com `trocada == nil`, a presença é `presencaR100m` e a saída é a de hoje, byte a byte; senão, `consumido` começa com as fichas das linhas trocadas, a linha trocada é presente, a linha com `presencaOriginal[i] == false` é ausente e não consome, e só a presente na R100m passa por `linhaNativaPresente` sobre o texto dado (o `Contains` de linha sem ficha incluído). O atalho "nenhuma falta" devolve o texto dado. Devolve também o vetor de presença final.

  `juntarPosicionalDetalhado`, nesta ordem:
  1. `nat := linhasNativas(nativo)`, `presR := presencaR100m(...)` sobre o texto original. Toda queda devolve `saida = juntarOCRComNativo(...)`, a razão, `inseridas` = os índices com `presR` falso e `presenteR100m = presR`.
  2. Pré-condições desta tarefa: `caixas` nil, `geo` nil, `caixaRenderizada` falsa, `len(geo.linhas) != len(nat)` (nativas desalinhadas) e o número de linhas não vazias de `linhasDoOCR(ocrText)` diferente do número de linhas do tsv ou de palavras por linha (OCR desalinhado). A Task 7 completa as pré-condições.
  3. Linhas do tsv: palavras seguidas com a mesma chave `(Bloco, Paragrafo, Linha)`, na ordem do arquivo; a g-ésima casa com a g-ésima linha não vazia do OCR.
  4. Conversão (3.3) e atribuição (3.5): cada palavra vai para a linha elegível (3.4: `elegivel`, `tam > 0`, números finitos) com `yc` e `xc` na faixa e `h ≤ rbcAlturaMax·tam`; mais de uma, a de linha de base mais próxima de `yc`; empate, menor índice.
  5. Campo de cada linha (3.6): não vazio, numa linha do tsv só, contíguo, com ao menos uma ficha (`fichasDoTexto(emNFC(...))` das palavras unidas por espaço) e `parear(pedacosRBc(campo), pedacosRBc(nat[i]))` aceito. Senão a linha não troca.
  6. Nenhuma troca: devolve como queda, mas com `queda = quedaNenhuma` (saída da R100m).
  7. Troca (3.9.1): em cada linha do OCR com campo, `strings.Fields` antes do campo, `nat[i]` (o texto que `linhasNativas` devolve) e as palavras depois, unidos por um espaço; vários campos na mesma linha, cada um no seu lugar. As outras linhas ficam como estão. O texto trocado é `strings.Join(linhas, "\n")` mais o espaço do fim de `ocrText` (o que `TrimRightFunc(unicode.IsSpace)` tirou).
  8. `saida, presente := juntarComTrocadas(trocado, nativo, linhasAcima, trocada, presR)`; `trocadas` são os índices trocados, `inseridas` os não trocados com `presente` falso, `pares` os de cada campo trocado, na ordem das linhas nativas, cada um com `linha` = o índice da linha nativa do campo.

  Ordem de implementação: escreva `juntarComTrocadas` por inteiro primeiro (com `trocada == nil` igual à R100m de hoje) e troque `juntarOCRComNativo` para chamá-la; rode os testes da R100m e só então crie o esqueleto de `juntarPosicionalDetalhado`. Assim a R100m nunca fica quebrada no meio da tarefa.

- [ ] **Step 1: Write the failing tests** `internal/etl/pdf_juncao_rbc_test.go` (o arquivo traz o DSL dos casos, que as Tasks 7, 8 e 9 reusam):

```go
package etl

import (
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"eprocia/internal/ocr"
)

// a4LargPx e a4AltPx: o tamanho que o pdftoppm dá à MediaBox A4 (a4) a 150 dpi.
const a4LargPx, a4AltPx = 1240, 1754

// tamRBc: tamanho de fonte das linhas e das palavras dos casos, em pontos.
const tamRBc = 10.0

// palT é uma palavra do OCR: x é a borda esquerda e y a linha de base, em
// pontos da página; a caixa vai de y-0,2·tam a y+0,7·tam e tem 0,6·tam de
// largura por runa.
type palT struct {
	texto string
	x, y  float64
	tam   float64
}

// em põe as palavras de texto em sequência a partir de x, na linha de base y,
// com 0,3·tam de espaço entre elas.
func em(x, y float64, texto string) []palT {
	var ps []palT
	for w := range strings.FieldsSeq(texto) {
		ps = append(ps, palT{w, x, y, tamRBc})
		x += 0.6*tamRBc*float64(utf8.RuneCountInString(w)) + 0.3*tamRBc
	}
	return ps
}

// paginaOCRT monta o texto do OCR (uma linha por elemento, as palavras unidas
// por espaço) e as caixas do tsv (bloco 1, parágrafo 1, linha k+1), em pixels
// da página A4 renderizada a 150 dpi.
func paginaOCRT(linhas ...[]palT) (string, *ocr.CaixasPagina) {
	cx := &ocr.CaixasPagina{Largura: a4LargPx, Altura: a4AltPx}
	sx, sy := 595.0/a4LargPx, 842.0/a4AltPx
	txt := make([]string, 0, len(linhas))
	for k, l := range linhas {
		ws := make([]string, 0, len(l))
		for _, p := range l {
			ws = append(ws, p.texto)
			larg := 0.6 * p.tam * float64(utf8.RuneCountInString(p.texto))
			topo := 842 - (p.y + 0.7*p.tam)
			cx.Palavras = append(cx.Palavras, ocr.PalavraOCR{
				Bloco: 1, Paragrafo: 1, Linha: k + 1,
				Esq: int(math.Round(p.x / sx)), Topo: int(math.Round(topo / sy)),
				Larg: int(math.Round(larg / sx)), Alt: int(math.Round(0.9 * p.tam / sy)),
				Texto: p.texto,
			})
		}
		txt = append(txt, strings.Join(ws, " "))
	}
	return strings.Join(txt, "\n"), cx
}

// natT é uma linha nativa: o texto como a extração o monta (pode ter espaço
// nas pontas), x0 e a linha de base em pontos, e o que a tira da troca.
type natT struct {
	texto             string
	x, y              float64
	invisivel, girada bool
}

// geoT monta o texto nativo (as linhas unidas por \n) e a geometria: A4, sem
// CropBox, sem /Rotate, /UserUnit 1, tam 10 e x1 = x0 + 0,6·tam por runa do
// texto sem as pontas.
func geoT(linhas ...natT) (string, *geometriaNativa) {
	g := &geometriaNativa{caixaMedia: a4, userUnit: 1}
	txt := make([]string, 0, len(linhas))
	for _, l := range linhas {
		n := utf8.RuneCountInString(strings.TrimSpace(l.texto))
		g.linhas = append(g.linhas, linhaNativaPos{
			texto: l.texto, x0: l.x, x1: l.x + 0.6*tamRBc*float64(n), y: l.y, tam: tamRBc,
			elegivel: !l.invisivel && !l.girada,
		})
		txt = append(txt, l.texto)
	}
	return strings.Join(txt, "\n"), g
}

// imagemRBc é uma linha do OCR fora de qualquer faixa (o texto da imagem).
var imagemRBc = em(72, 600, "TEXTO DA IMAGEM")

type casoRBc struct {
	nome  string
	ocr   [][]palT
	nat   []natT
	acima int
	r100m string // saída de juntarOCRComNativo, conferida também
	want  string // saída de juntarPosicional; "=" quando é a mesma da R100m
	troca []int  // índices (em linhasNativas) trocados
}

// casosRBc são os casos 1 a 10 e 12 a 18 da seção 7.3 da spec (o 11 está em
// TestJuntarPosicional_Quedas).
func casosRBc() []casoRBc {
	assinado := natT{texto: "Assinado em 05/11/2025", x: 72, y: 100}
	longo := natT{texto: "Assinado em 05/11/2025 pelo servidor", x: 72, y: 100}
	return []casoRBc{
		{nome: "01 campo idêntico", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 05/11/2025")}, nat: []natT{assinado},
			r100m: "TEXTO DA IMAGEM\nAssinado em 05/11/2025", want: "TEXTO DA IMAGEM\nAssinado em 05/11/2025", troca: []int{0}},
		{nome: "02 data lida errada", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{assinado},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025", want: "TEXTO DA IMAGEM\nAssinado em 05/11/2025", troca: []int{0}},
		{nome: "03a dobra", ocr: [][]palT{imagemRBc, em(72, 100, "Folhas O5 l2 S0")}, nat: []natT{{texto: "Folhas 05 12 50", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nFolhas O5 l2 S0\n\nFolhas 05 12 50", want: "TEXTO DA IMAGEM\nFolhas 05 12 50", troca: []int{0}},
		{nome: "03b dobra e dígito trocado", ocr: [][]palT{imagemRBc, em(72, 100, "Ano 2O25")}, nat: []natT{{texto: "Ano 2026", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nAno 2O25\n\nAno 2026", want: "TEXTO DA IMAGEM\nAno 2026", troca: []int{0}},
		{nome: "03c lo contra 10", ocr: [][]palT{imagemRBc, em(72, 100, "Item lo")}, nat: []natT{{texto: "Item 10", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nItem lo\n\nItem 10", want: "="},
		{nome: "03d o contra 0", ocr: [][]palT{imagemRBc, em(72, 100, "Item o")}, nat: []natT{{texto: "Item 0", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nItem o\n\nItem 0", want: "="},
		{nome: "03e sol contra 501", ocr: [][]palT{imagemRBc, em(72, 100, "Item sol")}, nat: []natT{{texto: "Item 501", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nItem sol\n\nItem 501", want: "="},
		{nome: "03f obs contra 085", ocr: [][]palT{imagemRBc, em(72, 100, "Item obs")}, nat: []natT{{texto: "Item 085", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nItem obs\n\nItem 085", want: "="},
		// Campo sem ficha (3.6.4): só um pedaço curto sem dígito não troca nada.
		{nome: "03g campo sem ficha", ocr: [][]palT{imagemRBc, em(72, 100, "de")}, nat: []natT{{texto: "de 2025", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nde\n\nde 2025", want: "="},
		{nome: "04 palavra sem par", ocr: [][]palT{imagemRBc, em(72, 100, "FULANO Assinado em 06/11/2025")}, nat: []natT{assinado},
			r100m: "TEXTO DA IMAGEM\nFULANO Assinado em 06/11/2025\n\nAssinado em 05/11/2025", want: "="},
		{nome: "05a campo em duas linhas do tsv", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em"), em(150, 100, "06/11/2025")}, nat: []natT{assinado},
			r100m: "TEXTO DA IMAGEM\nAssinado em\n06/11/2025\n\nAssinado em 05/11/2025", want: "="},
		{nome: "05b palavra não atribuída no meio", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Assinado"), []palT{{"XYZ", 123, 95, 30}}, em(180, 100, "em 06/11/2025"))}, nat: []natT{longo},
			r100m: "TEXTO DA IMAGEM\nAssinado XYZ em 06/11/2025\n\nAssinado em 05/11/2025 pelo servidor", want: "="},
		{nome: "06a fora da faixa vertical", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Assinado em"), em(140, 115, "06/11/2025"))}, nat: []natT{longo},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025 pelo servidor",
			want:  "TEXTO DA IMAGEM\nAssinado em 05/11/2025 pelo servidor 06/11/2025", troca: []int{0}},
		{nome: "06b alta demais", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Assinado em"), []palT{{"06/11/2025", 140, 95, 30}})}, nat: []natT{longo},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025 pelo servidor",
			want:  "TEXTO DA IMAGEM\nAssinado em 05/11/2025 pelo servidor 06/11/2025", troca: []int{0}},
		{nome: "07 campo no meio da linha", ocr: [][]palT{slices.Concat(em(60, 100, "Fls. 12"), em(150, 100, "assinado em 06/11/2025"), em(400, 100, "por"))},
			nat:   []natT{{texto: "  assinado em 05/11/2025 ", x: 150, y: 100}},
			r100m: "Fls. 12 assinado em 06/11/2025 por\n\nassinado em 05/11/2025", want: "Fls. 12 assinado em 05/11/2025 por", troca: []int{0}},
		{nome: "08 duas linhas nativas numa linha do OCR", ocr: [][]palT{imagemRBc, slices.Concat(em(72, 100, "Data: 06/11/2025"), em(300, 100, "Folha l2"))},
			nat:   []natT{{texto: "Data: 05/11/2025", x: 72, y: 100}, {texto: "Folha 12", x: 300, y: 102}},
			r100m: "TEXTO DA IMAGEM\nData: 06/11/2025 Folha l2\n\nData: 05/11/2025\nFolha 12", want: "TEXTO DA IMAGEM\nData: 05/11/2025 Folha 12", troca: []int{0, 1}},
		{nome: "09 linha nativa em NFD", ocr: [][]palT{imagemRBc, em(72, 100, "Peticao 2O25")}, nat: []natT{{texto: norm.NFD.String("Petição 2025"), x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nPeticao 2O25\n\n" + norm.NFD.String("Petição 2025"), want: "TEXTO DA IMAGEM\n" + norm.NFD.String("Petição 2025"), troca: []int{0}},
		{nome: "10 trocada com fichas repetidas na ausente", ocr: [][]palT{imagemRBc, em(72, 100, "Autos 5OO1234 conclusos")},
			nat:   []natT{{texto: "Autos 5001234 conclusos", x: 72, y: 100}, {texto: "Autos 5001234 remetidos", x: 72, y: 80}},
			r100m: "TEXTO DA IMAGEM\nAutos 5OO1234 conclusos\n\nAutos 5001234 conclusos\nAutos 5001234 remetidos",
			want:  "TEXTO DA IMAGEM\nAutos 5001234 conclusos\nAutos 5001234 remetidos", troca: []int{0}},
		{nome: "12a linha invisível", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100, invisivel: true}},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025", want: "="},
		{nome: "12b linha girada", ocr: [][]palT{imagemRBc, em(72, 100, "Assinado em 06/11/2025")}, nat: []natT{{texto: "Assinado em 05/11/2025", x: 72, y: 100, girada: true}},
			r100m: "TEXTO DA IMAGEM\nAssinado em 06/11/2025\n\nAssinado em 05/11/2025", want: "="},
		{nome: "13 inserção induzida", ocr: [][]palT{em(72, 100, "Processo 5001234 assinado")},
			nat:   []natT{{texto: "Processo 5001234 assinado hoje", x: 72, y: 100}, {texto: "Processo 5001234", x: 72, y: 80}},
			r100m: "Processo 5001234 assinado hoje\nProcesso 5001234 assinado", want: "Processo 5001234 assinado hoje\nProcesso 5001234", troca: []int{0}},
		{nome: "14 dígito trocado acima do limite", ocr: [][]palT{imagemRBc, em(72, 100, "Ano 1999")}, nat: []natT{{texto: "Ano 2025", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\nAno 1999\n\nAno 2025", want: "="},
		{nome: "15a carimbo pareado", ocr: [][]palT{imagemRBc, em(130, 100, "12/03/2024")}, nat: []natT{{texto: "Data: 12/08/2024", x: 72, y: 100}},
			r100m: "TEXTO DA IMAGEM\n12/03/2024\n\nData: 12/08/2024", want: "TEXTO DA IMAGEM\nData: 12/08/2024", troca: []int{0}},
		{nome: "15b carimbo com palavra a mais", ocr: [][]palT{imagemRBc, {{"Data:", 72, 100, 10}, {"12/03/2024", 105, 100, 10}, {"Cartório", 140, 100, 10}}},
			nat: []natT{{texto: "Data: 12/08/2024", x: 72, y: 100}}, r100m: "TEXTO DA IMAGEM\nData: 12/03/2024 Cartório\n\nData: 12/08/2024", want: "="},
		{nome: "16a nativo coberto, OCR sem par", ocr: [][]palT{em(72, 100, "RECEBIDO")}, nat: []natT{{texto: "Protocolo 2024", x: 72, y: 100}},
			r100m: "RECEBIDO\n\nProtocolo 2024", want: "="},
		{nome: "16b nativo coberto, OCR com par", ocr: [][]palT{em(72, 100, "Protocolo 2021")}, nat: []natT{{texto: "Protocolo 2024", x: 72, y: 100}},
			r100m: "Protocolo 2021\n\nProtocolo 2024", want: "Protocolo 2024", troca: []int{0}},
		{nome: "17 linha que a R100m inseria segue inserida", ocr: [][]palT{em(72, 100, "Processo 2O25"), em(72, 600, "Ano 2025")},
			nat:   []natT{{texto: "Processo 2025", x: 72, y: 100}, {texto: "Ano 2025 de", x: 72, y: 80}},
			r100m: "Processo 2O25\nAno 2025 de\nAno 2025", want: "Processo 2025\nAno 2025 de\nAno 2025", troca: []int{0}},
		{nome: "18 pedaço curto a menos, aceito", ocr: [][]palT{em(72, 100, "Prazo de 2O25"), em(72, 600, "Ver plano anexo")},
			nat:   []natT{{texto: "Prazo de 2025", x: 72, y: 100}, {texto: "Ver de plano", x: 72, y: 80}},
			r100m: "Prazo de 2O25\nPrazo de 2025\nVer plano anexo", want: "Prazo de 2025\nVer plano anexo", troca: []int{0}},
	}
}

func TestJuntarPosicional_Casos(t *testing.T) {
	for _, c := range casosRBc() {
		t.Run(c.nome, func(t *testing.T) {
			ocrText, cx := paginaOCRT(c.ocr...)
			nativo, geo := geoT(c.nat...)
			if got := juntarOCRComNativo(ocrText, nativo, c.acima); got != c.r100m {
				t.Fatalf("R100m = %q, quero %q", got, c.r100m)
			}
			want := c.want
			if want == "=" {
				want = c.r100m
			}
			res := juntarPosicionalDetalhado(ocrText, nativo, c.acima, geo, cx)
			if res.saida != want {
				t.Errorf("RBc = %q, quero %q", res.saida, want)
			}
			if got := juntarPosicional(ocrText, nativo, c.acima, geo, cx); got != res.saida {
				t.Errorf("juntarPosicional = %q, detalhado = %q", got, res.saida)
			}
			if !slices.Equal(res.trocadas, c.troca) {
				t.Errorf("trocadas = %v, quero %v", res.trocadas, c.troca)
			}
			if res.queda != quedaNenhuma {
				t.Errorf("queda = %d, quero quedaNenhuma", res.queda)
			}
		})
	}
}

// Os pares devolvidos são os do campo trocado, na ordem do campo.
func TestJuntarPosicional_ParesDoCampo(t *testing.T) {
	ocrText, cx := paginaOCRT(imagemRBc, em(72, 100, "Ano 2O25 06"))
	nativo, geo := geoT(natT{texto: "Folha 12", x: 72, y: 120}, natT{texto: "Ano 2026 05", x: 72, y: 100})
	res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
	want := []parRBc{
		{tipo: parIgual, ocr: "ano", nat: "ano", linha: 1},
		{tipo: parDigito, ocr: "2o25", nat: "2026", digito: true, difs: 1, linha: 1},
		{tipo: parDigito, ocr: "06", nat: "05", digito: true, difs: 1, linha: 1},
	}
	if !slices.Equal(res.pares, want) {
		t.Fatalf("pares = %+v, quero %+v", res.pares, want)
	}
}

// Duas faixas que se cruzam: a palavra vai para a linha de base mais próxima
// do centro dela.
func TestJuntarPosicional_LinhaDeBaseMaisProxima(t *testing.T) {
	ocrText, cx := paginaOCRT(em(72, 98, "Folha l2"), []palT{{"Anexo", 72, 105.5, 10}, {"8", 108, 105.5, 10}})
	nativo, geo := geoT(natT{texto: "Folha 12", x: 72, y: 100}, natT{texto: "Anexo 3", x: 72, y: 110})
	res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
	if res.saida != "Folha 12\nAnexo 3" || !slices.Equal(res.trocadas, []int{0, 1}) {
		t.Fatalf("RBc = %q, trocadas %v; quero \"Folha 12\nAnexo 3\" e [0 1]", res.saida, res.trocadas)
	}
}

// Empate (3.5): duas linhas nativas na mesma linha de base, com as faixas
// horizontais cruzadas; a palavra no cruzamento vai para a de menor índice.
func TestJuntarPosicional_EmpateMenorIndice(t *testing.T) {
	ocrText, cx := paginaOCRT(slices.Concat(em(72, 100, "Folha"), []palT{{"l2", 114, 100, 10}}))
	nativo, geo := geoT(natT{texto: "Folha 12", x: 72, y: 100}, natT{texto: "Anexo 12", x: 118, y: 100})
	res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
	if res.saida != "Folha 12\nAnexo 12" || !slices.Equal(res.trocadas, []int{0}) {
		t.Fatalf("RBc = %q, trocadas %v", res.saida, res.trocadas)
	}
}
```

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./internal/etl -run "TestJuntarPosicional" -v`
Expected: FAIL de asserção (esqueletos antes; com a R100m pura no esqueleto, os casos que trocam falham).

- [ ] **Step 3: Implement** `pdf_juncao_rbc.go` e `juntarComTrocadas`.

- [ ] **Step 4: Run to verify they pass**

Run: `go test ./internal/etl -run "TestJuntarPosicional|TestJuntar|TestPresencaR100m|TestConteudoAposOCR" -v` e o gate.
Expected: PASS; os testes da R100m sem mudança.

- [ ] **Step 5: Commit**

```bash
git add internal/etl/pdf_juncao_rbc.go internal/etl/pdf_juncao_rbc_test.go internal/etl/pdf_juncao.go
git commit -F <mensagem>   # feat(etl): RBc troca o campo do OCR pela linha nativa com par
```

### Task 7: As quedas da página inteira para a R100m

Spec: 3.2 (as seis pré-condições), caso 11 de 7.3.

**Files:**
- Modify: `internal/etl/pdf_juncao_rbc.go`
- Create: `internal/etl/pdf_juncao_quedas_test.go`

**Interfaces:**
- Consumes: o que a Task 6 produz.
- Produces: as pré-condições completas, nesta ordem, cada uma com a sua razão: `caixas` nil (`quedaSemCaixas`); `geo` nil (`quedaSemGeo`); `geo.rotacao != 0` (`quedaRotacao`, inclui o -1); `geo.userUnit != 1` (`quedaUserUnit`); `caixaRenderizada` falsa (`quedaCaixaNaoReconhecida`); linhas de `geo` diferentes de `linhasNativas(nativo)` em quantidade ou em texto depois de `strings.TrimSpace` (`quedaNativasDesalinhadas`); linhas não vazias do OCR diferentes das linhas do tsv em quantidade ou em `strings.Fields` contra os textos das palavras (`quedaOCRDesalinhado`).

- [ ] **Step 1: Write the failing tests** `internal/etl/pdf_juncao_quedas_test.go`:

```go
package etl

import (
	"math"
	"slices"
	"strings"
	"testing"

	"eprocia/internal/ocr"
)

// Linha vazia no meio do OCR e espaço no fim não desalinham o texto do tsv, e
// o espaço do fim fica como estava.
func TestJuntarPosicional_LinhaVaziaNoOCR(t *testing.T) {
	ocrText, cx := paginaOCRT(imagemRBc, em(72, 100, "Assinado em 06/11/2025"))
	ocrText = strings.Replace(ocrText, "\n", "\n\n", 1) + "\n"
	nativo, geo := geoT(natT{texto: "Assinado em 05/11/2025", x: 72, y: 100})
	if got := juntarPosicional(ocrText, nativo, 0, geo, cx); got != "TEXTO DA IMAGEM\n\nAssinado em 05/11/2025\n" {
		t.Fatalf("RBc = %q", got)
	}
}

func TestJuntarPosicional_Quedas(t *testing.T) {
	casos := []struct {
		nome  string
		mudar func(ocrText *string, geo **geometriaNativa, cx **ocr.CaixasPagina)
		queda razaoQueda
	}{
		{"caixas nil", func(_ *string, _ **geometriaNativa, cx **ocr.CaixasPagina) { *cx = nil }, quedaSemCaixas},
		{"geo nil", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) { *g = nil }, quedaSemGeo},
		{"/Rotate 90", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) { (*g).rotacao = 90 }, quedaRotacao},
		{"/Rotate não múltiplo de 90", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) { (*g).rotacao = -1 }, quedaRotacao},
		{"/UserUnit 2", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) { (*g).userUnit = 2 }, quedaUserUnit},
		{"caixa não reconhecida", func(_ *string, _ **geometriaNativa, cx **ocr.CaixasPagina) { (*cx).Largura = 1000 }, quedaCaixaNaoReconhecida},
		{"linha nativa com outro texto", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) {
			(*g).linhas[0].texto = "Assinado em 05/11/2024"
		}, quedaNativasDesalinhadas},
		{"linha nativa a mais na geometria", func(_ *string, g **geometriaNativa, _ **ocr.CaixasPagina) {
			(*g).linhas = append((*g).linhas, linhaNativaPos{texto: "outra", x0: 72, x1: 102, y: 60, tam: 10, elegivel: true})
		}, quedaNativasDesalinhadas},
		{"palavra a mais no texto do OCR", func(s *string, _ **geometriaNativa, _ **ocr.CaixasPagina) { *s += " extra" }, quedaOCRDesalinhado},
		{"linha a mais no texto do OCR", func(s *string, _ **geometriaNativa, _ **ocr.CaixasPagina) { *s += "\nlinha nova" }, quedaOCRDesalinhado},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			ocrText, cx := paginaOCRT(imagemRBc, em(72, 100, "Assinado em 06/11/2025"))
			nativo, geo := geoT(natT{texto: "Assinado em 05/11/2025", x: 72, y: 100})
			c.mudar(&ocrText, &geo, &cx)
			res := juntarPosicionalDetalhado(ocrText, nativo, 0, geo, cx)
			if want := juntarOCRComNativo(ocrText, nativo, 0); res.saida != want {
				t.Errorf("saída = %q, quero a da R100m %q", res.saida, want)
			}
			if res.queda != c.queda || res.trocadas != nil || res.pares != nil {
				t.Errorf("queda = %d, trocadas = %v, pares = %v; quero queda %d e nada trocado", res.queda, res.trocadas, res.pares, c.queda)
			}
			if !slices.Equal(res.inseridas, []int{0}) || !slices.Equal(res.presenteR100m, []bool{false}) {
				t.Errorf("inseridas = %v, presenteR100m = %v; quero [0] e [false]", res.inseridas, res.presenteR100m)
			}
		})
	}
}

// Espaços repetidos dentro da linha do OCR não desalinham do tsv; a linha
// remontada sai com espaço simples.
func TestJuntarPosicional_EspacosNoOCR(t *testing.T) {
	_, cx := paginaOCRT(slices.Concat(em(60, 100, "Fls. 12"), em(150, 100, "assinado em 06/11/2025"), em(400, 100, "por")))
	nativo, geo := geoT(natT{texto: "assinado em 05/11/2025", x: 150, y: 100})
	res := juntarPosicionalDetalhado("Fls.  12 \tassinado em 06/11/2025   por", nativo, 0, geo, cx)
	if res.queda != quedaNenhuma || res.saida != "Fls. 12 assinado em 05/11/2025 por" {
		t.Fatalf("queda %d, RBc = %q", res.queda, res.saida)
	}
}

// Página hostil: 20.000 palavras numa linha do OCR e 500 linhas nativas, sem
// pânico e em tempo curto; números absurdos na geometria não derrubam nada.
func TestJuntarPosicional_EntradaHostil(t *testing.T) {
	var nat []natT
	for i := range 500 {
		nat = append(nat, natT{texto: "linha nativa 2025", x: 72, y: 650 - 0.3*float64(i)})
	}
	nativo, geo := geoT(nat...)
	ocrText, cx := paginaOCRT(em(72, 500, strings.TrimSpace(strings.Repeat("palavra 2O25 ", 10000))))
	comPrazo(t, func() { juntarPosicional(ocrText, nativo, 0, geo, cx) })

	ocrText, cx = paginaOCRT(imagemRBc, em(72, 100, "Assinado em 06/11/2025"))
	nativo, geo = geoT(natT{texto: "Assinado em 05/11/2025", x: 72, y: 100})
	for _, mudar := range []func(){
		func() { geo.linhas[0].tam = 0 },
		func() { geo.linhas[0].tam = math.NaN() },
		func() { geo.linhas[0].x1 = math.Inf(1) },
		func() { cx.Largura, cx.Altura = 0, 0 },
		func() { cx.Palavras = nil },
	} {
		mudar()
		comPrazo(t, func() { juntarPosicional(ocrText, nativo, 0, geo, cx) })
	}
}
```

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./internal/etl -run "TestJuntarPosicional_(Quedas|LinhaVaziaNoOCR|EspacosNoOCR|EntradaHostil)" -v`
Expected: FAIL ao menos nos subtestes `/Rotate 90`, `/Rotate não múltiplo de 90`, `/UserUnit 2` e `linha nativa com outro texto` (a Task 6 ainda troca nessas páginas). Os outros podem já passar com a Task 6; registre no relatório quais.

- [ ] **Step 3: Implement** as pré-condições que faltam.

- [ ] **Step 4: Run to verify they pass**

Run: o mesmo comando, `go test ./internal/etl -run "TestJuntarPosicional|TestJuntar" -v` e o gate. Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/etl/pdf_juncao_rbc.go internal/etl/pdf_juncao_quedas_test.go
git commit -F <mensagem>   # feat(etl): RBc cai na R100m sem pré-condição
```

### Task 8: Propriedades P1 a P4 com gerador

Spec: 7.3, propriedades.

**Files:**
- Create: `internal/etl/pdf_juncao_rbc_prop_test.go`

**Interfaces:**
- Consumes: DSL da Task 6 (`palT`, `em`, `paginaOCRT`, `natT`, `geoT`, `imagemRBc`, `casosRBc`), `fichasOraculo` (`pdf_juncao_test.go`), `presencaR100m`, `juntarPosicional`, `juntarPosicionalDetalhado`.
- Produces (usados pelo medidor na Task 10): `conferirP1(nativo, saida string) error`, `pedacosTirados(ocrText string, nat []string, res resultadoRBc) (tirados, trazidos []string, err error)`, `semParOraculo(ocr, nat []string) int`, `conferirP2(ocrText string, nat []string, res resultadoRBc) error`, `conferirP4(ocrText string, nat []string, res resultadoRBc) error`, `pedacosOraculoRBc(s string) []string`.

O oráculo não chama nada de `pdf_juncao*.go` nem de `lingua.go`, salvo a P4(a), que a spec manda recalcular com o mesmo auxiliar da R100m (`presencaR100m`) e `emNFC`.

- [ ] **Step 1: Write the test** `internal/etl/pdf_juncao_rbc_prop_test.go`:

```go
package etl

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Gerador das propriedades da RBc (7.3 da spec). Tudo fictício.

var palavrasGerRBc = []string{"Processo", "autos", "de", "a", "Prazo", "Ver", "plano", "Data:", "juntada",
	"conclusos", "FULANO", "TAL", "Evento", "folha", "Petição", "o", "em", "sol", "obs"}

func numeroGerRBc(r *rand.Rand) string {
	switch r.IntN(4) {
	case 0:
		return fmt.Sprintf("%02d/%02d/%04d", r.IntN(28)+1, r.IntN(12)+1, 2020+r.IntN(8))
	case 1:
		return fmt.Sprintf("%d", r.IntN(10000))
	case 2:
		return "5001234"
	}
	return fmt.Sprintf("%02d", r.IntN(100))
}

func tokenGerRBc(r *rand.Rand) string {
	if r.IntN(10) < 6 {
		return palavrasGerRBc[r.IntN(len(palavrasGerRBc))]
	}
	return numeroGerRBc(r)
}

// defeitoOCR devolve a leitura do OCR de um token: às vezes um dígito
// trocado, às vezes a dobra (0→O, 1→l, 5→S), quase sempre igual.
func defeitoOCR(r *rand.Rand, tk string) string {
	rs := []rune(tk)
	switch r.IntN(7) {
	case 0:
		var ds []int
		for i, c := range rs {
			if unicode.IsDigit(c) {
				ds = append(ds, i)
			}
		}
		if len(ds) > 0 {
			i := ds[r.IntN(len(ds))]
			rs[i] = rune('0' + (int(rs[i]-'0')+1+r.IntN(9))%10)
		}
	case 1:
		for i, c := range rs {
			switch c {
			case '0':
				rs[i] = 'O'
			case '1':
				rs[i] = 'l'
			case '5':
				rs[i] = 'S'
			}
		}
	}
	return string(rs)
}

type paginaGerRBc struct {
	ocr   [][]palT
	nat   []natT
	acima int
}

// gerarPaginaRBc: 1 a 5 linhas nativas de 1 a 4 tokens; cada uma com 85% de
// chance de ter uma cópia no OCR, com defeitos, palavra a menos (8%), palavra
// a mais (15%) e a linha deslocada para fora da faixa (10%); entre elas,
// linhas só do OCR (30%) em x = 470, fora de toda faixa.
func gerarPaginaRBc(r *rand.Rand) paginaGerRBc {
	var p paginaGerRBc
	n := 1 + r.IntN(5)
	for i := range n {
		y := 700 - 20*float64(i)
		var tks []string
		for range 1 + r.IntN(4) {
			tks = append(tks, tokenGerRBc(r))
		}
		p.nat = append(p.nat, natT{texto: strings.Join(tks, " "), x: 72, y: y})
		if r.IntN(10) < 3 {
			var img []string
			for range 1 + r.IntN(3) {
				img = append(img, tokenGerRBc(r))
			}
			p.ocr = append(p.ocr, em(470, y-10, strings.Join(img, " ")))
		}
		if r.IntN(100) < 85 {
			var lido []string
			for _, tk := range tks {
				if len(tks) > 1 && r.IntN(100) < 8 {
					continue
				}
				lido = append(lido, defeitoOCR(r, tk))
			}
			if r.IntN(100) < 15 {
				lido = append(lido, tokenGerRBc(r))
			}
			x := 72.0
			if r.IntN(10) == 0 {
				x = 470
			}
			p.ocr = append(p.ocr, em(x, y, strings.Join(lido, " ")))
		}
	}
	if len(p.ocr) == 0 {
		p.ocr = append(p.ocr, imagemRBc)
	}
	p.acima = r.IntN(n + 1)
	return p
}

// --- oráculo: não chama nada de pdf_juncao*.go nem de lingua.go -------------

// pedacosOraculoRBc: sequências de letras e dígitos de qualquer tamanho, em
// NFC, minúsculas e sem acento.
func pedacosOraculoRBc(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(norm.NFC.String(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		d := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Mn, r) {
				return -1
			}
			return r
		}, norm.NFD.String(strings.ToLower(w)))
		out = append(out, norm.NFC.String(d))
	}
	return out
}

func dobraOraculo(s string) string {
	return strings.NewReplacer("o", "0", "i", "1", "l", "1", "s", "5", "b", "8", "z", "2").Replace(s)
}

func comDigitoOraculo(s string) bool { return strings.IndexFunc(s, unicode.IsDigit) >= 0 }

// serveOraculo: o pedaço do OCR o pode sair pelo pedaço nativo n (3.7):
// igual; ou, com dígito em o, mesmo tamanho depois da dobra, posições iguais
// ou ambas dígito, e no máximo max(1, D/2) diferenças (a dobra é o caso de 0).
func serveOraculo(o, n string) bool {
	if o == n {
		return true
	}
	if !comDigitoOraculo(o) {
		return false
	}
	a, b := []rune(dobraOraculo(o)), []rune(dobraOraculo(n))
	if len(a) != len(b) || !comDigitoOraculo(string(b)) {
		return false
	}
	d, difs := 0, 0
	for i := range a {
		da, db := unicode.IsDigit(a[i]), unicode.IsDigit(b[i])
		if da && db {
			d++
		}
		if a[i] != b[i] {
			if !da || !db {
				return false
			}
			difs++
		}
	}
	return difs <= max(1, d/2)
}

// semParOraculo: quantos pedaços de ocr ficam sem par distinto em nat no
// melhor emparelhamento possível. Busca exata por caminhos aumentantes (Kuhn):
// não depende da ordem nem das etapas do pareamento da produção.
func semParOraculo(ocr, nat []string) int {
	dono := make([]int, len(nat)) // pedaço de ocr que usa nat[j], ou -1
	for j := range dono {
		dono[j] = -1
	}
	var aumentar func(i int, visto []bool) bool
	aumentar = func(i int, visto []bool) bool {
		for j := range nat {
			if visto[j] || !serveOraculo(ocr[i], nat[j]) {
				continue
			}
			visto[j] = true
			if dono[j] < 0 || aumentar(dono[j], visto) {
				dono[j] = i
				return true
			}
		}
		return false
	}
	sem := 0
	for i := range ocr {
		if !aumentar(i, make([]bool, len(nat))) {
			sem++
		}
	}
	return sem
}

func contarOraculo(ps []string) map[string]int {
	m := map[string]int{}
	for _, p := range ps {
		m[p]++
	}
	return m
}

// conferirP1: cada ficha nativa, com repetição, aparece na saída ao menos
// tantas vezes quanto no nativo.
func conferirP1(nativo, saida string) error {
	cNat, cSai := contarOraculo(fichasOraculo(nativo)), contarOraculo(fichasOraculo(saida))
	for f, v := range cNat {
		if cSai[f] < v {
			return fmt.Errorf("P1: ficha %q aparece %d vez(es), quero %d", f, cSai[f], v)
		}
	}
	return nil
}

// pedacosTirados (P2) devolve os pedaços do OCR que sumiram da saída e os
// pedaços que as linhas nativas trocadas trouxeram. Sumir: a contagem no OCR é
// maior que a da saída descontado o que as linhas trocadas e as inseridas
// trazem.
func pedacosTirados(ocrText string, nat []string, res resultadoRBc) (tirados, trazidos []string, err error) {
	cO, cS := contarOraculo(pedacosOraculoRBc(ocrText)), contarOraculo(pedacosOraculoRBc(res.saida))
	for _, i := range res.trocadas {
		trazidos = append(trazidos, pedacosOraculoRBc(nat[i])...)
	}
	cT := contarOraculo(trazidos)
	cI := map[string]int{}
	for _, i := range res.inseridas {
		for _, x := range pedacosOraculoRBc(nat[i]) {
			cI[x]++
		}
	}
	for x := range cS {
		if cS[x] > cO[x]+cT[x]+cI[x] {
			return nil, nil, fmt.Errorf("P2: pedaço %q aparece mais na saída do que o OCR e as linhas nativas explicam", x)
		}
	}
	for x, v := range cO {
		for range max(0, v-(cS[x]-cT[x]-cI[x])) {
			tirados = append(tirados, x)
		}
	}
	slices.Sort(tirados)
	return tirados, trazidos, nil
}

// conferirP2: todo pedaço tirado tem par distinto entre os trazidos, e os
// pares que a RBc declara são exatamente os pedaços tirados, cada um servido
// pelo seu pedaço nativo.
func conferirP2(ocrText string, nat []string, res resultadoRBc) error {
	tirados, trazidos, err := pedacosTirados(ocrText, nat, res)
	if err != nil {
		return err
	}
	if n := semParOraculo(tirados, trazidos); n > 0 {
		return fmt.Errorf("P2: %d pedaço(s) do OCR tirado(s) sem par: %q contra %q", n, tirados, trazidos)
	}
	// Cada par declarado consome dos pedaços da sua própria linha nativa, que
	// precisa estar entre as trocadas.
	sobra := map[int]map[string]int{}
	var declarados []string
	for _, p := range res.pares {
		if !serveOraculo(p.ocr, p.nat) {
			return fmt.Errorf("P2: par declarado %q -> %q não serve", p.ocr, p.nat)
		}
		if !slices.Contains(res.trocadas, p.linha) {
			return fmt.Errorf("P2: par %q -> %q declarado na linha %d, que não foi trocada", p.ocr, p.nat, p.linha)
		}
		if sobra[p.linha] == nil {
			sobra[p.linha] = contarOraculo(pedacosOraculoRBc(nat[p.linha]))
		}
		if sobra[p.linha][p.nat]--; sobra[p.linha][p.nat] < 0 {
			return fmt.Errorf("P2: pedaço nativo %q usado mais vezes do que a linha %d traz", p.nat, p.linha)
		}
		declarados = append(declarados, p.ocr)
	}
	slices.Sort(declarados)
	if !slices.Equal(declarados, tirados) {
		return fmt.Errorf("P2: pares declarados %q, pedaços tirados %q", declarados, tirados)
	}
	return nil
}

// conferirP4 confere a garantia por linha (d2) com as três conferências de
// 7.3: (a) presença na R100m recalculada; (b) cada índice trocado ou inserido
// com uma ocorrência própria na saída; (c) trocadas e inseridas sem cruzar.
func conferirP4(ocrText string, nat []string, res resultadoRBc) error {
	natNFC := make([]string, len(nat))
	for i := range nat {
		natNFC[i] = emNFC(nat[i])
	}
	if pres := presencaR100m(natNFC, emNFC(ocrText)); !slices.Equal(pres, res.presenteR100m) {
		return fmt.Errorf("P4(a): presença recalculada %v, devolvida %v", pres, res.presenteR100m)
	}
	for _, i := range res.trocadas {
		if slices.Contains(res.inseridas, i) {
			return fmt.Errorf("P4(c): linha %d trocada e inserida", i)
		}
	}
	for i, p := range res.presenteR100m {
		if !p && !slices.Contains(res.trocadas, i) && !slices.Contains(res.inseridas, i) {
			return fmt.Errorf("P4: linha %d, inserida pela R100m, não está entre as trocadas nem entre as inseridas", i)
		}
	}
	if strings.Contains(res.saida, "\x00") || slices.ContainsFunc(nat, func(l string) bool { return strings.Contains(l, "\x00") }) {
		return errors.New("P4(b): premissa quebrada, \\x00 no texto")
	}
	idx := slices.Concat(res.trocadas, res.inseridas)
	slices.SortStableFunc(idx, func(a, b int) int {
		if d := len(nat[b]) - len(nat[a]); d != 0 {
			return d
		}
		return a - b
	})
	linhas := strings.Split(res.saida, "\n")
	for _, i := range idx {
		achou := false
		for k, l := range linhas {
			if j := strings.Index(l, nat[i]); j >= 0 {
				linhas[k] = l[:j] + "\x00" + l[j+len(nat[i]):]
				achou = true
				break
			}
		}
		if !achou {
			return fmt.Errorf("P4(b): linha %d %q sem ocorrência própria na saída", i, nat[i])
		}
	}
	return nil
}

func TestJuntarPosicional_Propriedades(t *testing.T) {
	r := rand.New(rand.NewPCG(20261201, 3))
	var paginas []paginaGerRBc
	for _, c := range casosRBc() {
		paginas = append(paginas, paginaGerRBc{ocr: c.ocr, nat: c.nat, acima: c.acima})
	}
	for range 3000 {
		paginas = append(paginas, gerarPaginaRBc(r))
	}
	agiu := 0
	for n, p := range paginas {
		ocrText, cx := paginaOCRT(p.ocr...)
		nativo, geo := geoT(p.nat...)
		res := juntarPosicionalDetalhado(ocrText, nativo, p.acima, geo, cx)
		nat := linhasNativas(nativo)
		onde := fmt.Sprintf("página %d (ocr %q, nativo %q, acima %d, saída %q)", n, ocrText, nativo, p.acima, res.saida)
		if len(res.trocadas) > 0 {
			agiu++
		}
		if err := conferirP1(nativo, res.saida); err != nil {
			t.Errorf("%s: %v", onde, err)
		}
		if err := conferirP2(ocrText, nat, res); err != nil {
			t.Errorf("%s: %v", onde, err)
		}
		if got, want := juntarPosicional(ocrText, nativo, p.acima, geo, nil), juntarOCRComNativo(ocrText, nativo, p.acima); got != want {
			t.Errorf("%s: P3: com caixas nil deu %q, a R100m dá %q", onde, got, want)
		}
		if err := conferirP4(ocrText, nat, res); err != nil {
			t.Errorf("%s: %v", onde, err)
		}
	}
	// O gerador precisa exercitar a troca, não só as quedas.
	if agiu < len(paginas)/2 {
		t.Errorf("a RBc agiu em %d de %d páginas; o gerador não exercita a troca", agiu, len(paginas))
	}
}
```

- [ ] **Step 2: Run** `go test ./internal/etl -run TestJuntarPosicional_Propriedades -v`. Se passar de primeira (a produção já está pronta), ele é **guarda**: faça na cópia local, sem commit, as duas quebras abaixo, veja cada uma reprovar e desfaça.
  - Em `juntarComTrocadas`, testar `linhaNativaPresente` também quando `presencaOriginal[i]` é falso: tem de reprovar a P4 (e o caso 17 da Task 6).
  - Em `casaPedaco`, aceitar `parDobra` sem dígito no pedaço do OCR: tem de reprovar a P2.

- [ ] **Step 3:** Se alguma propriedade reprovar com a produção da Task 7, não ajuste o teste: responda `NEEDS_CONTEXT` com a página que o teste imprime.

- [ ] **Step 4: Run** o gate. Expected: PASS, em menos de 5 s sem `-race`.

- [ ] **Step 5: Commit**

```bash
git add internal/etl/pdf_juncao_rbc_prop_test.go
git commit -F <mensagem>   # test(etl): propriedades da RBc com gerador e oráculo próprio
```

### Task 9: Integração no pipeline

Spec: 4 (último item), 5.3, 7.4, 7.5.

**Files:**
- Modify: `internal/etl/pdf_parser.go` (`ocrTask` :24-29, `analisePagina` :385-401, `analisarPagina` :434, `agendar` em :223, `PDFParser` :32-56 e `comOCREmLote` :80), `internal/etl/pdf_ocr_despacho.go` (`registrarOCR`, `runOCRTask`, `runOCRBloco`), `internal/etl/pdf_juncao.go` (`conteudoAposOCR` :30), `internal/etl/relatorio.go` (`doDoc` :130-172), `internal/etl/pipeline.go` (:313-314, :823), `internal/etl/abertura_test.go` (`TestMain`)
- Create: `internal/etl/pdf_despacho_rbc_test.go`, `internal/etl/pipeline_rbc_test.go`
- Test: os testes que chamam `doDoc` ou `registrarOCR` e quebram só pela assinatura.

**Interfaces:**
- Consumes: `ocr.RunOCRPaginasComCaixas`, `ocr.PaginaOCR` (Task 3); `metricasPagina.geo` (Task 4); `juntarPosicional` (Tasks 6 e 7); DSL da Task 6.
- Produces:
  - `pipeline.go`: `executarOCRComCaixas = ocr.RunOCRPaginasComCaixas`, no mesmo `var` de `executarOCR` e `executarOCRPaginas`. Nil desliga a RBc: `doDoc` devolve `loteCaixas` nil.
  - `type ocrLoteCaixas func(ctx context.Context, caminho string, paginas []int, aoConcluir func(pagina int)) ([]ocr.PaginaOCR, error)`; `PDFParser.loteCaixas` e `func (p *PDFParser) comOCRComCaixas(l ocrLoteCaixas) *PDFParser`.
  - `func (o *ocrDoZip) doDoc(i int) (func(context.Context, string, int) (string, error), ocrLote, ocrLoteCaixas)`: o terceiro tem o mesmo semáforo, a mesma atividade (`ocrInicio`, `ocrFim`, a página sai da contagem quando avisada) e as mesmas medidas (`medidas.registrar`, linha `Debug` "bloco de OCR") do `lote`. Em `pipeline.go:823`, o parser recebe `.comOCRComCaixas(...)`.
  - `ocrTask.geo *geometriaNativa` e `analisePagina.geo *geometriaNativa` (`an.geo = m.geo`); `agendar` põe `geo` na tarefa só com `an.motivo == motivoImagemDescoberta`.
  - `func caixasParaJuncao(task ocrTask, caixas *ocr.CaixasPagina) *ocr.CaixasPagina`: devolve `caixas` só quando `task.geo != nil && task.motivo == motivoImagemDescoberta`; senão nil.
  - `registrarOCR(task ocrTask, ocrText string, caixas *ocr.CaixasPagina, err error)` chama `conteudoAposOCRComCaixas(task, ocrText, caixas)`; os chamadores de hoje passam nil.
  - `func conteudoAposOCRComCaixas(task ocrTask, ocrText string, caixas *ocr.CaixasPagina) (string, bool)`: igual a `conteudoAposOCR` de hoje, mas o ramo `motivoImagemDescoberta` chama `juntarPosicional(ocrText, task.fallback, task.linhasAcima, task.geo, caixas)`. `conteudoAposOCR(task, ocrText)` vira `conteudoAposOCRComCaixas(task, ocrText, nil)`.
  - `runOCRBloco`: com `d.p.loteCaixas != nil` e alguma tarefa com `geo`, o bloco inteiro (também o de uma página) roda por `runOCRBlocoCaixas(tasks)`: `loteCaixas(ctx, caminho, paginas, d.concluir)`, cada página registrada com `caixasParaJuncao(task, pg.Caixas)`. O bloco de uma página vai como o `runOCRTask` de hoje, por `loteCaixas` com essa página: a falha é registrada direto, sem refação (refazer repetiria a mesma página e o prazo). Falha do lote de duas ou mais páginas, como hoje: cancelado, sai; senão `medidas.refacao`, `Warn` igual, e página a página, a tarefa com `geo` por `loteCaixas` com uma página e as outras por `runOCRTask`, com a mesma contagem de prazos seguidos. Sem `loteCaixas` ou sem tarefa com `geo`: o caminho de hoje. Número de páginas devolvidas diferente do pedido é erro do lote, como hoje.
  - `pdf_ocr_despacho.go`: `var aoRegistrarPagina func(task ocrTask, content string)`, nil em produção; `registrarOCR` o chama, quando não nil, no ramo sem erro, com o `content` já decidido, antes de gravar em `paginasMap`. Só o medidor o liga.
  - `rbc_medir_aux_test.go`: `tarefaDaAnalise` passa a copiar `geo: an.geo` quando `an.motivo == motivoImagemDescoberta`, como `agendar`.
  - `TestMain` (`abertura_test.go`): `executarOCRComCaixas = nil` junto dos falsos do segundo leitor. Teste que quer o real faz `antigo := executarOCRComCaixas; executarOCRComCaixas = ocr.RunOCRPaginasComCaixas; t.Cleanup(func() { executarOCRComCaixas = antigo })`.

- [ ] **Step 1: Write the failing tests** `internal/etl/pdf_despacho_rbc_test.go` (7.4). Base comum:

```go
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
```

  O despacho sai de `parserDeArquivo(t, pdfComPaginas(t, 3, nil)).comOCREmLote(lote, 1).comOCRComCaixas(caixas).novoDespachoOCR(context.Background(), 3, runner, aoConcluir)`, chamando `d.runOCRBloco(tarefas)` e lendo `d.paginasMap[strconv.Itoa(pg)].(map[string]any)["content"]`. `aoConcluir` grava as páginas avisadas sob mutex. Página que não é da junção: `ocrTask{pageNum: 2, motivo: motivoPadrao}`, e os falsos devolvem para ela o texto `"ocr da página 2"`. Os testes:
  - `TestDespachoRBc_BlocoSemGeoUsaLoteDeHoje`: tarefas 2 e 3 sem `geo`; `lote` chamado uma vez com `[2 3]`; `loteCaixas` falso que dá `t.Error` se chamado.
  - `TestDespachoRBc_BlocoComGeoUsaLoteCaixas`: tarefas `tarefaJuncao(1)` e a 2; `loteCaixas` chamado uma vez com `[1 2]`; página 1 com `saidaRBcCaso02`; página 2 com `"ocr da página 2"`; `lote` e `runner` não chamados; páginas avisadas `[1 2]`, uma vez cada.
  - `TestDespachoRBc_BlocoDeUmaPaginaComGeo`: só `tarefaJuncao(1)`; `loteCaixas` chamado com `[1]`; `runner` não chamado; página 1 com `saidaRBcCaso02`.
  - `TestDespachoRBc_SemLoteCaixas`: `comOCRComCaixas(nil)`; tarefas `tarefaJuncao(1)` e a 2; `lote` chamado com `[1 2]` e devolve `paginaJuncao().Texto` para a 1; página 1 com `saidaR100mCaso02`.
  - `TestDespachoRBc_FalhaRefazPaginaAPagina`: `loteCaixas` falha (`errors.New("tesseract caiu")`) no pedido `[1 2]` e acerta no `[1]`; `runner` chamado só para a página 2; chamadas de `loteCaixas` `[[1 2] [1]]`; página 1 com `saidaRBcCaso02`; páginas avisadas `[1 2]`, uma vez cada, mesmo com o `loteCaixas` falso avisando a página 1 antes de falhar.
  - `TestDespachoRBc_TSVIlegivel`: o bloco é `tarefaJuncao(1)` e a página 2 sem `geo` (`motivoPadrao`); `loteCaixas` é chamado com `[1 2]` e devolve, sem erro, `{Texto: paginaJuncao().Texto, Caixas: nil}` para a 1 e `{Texto: "ocr da página 2", Caixas: nil}` para a 2; chamado uma vez só (o bloco não é refeito); página 1 com `saidaR100mCaso02`, página 2 com `"ocr da página 2"`.
  - `TestRegistrarOCR_Gancho`: com `aoRegistrarPagina` ligado (restaurado a nil no `t.Cleanup`), `d.runOCRBloco([]ocrTask{tarefaJuncao(1)})` com o `loteCaixas` do caso 02 chama o gancho uma vez, com `pageNum == 1` e `content == saidaRBcCaso02`; com OCR que falha (`runner` e `loteCaixas` com erro), o gancho não é chamado.
  - `TestTarefaDaAnalise` (em `rbc_medir_aux_test.go`) ganha o caso com `geo`: `tarefaDaAnalise(1, analisePagina{motivo: motivoImagemDescoberta, geo: g})` leva `geo: g`; com `motivoPadrao`, `geo` fica nil.
  - `TestCaixasParaJuncao`: `caixasParaJuncao(ocrTask{motivo: motivoImagemDescoberta}, cx)` é nil (sem geo); `caixasParaJuncao(ocrTask{motivo: motivoPadrao, geo: g}, cx)` é nil; `caixasParaJuncao(tarefaJuncao(1), cx)` é `cx`.
  - `TestConteudoAposOCRComCaixas_ReservaAntes` (Review Focus 5): com `tarefaJuncao(1)` e as caixas do caso 02, OCR `"   \n"` e OCR `marcadorIlegivel`-like ilegível (use um texto que `textoIlegivel` aceite, como os de `TestConteudoAposOCR`) devolvem `(task.fallback, false)`; o OCR do caso 02 devolve `(saidaRBcCaso02, true)`.

  `internal/etl/pipeline_rbc_test.go`, `TestParsePages_RBcPontaAPonta` (7.5, real, pulado com `-short`; religa `executarOCRComCaixas` só para ler o real, e passa os lotes ao parser diretamente): PDF de uma página com `p := pdfgen.ScannedPage(pdfgen.Text(30, 0))` (imagem no topo, cerca de 59% da página) e, em `p.Content`, três linhas Helvetica 9 pt em `x = 72`, `y = 200, 186, 172`:

```
Certifico que o documento do processo 5000000-00.2026.8.26.0001 foi juntado aos autos em 05/11/2025.
Recebido pela secretaria da vara na data acima, conforme registro numero 000123 do sistema.
Assinado eletronicamente por FULANO DE TAL, servidor da secretaria, para os devidos fins.
```

  gravado com `pdfgen.Document`. Exige: `analisarPagina` com OCR ligado dá `precisaOcr`, `motivoImagemDescoberta` e `geo != nil`; `ParsePages` com o parser ligado a `ocr.RunOCRPaginas`/`ocr.RunOCR` (modo `normal`) e a um `loteCaixas` que embrulha `ocr.RunOCRPaginasComCaixas` e registra que `Caixas != nil`; na página 1: `motivo_ocr == "imagem_descoberta"`, cada linha nativa aparece exatamente uma vez no `content` (`strings.Count == 1`); toda palavra de 5 letras ou mais das linhas de `pdfgen.Text(30, 0)` que aparece no `content` da mesma página processada sem `loteCaixas` aparece também no `content` com ele; e `categoriaPagina` é a mesma nas duas execuções. Por fim, com a `geo` de `analisarPagina` e as `Caixas` reais que o `loteCaixas` registrou para a página 1, `juntarPosicionalDetalhado(texto, an.texto, an.linhasAcima, an.geo, caixas)` dá `queda == quedaNenhuma` e `trocadas` não vazio: prova as pré-condições 4 (caixa renderizada) e 6 (texto do `.txt` alinhado com o tsv) sobre o tesseract real.

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./internal/etl -run "TestDespachoRBc|TestRegistrarOCR_Gancho|TestTarefaDaAnalise|TestCaixasParaJuncao|TestConteudoAposOCRComCaixas|TestParsePages_RBcPontaAPonta" -v`
Expected: FAIL de asserção (esqueletos antes).

- [ ] **Step 3: Implement** o descrito em Interfaces. Nenhum log novo, nenhum campo novo no mapa da página; o único acréscimo fora da RBc é o gancho nil `aoRegistrarPagina`.

- [ ] **Step 4: Run to verify they pass**

Run: os testes acima com `-v` (o real sem `-short`), `go test -race ./internal/etl/...` e o gate.
Expected: PASS; `pdf_parser_lote_test.go`, `categoria_test.go`, `forcar_ocr_test.go` e `pdf_juncao_test.go` passam sem mudança de valores.

- [ ] **Step 5: Commit**

```bash
git add internal/etl/pdf_parser.go internal/etl/pdf_ocr_despacho.go internal/etl/pdf_juncao.go internal/etl/relatorio.go internal/etl/pipeline.go internal/etl/abertura_test.go internal/etl/pdf_despacho_rbc_test.go internal/etl/pipeline_rbc_test.go internal/etl/rbc_medir_aux_test.go <testes ajustados pela assinatura>
git commit -F <mensagem>   # feat(etl): RBc no pipeline, só nos blocos com página da junção
```

### Task 10: Benchmark do OCR, medidor completo e gate

Spec: 8.2, 8.3 (item 4), 9.

**Files:**
- Create: `internal/ocr/caixas_bench_test.go`, `internal/etl/pdf_juncao_rbc_bench_test.go`
- Modify: `internal/etl/rbc_medir_test.go` (tag `medir`), `internal/etl/rbc_medir_aux_test.go` (sem tag), `CLAUDE.md`

**Interfaces:**
- Consumes: tudo das Tasks 2 a 9; `conferirP1`, `pedacosTirados`, `semParOraculo`, `conferirP4` (Task 8).
- Produces:
  - `BenchmarkOCRBloco` (`internal/ocr`), com subbenchmarks `caminho=stdout` (`RunOCRPaginas`) e `caminho=caixas` (`RunOCRPaginasComCaixas`) sobre um PDF gerado de 4 páginas `pdfgen.ScannedPage(pdfgen.Text(30, i))`, modo `normal`, gravado uma vez em `b.TempDir()` antes do `b.ResetTimer`.
  - `BenchmarkJuntar` (`internal/etl`), com `regra=r100m` e `regra=rbc` sobre as páginas de `gerarPaginaRBc` (semente fixa, 500 páginas montadas fora do laço). Informativo.
  - Medidor, versão do cache 2: `entradaCacheOCR` ganha `TextoTxt string` e `TSV *ocr.CaixasPagina`; o OCR do cache vem de `RunOCRPaginas` e de `RunOCRPaginasComCaixas` sobre os mesmos blocos.
  - Caminho da produção: cada página da junção vira `tarefaDaAnalise(pg, an)` (com `geo`, Task 9), e a saída da RBc é `conteudoAposOCRComCaixas(tarefa, entrada.TextoTxt, caixasParaJuncao(tarefa, entrada.TSV))`, a da R100m `conteudoAposOCRComCaixas(tarefa, entrada.TextoStdout, nil)`; assim a reserva de OCR branco ou ilegível e o despacho por motivo valem no medidor como no pipeline. Para as contagens da RBc (`trocadas`, `inseridas`, `pares`, quedas), o medidor chama `juntarPosicionalDetalhado` com os mesmos argumentos só nas páginas em que `conteudoAposOCRComCaixas` não ficou com a reserva.
  - `func conferirZip(esperado, obtido map[chavePagina][]string) int` (sem tag, em `rbc_medir_aux_test.go`), com `type chavePagina struct{ pagina int; nativo [32]byte }` (`sha256` de `task.fallback`). Dois PDFs do mesmo ZIP podem ter a mesma página com o mesmo texto nativo, então cada chave guarda a lista dos conteúdos, comparada como multiconjunto (a ordem de chegada dos workers não conta): por chave, a soma, sobre cada conteúdo, de `|ocorrências no esperado − ocorrências no obtido|`; o total é a soma das chaves (chave de um lado só conta todos os seus conteúdos).
  - Os três falsos de OCR da execução extra, no arquivo sem tag para poderem ser testados, com `type cacheOCR map[[32]byte]map[int]entradaCacheOCR`: `func ocrPaginaDoCache(c cacheOCR, real func(context.Context, string, int, string) (string, error)) func(context.Context, string, int, string) (string, error)`, `func ocrPaginasDoCache(c cacheOCR, real func(context.Context, string, []int, string, func(int)) ([]string, error)) func(context.Context, string, []int, string, func(int)) ([]string, error)` e `func ocrCaixasDoCache(c cacheOCR, real func(context.Context, string, []int, string, func(int)) ([]ocr.PaginaOCR, error)) func(context.Context, string, []int, string, func(int)) ([]ocr.PaginaOCR, error)`, para `executarOCR` (página a página, o caminho que o despacho usa para refazer um lote que falhou), `executarOCRPaginas` e `executarOCRComCaixas`. Cada um calcula o `sha256` do arquivo que recebe e monta a resposta página a página, na ordem pedida: página no cache sai do cache (`TextoStdout` para os dois primeiros; `TextoTxt` e `TSV` para o terceiro); página fora do cache vai ao OCR real só daquela página (`ocr.RunOCR` em `ocrPaginaDoCache`, `ocr.RunOCRPaginas` com `[]int{pg}` em `ocrPaginasDoCache`, `ocr.RunOCRPaginasComCaixas` com `[]int{pg}` em `ocrCaixasDoCache`), sempre com `aoConcluir` nil no real, e o resultado entra na posição dela. Só o wrapper avisa `aoConcluir`, uma vez por página, na ordem pedida. O OCR real entra como parâmetro (no teste, falsos que gravam as páginas pedidas).

- [ ] **Step 1: Write** os dois benchmarks e, no medidor, as chaves de 8.2 que faltam (dados sintéticos nos testes dos auxiliares; **não** rode o medidor em dado real):
  - `queda.<razão>` (`sem_caixas`, `sem_geo`, `rotacao`, `user_unit`, `caixa_nao_reconhecida`, `nativas_desalinhadas`, `ocr_desalinhado`) e `rbc.paginas_agiu`.
  - Com o prefixo `rbc.`, as mesmas contagens da Task 2 (`palavras_perdidas`, `fichas_perdidas`, `fichas_digito_perdidas`, `linhas_inseridas`, `palavras_repetidas`, `bytes`, `juncao_ns_mediana_por_pagina`), mais `linhas_trocadas`, `insercoes_induzidas` (presentes na R100m e inseridas na RBc), `paginas_saida_diferente`.
  - `aceite.linhas_r100m_fora_da_rbc`: por página, os índices com `presenteR100m` falso que não estão em `trocadas` nem em `inseridas`. Antes de contar, `conferirP4(ocrText, nat, res)`; erro faz o teste falhar (`t.Errorf` só com a página numerada, nunca o texto).
  - `aceite.fichas_nativas_perdidas_rbc` (o mesmo `rbc.fichas_perdidas`) e `aceite.palavras_ocr_tiradas_sem_par` (`semParOraculo` sobre `pedacosTirados`).
  - `pares.igual`, `pares.dobra`, `pares.digito`, `pares.com_digito`, `pares.digito_diferente` (`parDigito` com `difs > 0`), `pares.digito_difs_1`, `pares.digito_difs_2`, `pares.digito_difs_3_ou_mais`.
  - `info.pedaco_curto_a_menos`: pares (página, pedaço de 1 ou 2 letras, sem dígito) com menos ocorrências na saída da RBc que na da R100m.
  - `ocr.caixas_ms_total`, `ocr.caixas_ms_mediana_por_pagina` (3 repetições por bloco, alternando a ordem dos dois caminhos), `ocr.blocos_txt_igual`, `ocr.blocos_txt_diferente`, `ocr.palavras_txt_diferentes` (por página, a soma de `|contagem no txt − contagem no stdout|` sobre `strings.Fields`).
  - `zip.com_rbc_ms_total` e `zip.sem_rbc_ms_total`: `ProcessarEntrada` com `executarOCRComCaixas = ocr.RunOCRPaginasComCaixas` e com `nil`, 3 repetições alternando a ordem, soma das medianas por ZIP.
  - `aceite.divergencias_pipeline` (conferência por ZIP, R7): numa execução extra de `ProcessarEntrada` com a RBc ligada, fora das cronometradas, `executarOCR`, `executarOCRPaginas` e `executarOCRComCaixas` passam a servir o OCR do cache por `ocrPaginaDoCache`, `ocrPaginasDoCache` e `ocrCaixasDoCache` (chave: `sha256` do arquivo que o pipeline passa, e a página; página fora do cache vai ao OCR real) e `aoRegistrarPagina` acrescenta, sob mutex, o `content` das tarefas com `motivo == motivoImagemDescoberta` à lista da sua `chavePagina`. Os quatro (`executarOCR`, `executarOCRPaginas`, `executarOCRComCaixas` e `aoRegistrarPagina`) ficam ligados só durante essa execução: guardados e trocados imediatamente antes dela, numa função própria, e restaurados com `defer` dentro dela, nunca no `t.Cleanup`; as execuções cronometradas rodam com o OCR real e o gancho nil. O esperado é a saída da RBc que o medidor calculou para as mesmas páginas, na mesma forma de lista. Soma de `conferirZip` por ZIP.
  - Teste sem tag `TestConferirZip`: mapas iguais dão 0; um conteúdo diferente dá 2 (um a menos de um lado, um a mais do outro); uma chave só de um lado, com um conteúdo, dá 1; duas páginas com o mesmo número e nativos diferentes são chaves distintas; colisão: a mesma chave com `["a", "b"]` no esperado e `["b", "a"]` no obtido dá 0, com `["a", "a"]` contra `["a"]` dá 1 e com `["a", "b"]` contra `["a", "a"]` dá 2.
  - Teste sem tag `TestOCRDoCache`: um PDF sintético qualquer gravado em `t.TempDir()`, com o cache das páginas 1 e 3; o falso de `executarOCRComCaixas` pedido com `[3 2 1]` devolve, nessa ordem, o cache da 3, o real da 2 e o cache da 1; o OCR real falso recebe só `[]int{2}`; `aoConcluir` vê `[3 2 1]`. O mesmo para `executarOCRPaginas` (com `TextoStdout`) e, página a página, para `executarOCR` (página 1 do cache, página 2 no real).
  - Em `CLAUDE.md`, seção "Processing pipeline", item 3, depois da frase da junção: uma frase sobre a RBc (com caixas do tsv e a posição das linhas nativas, `juntarPosicional` em `pdf_juncao_rbc.go` troca primeiro o campo do OCR cujo cada pedaço tem par na linha nativa da mesma faixa, e o nativo prevalece; sem pré-condição, a R100m, byte a byte; só nos blocos com página da junção, por `RunOCRPaginasComCaixas`); e, em "Known traps", uma linha: o `-c tessedit_create_txt=1 -c tessedit_create_tsv=1` com saída em arquivo é o único jeito de ter os dois numa execução; os nomes `txt tsv` no fim do comando são ignorados em silêncio, porque o tessdata embutido não tem `configs/`.

- [ ] **Step 2: Run** os testes dos auxiliares do medidor (`TestPastaSaidaMedidor|TestMedidor_Contagens|TestRelatorioMedicao_SoNumeros|TestTarefaDaAnalise|TestConferirZip|TestOCRDoCache`), `go vet -tags medir ./internal/etl` e `go test -tags medir ./internal/etl -run TestMedirRBc -v` (sem a variável: `SKIP`).

- [ ] **Step 3: Run the benchmark**

Run: `go test ./internal/ocr -run '^$' -bench BenchmarkOCRBloco -count=10 -benchtime=1x -timeout 60m > <scratchpad>/rbc-task-10/bench-ocr.txt`, depois `benchstat -col /caminho <scratchpad>/rbc-task-10/bench-ocr.txt`.
Expected: `caminho=caixas` no máximo 3% acima de `caminho=stdout` em `sec/op` (delta `~` ou `≤ +3%`). Acima disso, responda `DONE_WITH_CONCERNS` com a tabela; a decisão é da sessão principal. Rode também `go test ./internal/etl -run '^$' -bench BenchmarkJuntar -count=10` e cite a tabela no relatório (informativo).

- [ ] **Step 4: Run the full gate**

Run: `pwsh scripts/build/gate.ps1`
Expected: vet, `test -race`, `wails build` e smoke passam.

- [ ] **Step 5: Commit**

```bash
git add internal/ocr/caixas_bench_test.go internal/etl/pdf_juncao_rbc_bench_test.go internal/etl/rbc_medir_test.go internal/etl/rbc_medir_aux_test.go CLAUDE.md
git commit -F <mensagem>   # test: benchmark do OCR com tsv e medidor completo da RBc
```

---

## Depois da Task 10: aceite (sessão principal)

Nenhum implementador faz esta parte.

1. A linha de base sai depois da Task 2: o medidor roda sobre o commit da Task 2 nos ZIPs reais (`go test -tags medir ./internal/etl -run TestMedirRBc -v -timeout 0`), com `EPROCIA_RBC_DIR` e `EPROCIA_RBC_SAIDA` fora de qualquer checkout. Depois da Task 10, o medidor roda de novo; as contagens `r100m.*` precisam dar os mesmos números da linha de base (a R100m não mudou). Os tempos (`r100m.juncao_ns_mediana_por_pagina` e os de `ocr.*` e `zip.*`) ficam fora dessa comparação.
2. Critério de 8.3, todos obrigatórios: `aceite.fichas_nativas_perdidas_rbc == 0` e `aceite.linhas_r100m_fora_da_rbc == 0` (decisão d2); `aceite.palavras_ocr_tiradas_sem_par == 0`; `ocr.blocos_txt_diferente == 0`; `aceite.divergencias_pipeline == 0` (R7); `ocr.caixas_ms_total ≤ 1,03 × ocr.stdout_ms_total` e `zip.com_rbc_ms_total ≤ 1,03 × zip.sem_rbc_ms_total`; `rbc.palavras_repetidas ≤ 0,90 × r100m.palavras_repetidas` e `rbc.bytes < r100m.bytes` (Q4). Informativos: `queda.*` (se mais da metade das páginas cair, o relatório diz por quê antes de qualquer decisão), `rbc.palavras_perdidas`, `info.pedaco_curto_a_menos`.
3. Passou: a sessão principal leva os números ao dono e segue para o PR. Não passou em qualquer item obrigatório: **a RBc não entra**; a branch fica sem merge, e o relatório da medição vai ao dono com os números.
4. No fim, a sessão principal apaga `<saída>/cache` e `<saída>/trabalho` (texto real de processo).
