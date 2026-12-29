# H11, código de conferência em linha inteira (Máxima) Implementation Plan

> **Não entrou (2026-12-28).** Ganho medido de 0,074% na Máxima, abaixo do mínimo de 0,5% (decisão a3). Ver o adendo de 2026-12-28 de `docs/revisao/2026-11-26-precisao-higienizacao.md`. Plano mantido só como registro.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Na Máxima, apagar a linha que é só um código de conferência (F1 a F6 da spec), com um medidor versionado que a sessão principal roda nos ZIPs reais antes do merge.

**Architecture:** Uma função pura `familiaConferencia` (arquivo novo `internal/etl/conferencia.go`) decide se a linha básica é só código, por segmento e família. `saiPorConferencia` acrescenta a posição (janela do H6) e o estado por documento da F6. `cleanLinhas` a chama na Máxima entre o H6 e o H4, e na cauda do H6. O medidor é um teste com build tag `medir` no pacote `etl`, que chama o código de produção.

**Tech Stack:** Go 1.27, `regexp` (RE2), `encoding/gob`, `go tool benchstat`.

**Spec:** `docs/superpowers/specs/2026-12-01-higienizacao-verificador-design.md` (commit 317aae9).

**Regras do implementador:** `docs/superpowers/plans/2026-12-01-higienizacao-verificador-regras.md` (worktree `C:\Users\jonyd\Projetos\eprocia\.worktrees\verificador`, branch `specs/codigo-verificador`).

## Global Constraints

- Só a Máxima (`NivelMaximo`) muda. Nenhuma, Básica e Padrão saem byte a byte iguais.
- A H11 apaga a linha inteira ou não faz nada; nunca corta trecho.
- `conferenciaMaxBytes = 300`: linha com mais de 300 bytes nunca casa.
- Pré-filtro antes de qualquer regex: a linha tem dígito ASCII, ou contém `://`, `www.` ou `crc` (os dois últimos sem diferenciar caixa ASCII).
- `linhaMarcador(l)` verdadeira nunca casa.
- Borda = janela do H6: `pos < chancelaJanelaTopo || pos >= n-chancelaJanelaFim` (5 e 8), contada nas linhas básicas; página de até 13 linhas é toda borda.
- Ids de família, exatos: `codigo`, `url`, `url_radical`, `pagina`, `folha`, `hash`, `pje`, `misto`.
- F6 diferencia caixa em `Num.` e `Pág.`/`Página`; todo o resto é sem diferenciar caixa.
- Decisões do dono (2026-12-01), ao pé da letra: a1 "hash sem rótulo e 'Fls. N/M' saem só nas bordas"; a2 "'Fls. 45' sem total fica"; a3 "com menos de 0,5% de ganho, a regra não entra"; a4 "o rodapé do PJe entra (F6)"; a5 "na F6, a primeira ocorrência de cada id no documento fica; as seguintes saem".
- Regexes compiladas uma vez, no pacote. Nenhuma dependência nova (acentos por `normalizarPalavra`, `internal/etl/lingua.go:189`).
- Telemetria, relatório de limpeza (além dos totais), painel e texto da interface não mudam.

## Review Focus

1. Linha de exatamente 300 bytes (casa) contra 301 (fica), com URL de conferência e rótulo forte: Task 3, `TestFamiliaConferencia_LimiteURL`.
2. URL entre parênteses com pontuação depois, `(https://exemplo.jus.br/conferencia).`: a abertura tira o `(`, a URL perde o `)` e o fecho tira o `.`; sai na borda como `url_radical` (Task 3, linha da tabela).
3. Rótulo forte em caixa alta com cedilha e til (`AUTENTICAÇÃO DO DOCUMENTO EM:`): a normalização tem de baixar a caixa antes de tirar o acento (Task 3, tabela; Task 7, `TestMaxima_TiraCodigoConferencia`).
4. Código lido pelo OCR com espaço no meio (`Código verificador: 4000 123456`): fica, falha segura (Task 2, tabela).
5. Código em linha com NBSP e tab (`Código\u00a0verificador:\t4000123456`): `linhasBasicas` normaliza e a Máxima tira (Task 7, `TestMaxima_ConferenciaEspacosIrregulares`).

## Divergências da spec e decisões do plano

- **Medidor versionado.** O brief deste plano manda versionar o medidor, para não se perder (o de 2026-11-26 sumiu com o scratchpad); a spec foi atualizada no mesmo commit do plano. Ele vira `internal/etl/medir_higienizacao_test.go` com `//go:build medir`: não entra no `go test ./...`, e as saídas dele (cache, textos, amostra, contagens) ficam fora do repositório.
- **Medidor em duas tarefas.** A Task 1 escreve o medidor das regras atuais (linha de base, conferência com a produção e a comparação base/depois). As métricas próprias da H11 dependem de `familiaConferencia` e entram na Task 10, depois da integração.
- **Detector antigo reconstruído** (decisão do orquestrador, 2026-12-01, Q1 opção a). O detector `codigo_verificador` do relatório de 2026-11-26 se perdeu com o medidor. A Task 10 usa uma reconstrução (`detectorAntigo`, regex na Task 10). A comparação com os 51.550 bytes daquele relatório fica aproximada.
- **Arquivos.** O código vai num arquivo novo, `internal/etl/conferencia.go`, e os testes em `internal/etl/conferencia_test.go`, no mesmo pacote. Os dados de teste compartilhados (prosa, processos fictícios do PJe) ficam em `internal/etl/conferencia_fixtures_test.go`, criado na Task 1, porque a soma da Padrão da Task 9 é calculada no commit da Task 1. O `higienizacao.go` já tem 589 linhas. A spec cita `higienizacao.go` e `higienizacao_test.go` como lugar; o comportamento e os nomes dos testes são os dela.
- **Acento nos rótulos de F1** (decisão do orquestrador, 2026-12-01, Q3 opção a). Além de `Codigo`, a segunda palavra também vale sem acento (`verificacao`, `autenticacao`, `validacao`, `conferencia`), como na F2. A spec foi atualizada no mesmo commit do plano.
- **Base do ganho** (decisão do orquestrador, 2026-12-01, Q2 opção a). Ganho = (Σ `Limpeza.BytesDepois` da Máxima na base − Σ depois) / Σ da base, sobre os mesmos ZIPs, como no relatório de 2026-11-26 ("saída atual da Máxima, sem o que o H7 já trocou"). O medidor informa também a conta sobre o `.txt` inteiro.

---

### Task 1: Medidor e linha de base

**Files:**
- Create: `internal/etl/medir_higienizacao_test.go` (primeira linha `//go:build medir`)
- Create: `internal/etl/conferencia_fixtures_test.go` (sem build tag: dados de teste usados pelas Tasks 1, 7, 8, 9 e 10)

**Interfaces:**
- Consumes (produção, sem mudar): `GerarSaida`, `documentosOrdenados`, `prepararLinhas`, `duplicadasPorConteudo`, `repeatedEdgeLinesDe`, `cleanLinhas`, `planoChancelas`, `marcadorPagina`, `linhaSoSimbolos`, `linhaLetraSolta`, `paginaCertificado`, `normalizeEdgeLine`, `paginaCurta`, `refluir`, `juntaLinhas`, `ehHTML`, `gerarSaida` (variável trocável, `pipeline.go:325`), `agoraFormatter`, `trocarPoppler` (`abertura_test.go:38`), `ocr.InfoPDF`, `ocr.TextoPDF`.
- Produces (usadas pela Task 10):
  - `type remocao struct { Regra string; Pos int; Linha string }`
  - `func cleanLinhasMedido(lines []string, level string, ctx *ctxDocumento) (string, []remocao)`: o mesmo laço de `cleanLinhas` (`formatter.go:177-234`), devolvendo também, por linha tirada, a regra: `certificado`, `H6_chancela`, `marcador_pagina`, `H3a_simbolos`, `H3b_letra_solta`, `H4_borda`. O H9 não tira linha; o medidor conta as junções (`H9_juncoes`) à parte.
  - `type paginaMedida struct { Evento, Doc, Pag int; Origem string; Linhas []string; Remocoes []remocao; Saida string; Duplicada bool }`, com `Origem` em `nativa`, `ocr` ou `html` (`html` pelo nome do documento, `ocr` pelo campo `"ocr"` da página).
  - `func medirDocumentos(eventos map[string]any, nivel string) (paginas []paginaMedida, divergencias, semRegra int)`: repete o laço de documentos de `GerarSaida` (`formatter.go:552-662`: omitidos, não lidos, duplicata de documento, `ctx` com `repetidas`), e em cada página não `semOCR` roda `cleanLinhas` num `ctx` e `cleanLinhasMedido` num segundo `ctx` montado igual. `divergencias` conta as páginas em que as duas saídas diferem e soma 1 quando os totais `BytesAntes`/`BytesDepois`, somados página a página como `GerarSaida` soma (`formatter.go:635-648`: duplicata só em `BytesDuplicatas`; página esvaziada conta 0 no depois; sem o aviso de OCR), diferem de `GerarSaida(eventos, nivel, 0).Limpeza`; `semRegra` conta as linhas de entrada que não ficaram na saída e não têm regra (posições: cada uma fica, sai por uma regra ou é linha do H6).
  - `func init() { gob.Register(map[string]any{}) }`.
  - `func caminhoCache(zip, dirCache string) (string, error)`: `dirCache/<16 primeiros hex do sha256 do conteúdo do ZIP>.gob`.
  - `func gravarCache(caminho string, eventos map[string]any) error`: cria antes a pasta de destino com `os.MkdirAll(filepath.Dir(caminho), 0o755)`.
  - `func carregarEventos(t *testing.T, zip, dirCache string) map[string]any`: lê o `.gob` de `caminhoCache` quando ele existe. Sem cache: copia o ZIP para `t.TempDir()`, `trocarPoppler(t, ocr.InfoPDF, ocr.TextoPDF)`, troca `gerarSaida` por uma função que guarda o mapa e chama a original (restaurada no `t.Cleanup`), roda `NewPipeline().ProcessarEntrada(context.Background(), Entrada{Kind: "zip", Caminhos: []string{copia}}, &models.Config{OcrMode: "normal", CleaningLevel: NivelPadrao, OmitirTipos: []string{}}, nil, nil)` e grava o `.gob`.
  - `func saidaForaDoRepositorio(dir string) error`: faz `filepath.Abs(dir)` e sobe pelos ancestrais; erro se algum deles tem `.git` (com `os.Stat`: numa worktree, `.git` é arquivo) ou `go.mod`.

