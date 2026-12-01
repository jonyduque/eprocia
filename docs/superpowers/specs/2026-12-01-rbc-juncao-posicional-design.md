# RBc: junção posicional conservadora do OCR com o texto nativo

Data: 2026-12-01. Base lida: `main` em `d602cfa` (worktree `.worktrees/rbc`, branch `specs/rbc`). Só spec: sem plano e sem código de produção.

Decisões do dono que esta spec segue:

- 2026-11-22: a R100m (presença por contagem com consumo) é a regra atual, porque não perde nenhuma palavra nativa. A RBc não pode perder palavra nativa que a R100m preserva. Sem posição válida, a RBc cai na R100m.
- 2026-11-27: "RBc aprovada para spec/plano com txt+tsv por `-c` numa execução do tesseract, revisão sem contexto".

Pontos marcados **"a confirmar"** seguem a opção recomendada e estão na seção 10 como pergunta ao dono.

## 1. Problema

Na junção (páginas que vão ao OCR por `motivoImagemDescoberta`, `pdf_regras.go:25`), a R100m (`juntarOCRComNativo`, `pdf_juncao.go:160`) mantém o OCR inteiro e só insere a linha nativa que o OCR não trouxe por inteiro. A linha nativa ausente entra, mas a leitura errada do OCR para a mesma linha fica junto. Exemplo: o rodapé nativo diz `assinado em 05/11/2025`, o OCR leu `assinado em 06/11/2025`. A ficha `05` falta no OCR, então a linha nativa entra, e a saída traz as duas versões, uma delas com a data errada.

Na medição de 2026-11-22 (117 páginas, 9 ZIPs; `docs/superpowers/plans/2026-11-22-juncao-r100m.md:13-29`), a RBc daquela época cortou as palavras repetidas de 1.287 para 817 e os bytes em 4,7% contra a R100m, sem perder palavra nativa e sem perder palavra do OCR sem equivalente nativo. Das 379 fichas com dígito que ela tirou do OCR, 256 tinham dígito diferente do nativo: ali o nativo prevaleceu.

O código daquele medidor não existe mais (o `cp10-cache` e a worktree `cp10-medir` sumiram; ver memória do projeto). A regra abaixo foi reconstruída a partir da descrição da decisão d1 (`2026-11-22-juncao-r100m.md:43`) e fica presa por testes. Os números de 2026-11-22 servem de referência, não de alvo exato: a medição da seção 8 refaz tudo.

## 2. A regra em uma frase

Para cada linha nativa com posição conhecida, a RBc procura, nas caixas de palavra que o tesseract devolve (tsv), as palavras do OCR que caem dentro da faixa da linha. Se essas palavras formam um trecho contíguo de uma só linha do OCR e **cada pedaço delas tem um par próprio na linha nativa**, o trecho sai do OCR e a linha nativa entra no lugar dele. O resto da página segue a R100m, com as linhas trocadas já contadas como presentes.

## 3. A regra em termos exatos

### 3.1 Entradas

Por página da junção:

- `ocrText`: o texto da página no `.txt` do tesseract (o mesmo texto de hoje; seção 5.1).
- `caixas`: as palavras do tsv da página (nível 5) e o tamanho da imagem em pixels (nível 1). Pode faltar.
- `geo`: a geometria nativa da página (seção 4). Pode faltar.
- `fallback` e `linhasAcima`: como hoje (`ocrTask`, `pdf_parser.go:24-29`).

### 3.2 Pré-condições (qualquer falha: a página inteira vai para a R100m)

A RBc só age quando tudo isto vale. Caso contrário, a saída é exatamente `juntarOCRComNativo(ocrText, fallback, linhasAcima)`, byte a byte.