- Produces em `conferencia_fixtures_test.go` (Tasks 7 a 10 os consomem):
  - `func prosa(tag string, n int) []string`: n linhas distintas, sem dígito, que terminam em ponto (`"Frase " + tag + string(rune('a'+i)) + " do conteúdo da peça fictícia."`). A tag só tem letras.
  - `func pagina20(l string, pos int) string`: 20 linhas, `prosa("p", 19)` com `l` inserida na posição `pos` (0 = primeira).
  - `type docTeste struct { evento int; nome string; paginas []string }` e `func processoTeste(docs ...docTeste) map[string]any`: o mapa de eventos no formato de `docPadrao` (`formatter_test.go:527`), com o índice do documento pela ordem dentro do evento.
  - `func processoPJe() map[string]any` (dados abaixo) e `func processoDuplicadaPJe() map[string]any` (dados abaixo).
  - `func docN(t *testing.T, saida string, n int) string`: o corpo do documento n (1-based) da saída: `strings.Split(saida, "<documento ")[n]` até `</documento>`, com `t.Fatalf` se faltar.
  - `func somaSaida(t *testing.T, ev map[string]any, nivel string) string`: fixa `agoraFormatter` em `time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)` (restaurado no `t.Cleanup`) e devolve o sha256 em hexadecimal de `GenerateConsolidatedOutput(ev, nivel)`.

`processoPJe()`: evento 1, dois documentos, todas as páginas com 20 linhas. Cada página tem a sua tag de prosa, só com letras (`pa`, `pb`, `pc`, `pd`, `qa`, `qb`): tag com dígito viraria `#` em `normalizeEdgeLine` e faria a prosa repetir na borda. Posições contadas a partir de 0.
- `Evento 1 - INIC1.pdf`, 4 páginas:
  - pág. 1: `prosa("pa", 19)` e `Num. 41234567 - Pág. 1` na posição 19;
  - pág. 2: `prosa("pb", 17)`, com `(Num. 41234567 - Pág. 3)` na posição 7, `Conforme Num. 41234567 - Pág. 3, o laudo concluiu.` na 8 e `Num. 41234567 - Pág. 2` na 19;
  - pág. 3: `prosa("pc", 18)`, com `Num. 47654321 - Pág. 1` na posição 1 e `Num. 41234567 - Pág. 3` na 19;
  - pág. 4: `prosa("pd", 19)`, com `Num. 41234567 - Pág. 40` na posição 6.
- `Evento 1 - CONTES2.pdf`, 2 páginas: `prosa("qa", 19)` + `Num. 41234567 - Pág. 1` e `prosa("qb", 19)` + `Num. 41234567 - Pág. 2`.

Com isso, a chave `Num. ######## - Pág. #` está na borda de 3 das 4 páginas do primeiro documento (75%), e o H4 a trata como repetida.

`processoDuplicadaPJe()` (teste 14 da spec), com `pag1 = prosa("e", 19)` + `Num. 41234567 - Pág. 1` e `pag2 = prosa("f", 19)` + `Num. 41234567 - Pág. 2`, unidas por `\n`:
- `docTeste{1, "Evento 1 - INIC1.pdf", []string{pag1}}`;
- `docTeste{2, "Evento 2 - PET1.pdf", []string{pag1, pag2}}` (a página 1 vira duplicata pelo H7);
- `docTeste{3, "Evento 3 - DESPADEC1.html", []string{strings.Join(comMiolo(blocoEproc...), "\n") + "\nCódigo verificador: 4000123456"}}` (documento HTML).

- [ ] **Step 1: Escrever os autotestes do medidor**, no mesmo arquivo (rodam com `-tags medir` e sem variável de ambiente):

```go
func TestMedidor_ConfereComProducao(t *testing.T) {
	for _, nivel := range []string{NivelPadrao, NivelMaximo} {
		pags, div, semRegra := medirDocumentos(processoSintetico(6, 12), nivel)
		if len(pags) == 0 || div != 0 || semRegra != 0 {
			t.Errorf("%s: %d páginas, %d divergências, %d linhas sem regra", nivel, len(pags), div, semRegra)
		}
	}
}

func TestMedidor_AtribuiRegras(t *testing.T) {
	ctx := &ctxDocumento{jaVistas: map[string]bool{}}
	linhas := []string{"Primeira frase do texto.", "Página 3", "----", "o", "Segunda frase do texto."}
	_, rem := cleanLinhasMedido(linhas, NivelMaximo, ctx)
	quer := []remocao{
		{Regra: "marcador_pagina", Pos: 1, Linha: "Página 3"},
		{Regra: "H3a_simbolos", Pos: 2, Linha: "----"},
		{Regra: "H3b_letra_solta", Pos: 3, Linha: "o"},
	}
	if !slices.Equal(rem, quer) {
		t.Errorf("got %v, quer %v", rem, quer)
	}
}

func TestMedidor_CacheIdaEVolta(t *testing.T) {
	ev := processoSintetico(2, 3)
	dir := t.TempDir()
	zip := filepath.Join(dir, "falso.zip")
	if err := os.WriteFile(zip, []byte("conteúdo fictício"), 0o600); err != nil {
		t.Fatal(err)
	}
	cache, err := caminhoCache(zip, filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	if err := gravarCache(cache, ev); err != nil {
		t.Fatal(err)
	}
	// Com o cache presente, carregarEventos não chama o pipeline.
	if volta := carregarEventos(t, zip, filepath.Join(dir, "cache")); !reflect.DeepEqual(ev, volta) {
		t.Error("o mapa de eventos não voltou igual do cache")
	}
}

func TestMedidor_RecusaSaidaNoRepositorio(t *testing.T) {
	wd, _ := os.Getwd()
	for _, dir := range []string{wd, ".", filepath.Join("..", "..", "docs")} {
		if saidaForaDoRepositorio(dir) == nil {
			t.Errorf("aceitou gravar em %q, dentro do repositório", dir)
		}
	}
	if err := saidaForaDoRepositorio(t.TempDir()); err != nil {
		t.Errorf("recusou t.TempDir(): %v", err)
	}
}
```

- [ ] **Step 2: Rodar e ver falhar.** `go test -tags medir -run TestMedidor_ ./internal/etl/` → falha de compilação dos símbolos novos; crie os esqueletos e veja as asserções falharem.

- [ ] **Step 3: Implementar** as funções da seção Interfaces e o teste de medição:

`TestMedirHigienizacao(t *testing.T)`:
- `t.Skip` se `EPROCIA_MEDIR_ZIPS` ou `EPROCIA_MEDIR_SAIDA` estiver vazia. `t.Fatal` se `saidaForaDoRepositorio(saida)` der erro.
- Fase em `EPROCIA_MEDIR_FASE`: `base` (padrão) ou `depois`. Grava em `<saida>/<fase>/`; cache em `<saida>/cache/`.
- Fixa `agoraFormatter` numa data constante (restaurada no `t.Cleanup`).
- Os ZIPs (`*.zip` da pasta, ordem alfabética) são chamados `zip01`, `zip02`... em toda saída. Nome de arquivo real nunca sai.
- Por ZIP e por nível (os 4): `GerarSaida(ev, nivel, 0)`; guarda bytes do texto, `Limpeza.BytesAntes`, `Limpeza.BytesDepois`, tokens e número de linhas. Na Padrão e na Máxima, `medirDocumentos`: por regra, linhas e bytes tirados, por origem; junções do H9 na Máxima (pares vizinhos de `cleanedLines` com `juntaLinhas != naoJunta`); divergências e linhas sem regra.
- Grava `<fase>/padrao/zipNN.txt` e `<fase>/maxima/zipNN.txt` (o texto da saída) e `<fase>/contagens.json` (só números e nomes `zipNN`, nenhum texto).
- Na fase `depois`, lê `<saida>/base/`: conta as linhas diferentes entre `base/padrao/zipNN.txt` e `depois/padrao/zipNN.txt` (comparação linha a linha, em ordem) e grava em `contagens.json` `padrao_linhas_diferentes`, `maxima_bytes_depois_base`, `maxima_bytes_depois`, `ganho_bytes`, `ganho_pct` (base da conta: ver "Base do ganho" acima) e `ganho_pct_txt` (sobre o `.txt` inteiro).
- `t.Logf` com o resumo: totais por nível, divergências, linhas sem regra e, na fase `depois`, `padrao_linhas_diferentes` e `ganho_pct`.

- [ ] **Step 4: Rodar e ver passar.**

Run: `go test -tags medir -run 'TestMedidor_|TestMedirHigienizacao' -v ./internal/etl/ > <scratch>/task1.txt 2>&1`
Expected: os quatro `TestMedidor_` com PASS e `TestMedirHigienizacao` com SKIP. Depois, o gate das regras (`go test -race ./internal/etl/...` não compila o arquivo do medidor; o de fixtures, sim).

- [ ] **Step 4b: Soma da Padrão para a Task 9.** Com um teste temporário, sem commit, que chama `t.Log(somaSaida(t, processoPJe(), NivelPadrao))`, anote o valor. Grave-o no relatório da Task 1 numa linha própria: `SOMA_PADRAO_PJE=<64 hex>`. Apague o teste temporário.

- [ ] **Step 5: Commit**

`gofmt -w internal/etl/medir_higienizacao_test.go internal/etl/conferencia_fixtures_test.go`, depois:

```bash
git add internal/etl/medir_higienizacao_test.go internal/etl/conferencia_fixtures_test.go
git commit -F <scratch>/msg-task1.txt   # "test(etl): medidor da higienização com linha de base (build tag medir)"
```

## Checkpoint S1 (sessão principal, não é tarefa de implementador): linha de base

Depois do commit da Task 1, e antes de medir a H11, a sessão principal roda o medidor sobre o código atual, no commit da Task 1 (a produção ainda não mudou ali; pode ser feito mais tarde num worktree desse commit):

```
EPROCIA_MEDIR_ZIPS=<pasta dos 11 ZIPs> EPROCIA_MEDIR_SAIDA=<pasta fora do repo> EPROCIA_MEDIR_FASE=base \
  go test -tags medir -run TestMedirHigienizacao -timeout 0 -v ./internal/etl/
```

Confere: 0 divergências e 0 linhas sem regra na Padrão e na Máxima, e os totais por nível perto dos do relatório de 2026-11-26 (a Máxima perto de 4,75 MB). Com divergências > 0 ou linhas sem regra > 0, a sessão para: o medidor é corrigido (tarefa nova de implementador, com revisão) antes da Task 2. O cache `.gob` criado aqui é o mesmo da fase `depois`.

A sessão anota em `.orquestracao/estado.md` o hash do commit da Task 1 (base do benchmark da Task 11) e o `SOMA_PADRAO_PJE` do relatório da Task 1 (usado na Task 9).

---

### Task 2: Esqueleto de `familiaConferencia` e F1 (código verificador ou CRC)

**Files:**
- Create: `internal/etl/conferencia.go`
- Create: `internal/etl/conferencia_test.go`

**Interfaces:**
- Produces:
  - `const conferenciaMaxBytes = 300`
  - `func familiaConferencia(l string, borda bool) string`, sem estado. Devolve `""` ou um dos ids das Global Constraints.
  - Leitura da linha, nesta ordem (a F6 entra antes, na Task 6):
    1. `len(l) > conferenciaMaxBytes`, `linhaMarcador(l)` ou pré-filtro falso → `""`.
    2. Tira a abertura (prefixo de `-`, `–`, `—`, `|`, `•`, `·`, `*`, `(` e espaços) e o fecho (sufixo de `.`, `,`, `;`, `:`, `-`, `–`, `—`, `|`, `)` e espaços). Vem antes das URLs para que `(https://...)` seja lido como URL.
    3. Cada campo (separado por espaço) que começa por `http://`, `https://` ou `www.` (sem caixa) é uma URL: a sequência final de `.`, `,`, `;`, `:`, `)` sai dela e fica na linha como texto comum, logo depois. A URL é trocada na linha por `\x01` e guardada numa lista, em ordem.
    4. Separa em segmentos por ` - `, ` – `, ` — `, ` | ` e `; `. Segmento vazio → `""`.
    5. Cada segmento casa uma família, devolvendo `(familia string, soBorda bool, ok bool)`. Segmento com `\x01` vai para a F2 (Task 3; nesta task, não casa); os outros tentam F1, F3, F4, F5, nesta ordem. Um segmento que não casa → `""`.
    6. Algum segmento `soBorda` e `!borda` → `""`. Um segmento → a família dele; dois ou mais → `misto`.
  - `func segmentoF1(s string) bool`. Par rótulo-código, sem caixa:
    - rótulo, agrupado dentro do PAR: `(?P<rotulo>c[óo]digo\s(?:verificador|de\s(?:verifica[çc][ãa]o|autenticidade|autentica[çc][ãa]o|valida[çc][ãa]o|confer[êe]ncia)|crc)|crc)`;
    - depois `(?:\s?(?:nº|n\.º|n°|no\.|n\.))?\s?:?\s`;
    - código `[0-9a-z][0-9a-z.\-]{3,127}`.
    - O segmento inteiro é `^PAR(?:(?: e |, )PAR)*$`. Cada código (`FindAllStringSubmatch` do par) precisa de 1 dígito ASCII, ou, com rótulo que contém `crc` (sem caixa), casar `(?i)^[0-9a-f]{4,16}$` (`CRC: ABCDEFAB` casa).

- [ ] **Step 1: Escrever o teste que falha**

```go
var (
	hash64  = strings.Repeat("3f2a", 16)
	hash32U = strings.Repeat("A1B2", 8)
	hash40  = strings.Repeat("0a1b2c3d4e", 4)
	hash128 = strings.Repeat("3f2a", 32)
)

// casoConferencia: família esperada com a linha na borda e no miolo.
type casoConferencia struct{ linha, borda, miolo string }

var casosF1 = []casoConferencia{
	{"Código verificador: 4000123456", "codigo", "codigo"},
	{"Código verificador 4000123456 e código CRC 1A2B3C4D.", "codigo", "codigo"},
	{"CRC: ABCDEFAB", "codigo", "codigo"},
	{"Codigo de autenticação nº 4000123456", "codigo", "codigo"},
	{"Código CRC n.º 1A2B3C4D", "codigo", "codigo"},
	{"Código de validação: AB12-CD34.EF56", "codigo", "codigo"},
	{"Código de verificação: " + hash128, "codigo", "codigo"},
	{"- Código verificador: 4000123456 -", "codigo", "codigo"},
	{"Código verificador", "", ""},
	{"Código CRC", "", ""},
	{"Código verificador: ABCDEFGH", "", ""},
	{"Código verificador: 123", "", ""},
	{"Código verificador: 4000 123456", "", ""},
	{"O código verificador 4000123456 confere.", "", ""},
	{"0001234-56.2026.8.21.0001", "", ""},
	{"Processo 0001234-56.2026.8.21.0001", "", ""},
	{"123.456.789-00", "", ""},
	{"12.345.678/0001-90", "", ""},
	{"R$ 1.234,56", "", ""},
	{"01/02/2026", "", ""},
	{"[assinado: FULANO DE TAL]", "", ""},
	{"[Código verificador: 4000123456]", "", ""},
}

func TestFamiliaConferencia(t *testing.T) {
	for _, c := range slices.Concat(casosF1) {
		if got := familiaConferencia(c.linha, true); got != c.borda {
			t.Errorf("borda %q: got %q, quer %q", c.linha, got, c.borda)
		}
		if got := familiaConferencia(c.linha, false); got != c.miolo {
			t.Errorf("miolo %q: got %q, quer %q", c.linha, got, c.miolo)
		}
	}
}

func TestFamiliaConferencia_Limite(t *testing.T) {
	const par = " e código CRC 1A2B3C4D"
	l := "Código verificador 4000123456"
	for len(l+par) <= conferenciaMaxBytes {
		l += par
	}
	if got := familiaConferencia(l, false); got != "codigo" {
		t.Errorf("%d bytes: got %q, quer codigo", len(l), got)
	}
	if l += par; familiaConferencia(l, false) != "" {
		t.Errorf("%d bytes casou", len(l))
	}
}
```

- [ ] **Step 2: Rodar e ver falhar.** `go test -run 'TestFamiliaConferencia' ./internal/etl/` → asserções falham com o esqueleto devolvendo `""`.
- [ ] **Step 3: Implementar** `familiaConferencia` (passos 1 a 6) e `segmentoF1` em `conferencia.go`.
- [ ] **Step 4: Rodar e ver passar**, depois o gate das regras.
- [ ] **Step 5: `gofmt -w` nos arquivos Go tocados, depois commit** `internal/etl/conferencia.go internal/etl/conferencia_test.go`, mensagem `feat(etl): H11, leitura da linha e família F1 (código verificador)`.

---

### Task 3: F2 (URL de conferência)

**Files:**
- Modify: `internal/etl/conferencia.go`
- Modify: `internal/etl/conferencia_test.go`

**Interfaces:**
- Consumes: o passo 5 de `familiaConferencia` (Task 2).
- Produces (o medidor da Task 10 usa as quatro primeiras):
  - `func normalizarRotulo(s string) string`: `normalizarPalavra` (minúsculas e sem acento), espaços colapsados num só, aparado.
  - `func temRadicalConferencia(url string) bool`: a URL em minúsculas contém `confer`, `autentic`, `valid`, `verific` ou `consultadocumento`.
  - `func rotuloForte(norm string) (forte, longa bool)`. Com `F = (?::| em| em:|, acesse|, acesse o site|, acesse:)?`:
    - curtas: `^(?:para conferir o original|para conferir a autenticidade|para verificar a autenticidade|verifique a autenticidade)( do documento| deste documento)?F$`; `longa` é verdadeiro quando o complemento aparece;
    - longas: `^(?:autenticidade do documento|autenticacao do documento|conferencia do documento|validacao do documento|verificacao do documento)F$`, com `longa` verdadeiro;
    - `autenticidade:` exato: forte, `longa` falso.
  - `func rotuloFracoValido(norm string) bool`. Começa por uma palavra inicial, até o limite de palavra: `para conferir`, `para verificar`, `para validar`, `confira`, `conferencia`, `verifique`, `verificacao`, `valide`, `validacao`, `autenticidade`, `autenticacao`, `consulte`, `acesse`. E, além disso, ou é só essa palavra inicial, ou termina em `:`, ` em`, ` acesse` ou ` site`.
  - `func segmentoF2(prefixo, url string) (familia string, soBorda, ok bool)`. O `prefixo` é o texto antes do `\x01`, aparado; o `\x01` tem de ser o fim do segmento, e só um por segmento. Regras:
    - a URL precisa de ponto no host (o trecho depois de `://`, ou desde `www.`, até `/`, `?` ou `#`);
    - o rótulo tem até 60 runas e nenhum dígito, ou o segmento não casa;
    - sem rótulo: casa só com radical, como `url_radical`, só na borda;
    - rótulo forte e longo: `url`, em qualquer posição;
    - rótulo forte e curto: `url` com radical; sem radical, não casa;
    - rótulo fraco válido: `url_radical` com radical, só na borda; sem radical, não casa;
    - qualquer outro rótulo: não casa.

- [ ] **Step 1: Escrever o teste que falha.** Acrescente `casosF2` e troque o laço para `slices.Concat(casosF1, casosF2)`:

```go
var casosF2 = []casoConferencia{
	{"https://eproc.exemplo.jus.br/eproc/externo_controlador.php?acao=consulta_autenticidade_documentos", "url_radical", ""},
	{"https://exemplo.jus.br/conferencia", "url_radical", ""},
	{"www.exemplo.jus.br/conferencia", "url_radical", ""},
	{"(https://exemplo.jus.br/conferencia).", "url_radical", ""},
	{"https://localhost/conferencia", "", ""},
	{"Acesse: https://exemplo.jus.br/conferencia", "url_radical", ""},
	{"Verifique o original do contrato em: https://exemplo.jus.br/conferencia", "url_radical", ""},
	{"Para conferir o original, acesse https://esaj.exemplo.jus.br/pastadigital/pg/abrirConferenciaDocumento.do", "url", "url"},
	{"Para conferir o original, acesse o site https://esaj.exemplo.jus.br/pastadigital/pg/abrirConferenciaDocumento.do", "url", "url"},
	{"Verifique a autenticidade em: https://validar.exemplo.gov.br", "url", "url"},
	{"Verifique a autenticidade em: https://exemplo.jus.br/conferencia", "url", "url"},
	{"Autenticidade: https://exemplo.jus.br/conferencia", "url", "url"},
	{"Autenticidade: https://exemplo.com/x", "", ""},
	{"Autenticacao do documento: https://exemplo.jus.br/doc.", "url", "url"},
	{"AUTENTICAÇÃO DO DOCUMENTO EM: https://exemplo.com/x", "url", "url"},
	{"Conferência do documento em: https://exemplo.com/x", "url", "url"},
	{"Verifique a autenticidade do documento em: https://exemplo.com/x", "url", "url"},
	{"Para conferir a autenticidade deste documento, acesse: https://exemplo.com/x", "url", "url"},
	{"Confira em https://exemplo.jus.br/conferencia; Código CRC 1A2B3C4D.", "misto", ""},
	{"https://www.planalto.gov.br/ccivil_03/leis/l8078.htm", "", ""},
	{"Acesse: https://www.inss.gov.br", "", ""},
	{"Consulte https://exemplo.jus.br/jurisprudencia", "", ""},
	{"Confira a íntegra da decisão em: https://www.stf.jus.br/noticia", "", ""},
	{"Confira a cópia autenticada da procuração em: https://exemplo.com/x", "", ""},
	{"Verifique o original do contrato em: https://exemplo.com/x", "", ""},
	{"Para validar a tese, confira o acórdão em: https://exemplo.com/x", "", ""},
	{"Verifique a autenticidade da nota fiscal em: https://exemplo.com/x", "", ""},
	{"Para conferir a autenticidade da CNH do autor, acesse: https://exemplo.com/x", "", ""},
	{"Para conferir o original da escritura em: https://exemplo.com/x", "", ""},
	{"Para conferir o original, acesse: https://www.instagram.com/p/AbC123", "", ""},
	{"Verifique o documento em: https://exemplo.com/x", "", ""},
	{"Consulte o documento em: https://drive.google.com/file/d/xyz", "", ""},
	{"Acesse o documento juntado em https://exemplo.com/x", "", ""},
	{"Disponível em: https://www.exemplo.jus.br/noticias/verificacao-de-prazos", "", ""},
	{"O documento pode ser conferido em https://exemplo.jus.br/autenticidade", "", ""},
	{"Conferência do documento 2 em: https://exemplo.com/x", "", ""},
}

func TestFamiliaConferencia_LimiteURL(t *testing.T) {
	base := "Conferência do documento em: https://exemplo.jus.br/conferencia?x="
	l := base + strings.Repeat("a", conferenciaMaxBytes-len(base))
	if got := familiaConferencia(l, false); got != "url" {
		t.Errorf("300 bytes: got %q, quer url", got)
	}
	if got := familiaConferencia(l+"a", true); got != "" {
		t.Errorf("301 bytes: got %q, quer \"\"", got)
	}
}

func TestRotuloForte(t *testing.T) {
	for _, c := range []struct {
		norm          string
		forte, longa  bool
	}{
		{"para conferir o original", true, false},
		{"para conferir o original, acesse o site", true, false},
		{"para conferir o original deste documento, acesse:", true, true},
		{"verificacao do documento em:", true, true},
		{"autenticidade:", true, false},
		{"autenticidade: do documento", false, false},
		{"para conferir o original da escritura em:", false, false},
		{"confira", false, false},
	} {
		if f, l := rotuloForte(c.norm); f != c.forte || l != c.longa {
			t.Errorf("%q: got (%v, %v), quer (%v, %v)", c.norm, f, l, c.forte, c.longa)
		}
	}
}
```

- [ ] **Step 2: Rodar e ver falhar.** `go test -run 'TestFamiliaConferencia|TestRotuloForte' ./internal/etl/`.
- [ ] **Step 3: Implementar** as funções da seção Interfaces e ligar `segmentoF2` no passo 5.
- [ ] **Step 4: Rodar e ver passar**, depois o gate das regras.
- [ ] **Step 5: `gofmt -w` nos arquivos Go tocados, depois commit** `internal/etl/conferencia.go internal/etl/conferencia_test.go`, mensagem `feat(etl): H11, família F2 (URL de conferência)`.

---

### Task 4: F3 ("Página X de Y"), F4 ("Folha N/M") e linha mista

**Files:**
- Modify: `internal/etl/conferencia.go`
- Modify: `internal/etl/conferencia_test.go`

**Interfaces:**
- Produces:
  - `func segmentoF3(s string) bool`: `(?i)^p[áa]g(?:ina|\.)?\s?:?\s?(\d{1,5})\s?(?:de|/|of)\s?(\d{1,5})$`, com 1 ≤ X ≤ Y.
  - `func segmentoF4(s string) (soBorda, ok bool)`: `(?i)^(folhas?|fls?\.?)\s?:?\s?(\d{1,5})\s?(?:/|de)\s?(\d{1,5})$`, com 1 ≤ N ≤ M. Não casa se 1900 ≤ M ≤ 2099 e 1 ≤ N ≤ 12 (competência). `soBorda` vale para `Fl`, `Fl.`, `Fls`, `Fls.` (F4b); `Folha` e `Folhas` (F4a) valem em qualquer posição.

- [ ] **Step 1: Escrever o teste que falha.** Acrescente `casosF34` ao `slices.Concat`:

```go
var casosF34 = []casoConferencia{
	{"- Página 2 de 3 -", "pagina", "pagina"},
	{"Página: 2/3", "pagina", "pagina"},
	{"Pág. 3 of 10.", "pagina", "pagina"},
	{"Página 4 de 3", "", ""},
	{"Página 0 de 3", "", ""},
	{"Folha 5/12", "folha", "folha"},
	{"Folha 5 de 12.", "folha", "folha"},
	{"Folhas: 5/12", "folha", "folha"},
	{"Fls. 5/12", "folha", ""},
	{"Fl 5 de 12", "folha", ""},
	{"Fls. 12/13", "folha", ""},
	{"Folha 03/2026", "", ""},
	{"Fls. 45", "", ""},
	{"Folha 45", "", ""},
	{"Conforme fls. 12, o autor juntou o contrato.", "", ""},
	{"Página 1 de 3 | Código verificador: 4000123456", "misto", "misto"},
	{"Fls. 5/12 - Código verificador: 4000123456", "misto", ""},
	{"Página 1 de 3 | Intime-se", "", ""},
}
```

- [ ] **Step 2: Rodar e ver falhar.** `go test -run TestFamiliaConferencia ./internal/etl/`.
- [ ] **Step 3: Implementar** `segmentoF3` e `segmentoF4` e ligá-las no passo 5.
- [ ] **Step 4: Rodar e ver passar**, depois o gate das regras.
- [ ] **Step 5: `gofmt -w` nos arquivos Go tocados, depois commit** `internal/etl/conferencia.go internal/etl/conferencia_test.go`, mensagem `feat(etl): H11, famílias F3 (página X de Y) e F4 (folha N/M)`.

---

### Task 5: F5 (hash)

**Files:**
- Modify: `internal/etl/conferencia.go`
- Modify: `internal/etl/conferencia_test.go`

**Interfaces:**
- Produces: `func segmentoF5(s string) bool`. Rótulo opcional (sem caixa), seguido de `\s?:?\s`: `hash(?:\s(?:sha-?(?:1|256|512)|md5))?|sha-?(?:1|256|512)|md5|resumo\scriptogr[áa]fico`. Depois, um token hexadecimal de exatamente 32, 40, 64 ou 128 caracteres, todo em minúsculas ou todo em maiúsculas, com pelo menos 1 letra e 1 dígito. Sempre `soBorda`.

- [ ] **Step 1: Escrever o teste que falha.** Acrescente `casosF5` ao `slices.Concat`:

```go
var casosF5 = []casoConferencia{
	{hash64, "hash", ""},
	{"SHA-256: " + hash64, "hash", ""},
	{"Hash SHA-256: " + hash64, "hash", ""},
	{"MD5 " + hash32U, "hash", ""},
	{"SHA1: " + hash40, "hash", ""},
	{"Resumo criptográfico: " + hash128, "hash", ""},
	{hash64[:63], "", ""},
	{"3F" + hash64[2:], "", ""},
	{strings.Repeat("1234", 16), "", ""},
	{strings.Repeat("abcd", 16), "", ""},
	{hash64[:32] + " " + hash64[32:], "", ""},
	{hash64[:63] + "O", "", ""},
	{"Código de verificação: " + hash64, "codigo", "codigo"},
}
```

- [ ] **Step 2: Rodar e ver falhar.**
- [ ] **Step 3: Implementar** `segmentoF5` e ligá-la no passo 5.
- [ ] **Step 4: Rodar e ver passar**, depois o gate das regras.
- [ ] **Step 5: `gofmt -w` nos arquivos Go tocados, depois commit** `internal/etl/conferencia.go internal/etl/conferencia_test.go`, mensagem `feat(etl): H11, família F5 (hash, só na borda)`.