1. `caixas` existe e foi lida sem erro (seção 5.2).
2. `geo` existe. Ela só existe quando `metricasPagina.valida` é verdadeiro, ou seja, o texto veio do extrator posicional e há MediaBox legível. Texto do `GetTextByRow` (`pdf_parser.go:620-621`) e página do segundo leitor (Poppler, `pdf_poppler.go:82`, que nunca usa `motivoImagemDescoberta`) não têm `geo`.
3. A página não tem `/Rotate` diferente de 0 (módulo 360, herdado por `/Parent`) nem `/UserUnit` diferente de 1.
4. A caixa renderizada é reconhecida pelo tamanho da imagem (seção 3.3).
5. As linhas de `geo` batem uma a uma com `linhasNativas(fallback)` (`pdf_juncao.go:86`): mesma quantidade e mesmo texto depois de `TrimSpace`. Isso protege contra um trecho com `\n` no meio, que partiria uma linha em duas.
6. As linhas não vazias de `ocrText` batem uma a uma com as linhas do tsv (chave `block_num`, `par_num`, `line_num`, na ordem do arquivo): mesma quantidade, e `strings.Fields` da linha do texto igual à lista de palavras da linha do tsv. A medição de 2026-11-27 achou 0 diferenças em 34.955 palavras entre o texto e o tsv remontado; esta checagem garante que a troca mexe no lugar certo.

### 3.3 Conversão de coordenadas

O `pdftoppm` renderiza a 150 dpi (`dpiRender`, `tesseract.go:275`), com a origem no canto superior esquerdo. O PDF usa pontos (1/72 pol.) com a origem embaixo.

- **Caixa renderizada.** Candidatas: a CropBox efetiva (a `/CropBox` da página ou herdada, recortada pela MediaBox; sem CropBox, a própria MediaBox) e a MediaBox. Para cada candidata `B`, o tamanho esperado é `larg(B) × 150/72` por `alt(B) × 150/72` pixels. A primeira candidata (CropBox antes da MediaBox) com as duas medidas a até 2 px do tamanho do nível 1 do tsv é a caixa renderizada. Nenhuma bate: a página cai na R100m. Assim a spec não depende de qual caixa o `pdftoppm` usa por padrão; um teste com CropBox diferente da MediaBox fixa o comportamento real (seção 7.2).
- **Escala.** `sx = larg(B) / largura_px` e `sy = alt(B) / altura_px` (absorve o arredondamento do `pdftoppm`).
- **Palavra do tsv em pontos.** `x0 = B.x0 + left·sx`, `x1 = B.x0 + (left+width)·sx`, `yTopo = B.y1 − top·sy`, `yBase = B.y1 − (top+height)·sy`. Centro: `xc = (x0+x1)/2`, `yc = (yTopo+yBase)/2`. Altura: `h = yTopo − yBase`.

### 3.4 Faixa de cada linha nativa

Uma linha nativa é **elegível** quando todos os trechos dela são horizontais e visíveis (seção 4), `tam > 0` e todos os números são finitos. A faixa da linha `L` é:

- vertical: `[L.y − 0,25·L.tam, L.y + 0,85·L.tam]`, em que `L.y` é a linha de base e `L.tam` o maior tamanho de fonte dos trechos;
- horizontal: `[L.x0 − 0,5·L.tam, L.x1 + 0,5·L.tam]`.

Constantes (`rbcFaixaAbaixo = 0,25`, `rbcFaixaAcima = 0,85`, `rbcFolgaX = 0,5`, `rbcAlturaMax = 2,5`) ficam num bloco só, comentadas. Só mudam com nova medição.

### 3.5 Atribuição das palavras do OCR

Cada palavra do tsv vai para no máximo uma linha nativa elegível: a que tem `yc` e `xc` dentro da faixa e `h ≤ 2,5·L.tam`. Com mais de uma candidata, vence a de linha de base mais próxima de `yc`; no empate, a de menor índice. Palavra sem candidata não é atribuída e nunca sai do OCR.

### 3.6 O campo e quando ele é trocado

O **campo** de `L` é o conjunto das palavras atribuídas a `L`. O campo só é trocado quando:

1. não é vazio;
2. todas as palavras estão na mesma linha do tsv;
3. são contíguas nessa linha (nenhuma palavra não atribuída a `L` entre a primeira e a última);
4. tem pelo menos uma ficha (`fichasDoTexto`, `pdf_juncao.go:53`): um campo só de pontuação ou de sílabas soltas não troca nada;
5. **cada pedaço do campo tem um par próprio na linha nativa** (3.7).

Faltando qualquer item, `L` não é trocada e segue a R100m.

### 3.7 Pares (o que é "conservador")