---

### Task 6: F6 (rodapé do PJe) e `saiPorConferencia`

**Files:**
- Modify: `internal/etl/higienizacao.go:19-26` (dois campos em `ctxDocumento`)
- Modify: `internal/etl/conferencia.go`
- Modify: `internal/etl/conferencia_test.go`

**Interfaces:**
- Produces:
  - Em `ctxDocumento`: `pjeVistos map[string]bool`, criado sob demanda como `assinados`; e `paginaDuplicada bool`, que o formatter liga só durante o `cleanLinhas` de uma página duplicada (Task 8). Comentário de cada um em pt-BR, como os vizinhos.
  - `func rodapePJe(l string) (id string, ok bool)`. Regex exata da spec, com caixa: `^Num\.\s?(\d{5,12})\s[-–]\s(?:P[áa]g\.|P[áa]gina)\s?(\d{1,5})\.?$`, com P ≥ 1.
  - Em `familiaConferencia`: depois do passo 1 e antes do passo 2, se `rodapePJe(l)` casa, devolve `pje` em qualquer posição.
  - `func bordaConferencia(pos, n int) bool`: `pos < chancelaJanelaTopo || pos >= n-chancelaJanelaFim`.
  - `func saiPorConferencia(l string, pos, n int, ctx *ctxDocumento) (sai, primeiraPJe bool)`:
    - família `""` → `(false, false)`;
    - família diferente de `pje` → `(true, false)`;
    - `pje` com `ctx == nil` → `(false, false)`;
    - `pje` com id já em `ctx.pjeVistos` → `(true, false)`;
    - `pje` com id novo → `(false, true)`, e grava o id, menos quando `ctx.paginaDuplicada`.

- [ ] **Step 1: Escrever o teste que falha.** Acrescente `casosF6` ao `slices.Concat`:

```go
var casosF6 = []casoConferencia{
	{"Num. 41234567 - Pág. 2", "pje", "pje"},
	{"Num.41234567 – Pág. 3.", "pje", "pje"},
	{"Num. 41234567 - Página 12", "pje", "pje"},
	{"(Num. 41234567 - Pág. 3)", "", ""},
	{"Conforme Num. 41234567 - Pág. 3, o laudo concluiu...", "", ""},
	{"Num. 41234567", "", ""},
	{"Num. 1234 - Pág. 1", "", ""},
	{"NUM. 41234567 - PÁG. 1", "", ""},
	{"Num. 41234567 - Pág. 0", "", ""},
	{"Id. 41234567", "", ""},
	{"Número do documento: 21012712345678900000012345678", "", ""},
	{"Num. 41234567 - Pág. 1 | Código verificador: 4000123456", "", ""},
}

func TestRodapePJe(t *testing.T) {
	if id, ok := rodapePJe("Num.41234567 – Pág. 3."); !ok || id != "41234567" {
		t.Errorf("got (%q, %v)", id, ok)
	}
	if _, ok := rodapePJe("(Num. 41234567 - Pág. 3)"); ok {
		t.Error("casou citação entre parênteses")
	}
}

func TestSaiPorConferencia(t *testing.T) {
	ctx := &ctxDocumento{jaVistas: map[string]bool{}}
	for _, c := range []struct {
		l           string
		pos, n      int
		sai, prim   bool
	}{
		{"Fls. 5/12", 6, 20, false, false},
		{"Fls. 5/12", 18, 20, true, false},
		{"Fls. 5/12", 6, 13, true, false},
		{"Código verificador: 4000123456", 6, 20, true, false},
		{"Intime-se.", 18, 20, false, false},
		{"Num. 41234567 - Pág. 1", 19, 20, false, true},
		{"Num. 41234567 - Pág. 2", 19, 20, true, false},
		{"Num. 41234567 - Pág. 40", 6, 20, true, false},
		{"Num. 47654321 - Pág. 1", 1, 20, false, true},
	} {
		if sai, prim := saiPorConferencia(c.l, c.pos, c.n, ctx); sai != c.sai || prim != c.prim {
			t.Errorf("%q pos %d/%d: got (%v, %v), quer (%v, %v)", c.l, c.pos, c.n, sai, prim, c.sai, c.prim)
		}
	}

	dup := &ctxDocumento{paginaDuplicada: true}
	if sai, prim := saiPorConferencia("Num. 41234567 - Pág. 1", 19, 20, dup); sai || !prim || dup.pjeVistos["41234567"] {
		t.Errorf("duplicada: got (%v, %v), vistos %v", sai, prim, dup.pjeVistos)
	}
	dup.paginaDuplicada = false
	if sai, prim := saiPorConferencia("Num. 41234567 - Pág. 2", 19, 20, dup); sai || !prim {
		t.Errorf("depois da duplicada, a primeira devia ficar: (%v, %v)", sai, prim)
	}

	if sai, prim := saiPorConferencia("Num. 41234567 - Pág. 2", 19, 20, nil); sai || prim {
		t.Errorf("ctx nulo: got (%v, %v)", sai, prim)
	}
	if sai, _ := saiPorConferencia("Código verificador: 4000123456", 6, 20, nil); !sai {
		t.Error("ctx nulo devia continuar tirando F1")
	}
}
```

- [ ] **Step 2: Rodar e ver falhar.** `go test -run 'TestFamiliaConferencia|TestRodapePJe|TestSaiPorConferencia' ./internal/etl/`.
- [ ] **Step 3: Implementar** o que está na seção Interfaces.
- [ ] **Step 4: Rodar e ver passar**, depois o gate das regras. Com isso, `TestFamiliaConferencia` cobre as duas tabelas de exemplos da spec (teste 1 da spec).
- [ ] **Step 5: `gofmt -w` nos arquivos Go tocados, depois commit** `internal/etl/higienizacao.go internal/etl/conferencia.go internal/etl/conferencia_test.go`, mensagem `feat(etl): H11, família F6 (rodapé do PJe) e saiPorConferencia`.

---

### Task 7: H11 no `cleanLinhas` (Máxima), entre o H6 e o H4

**Files:**
- Modify: `internal/etl/formatter.go:198-226` (laço de `cleanLinhas`) e o comentário de `cleanPage` (`formatter.go:157-167`), que passa a citar a H11
- Modify: `internal/etl/conferencia_test.go`

**Interfaces:**
- Consumes: `saiPorConferencia` (Task 6).
- Produces: o comportamento no laço:
  - na cauda do H6 (`formatter.go:209-211`), só com `level == NivelMaximo`, a cauda `c` entra apenas se o `sai` de `saiPorConferencia(c, pos, len(lines), ctx)` for falso; na Padrão, o trecho fica como está;
  - depois da linha `formatter.go:214`, só com `level == NivelMaximo`, `continue` quando o `sai` de `saiPorConferencia(line, pos, len(lines), ctx)` é verdadeiro. Nesta task, `primeiraPJe` é ignorado (a linha segue para o H4); a Task 8 trata dele.
  - Helpers de teste: `prosa` e `pagina20` (Task 1, `conferencia_fixtures_test.go`).

- [ ] **Step 1: Escrever os testes que falham** (testes 2, 4 a 9, 10, 11 e 15 da spec):