Os pedaços são as sequências de letras e dígitos de **qualquer tamanho**, em NFC e normalizados por `normalizarPalavra` (`lingua.go:189`: minúsculas, sem acento). Isso é mais estrito que as fichas: um `de` ou um `a` do OCR também precisa de par (**a confirmar**, Q3).

Um pedaço do OCR `o` faz par com um pedaço nativo `n` quando:

- **igual:** `o == n`;
- **igual pela dobra:** depois de trocar, nos dois lados, `o→0`, `i→1`, `l→1`, `s→5`, `b→8`, `z→2`, ficam iguais;
- **dígito trocado:** mesmo número de runas, cada um com pelo menos um dígito, e em cada posição as runas são iguais pela dobra ou são ambas dígitos (**a confirmar**, Q2).

O pareamento consome: cada pedaço nativo serve a um só pedaço do OCR. A ordem é fixa, para o resultado ser determinístico: primeiro todos os pares iguais, depois os da dobra, depois os de dígito trocado; em cada etapa, os pedaços do OCR na ordem do campo, cada um com o primeiro pedaço nativo livre que serve. Sobrar pedaço do OCR sem par impede a troca. Sobrar pedaço nativo sem par não impede: é o que o OCR não leu e a linha nativa traz de volta.

"Conservador" quer dizer isto: **nenhuma palavra do OCR sai sem um par na linha nativa que entra no lugar dela**. A RB sem esse filtro perdia 879 palavras do OCR sem equivalente nativo em 2026-11-22; a RBc, 0.

### 3.8 Quando o nativo prevalece

No par por dobra ou por dígito trocado, o texto que fica é o nativo. O texto nativo de uma linha visível é o que o PDF diz; o OCR dessa mesma linha é a leitura da renderização desse texto. Uma divergência de dígito ali é erro de leitura do OCR. Na medição de 2026-11-22, 256 das 379 fichas com dígito tiradas do OCR tinham dígito diferente do nativo; as outras 123 eram iguais ou iguais pela dobra.

Exceção: texto nativo invisível (modo de renderização `Tr 3`, típico da camada de busca que outro programa de OCR deixa sobre um escaneado) não é a fonte de verdade. A linha com algum trecho invisível não é elegível (**a confirmar**, Q5).

### 3.9 A troca e o resto da página

1. Na linha do texto do OCR que corresponde à linha do tsv do campo (pela pré-condição 6), as palavras do campo saem e o texto original da linha nativa (sem NFC) entra no lugar, separado por um espaço das palavras que ficam antes e depois. Duas linhas nativas na mesma linha do OCR, com campos disjuntos, trocam as duas, cada uma no seu lugar. As demais linhas do OCR, as vazias e a ordem ficam como estão.
2. O texto resultante passa pela R100m com as linhas trocadas marcadas como presentes e com as fichas delas já consumidas antes do laço (`consumido` começa com elas). A âncora, as quatro regras de colocação e `linhasAcima` não mudam.

Por construção, a RBc não perde ficha nativa: a linha trocada está na saída por inteiro; a linha presente da R100m tem ocorrências próprias no texto, que vai inteiro para a saída; a linha ausente é inserida. E não perde palavra do OCR sem par: só sai o que o pareamento de 3.7 explicou.

## 4. Posição do texto nativo: o que existe e o que falta

Hoje cada `trecho` guarda `x`, `y`, `fimX` e `tamanho` em coordenadas da página (`pdf_texto.go:183-189`), Forms incluídos (`interpretarPagina`, `pdf_texto.go:554-599`). As linhas são montadas por `paraCadaLinha` (`pdf_texto.go:666-692`), que passa a `f` só a linha de base e o texto. Nada disso chega à junção: `extrairNativoContando` (`pdf_texto.go:623-636`) devolve só o texto, as métricas e `linhasAcima`. A posição por linha **precisa ser guardada**.

O que muda:

- `trecho` ganha `horizontal bool` e `invisivel bool`. Em `mostrar` (`pdf_texto.go:296-307`), com `m = tm × ctm`: horizontal quando `m[0] > 0`, `m[3] > 0`, `|m[1]| ≤ 0,001·|m[0]|` e `|m[2]| ≤ 0,001·|m[3]|` (sem giro, sem espelho, sem inclinação). `invisivel` quando o modo de renderização é 3, o que pede ao interpretador tratar o operador `Tr`, guardado e restaurado com o estado gráfico em `q`/`Q`, e zerado em cada página.
- `paraCadaLinha` passa também os trechos da linha a `f`. `montarEContar` monta, além do texto, um `[]linhaNativaPos` com uma entrada por linha emitida: `texto` (a linha montada), `x0` (menor `x`), `x1` (maior `fimX`), `y` (a linha de base que `paraCadaLinha` já usa), `tam` (maior `tamanho`), `elegivel` (todos os trechos horizontais e visíveis).
- Uma `geometriaNativa{caixaMedia, caixaCrop caixa; temCrop bool; rotacao int; userUnit float64; linhas []linhaNativaPos}` sai de `extrairNativoContando` só quando a página tem imagem útil e métricas válidas (o mesmo caso em que `topo` é finito hoje, `pdf_texto.go:630`). Fora disso, nil, sem custo.
- `/CropBox`, `/Rotate` e `/UserUnit` são lidos como a MediaBox (`mediaBoxDe`, `pdf_estrutura.go:14`): subindo por `/Parent`, no máximo 32 níveis, com pânico tratado como "não há".
- `analisePagina` leva a geometria e o `agendar` (`pdf_parser.go:223`) a põe em `ocrTask.geo` só quando o motivo é `motivoImagemDescoberta`. Nos outros motivos ela é descartada ali.

Memória: cerca de 64 bytes por linha nativa, só nas páginas da junção, do fim da análise ao fim do OCR da página.

## 5. Interfaces

### 5.1 `internal/ocr`

Novo, ao lado de `RunOCRPaginas` (`tesseract.go:455`):

```go
type PalavraOCR struct {
    Bloco, Paragrafo, Linha int      // block_num, par_num, line_num
    Esq, Topo, Larg, Alt   int       // left, top, width, height, em pixels
    Texto                  string
}
type CaixasPagina struct {
    Largura, Altura int              // do nível 1
    Palavras        []PalavraOCR     // nível 5, na ordem do arquivo
}
type PaginaOCR struct {
    Texto  string
    Caixas *CaixasPagina             // nil: sem tsv utilizável
}
func RunOCRPaginasComCaixas(ctx context.Context, pdfPath string, paginas []int, mode string, aoConcluir func(pagina int)) ([]PaginaOCR, error)
```

Execução, numa só chamada do tesseract por bloco (decisão de 2026-11-27):

- Mesma renderização de `ocrPaginas` (`tesseract.go:459-524`).
- `tesseract <entrada> saida --dpi 150 -l por -c tessedit_create_txt=1 -c tessedit_create_tsv=1`, com o mesmo ambiente, prazo (`prazoOCRBase` + `prazoOCRPorPagina` por página) e `prepareCmd` de `reconhecer` (`tesseract.go:379-439`). Saída em arquivo, não em `stdout`: com `stdout`, o `-c` devolve só o tsv. Nunca os nomes `txt tsv` no fim do comando: o tessdata embutido não tem `configs/`, o tesseract os ignora em silêncio e sai com 0 sem gerar o tsv.
- Se o português falhar sem ser prazo nem cancelamento, a mesma tentativa com o modelo padrão (sem `-l por`), como hoje, depois de apagar `saida.*`.
- `saida.txt`: `\r\n` vira `\n`; cortado em `\f`, precisa dar uma parte por imagem, como em `ocrPaginas` (`tesseract.go:544-547`). Arquivo ausente ou partes erradas: erro, e o bloco é refeito página a página como hoje. Em 2026-11-27, o `.txt` assim gravado saiu idêntico ao `stdout` de hoje em 21 blocos, com +0,9% de tempo total.
- `saida.tsv`: lido por `lerTSV` (5.2). Qualquer problema no tsv deixa `Caixas` nil em todas as páginas do bloco e **não** falha o OCR: o texto segue e a junção cai na R100m.
- `aoConcluir`: sem `stdout`, não há `\f` em tempo real. Cada página do bloco é avisada quando o processo termina, na ordem (**a confirmar**, Q1). Só os blocos com página da junção passam por aqui (5.3); os outros mantêm o aviso página a página de hoje.

`RunOCRPaginas` e `RunOCR` não mudam.

### 5.2 Leitura do tsv (`lerTSV`, pura, em `internal/ocr`)

- Primeira linha: o cabeçalho `level page_num block_num par_num line_num word_num left top width height conf text`; diferente disso, tsv ilegível.
- Cada linha: pelo menos 12 colunas separadas por tab; `text` é a junção das colunas 12 em diante (um tab no texto não quebra a leitura). Números inválidos ou negativos, `page_num` fora de `1..N`, ou nível 5 antes do nível 1 da página: tsv ilegível.
- Nível 1 dá `Largura` e `Altura` da página. Nível 5 com texto em branco é ignorado. Os demais níveis são ignorados.
- Limites: no máximo 1 MiB de tsv por página do bloco (o arquivo é lido com `io.LimitReader`; passou do limite, tsv ilegível) e 20.000 palavras por página (passou, `Caixas` nil só naquela página). A medição achou cerca de 17 KB por página, então o limite fica 60 vezes acima do normal.

Memória: as caixas lidas ocupam cerca de 2 vezes o tsv, uns 35 KB por página, até 20 páginas por bloco (`maxPaginasBlocoOCR`), e no máximo `NumCPU()-1` blocos ao mesmo tempo. As caixas de uma página são soltas assim que `registrarOCR` termina; as de páginas sem `geo` são descartadas logo após a leitura.

### 5.3 `internal/etl`: o despacho

- `pipeline.go:313-314` ganha `executarOCRComCaixas = ocr.RunOCRPaginasComCaixas` (trocável nos testes, como os outros dois).
- `ocrDoZip.doDoc` (`relatorio.go:130-172`) devolve também um `ocrLoteCaixas` com o mesmo semáforo, a mesma atividade e as mesmas medidas do lote de hoje.
- `PDFParser` ganha `loteCaixas ocrLoteCaixas` e `comOCRComCaixas(l)`, ao lado de `comOCREmLote` (`pdf_parser.go:80`). `pipeline.go:823` liga os dois. Sem `loteCaixas` (testes antigos, fakes de hoje), nada muda: a junção é a R100m.
- `ocrTask` ganha `geo *geometriaNativa`.
- `runOCRBloco` (`pdf_ocr_despacho.go:211-257`): se `loteCaixas` existe e **alguma** tarefa do bloco tem `geo`, o bloco inteiro (também o de uma página só, que hoje vai por `runOCRTask`) roda por `loteCaixas`. Senão, o caminho de hoje, sem tsv. As páginas fora da junção num bloco com tsv recebem o texto do `.txt`, idêntico ao de hoje (5.1).
- **Refazer página a página** (`pdf_ocr_despacho.go:233-252`): a tarefa com `geo` roda por `loteCaixas` com uma página; as demais por `runOCRTask`, como hoje. A contagem de prazos seguidos e o `ErrPrazo` valem igual.
- `registrarOCR` passa a receber as caixas da página (nil fora da junção) e chama `conteudoAposOCRComCaixas(task, texto, caixas)`. `conteudoAposOCR(task, texto)` (`pdf_juncao.go:30`) vira esse com caixas nil, para os testes de hoje continuarem valendo.
- Em `conteudoAposOCRComCaixas`, só o ramo `motivoImagemDescoberta` muda: chama `juntarPosicional(ocrText, fallback, linhasAcima, geo, caixas)`, que confere as pré-condições e, falhando qualquer uma, devolve `juntarOCRComNativo(...)`. OCR em branco ou ilegível continua devolvendo a reserva antes de qualquer junção.
- `juntarOCRComNativo` passa a chamar uma interna `juntarComTrocadas(ocrText, nativo, linhasAcima, trocada []bool)`; com `trocada` nil, a saída é a de hoje, byte a byte (`casosJuntar` e o teste de propriedade não mudam).

## 6. O que não muda