```go
func maxima(pag string) string {
	return cleanPage(pag, NivelMaximo, &ctxDocumento{jaVistas: map[string]bool{}})
}

// Teste 2 da spec.
func TestMaxima_TiraCodigoConferencia(t *testing.T) {
	antes, depois := prosa("a", 5), prosa("b", 8)
	pag := slices.Concat(antes, []string{"Código verificador: 4000123456",
		"Conferência do documento em: https://exemplo.com/x", "- Página 2 de 3 -", "Folha 5/12"}, depois)
	if got, quer := maxima(strings.Join(pag, "\n")), strings.Join(slices.Concat(antes, depois), "\n"); got != quer {
		t.Errorf("got %q, quer %q", got, quer)
	}
	saem := []string{
		"Autenticidade do documento: https://exemplo.com/x",
		"AUTENTICAÇÃO DO DOCUMENTO EM: https://exemplo.com/x",
		"Conferencia do documento em https://exemplo.com/x",
		"Validação do documento, acesse: https://exemplo.com/x",
		"Verificacao do documento: https://exemplo.com/x",
		"Para conferir o original do documento, acesse o site https://exemplo.com/x",
		"Para conferir o original deste documento: https://exemplo.com/x",
		"PARA CONFERIR A AUTENTICIDADE DO DOCUMENTO, ACESSE https://exemplo.com/x",
		"Para conferir a autenticidade deste documento, acesse: https://exemplo.com/x",
		"Para verificar a autenticidade do documento em: https://exemplo.com/x",
		"Para verificar a autenticidade deste documento https://exemplo.com/x",
		"Verifique a autenticidade do documento em: https://exemplo.com/x",
		"VERIFIQUE A AUTENTICIDADE DESTE DOCUMENTO: https://exemplo.com/x",
		"Para conferir o original, acesse o site https://exemplo.jus.br/conferencia",
		"Para conferir a autenticidade: https://exemplo.jus.br/conferencia",
		"Para verificar a autenticidade em https://exemplo.jus.br/conferencia",
		"Verifique a autenticidade, acesse: https://exemplo.jus.br/conferencia",
		"Autenticidade: https://exemplo.jus.br/conferencia",
		"Para conferir o original, acesse o site https://esaj.exemplo.jus.br/pastadigital/pg/abrirConferenciaDocumento.do",
	}
	ficam := []string{
		"Para conferir o original, acesse o site https://exemplo.com/x",
		"Para conferir a autenticidade: https://exemplo.com/x",
		"Para verificar a autenticidade em https://exemplo.com/x",
		"Verifique a autenticidade, acesse: https://exemplo.com/x",
		"Autenticidade: https://exemplo.com/x",
	}
	for _, l := range saem {
		if got := maxima(pagina20(l, 6)); strings.Contains(got, l) {
			t.Errorf("miolo: %q devia sair", l)
		}
	}
	for _, l := range ficam {
		if got := maxima(pagina20(l, 6)); !strings.Contains(got, l) {
			t.Errorf("miolo: %q devia ficar", l)
		}
	}
}

// Teste 4 da spec.
func TestMaxima_SoNaBorda(t *testing.T) {
	for _, l := range []string{
		hash64, "Fls. 5/12", "https://exemplo.jus.br/conferencia",
		"Acesse: https://exemplo.jus.br/conferencia",
		"Verifique o original do contrato em: https://exemplo.jus.br/conferencia",
	} {
		if got := maxima(pagina20(l, 6)); !strings.Contains(got, l) {
			t.Errorf("linha 7: %q devia ficar", l)
		}
		if got := maxima(pagina20(l, 18)); strings.Contains(got, l) {
			t.Errorf("penúltima: %q devia sair", l)
		}
	}
	forte := "Verifique a autenticidade em: https://exemplo.jus.br/conferencia"
	if got := maxima(pagina20(forte, 6)); strings.Contains(got, forte) {
		t.Errorf("rótulo forte devia sair na linha 7: %q", got)
	}
	pag := slices.Concat(prosa("a", 5), []string{"Disponível em:", "https://exemplo.jus.br/conferencia"}, prosa("b", 13))
	if got := maxima(strings.Join(pag, "\n")); !strings.Contains(got, "Disponível em:") || !strings.Contains(got, "https://exemplo.jus.br/conferencia") {
		t.Errorf("citação quebrada perdeu linha: %q", got)
	}
}

// Teste 5 da spec.
func TestMaxima_ConferenciaFalsoPositivo(t *testing.T) {
	for _, l := range []string{
		"0001234-56.2026.8.21.0001", "123.456.789-00", "12.345.678/0001-90", "R$ 1.234,56", "01/02/2026",
		"Folha 03/2026", "Conforme fls. 12, o autor juntou o contrato.", "Fls. 45",
		"https://www.planalto.gov.br/ccivil_03/leis/l8078.htm",
		"Disponível em: https://www.exemplo.jus.br/noticias/verificacao-de-prazos",
		"Confira a íntegra da decisão em: https://www.stf.jus.br/noticia",
		"Confira a cópia autenticada da procuração em: https://exemplo.com/x",
		"Verifique o original do contrato em: https://exemplo.com/x",
		"Verifique o documento em: https://exemplo.com/x",
		"Consulte o documento em: https://drive.google.com/file/d/xyz",
		"Acesse o documento juntado em https://exemplo.com/x",
		"Para validar a tese, confira o acórdão em: https://exemplo.com/x",
		"Verifique a autenticidade da nota fiscal em: https://exemplo.com/x",
		"Para conferir a autenticidade da CNH do autor, acesse: https://exemplo.com/x",
		"Para conferir o original da escritura em: https://exemplo.com/x",
		"Para conferir o original, acesse: https://www.instagram.com/p/AbC123",
		"(Num. 41234567 - Pág. 3)", "Conforme Num. 41234567 - Pág. 3, o laudo concluiu.",
		"Num. 41234567", "Num. 1234 - Pág. 1", "NUM. 41234567 - PÁG. 1", "Id. 41234567",
		"Número do documento: 21012712345678900000012345678",
	} {
		for _, pos := range []int{6, 18} {
			if got := maxima(pagina20(l, pos)); !strings.Contains(got, l) {
				t.Errorf("pos %d: %q sumiu", pos, l)
			}
		}
	}
}

// Teste 6 da spec.
func TestMaxima_ConferenciaNaoTocaMarcador(t *testing.T) {
	for _, l := range []string{"[assinado: FULANO DE TAL]", "[conteúdo idêntico a: evento 1, INIC1, pág. 2]"} {
		if got := maxima(pagina20(l, 18)); !strings.Contains(got, l) {
			t.Errorf("%q sumiu", l)
		}
	}
}

// Teste 7 da spec.
func TestMaxima_ConferenciaDepoisDaChancela(t *testing.T) {
	pag := strings.Join(comMiolo(append(slices.Clone(blocoEproc[:5]), "https://exemplo.jus.br/conferencia")...), "\n")
	if got, quer := maxima(pag), strings.Join(comMiolo("[assinado: FULANO DE TAL, Juiz de Direito]"), "\n"); got != quer {
		t.Errorf("linha de baixo: got %q, quer %q", got, quer)
	}
	chancela := "Documento eletrônico assinado por FULANO DE TAL, Juiz de Direito, na forma do artigo 1º, inciso III, da Lei 11.419, código CRC 1A2B3C4D."
	for _, c := range []struct{ cauda, maxima, padrao string }{
		{"https://exemplo.jus.br/autenticidade", "", "\nhttps://exemplo.jus.br/autenticidade"},
		{"Intime-se.", "\nIntime-se.", "\nIntime-se."},
	} {
		pag := strings.Join(comMiolo(chancela+" "+c.cauda), "\n")
		base := strings.Join(comMiolo("[assinado: FULANO DE TAL, Juiz de Direito]"), "\n")
		if got := maxima(pag); got != base+c.maxima {
			t.Errorf("Máxima, cauda %q: got %q", c.cauda, got)
		}
		if got := cleanPage(pag, NivelPadrao, &ctxDocumento{jaVistas: map[string]bool{}}); got != base+c.padrao {
			t.Errorf("Padrão, cauda %q: got %q", c.cauda, got)
		}
	}
}

// Teste 8 da spec.
func TestMaxima_ConferenciaJuntaParagrafo(t *testing.T) {
	pag := "O autor requereu a juntada do documento anexo ao processo e\nCódigo verificador: 4000123456\npediu a intimação da parte contrária."
	if got, quer := maxima(pag), "O autor requereu a juntada do documento anexo ao processo e pediu a intimação da parte contrária."; got != quer {
		t.Errorf("got %q, quer %q", got, quer)
	}
}

// Teste 9 da spec.
func TestMaxima_ConferenciaLinhaLonga(t *testing.T) {
	base := "Conferência do documento em: https://exemplo.jus.br/conferencia?x="
	l := base + strings.Repeat("a", conferenciaMaxBytes+1-len(base))
	if got := maxima(pagina20(l, 18)); !strings.Contains(got, l) {
		t.Error("linha de 301 bytes sumiu")
	}
}

// Review Focus 5.
func TestMaxima_ConferenciaEspacosIrregulares(t *testing.T) {
	if got := maxima(pagina20("Código\u00a0verificador:\t4000123456", 6)); strings.Contains(got, "4000123456") {
		t.Errorf("código com NBSP e tab ficou: %q", got)
	}
}

// Teste 15 da spec.
func TestMaxima_RodapePJeSemCtx(t *testing.T) {
	pag := strings.Join([]string{"Frase do conteúdo.", "Código verificador: 4000123456", "Num. 41234567 - Pág. 2"}, "\n")
	got := cleanPage(pag, NivelMaximo, nil)
	if !strings.Contains(got, "Num. 41234567 - Pág. 2") || strings.Contains(got, "4000123456") {
		t.Errorf("got %q", got)
	}
}

// Teste 10 da spec.
func TestGerarSaida_ConferenciaReduzLimpeza(t *testing.T) {
	a := docPadrao(
		"Primeira frase da página um do processo fictício.\nCódigo verificador: 4000123456\nSegunda frase da página um, sem repetição.\nFolha 1/2",
		"Primeira frase da página dois do processo fictício.\nCódigo verificador: 4000123456\nSegunda frase da página dois, sem repetição.\nFolha 2/2")
	b := docPadrao(
		"Primeira frase da página um do processo fictício.\nSegunda frase da página um, sem repetição.",
		"Primeira frase da página dois do processo fictício.\nSegunda frase da página dois, sem repetição.")
	sa, sb := GerarSaida(a, NivelMaximo, 0).Limpeza, GerarSaida(b, NivelMaximo, 0).Limpeza
	if sa.BytesDepois != 198 || sb.BytesDepois != 198 {
		t.Errorf("BytesDepois: A %d, B %d, quer 198", sa.BytesDepois, sb.BytesDepois)
	}
	if d := sa.BytesAntes - sb.BytesAntes; d != 84 {
		t.Errorf("BytesAntes de A excede o de B em %d, quer 84", d)
	}
	if pa, pb := GerarSaida(a, NivelPadrao, 0).Limpeza, GerarSaida(b, NivelPadrao, 0).Limpeza; pa.BytesDepois <= pb.BytesDepois {
		t.Errorf("Padrão: A %d não é maior que B %d", pa.BytesDepois, pb.BytesDepois)
	}
}

// Teste 11 da spec.
func TestMaxima_PaginaSoDeCodigos(t *testing.T) {
	saida, _ := GenerateConsolidatedOutput(docPadrao(
		"Frase única do conteúdo da peça fictícia.",
		"Código verificador: 4000123456\nFolha 2/2"), NivelMaximo)
	if !strings.Contains(saida, `<pag n="1">`) || strings.Contains(saida, `<pag n="2">`) {
		t.Errorf("a página só com códigos não devia emitir <pag>:\n%s", saida)
	}
}
```

(198 = 97 + 101 bytes das duas páginas de B; 84 = 2 × 31 bytes de `Código verificador: 4000123456` + 2 × 9 bytes de `Folha N/2` + 4 quebras de linha.)

- [ ] **Step 2: Rodar e ver falhar.** `go test -run 'TestMaxima_|TestGerarSaida_Conferencia' ./internal/etl/`. Os testes de "fica" (5, 6, 9 e 15 em parte) já passam; os de "sai" falham.
- [ ] **Step 3: Implementar** as duas mudanças no laço (seção Interfaces).
- [ ] **Step 4: Rodar e ver passar**, depois o gate das regras (com `TestGenerateConsolidatedOutput_SaidaFixada` intacto).
- [ ] **Step 5: `gofmt -w` nos arquivos Go tocados, depois commit** `internal/etl/formatter.go internal/etl/conferencia_test.go`, mensagem `feat(etl): H11 na Máxima, depois do H6 e antes do H4`.