- O formato do `.txt` (PRD §6): mesmas tags, cabeçalho, marcadores. Só muda o conteúdo das páginas da junção.
- Categorias (`categoria.go`), `Leitura`, `motivo_ocr`, `ocr_aviso`, `ocr_erro`, `ocr_prazo`, `ocr_sem_ganho`, `avisoOCRComReserva`, `marcadorErroOCR`, relatório, telemetria e histórico. Nenhum campo novo, nenhum log novo.
- Quando a página vai ao OCR e com que motivo (`pdf_regras.go`, `analisarPagina`). Nenhuma regra nova de envio ao OCR.
- OCR desligado: nada vai ao OCR, não há junção, nada muda.
- Forçar OCR: a página forçada tem `motivoForcado` e nunca passa pela junção. A página que já iria por imagem descoberta mantém esse motivo (`pdf_parser.go:199-204`) e usa a RBc como hoje usa a R100m; OCR com falha, em branco ou ilegível segue com a reserva antes de qualquer junção, então a página forçada nunca piora.
- O segundo leitor (Poppler): não gera `motivoImagemDescoberta` e não gera `geo`.
- A R100m: mesma regra, mesmos testes, mesma saída quando a RBc não age.
- `go.mod`, `go.sum`, `internal/ocr/embed/` e `frontend/`.

## 7. Testes (só dados fictícios)

### 7.1 `internal/ocr`

1. `lerTSV`, tabela: duas páginas; `\r\n`; texto com tab; nível 5 em branco; cabeçalho faltando ou trocado; coluna não numérica; `page_num` fora da faixa; nível 5 antes do nível 1; mais de 20.000 palavras numa página (só ela fica nil); mais de 1 MiB por página (tudo nil).
2. Real, pulado com `-short`: `RunOCRPaginasComCaixas` na fixture `scripts/bench/fixtures/escaneado.pdf` (bloco de 1 e de 2 páginas, se a fixture tiver; senão a mesma página em dois PDFs). Exige: textos iguais aos de `RunOCRPaginas`; `Caixas` não nil (pega a armadilha de `txt tsv` ignorados); tamanho do nível 1 a até 2 px de MediaBox × 150/72; cada linha não vazia do texto com `Fields` igual às palavras da linha do tsv.
3. Com um tesseract falso (costura do executável ou do runner, a escolher no plano): `saida.tsv` ausente dá `Caixas` nil e texto normal; `saida.txt` ausente dá erro.

### 7.2 `internal/etl`, geometria

Com `paginaComXObjects`, `imagemXObject` e `primeiraPagina` (já usados em `pdf_estrutura_test.go`):

- página com imagem útil e três linhas Helvetica em posições conhecidas: `x0`, `x1`, `y`, `tam` de cada linha, e linhas iguais a `linhasNativas` do texto;
- texto girado (`Tm` com rotação) e espelhado: `elegivel` falso;
- `3 Tr` e `q 3 Tr ... Q` seguido de texto: só o de dentro fica invisível;
- `/CropBox` própria, herdada e maior que a MediaBox (recortada); `/Rotate 90` herdado; `/UserUnit 2`;
- página sem imagem útil: `geo` nil.
- Real, pulado com `-short`: um PDF sintético com `/CropBox` menor que a MediaBox, renderizado pelo `pdftoppm` embutido, para fixar qual caixa ele usa e conferir que 3.3 a reconhece.

### 7.3 `internal/etl`, `juntarPosicional` (pura, `geo` e `caixas` montados no teste)

Casos de tabela, cada um com a saída exata:

1. Campo idêntico à linha nativa: a linha nativa substitui o campo e não aparece duas vezes.
2. `06/11/2025` no OCR, `05/11/2025` no nativo: sai o nativo.
3. Dobra: `O5`, `l2`, `S0` contra `05`, `12`, `50`.
4. Campo com uma palavra sem par: nenhuma troca, saída igual à R100m.
5. Campo em duas linhas do tsv, ou com palavra não atribuída no meio: nenhuma troca.
6. Palavra fora da faixa vertical ou alta demais: não atribuída, fica.
7. Campo no meio de uma linha do OCR: as palavras de antes e depois ficam.
8. Duas linhas nativas na mesma linha do OCR: as duas trocadas.
9. Linha nativa em NFD: troca, e o texto que sai é o original.
10. Linha trocada com fichas repetidas em outra linha nativa ausente: a ausente é inserida, a trocada não se repete.
11. Uma falha por pré-condição (caixas nil, geo nil, rotação, caixa não reconhecida, linhas nativas desalinhadas, texto do OCR desalinhado do tsv): saída igual a `juntarOCRComNativo`, byte a byte.
12. Linha nativa invisível ou girada: não é trocada.