---

### Task 8: F6, primeira ocorrência fora do H4 e página duplicada

**Files:**
- Modify: `internal/etl/formatter.go` (laço de `cleanLinhas`; `GerarSaida`, `formatter.go:629-634`)
- Modify: `internal/etl/conferencia_test.go`

**Interfaces:**
- Consumes: `saiPorConferencia`, `ctxDocumento.paginaDuplicada` (Task 6).
- Produces:
  - em `cleanLinhas`, com `primeiraPJe` verdadeiro, a linha entra em `cleanedLines` e o laço segue (`continue`), sem a consulta ao H4 e sem gravar a chave em `jaVistas`;
  - em `GerarSaida`, antes do `cleanLinhas` da página: `_, ctx.paginaDuplicada = h7.paginas[chavePagina{num, d.index, p.index}]`; depois da chamada, `ctx.paginaDuplicada = false`;
  - Consome de `conferencia_fixtures_test.go` (Task 1): `processoPJe`, `processoDuplicadaPJe`, `docN`.

- [ ] **Step 1: Escrever os testes que falham** (testes 12 e 14 da spec):

```go
// Teste 12 da spec.
func TestMaxima_RodapePJe(t *testing.T) {
	saida, _ := GenerateConsolidatedOutput(processoPJe(), NivelMaximo)
	d1 := docN(t, saida, 1)
	for n, c := range map[int]struct{ ficam, saem []string }{
		1: {ficam: []string{"Num. 41234567 - Pág. 1"}},
		2: {ficam: []string{"(Num. 41234567 - Pág. 3)", "Conforme Num. 41234567 - Pág. 3, o laudo concluiu."}, saem: []string{"Num. 41234567 - Pág. 2"}},
		3: {ficam: []string{"Num. 47654321 - Pág. 1"}, saem: []string{"\nNum. 41234567 - Pág. 3"}},
		4: {saem: []string{"Num. 41234567 - Pág. 40"}},
	} {
		p := pagina(t, d1, n)
		for _, l := range c.ficam {
			if !strings.Contains(p, l) {
				t.Errorf("pág. %d: falta %q", n, l)
			}
		}
		for _, l := range c.saem {
			if strings.Contains(p, l) {
				t.Errorf("pág. %d: %q devia sair", n, l)
			}
		}
	}
	d2 := docN(t, saida, 2)
	if !strings.Contains(pagina(t, d2, 1), "Num. 41234567 - Pág. 1") || strings.Contains(pagina(t, d2, 2), "Num. 41234567 - Pág. 2") {
		t.Errorf("segundo documento: a primeira ocorrência devia ficar e a segunda sair:\n%s", d2)
	}
}

// Teste 14 da spec.
func TestMaxima_RodapePJeNaoContaDuplicada(t *testing.T) {
	saida, _ := GenerateConsolidatedOutput(processoDuplicadaPJe(), NivelMaximo)
	if !strings.Contains(pagina(t, saida, 1), "[conteúdo idêntico a:") {
		t.Fatalf("a página 1 do evento 2 devia ser duplicata:\n%s", saida)
	}
	if !strings.Contains(pagina(t, saida, 2), "Num. 41234567 - Pág. 2") {
		t.Errorf("o rodapé da página 2 do evento 2 sumiu:\n%s", saida)
	}
}
```

(`pagina(t, saida, 1)` acha a página do evento 2, porque o documento do evento 1 tem uma página e sai sem `<pag>`.)

- [ ] **Step 2: Rodar e ver falhar.** `go test -run 'TestMaxima_RodapePJe' ./internal/etl/`. No 12, a linha `Num. 47654321 - Pág. 1` sai pelo H4; no 14, o rodapé da página 2 sai.
- [ ] **Step 3: Implementar** as duas mudanças da seção Interfaces.
- [ ] **Step 4: Rodar e ver passar**, depois o gate das regras.
- [ ] **Step 5: `gofmt -w` nos arquivos Go tocados, depois commit** `internal/etl/formatter.go internal/etl/conferencia_test.go`, mensagem `feat(etl): H11, primeira ocorrência da F6 fora do H4 e da página duplicada`.

---

### Task 9: Não-regressão da Padrão e documentos

**Files:**
- Modify: `internal/etl/conferencia_test.go`
- Modify: `README.md:56` e `README.md:233`
- Modify: `docs/superpowers/specs/2026-11-08-higienizacao-design.md` (seção `### Máxima (aggressive)`, linha 113)

**Interfaces:**
- Consumes: `processoPJe`, `prosa`, `docN`, `somaSaida` (Task 1) e `pagina` (`formatter_test.go:543`).
- O valor `SOMA_PADRAO_PJE` vem do relatório da Task 1 (`.orquestracao/verificador/relatorio-task1.txt`); o despacho da Task 9 o repete.

- [ ] **Step 1: Escrever as guardas de regressão** (testes 3 e 13 da spec):

```go
// Teste 3 da spec: guarda de regressão.
func TestPadrao_NaoTiraCodigoConferencia(t *testing.T) {
	antes, depois := prosa("a", 5), prosa("b", 8)
	codigos := []string{"Código verificador: 4000123456", "Conferência do documento em: https://exemplo.com/x",
		"- Página 2 de 3 -", "Folha 5/12", "Num. 41234567 - Pág. 2", hash64}
	pag := slices.Concat(antes, codigos, []string{"Página 2 de 3"}, depois)
	quer := strings.Join(slices.Concat(antes, codigos, depois), "\n")
	if got := cleanPage(strings.Join(pag, "\n"), NivelPadrao, &ctxDocumento{jaVistas: map[string]bool{}}); got != quer {
		t.Errorf("got %q, quer %q", got, quer)
	}
}

// Teste 13 da spec: guarda de regressão.
func TestPadrao_RodapePJeComoHoje(t *testing.T) {
	// Soma calculada no commit da Task 1, antes de qualquer mudança da H11.
	const quer = "<SOMA_PADRAO_PJE do relatório da Task 1>"
	if got := somaSaida(t, processoPJe(), NivelPadrao); got != quer {
		t.Errorf("a saída Padrão de processoPJe mudou: soma %s, quer %s", got, quer)
	}
	saida, _ := GenerateConsolidatedOutput(processoPJe(), NivelPadrao)
	d1 := docN(t, saida, 1)
	for n, c := range map[int]struct{ ficam, saem []string }{
		1: {ficam: []string{"Num. 41234567 - Pág. 1"}},
		2: {saem: []string{"Num. 41234567 - Pág. 2"}},
		3: {saem: []string{"Num. 47654321 - Pág. 1", "\nNum. 41234567 - Pág. 3"}},
		4: {ficam: []string{"Num. 41234567 - Pág. 40"}},
	} {
		p := pagina(t, d1, n)
		for _, l := range c.ficam {
			if !strings.Contains(p, l) {
				t.Errorf("pág. %d: falta %q", n, l)
			}
		}
		for _, l := range c.saem {
			if strings.Contains(p, l) {
				t.Errorf("pág. %d: %q devia sair pelo H4", n, l)
			}
		}
	}
}
```

- [ ] **Step 2: Provar as guardas.** As duas passam já. Numa cópia local sem commit, troque `level == NivelMaximo` por `level != NivelNenhum` na condição da H11 do laço (Task 7) e veja as duas falharem; desfaça. Registre no relatório.
- [ ] **Step 3: Documentos.**
  - `README.md:56`: "O Máxima também tira ruído de OCR e junta parágrafos quebrados." passa a "O Máxima também tira ruído de OCR e códigos de conferência, e junta parágrafos quebrados."
  - `README.md:233`: "Máxima acrescenta a limpeza de ruído de OCR e junta parágrafos." passa a "Máxima acrescenta a limpeza de ruído de OCR e de códigos de conferência, e junta parágrafos."
  - Spec de 2026-11-08, no fim da seção Máxima, um parágrafo: "A Máxima também tira a linha que é só um código de conferência (H11: código verificador, URL de conferência, "Página X de Y", "Folha N/M", hash e rodapé do PJe). Regras e exemplos em `2026-12-01-higienizacao-verificador-design.md`."
- [ ] **Step 4: Gate das regras.**
- [ ] **Step 5: `gofmt -w internal/etl/conferencia_test.go`, depois commit** `internal/etl/conferencia_test.go README.md docs/superpowers/specs/2026-11-08-higienizacao-design.md`, mensagem `test(etl): guardas da Padrão para a H11; README e spec da higienização`.

---

### Task 10: Medidor, métricas da H11

**Files:**
- Modify: `internal/etl/medir_higienizacao_test.go`