Propriedade (gerador aleatório com semente fixa, mesmo estilo de `TestJuntar_NuncaPerdeLinhaNativa`): linhas nativas fictícias; o OCR de cada uma é uma cópia com defeitos sorteados (dígito trocado, dobra, palavra a menos, palavra a mais, caixa deslocada para fora da faixa); linhas só do OCR (o texto da "imagem") no meio. O oráculo tem o próprio cortador de pedaços e o próprio pareamento por força bruta (campos de até 6 pedaços) e não chama nada de `pdf_juncao.go` nem de `lingua.go`. Propriedades:

- P1: cada ficha nativa, contada com repetição, aparece na saída pelo menos tantas vezes quanto no nativo;
- P2: todo pedaço do OCR que some da saída (contagem no OCR maior que na saída, descontado o que a linha nativa trocada traz) tem um par distinto na linha nativa que entrou no lugar dele;
- P3: com `caixas` nil, a saída é a da R100m.

### 7.4 `internal/etl`, despacho (lote falso, sem tesseract)

- Bloco sem tarefa com `geo` usa o lote de hoje; bloco com uma tarefa com `geo` usa `loteCaixas` inteiro.
- `loteCaixas` nil: comportamento de hoje.
- Bloco com tsv que falha: refeito página a página; a tarefa com `geo` vai por `loteCaixas` de uma página, as outras pelo runner; cada página avisada uma vez no progresso.
- Caixas de página sem `geo` não chegam a `conteudoAposOCRComCaixas`.

### 7.5 Ponta a ponta sintético (pulado com `-short`, OCR real)

PDF montado no teste: uma imagem com texto fictício desenhado com `basicfont` (como `scripts/bench/pdfgen`) cobrindo uns 60% da página, e abaixo dela três linhas nativas Helvetica em português com mais de 100 bytes no total (uma com data e número), para cair em `motivoImagemDescoberta` (`fDesc ≥ 0,30`, `fTxt ≤ 0,10`) e não em isca. Exige: motivo `imagem_descoberta`; `geo` e `caixas` presentes; cada linha nativa aparece na saída exatamente uma vez e igual ao original; as palavras do texto da imagem que o OCR leu continuam lá; categoria e `Leitura` iguais às de hoje.

## 8. Medição nos ZIPs reais (roda a sessão principal)

### 8.1 Medidor

`internal/etl/zz_rbc_medir_test.go`, fora do git (como o de 2026-11-22), ativo só com `EPROCIA_RBC_DIR`. Imprime só contagens e nomes de regra: nunca texto, nome de arquivo ou caminho. Para cada PDF dos ZIPs da pasta:

1. `analisarPagina` com OCR ligado; ficam as páginas com `motivoImagemDescoberta`.
2. OCR real com `RunOCRPaginasComCaixas`, em blocos como na produção; texto e tsv guardados num cache na pasta temporária da sessão (nunca no repositório), para repetir a junção sem refazer o OCR.
3. Para cada página: saída da R100m (`juntarOCRComNativo`) e da RBc (`juntarPosicional`), e o tempo de cada uma (20 repetições).
4. Tempo de OCR: cada bloco pelo caminho de hoje (`RunOCRPaginas`, `stdout`) e pelo novo, 3 repetições alternando a ordem, mesmo modo (`normal`).

O medidor precisa que `juntarPosicional` exponha, só para ele, um resultado com: a razão da queda (enum), o número de linhas trocadas, e para cada pedaço do OCR tirado, o tipo do par (igual, dobra, dígito trocado) e se tem dígito. Um `juntarPosicionalDetalhado` não exportado, que `juntarPosicional` chama, resolve sem custo na produção.

### 8.2 Métricas (por regra, R100m e RBc, só contagens)