**Interfaces:**
- Consumes: `familiaConferencia`, `saiPorConferencia`, `bordaConferencia`, `rodapePJe`, `normalizarRotulo`, `temRadicalConferencia`, `rotuloForte`, `rotuloFracoValido` (Tasks 2 a 6); `cleanLinhasMedido`, `medirDocumentos` (Task 1).
- Produces:
  - `cleanLinhasMedido` com a regra `H11_conferencia`, no mesmo lugar e com a mesma lógica da produção (linha e cauda, primeira ocorrência da F6 fora do H4). A `remocao` ganha `Familia string` e `Borda bool`.
  - `medirDocumentos` liga `ctx.paginaDuplicada` como `GerarSaida` (Task 8).
  - `func sinaisConteudo(l string) []string`: cada sinal presente entre `cnj` (`\d{7}-?\d{2}\.?\d{4}\.?\d\.?\d{2}\.?\d{4}`), `cpf_cnpj` (`\d{3}\.\d{3}\.\d{3}-\d{2}|\d{2}\.\d{3}\.\d{3}/\d{4}-\d{2}`), `valor` (`R\$\s?\d`), `data` (`\b\d{1,2}/\d{1,2}/\d{2,4}\b`), `frase6` (6 ou mais campos com letra) e `nome_proprio` (`\p{Lu}\p{Ll}+ \p{Lu}\p{Ll}+` fora do começo da linha).
  - `func detectorAntigo(l string) bool` (reconstrução; Q1, opção a). A linha tem um destes, sem caixa:
    - `c[óo]digo\s+(?:verificador|crc|de\s+(?:verifica|autentic|valida|confer))` ou `\bcrc\b`;
    - token hexadecimal de 32 a 128 caracteres;
    - URL com radical;
    - `p[áa]g(?:ina|\.)?\s*\d+\s*(?:de|/)\s*\d+`;
    - `\bfl(?:s|ha|has)?\.?\s*\d+`.
  - `func motivoQuaseCaso(l string, borda bool) string`, para a linha que o `detectorAntigo` pega e a H11 deixa, no primeiro motivo que couber, em ordem:
    - `longa` (mais de 120 runas);
    - `fora_da_borda` (`!borda` e `familiaConferencia(l, true) != ""`);
    - `competencia`: a linha, sem o fecho (`strings.TrimRight(l, ".,;: ")`), casa `(?i)^(?:folhas?|fls?\.?)\s?:?\s?(\d{1,2})\s?(?:/|de)\s?((?:19|20)\d{2})$` com 1 ≤ N ≤ 12;
    - `fls_sem_total`: a linha, sem o fecho, casa `(?i)^(?:folhas?|fls?\.?)\s?:?\s?\d{1,5}$`;
    - `hash_fora_da_lista`: algum campo da linha casa `^[0-9A-Fa-f]{16,160}$`, com pelo menos 1 letra e 1 dígito;
    - `url_sem_radical`: algum campo começa por `http://`, `https://` ou `www.`, o texto antes do primeiro desses campos é vazio e `!temRadicalConferencia(url)`;
    - `rotulo_fraco`: há URL, e o texto antes dela, por `normalizarRotulo`, é não vazio, `rotuloFracoValido` e não `rotuloForte`;
    - `rotulo_fora_da_lista`: há URL, e o texto antes dela, normalizado, é não vazio, não `rotuloFracoValido` e não `rotuloForte`;
    - `palavra_fora_do_rotulo`: o resto.

Métricas novas em `contagens.json` (só números), na Máxima, conforme a seção "Métricas" da spec:
- linhas, bytes e tokens tirados pela H11, e o % dos bytes da Máxima da base;
- por família (com `url` e `url_radical` à parte), por posição (`borda`, `miolo`) e por origem;
- sobreposição com o H4 por família, com uma cópia de `jaVistas` por documento que evolui como se a H11 não existisse (a linha conta quando a chave está em `ctx.repetidas`, a linha está na janela de `edgeLineCount` e a chave já está na cópia);
- F6:
  - rodapés que ficaram como primeira ocorrência, e quantos o H4 tiraria sem a proteção;
  - tirados na borda e no miolo;
  - documentos com rodapé;
  - ids de rodapé citados em outro documento do mesmo ZIP (`(?:Id\.|Num\.)\s?<id>`);
- linhas tiradas com sinal de conteúdo, por sinal;
- páginas que a H11 esvaziou, e documentos que ficaram sem página com texto por causa dela;
- junções novas do H9 (vizinhos da linha tirada com `juntaLinhas != naoJunta`);
- quase-casos por motivo.

Arquivos locais (fora do `contagens.json`, nunca em commit), na pasta da fase:
- `rotulos-fracos.json`: rótulo normalizado e contagem;
- `amostra.jsonl`, com semente fixa 20261201. Cada registro traz `zip`, `familia`, `posicao`, `origem`, `sinais`, `motivo`, `linha`, `anterior` e `seguinte`. Entram:
  - todas as tiradas com sinal (fora `nome_proprio`);
  - todas as `url` tiradas no miolo;
  - até 30 sem sinal por família (`url` e `url_radical` à parte; `pje` com 30 da borda e 30 do miolo);
  - até 20 quase-casos por motivo.

- [ ] **Step 1: Escrever os autotestes que falham**

```go
func TestMedidor_H11ConfereComProducao(t *testing.T) {
	for nome, ev := range map[string]map[string]any{"duplicada": processoDuplicadaPJe(), "pje": processoPJe()} {
		for _, nivel := range []string{NivelPadrao, NivelMaximo} {
			if _, div, semRegra := medirDocumentos(ev, nivel); div != 0 || semRegra != 0 {
				t.Errorf("%s, %s: %d divergências, %d linhas sem regra", nome, nivel, div, semRegra)
			}
		}
	}
	pags, _, _ := medirDocumentos(processoPJe(), NivelMaximo)
	n := 0
	for _, p := range pags {
		for _, r := range p.Remocoes {
			if r.Regra == "H11_conferencia" && r.Familia == "pje" {
				n++
			}
		}
	}
	if n != 4 { // págs. 2, 3 e 4 do primeiro documento e pág. 2 do segundo
		t.Errorf("H11 pje tirou %d linhas, quer 4", n)
	}
}

func TestMedidor_MotivoQuaseCaso(t *testing.T) {
	for _, c := range []struct {
		l      string
		borda  bool
		motivo string
	}{
		{"Fls. 5/12", false, "fora_da_borda"},
		{"Folha 03/2026", true, "competencia"},
		{"Fls. 45", true, "fls_sem_total"},
		{hash64[:63], true, "hash_fora_da_lista"},
		{"Verifique o original do contrato em: https://exemplo.com/x", true, "rotulo_fraco"},
		{"Disponível em: https://exemplo.jus.br/conferencia", true, "rotulo_fora_da_lista"},
		{"O código verificador 4000123456 confere.", true, "palavra_fora_do_rotulo"},
	} {
		if got := motivoQuaseCaso(c.l, c.borda); got != c.motivo {
			t.Errorf("%q: got %q, quer %q", c.l, got, c.motivo)
		}
	}
}
```

- [ ] **Step 2: Rodar e ver falhar.** `go test -tags medir -run TestMedidor_ ./internal/etl/`. `TestMedidor_H11ConfereComProducao` falha por divergência (o medidor ainda não tem a H11); o `processoSintetico` não tem linha que a H11 pegue, então `TestMedidor_ConfereComProducao` segue passando.
- [ ] **Step 3: Implementar** o que está na seção Interfaces.
- [ ] **Step 4: Rodar e ver passar.** `go test -tags medir -run 'TestMedidor_|TestMedirHigienizacao' -v ./internal/etl/`: todos os `TestMedidor_` com PASS e `TestMedirHigienizacao` com SKIP. Depois, o gate das regras.
- [ ] **Step 5: `gofmt -w` nos arquivos Go tocados, depois commit** `internal/etl/medir_higienizacao_test.go`, mensagem `test(etl): medidor da H11 (famílias, sobreposição com o H4, quase-casos e amostra)`.

---

### Task 11: Benchmark e gate final

**Files:**
- Nenhum arquivo de produção. Se o benchmark reprovar, pare e responda `DONE_WITH_CONCERNS` com a tabela; não otimize sem nova tarefa.

- [ ] **Step 1: Binários de teste, antes e depois.** O commit-base é o da Task 1, que a sessão anota no Checkpoint S1 e repete no despacho desta tarefa (a produção não muda até a Task 2). Sem esse hash no despacho, responda `NEEDS_CONTEXT`.
  - `git -C <worktree> switch --detach <base>`, depois `go test -c -o <scratch>/base.test.exe ./internal/etl`.
  - `git -C <worktree> switch specs/codigo-verificador`, depois `go test -c -o <scratch>/novo.test.exe ./internal/etl`.
- [ ] **Step 2: Rodar alternado.** Com o diretório de trabalho em `internal/etl`, 10 rodadas de cada binário, uma de cada por vez, cada uma com `-test.run '^$' -test.bench 'BenchmarkGenerateConsolidatedOutput' -test.benchmem -test.count=1`. A saída do base vai para `<scratch>/antes.txt` e a do novo para `<scratch>/depois.txt`.
- [ ] **Step 3: Comparar.** `go tool benchstat <scratch>/antes.txt <scratch>/depois.txt`. Passa se `BenchmarkGenerateConsolidatedOutput/aggressive` não piora mais que 5% em `sec/op` (ou p ≥ 0,05), e se `standard` não muda além do ruído. Cole a tabela no relatório.
- [ ] **Step 4: Gate completo.** Em `frontend`: `npm ci` e `npm run build`. Depois `pwsh scripts/build/gate.ps1`, com a saída em arquivo. Por último, `go test -tags medir -run TestMedidor_ ./internal/etl/`.
- [ ] **Step 5: Sem commit**, salvo ajuste de CRLF do `wails build` (reverter, ver as regras). O relatório traz a tabela do benchstat e o fim do gate.

## Checkpoint S2 (sessão principal): medição e critério de aceite

Depois da Task 11, na branch com a H11 e antes de qualquer merge:

1. Rodar o medidor com `EPROCIA_MEDIR_FASE=depois`, mesma `EPROCIA_MEDIR_ZIPS`, mesma `EPROCIA_MEDIR_SAIDA` (com o cache e a `base/` do Checkpoint S1).
2. Conferir os critérios da spec ("Critério de aceite"):
   1. 0 divergências, 0 linhas sem regra e `padrao_linhas_diferentes` = 0. Qualquer divergência ou linha sem regra reprova;
   2. 0 linhas de conteúdo na leitura da `amostra.jsonl`: todas as com sinal, todas as `url` do miolo e a amostra sem sinal;
   3. `ganho_pct` ≥ 0,5;
   4. benchmark da Task 11 aprovado.
3. Se o critério 3 falhar: a H11 **não entra** (a3). A branch fica sem merge, e o resultado vai ao relatório.
4. Se uma linha de conteúdo aparecer na amostra, a família dela cai. Abre-se uma tarefa nova de implementador para ajustar o padrão ou tirar a família, com revisão, e mede-se de novo.
5. O resultado (só contagens, taxas e descrições de categoria) vira um adendo a `docs/revisao/2026-11-26-precisao-higienizacao.md`, escrito por um subagente a partir do `contagens.json`.