- Páginas na junção; páginas em que a RBc agiu; quedas por razão (sem caixas, tsv ilegível, sem geo, rotação, UserUnit, caixa não reconhecida, linhas nativas desalinhadas, OCR desalinhado do tsv).
- Linhas nativas, palavras nativas, fichas nativas com dígito.
- **Palavras nativas perdidas** e **fichas nativas com dígito perdidas**, por ocorrência: soma, por ficha, de `max(0, nativo − saída)`.
- Linhas inseridas (R100m e RBc) e linhas trocadas (RBc).
- Palavras repetidas: soma, por palavra, de `max(0, saída − max(nativo, OCR))`.
- Pedaços do OCR tirados, por tipo de par; destes, com dígito; com dígito diferente do nativo.
- **Palavras do OCR tiradas sem par** (o oráculo de 7.3 refaz o pareamento por conta própria).
- Bytes de saída das páginas da junção; páginas com saída diferente da R100m.
- Tempo da junção por página; tempo de OCR total e mediana por página, caminho de hoje contra o novo.
- Texto do `.txt` contra o `stdout`: blocos iguais e diferentes, palavras diferentes.

### 8.3 Critério de aceite

Obrigatórios (qualquer falha reprova):

1. Palavras nativas perdidas = 0 e fichas nativas com dígito perdidas = 0, na RBc.
2. Palavras do OCR tiradas sem par = 0.
3. Texto do `.txt` igual ao do `stdout` em todos os blocos.
4. Tempo total de OCR dos blocos com tsv no máximo 3% acima do caminho de hoje (mediana das 3 repetições). Em 2026-11-27 foi +0,9%.

De ganho (**a confirmar**, Q4): palavras repetidas pelo menos 20% abaixo da R100m e bytes das páginas da junção abaixo da R100m. Em 2026-11-22, −36% e −4,7%.

Informativo: páginas que caem na R100m, por razão. Se mais da metade cair, o relatório diz por quê antes de qualquer decisão.

## 9. Riscos

- **Regra reconstruída.** O código da RBc de 2026-11-22 sumiu. A regra desta spec segue a descrição da d1, com duas mudanças para o lado conservador (pedaços curtos com par, Q3; linha invisível fora, Q5). Os números podem sair diferentes da tabela de 2026-11-22; a medição da seção 8 decide.
- **Texto nativo errado.** Se o texto nativo visível não for o que a página mostra (fonte com `ToUnicode` errado, mas legível), o nativo prevalece sobre um OCR certo. O texto ilegível já vai ao OCR por outro motivo (`motivoIlegivel`), sem junção; o caso que sobra é a fonte com mapa errado mas com letras plausíveis. Mitigação: o pareamento exige par para todo pedaço, então só troca quando a diferença é de dígito ou de dobra.
- **Caixa renderizada errada.** Mitigada pela checagem do tamanho (3.3) e pelo teste real com CropBox (7.2).
- **Progresso mais grosso** nos blocos com tsv (Q1): até 20 páginas avisadas de uma vez.
- **Mudança de versão do tesseract** pode mudar o formato do tsv ou a igualdade entre `.txt` e `stdout`. O teste real de 7.1 pega as duas coisas.
- **Disco:** o tsv vai para a mesma pasta temporária do bloco, apagada no fim como hoje; cerca de 17 KB por página.

## 10. Perguntas ao dono

- **Q1. Progresso nos blocos com tsv.** (a) Avisar as páginas do bloco quando o processo termina. **Recomendada**: simples, e só os blocos com página da junção mudam. (b) Ler o `.txt` enquanto cresce e avisar a cada `\f`. (c) Separar as páginas da junção em blocos próprios.
- **Q2. Dígito trocado conta como par (o nativo prevalece).** (a) Sim, como medido em 2026-11-22. **Recomendada**: o nativo visível é a fonte, e é aí que está o ganho. (b) Não; só igual e dobra trocam.
- **Q3. Pedaços curtos sem dígito (`de`, `a`) no campo do OCR.** (a) Também precisam de par. **Recomendada**: nunca some palavra do OCR sem par, nem curta. (b) Ignorados, como só as fichas na regra de 2026-11-22.
- **Q4. Ganho mínimo para adotar.** (a) Repetidas pelo menos 20% abaixo da R100m e bytes abaixo. **Recomendada**. (b) Qualquer ganho com perda zero. (c) Bytes pelo menos 3% abaixo.
- **Q5. Texto nativo invisível (`Tr 3`).** (a) Linha com trecho invisível não é trocada. **Recomendada**: costuma ser OCR de outro programa, não fonte de verdade. (b) Tratar como texto visível.
