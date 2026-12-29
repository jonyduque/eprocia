# RBc: junção posicional conservadora do OCR com o texto nativo

Data: 2026-12-01. Base lida: `main` em `d602cfa` (worktree `.worktrees/rbc`, branch `specs/rbc`). Só spec: sem plano e sem código de produção.

Decisões do dono que esta spec segue:

- 2026-11-22: a R100m (presença por contagem com consumo) é a regra atual, porque não perde nenhuma palavra nativa. Na época, a frase foi "a RBc não pode perder palavra nativa que a R100m preserva"; ela foi substituída pela d2 de 2026-12-01 (abaixo). Sem posição válida, a RBc cai na R100m.
- 2026-11-27: "RBc aprovada para spec/plano com txt+tsv por `-c` numa execução do tesseract, revisão sem contexto".
- 2026-12-01: d2, "Por linha + fichas zero": toda linha nativa que a R100m insere sai inteira na RBc, e nenhuma ficha nativa se perde; o pedaço curto (não ficha) é só informativo (3.9, 8.3.1). Substitui a frase de 2026-11-22 acima. Também Q2 (dígito trocado faz par, o nativo prevalece) e Q4 (ganho mínimo) pelo dono; Q1, Q3 e Q5 pelo orquestrador. Todas na seção 10.

## 1. Problema

Na junção (páginas que vão ao OCR por `motivoImagemDescoberta`, `pdf_regras.go:25`), a R100m (`juntarOCRComNativo`, `pdf_juncao.go:160`) mantém o OCR inteiro e só insere a linha nativa que o OCR não trouxe por inteiro. A linha nativa ausente entra, mas a leitura errada do OCR para a mesma linha fica junto. Exemplo: o rodapé nativo diz `assinado em 05/11/2025`, o OCR leu `assinado em 06/11/2025`. A ficha `05` falta no OCR, então a linha nativa entra, e a saída traz as duas versões, uma delas com a data errada.

Na medição de 2026-11-22 (117 páginas, 9 ZIPs; `docs/superpowers/plans/2026-11-22-juncao-r100m.md:13-29`), a RBc daquela época cortou as palavras repetidas de 1.287 para 817 e os bytes em 4,7% contra a R100m, sem perder palavra nativa e sem perder palavra do OCR sem equivalente nativo. Das 379 fichas com dígito que ela tirou do OCR, 256 tinham dígito diferente do nativo: ali o nativo prevaleceu.

O código daquele medidor não existe mais (o `cp10-cache` e a worktree `cp10-medir` sumiram; ver memória do projeto). A regra abaixo foi reconstruída a partir da descrição da decisão d1 (`2026-11-22-juncao-r100m.md:43`) e fica presa por testes. Os números de 2026-11-22 servem de referência, não de alvo exato: a medição da seção 8 refaz tudo.

## 2. A regra em uma frase

Para cada linha nativa com posição conhecida, a RBc procura, nas caixas de palavra que o tesseract devolve (tsv), as palavras do OCR que caem dentro da faixa da linha. Se essas palavras formam um trecho contíguo de uma só linha do OCR e **cada pedaço delas tem um par próprio na linha nativa**, o trecho sai do OCR e a linha nativa entra no lugar dele. O resto da página segue a R100m, com as linhas trocadas já contadas como presentes.

Desde 2026-12-28 a regra é a combinada da seção 11: o campo não precisa ser contíguo nem estar numa linha só, há o par aproximado, e o pedaço sem par fica depois da linha nativa em vez de impedir a troca.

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
2. `geo` existe. Ela só existe quando `metricasPagina.valida` é verdadeiro, ou seja, o texto veio do extrator posicional e há MediaBox legível. Texto do `GetTextByRow` (a chamada está em `pdf_parser.go:626`; as métricas são zeradas antes dela, na linha 621) e página do segundo leitor (Poppler, `pdf_poppler.go:82`, que nunca usa `motivoImagemDescoberta`) não têm `geo`.
3. A página tem `/Rotate` ausente ou 0 (módulo 360, herdado por `/Parent`) e `/UserUnit` ausente ou 1. `/Rotate` que não é inteiro, ou que não é múltiplo de 90, também cai na R100m. A página girada fica fora por simplicidade: a conversão girada pede mais um caminho de coordenadas e mais testes, e a medição (seção 8) conta as quedas por rotação. Se forem muitas, a rotação vira trabalho futuro.
4. A caixa renderizada é reconhecida pelo tamanho da imagem (seção 3.3).
5. As linhas de `geo` batem uma a uma com `linhasNativas(fallback)` (`pdf_juncao.go:86`): mesma quantidade e mesmo texto depois de `TrimSpace`. Isso protege contra um trecho com `\n` no meio, que partiria uma linha em duas.
6. As linhas não vazias de `ocrText` batem uma a uma com as linhas do tsv (chave `block_num`, `par_num`, `line_num`, na ordem do arquivo): mesma quantidade, e `strings.Fields` da linha do texto igual à lista de palavras da linha do tsv. A medição de 2026-11-27 achou 0 diferenças em 34.955 palavras entre o texto e o tsv remontado; esta checagem garante que a troca mexe no lugar certo.

### 3.3 Conversão de coordenadas

O `pdftoppm` renderiza a 150 dpi (`dpiRender`, `tesseract.go:275`), com a origem no canto superior esquerdo. O PDF usa pontos (1/72 pol.) com a origem embaixo.

- **Caixa renderizada.** O `renderizar` (`tesseract.go:280-303`, comando nas linhas 285-292) não passa `-cropbox`, e o `pdftoppm` renderiza a MediaBox por padrão. Candidatas, nesta ordem: a MediaBox e a CropBox efetiva (a `/CropBox` da página ou herdada, recortada pela MediaBox; sem CropBox, só a MediaBox). Para cada candidata `B`, o tamanho esperado é `larg(B) × 150/72` por `alt(B) × 150/72` pixels. A primeira candidata com as duas medidas a até 2 px do tamanho do nível 1 do tsv é a caixa renderizada. Nenhuma bate: a página cai na R100m. A checagem continua valendo se o comando ou a versão do Poppler mudar; um teste real com CropBox diferente da MediaBox fixa o comportamento (seção 7.2).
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

Mudou em 2026-12-28 (11.2): os itens 2 e 3 caem, e o item 5 deixa de impedir a troca (o pedaço sem par fica como sobra).

### 3.7 Pares (o que é "conservador")

Os pedaços são as sequências de letras e dígitos de **qualquer tamanho**, em NFC e normalizados por `normalizarPalavra` (`lingua.go:189`: minúsculas, sem acento). Isso é mais estrito que as fichas: um `de` ou um `a` do OCR também precisa de par (Q3, decidida).

Um pedaço do OCR `o` faz par com um pedaço nativo `n` quando:

- **igual:** `o == n`;
- **igual pela dobra:** só quando `o` tem pelo menos um dígito; depois de trocar, nos dois lados, `o→0`, `i→1`, `l→1`, `s→5`, `b→8`, `z→2`, ficam iguais;
- **dígito trocado:** só quando `o` tem pelo menos um dígito. Tudo se conta **depois da dobra** nos dois lados: mesmo número de runas, cada um com pelo menos um dígito, em cada posição as runas são iguais ou são ambas dígitos, e **o número de posições que diferem não passa do limite** `max(1, ⌊D/2⌋)`, em que `D` é o número de posições em que os dois lados têm dígito (Q2, decidida). Os pedaços são cortados na pontuação, então `05/11/2025` contra `06/11/2025` compara `05` com `06` (`D = 2`, limite 1, 1 diferença): faz par. `2025` contra `1999` (`D = 4`, limite 2, 4 diferenças): não faz par. `2025` contra `2026`: faz par. `2O25` contra `2026`: depois da dobra, `2025` contra `2026` (`D = 4`, limite 2, 1 diferença): faz par. Sem o limite, qualquer número do mesmo tamanho casaria com qualquer outro.

Pedaço do OCR sem nenhum dígito (`o`, `lo`, `de`, `sol`, `obs`) faz par só por igualdade. A dobra e o dígito trocado existem para corrigir um número que o OCR leu com uma letra no lugar de um dígito (`2O25`); um pedaço do OCR sem dígito foi lido como palavra, e a dobra o transformaria num número que ele não é. Sem a restrição, `o` e `lo` virariam `0` e `10`, `sol` faria par com `501` e `obs` com `085`, e uma palavra lida pelo OCR sairia por um par fraco demais para dizer que os dois são a mesma coisa.

O pareamento consome: cada pedaço nativo serve a um só pedaço do OCR. A ordem é fixa, para o resultado ser determinístico: primeiro todos os pares iguais, depois os da dobra, depois os de dígito trocado; em cada etapa, os pedaços do OCR na ordem do campo, cada um com o primeiro pedaço nativo livre que serve. Sobrar pedaço do OCR sem par impede a troca. Sobrar pedaço nativo sem par não impede: é o que o OCR não leu e a linha nativa traz de volta.

"Conservador" quer dizer isto: **nenhuma palavra do OCR sai sem um par na linha nativa que entra no lugar dela**. A RB sem esse filtro perdia 879 palavras do OCR sem equivalente nativo em 2026-11-22; a RBc, 0.

Mudou em 2026-12-28 (11.2): depois das três etapas há a do par aproximado, e o pedaço do OCR sem par fica na saída como sobra em vez de impedir a troca.

### 3.8 Quando o nativo prevalece

No par por dobra ou por dígito trocado, o texto que fica é o nativo. O texto nativo de uma linha visível é o que o PDF diz; o OCR dessa mesma linha é a leitura da renderização desse texto. Uma divergência de dígito ali é erro de leitura do OCR. Na medição de 2026-11-22, 256 das 379 fichas com dígito tiradas do OCR tinham dígito diferente do nativo; as outras 123 eram iguais ou iguais pela dobra.

Exceção: texto nativo invisível (modo de renderização `Tr 3`, típico da camada de busca que outro programa de OCR deixa sobre um escaneado, ou `Tr 7`, que só recorta e também não pinta) não é a fonte de verdade. A linha com algum trecho invisível não é elegível (Q5, decidida).

### 3.9 A troca e o resto da página

1. Na linha do texto do OCR que corresponde à linha do tsv do campo (pela pré-condição 6), a linha é remontada assim: as palavras da linha (`strings.Fields`, pela pré-condição 6 iguais às do tsv) que vêm antes do campo, a linha nativa e as palavras que vêm depois, unidas por um espaço simples. A linha nativa entra como `linhasNativas` a devolve: o texto original (sem NFC), sem espaços nas pontas. Exemplo exato: linha do OCR `Fls. 12 assinado em 06/11/2025 por`, campo `assinado em 06/11/2025`, linha nativa `  assinado em 05/11/2025 ` dá `Fls. 12 assinado em 05/11/2025 por`. Duas linhas nativas na mesma linha do OCR, com campos disjuntos, trocam as duas, cada uma no seu lugar. As demais linhas do OCR, as vazias e a ordem ficam como estão. Com a regra de 2026-12-28 (11.2.3 e 11.2.4), as sobras vêm logo depois da linha nativa, e o campo espalhado por várias linhas do tsv entra no lugar da primeira palavra dele.
2. O texto resultante passa pela R100m com as linhas trocadas marcadas como presentes e com as fichas delas já consumidas antes do laço (`consumido` começa com elas). **Uma linha não trocada só conta como presente se também conta como presente na R100m sobre o texto original do OCR.** A presença da R100m (o laço de `juntarOCRComNativo` sobre o texto original, sem nenhuma troca) é calculada antes, na mesma página. Na passada sobre o texto modificado, a condição da R100m é testada primeiro: a linha que a R100m dava como ausente é ausente na RBc, é inserida e **não consome nenhuma ficha**; só a linha presente na R100m passa ao teste de contagem sobre o texto modificado, e só ela consome, se passar. A linha sem fichas que está presente na R100m é testada de novo, com o `Contains` de `linhaNativaPresente` (`pdf_juncao.go:132-133`) sobre o texto modificado. Quando nenhuma linha falta, o atalho de `juntarOCRComNativo` (`pdf_juncao.go:178-179`) devolve o texto modificado, como devolve hoje o texto do OCR. A âncora, as quatro regras de colocação e `linhasAcima` não mudam. Esta regra dá a garantia por linha da decisão d2 do dono (ver o fim de 3.9).
3. **Inserção induzida pela troca.** Uma linha nativa `L2` que na R100m contava como presente graças às fichas do campo trocado (`L2` repete palavras de `L`) perde essas ocorrências: elas saíram com o campo, e as da linha nativa de `L` já estão consumidas. `L2` passa a ser inserida. Há repetição, não perda: as fichas de `L2` estão na linha inserida. Um caso de tabela (7.3, caso 13) fixa isso, e a medição conta essas inserções (8.2).

4. **Por que a regra do item 2.** Sem ela, a troca pode liberar uma ocorrência que a R100m dava a outra linha. Exemplo (caso 17): nativo `Processo 2025` (`L`) e `Ano 2025 de` (`L4`); OCR `Processo 2O25` na faixa de `L` e `Ano 2025` fora de qualquer faixa. Na R100m, `L` é presente e consome o único `2025` (o da segunda linha), `L4` falta e é inserida: o `de` está na saída. Na RBc, `2O25` faz par pela dobra, `L` é trocada com as fichas dela já consumidas, e o `2025` da segunda linha fica livre: `L4` passaria a contar como presente pelas fichas (`ano`, `2025`) e o `de`, que não é ficha, sumiria. A R100m inseria `L4` inteira; a RBc a deixaria de fora. Com a regra, `L4` continua inserida.

**O que a RBc preserva (decisão d2 do dono, 2026-12-01: "Por linha + fichas zero").** Duas garantias, as duas por construção:

- **Por linha.** Toda linha nativa que a R100m insere sai inteira na saída da RBc: ou foi trocada (a linha nativa entra no lugar do campo, inteira), ou é inserida, porque a regra do item 2 a mantém ausente.
- **Fichas zero.** Nenhuma ficha nativa se perde, no absoluto: a linha trocada está na saída por inteiro; a linha presente tem ocorrências próprias no texto modificado, que vai inteiro para a saída; a linha ausente é inserida.

**Pedaço curto, só informativo.** Um pedaço curto só de letras (`de`, `a`) não é ficha, e nem a R100m o protege por construção. A RBc pode ter menos ocorrências dele na saída que a R100m, e isso é aceito: a R100m só o "preserva", às vezes, porque insere a linha nativa e mantém o campo do OCR, ou seja, porque duplica a linha. Exemplo (caso 18 de 7.3): nativo `Prazo de 2025` e `Ver de plano`; OCR `Prazo de 2O25` e `Ver plano anexo`. A R100m dá `Prazo de 2O25\nPrazo de 2025\nVer plano anexo` (dois `de`); a RBc dá `Prazo de 2025\nVer plano anexo` (um `de`). O `de` de `Ver de plano` falta nas duas regras; na R100m, a falta fica escondida pelo `de` duplicado. A contagem por (página, pedaço curto) contra a R100m sai no relatório da medição (8.2), mas não é critério.

**OCR.** A RBc não perde palavra do OCR sem par: só sai o que o pareamento de 3.7 explicou.

## 4. Posição do texto nativo: o que existe e o que falta

Hoje cada `trecho` guarda `x`, `y`, `fimX` e `tamanho` em coordenadas da página (`pdf_texto.go:183-189`), Forms incluídos (`interpretarPagina`, `pdf_texto.go:554-599`). As linhas são montadas por `paraCadaLinha` (`pdf_texto.go:666-692`), que passa a `f` só a linha de base e o texto. Nada disso chega à junção: `extrairNativoContando` (`pdf_texto.go:623-636`) devolve só o texto, as métricas e `linhasAcima`. A posição por linha **precisa ser guardada**.

O que muda:

- `trecho` ganha `horizontal bool` e `invisivel bool`. Em `mostrar` (`pdf_texto.go:296-307`), com `m = tm × ctm`: horizontal quando `m[0] > 0`, `m[3] > 0`, `|m[1]| ≤ 0,001·|m[0]|` e `|m[2]| ≤ 0,001·|m[3]|` (sem giro, sem espelho, sem inclinação). `invisivel` quando o modo de renderização é 3 ou 7. Isso pede ao interpretador tratar o operador `Tr`: o modo fica em `estadoForm` (`pdf_texto.go:243-253`), então é salvo e restaurado em torno de cada Form (`rodarForm`, `pdf_texto.go:494` e `503`); e é salvo e restaurado em `q`/`Q`, que hoje só empilham a CTM (`pdf_texto.go:317-323`), então a pilha passa a guardar a CTM e o modo. Começa em 0 em cada página. O `Tr` só marca o trecho: não muda o texto extraído, nem `metricasPagina`, nem `linhasAcima` (teste de não regressão em 7.2).
- `paraCadaLinha` passa também os trechos da linha a `f`. `montarEContar` monta, além do texto, um `[]linhaNativaPos` com uma entrada por linha emitida: `texto` (a linha montada), `x0` (menor `x`), `x1` (maior `fimX`), `y` (a linha de base que `paraCadaLinha` já usa), `tam` (maior `tamanho`), `elegivel` (todos os trechos horizontais e visíveis).
- Uma `geometriaNativa{caixaMedia, caixaCrop caixa; temCrop bool; rotacao int; userUnit float64; linhas []linhaNativaPos}` sai de `extrairNativoContando` só quando a página tem imagem útil e métricas válidas (o mesmo caso em que `topo` é finito hoje, `pdf_texto.go:630`). Fora disso, nil, sem custo. Desvio aceito no plano: ela viaja em `metricasPagina.geo`, para zerar junto com as métricas quando o texto vem do `GetTextByRow` e chegar a `analisarPagina` sem mudar a assinatura de `extrairNativoContando`.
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
- `aoConcluir`: sem `stdout`, não há `\f` em tempo real. Cada página do bloco é avisada quando o processo termina, na ordem (Q1, decidida). Só os blocos com página da junção passam por aqui (5.3); os outros mantêm o aviso página a página de hoje.

`RunOCRPaginas` e `RunOCR` não mudam.

### 5.2 Leitura do tsv (`lerTSV`, pura, em `internal/ocr`)

- Primeira linha: o cabeçalho `level page_num block_num par_num line_num word_num left top width height conf text`; diferente disso, tsv ilegível.
- Cada linha: pelo menos 12 colunas separadas por tab; `text` é a junção das colunas 12 em diante (um tab no texto não quebra a leitura). São validadas só as colunas `level`, `page_num`, `block_num`, `par_num`, `line_num`, `word_num`, `left`, `top`, `width` e `height`: inteiros ≥ 0. A coluna `conf` não é lida nem validada: o tesseract grava `-1` nos níveis 1 a 4 e um decimal no nível 5. Coluna validada inválida, ou `page_num` fora de `1..N`: tsv ilegível (todo o bloco).
- Nível 1 dá `Largura` e `Altura` da página. Página sem nível 1, com nível 1 repetido, ou com nível 5 antes do nível 1 dela: só essa página fica com `Caixas` nil. Nível 5 com texto em branco é ignorado. Os demais níveis são ignorados.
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
- `juntarOCRComNativo` passa a chamar uma interna `juntarComTrocadas(ocrText, nativo, linhasAcima, trocada []bool)`; com `trocada` nil, a saída é a de hoje, byte a byte (`casosJuntar` e o teste de propriedade não mudam). Desvio aceito no plano: a assinatura é `juntarComTrocadas(ocrText, nativo string, linhasAcima int, trocada, presencaOriginal []bool) (string, []bool)`; o quinto argumento é o vetor de presença da R100m que 3.9.2 já manda calcular, e o segundo retorno dá as linhas inseridas sem recalcular.
- Desvio aceito no plano: uma variável de pacote `aoRegistrarPagina func(task ocrTask, content string)`, nil em produção, é chamada por `registrarOCR` com o conteúdo final da página. Só o medidor a liga, para conferir o pipeline (8.1).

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

1. `lerTSV`, tabela. Caso válido com linhas no formato real: níveis 1 a 4 com `conf` `-1` e nível 5 com `conf` decimal (`96.123456`), duas páginas, `\r\n`, texto com tab, nível 5 em branco. Casos de erro do bloco inteiro: cabeçalho faltando ou trocado; coluna validada não numérica ou negativa; `page_num` fora da faixa; mais de 1 MiB por página. Casos de uma página só nil (a outra segue): sem nível 1; nível 1 repetido; nível 5 antes do nível 1; mais de 20.000 palavras.
2. Real, pulado com `-short`: `RunOCRPaginasComCaixas` na fixture `scripts/bench/fixtures/escaneado.pdf` (bloco de 1 página; a fixture tem uma só, e o bloco de 2 páginas usa um PDF gerado no teste com `scripts/bench/pdfgen`, desvio aceito no plano). Exige: textos iguais aos de `RunOCRPaginas`; `Caixas` não nil (pega a armadilha de `txt tsv` ignorados); tamanho do nível 1 a até 2 px de MediaBox × 150/72; cada linha não vazia do texto com `Fields` igual às palavras da linha do tsv.
3. Com um tesseract falso (costura do executável ou do runner, a escolher no plano): `saida.tsv` ausente dá `Caixas` nil e texto normal; `saida.txt` ausente dá erro.

### 7.2 `internal/etl`, geometria

Com `paginaComXObjects`, `imagemXObject` e `primeiraPagina` (já usados em `pdf_estrutura_test.go`):

- página com imagem útil e três linhas Helvetica em posições conhecidas: `x0`, `x1`, `y`, `tam` de cada linha, e linhas iguais a `linhasNativas` do texto;
- texto girado (`Tm` com rotação) e espelhado: `elegivel` falso;
- modos `3 Tr` e `7 Tr`: trecho invisível; `0 Tr` e `2 Tr`: visível;
- `q 3 Tr (A) Tj Q (B) Tj`: só `A` invisível (restaurado no `Q`);
- `3 Tr` dentro de um Form, e texto da página depois do `Do`: o texto da página volta ao modo de antes do Form; e `3 Tr` na página antes do `Do`: o texto do Form herda o modo invisível;
- não regressão (O2): para cada página dos testes existentes de `pdf_estrutura_test.go` e para uma página com `3 Tr`, o texto extraído, `metricasPagina` e `linhasAcima` são iguais aos da versão sem o `Tr` (o mesmo stream sem o operador `Tr`);
- `/CropBox` própria, herdada e maior que a MediaBox (recortada); `/Rotate 90` herdado; `/Rotate 45` e `/Rotate 90.5`; `/UserUnit 2`;
- página sem imagem útil: `geo` nil.
- Real, pulado com `-short`: um PDF sintético com `/CropBox` menor que a MediaBox, renderizado pelo `pdftoppm` embutido. Fixa que ele usa a MediaBox (3.3) e confere que 3.3 a reconhece.

### 7.3 `internal/etl`, `juntarPosicional` (pura, `geo` e `caixas` montados no teste)

Casos de tabela, cada um com a saída exata (com a regra de 2026-12-28, os casos 3c a 3f, 4, 5, 14, 15b e 16a passam a trocar, com sobra ou pela geometria; a tabela guarda as duas saídas, e P2 aceita o par aproximado, 11.3):

1. Campo idêntico à linha nativa: a linha nativa substitui o campo e não aparece duas vezes.
2. `06/11/2025` no OCR, `05/11/2025` no nativo: sai o nativo.
3. Dobra: `O5`, `l2`, `S0` contra `05`, `12`, `50`. Dobra com dígito trocado, contados depois da dobra: `2O25` contra `2026` faz par. Pedaço do OCR sem dígito: OCR `lo` contra nativo `10`, OCR `o` contra nativo `0`, OCR `sol` contra nativo `501` e OCR `obs` contra nativo `085` não fazem par (nenhuma troca).
4. Campo com uma palavra sem par: nenhuma troca, saída igual à R100m.
5. Campo em duas linhas do tsv, ou com palavra não atribuída no meio: nenhuma troca.
6. Palavra fora da faixa vertical ou alta demais: não atribuída, fica.
7. Campo no meio de uma linha do OCR: o exemplo exato de 3.9.1 (`Fls. 12 assinado em 06/11/2025 por` vira `Fls. 12 assinado em 05/11/2025 por`, com a linha nativa vinda com espaços nas pontas).
8. Duas linhas nativas na mesma linha do OCR: as duas trocadas.
9. Linha nativa em NFD: troca, e o texto que sai é o original.
10. Linha trocada com fichas repetidas em outra linha nativa ausente: a ausente é inserida, a trocada não se repete.
11. Uma falha por pré-condição (caixas nil, geo nil, `/Rotate` 90, `/Rotate` não múltiplo de 90, `/UserUnit` 2, caixa não reconhecida, linhas nativas desalinhadas, texto do OCR desalinhado do tsv): saída igual a `juntarOCRComNativo`, byte a byte.
12. Linha nativa invisível (`Tr 3` ou `Tr 7`) ou girada: não é trocada.
13. Inserção induzida (3.9.3): nativo `Processo 5001234 assinado hoje` (`L`) e `Processo 5001234` (`L2`), `linhasAcima` 0; OCR de uma linha, `Processo 5001234 assinado`, toda na faixa de `L`. Na R100m, `L` falta (`hoje`) e é inserida antes da âncora de `L2`, que conta como presente pelas fichas do OCR: `Processo 5001234 assinado hoje\nProcesso 5001234 assinado`. Na RBc, o campo é trocado por `L`, as fichas de `L` são consumidas e `L2` passa a ser inserida depois da âncora de `L`: `Processo 5001234 assinado hoje\nProcesso 5001234`. Repetição, nenhuma ficha nativa perdida.
14. Dígito trocado acima do limite: OCR `1999`, nativo `2025` (4 posições diferem, limite 2), na mesma faixa: não faz par, nenhuma troca, saída igual à R100m.
15. Carimbo da imagem na faixa de uma linha nativa: a imagem tem uma data `12/03/2024` que o OCR lê na altura da linha nativa `Data: 12/08/2024`, sobreposta a ela. Fixa o que acontece: com o campo todo pareado (`12`, `03`→`08` dentro do limite, `2024`), o nativo prevalece. O caso documenta esse risco (seção 9) e prova que um campo com qualquer palavra a mais (`Data: 12/03/2024 Cartório`) não troca.
16. Texto nativo coberto pela imagem (desenhado antes dela, invisível na renderização), linha nativa `Protocolo 2024`. (a) O OCR lê na faixa o que a imagem mostra, `RECEBIDO`: sem par, nada é trocado. (b) O OCR lê `Protocolo 2021`: faz par (1 dígito de 4) e o nativo escondido prevalece. O caso fixa esse comportamento, que é o segundo risco de pareamento da seção 9.
17. Linha que a R100m inseria não vira presente (3.9.4): nativo `Processo 2025` e `Ano 2025 de`, `linhasAcima` 0; OCR `Processo 2O25` (as duas palavras na faixa da primeira linha nativa) e `Ano 2025` (fora de qualquer faixa). R100m: `Processo 2O25\nAno 2025 de\nAno 2025`. RBc: `Processo 2025\nAno 2025 de\nAno 2025`. Sem a regra de 3.9.2, a RBc daria `Processo 2025\nAno 2025` e deixaria de fora a linha `Ano 2025 de`, que a R100m inseria; o caso falha se a regra sair.
18. Pedaço curto a menos que na R100m, aceito (3.9, "Pedaço curto"): nativo `Prazo de 2025` e `Ver de plano`, `linhasAcima` 0; OCR `Prazo de 2O25` (na faixa da primeira linha nativa) e `Ver plano anexo` (fora de qualquer faixa). R100m: `Prazo de 2O25\nPrazo de 2025\nVer plano anexo`. RBc: `Prazo de 2025\nVer plano anexo`. A linha que a R100m inseria (`Prazo de 2025`) sai inteira, e nenhuma ficha se perde.

Propriedade (gerador aleatório com semente fixa, mesmo estilo de `TestJuntar_NuncaPerdeLinhaNativa`): linhas nativas fictícias; o OCR de cada uma é uma cópia com defeitos sorteados (dígito trocado, dobra, palavra a menos, palavra a mais, caixa deslocada para fora da faixa); linhas só do OCR (o texto da "imagem") no meio. O oráculo tem o próprio cortador de pedaços e o próprio pareamento por força bruta (campos de até 6 pedaços, com o mesmo limite de dígitos de 3.7, contado depois da dobra, e dobra e dígito trocado só para pedaço do OCR com dígito) e não chama nada de `pdf_juncao.go` nem de `lingua.go`. Propriedades:

- P1: cada ficha nativa, contada com repetição, aparece na saída pelo menos tantas vezes quanto no nativo;
- P2: todo pedaço do OCR que some da saída (contagem no OCR maior que na saída, descontado o que a linha nativa trocada traz) tem um par distinto na linha nativa que entrou no lugar dele (desvio aceito no plano: o oráculo confere pela união das linhas trocadas da página, por busca exata; os pares que a RBc declara, cada um com o índice da sua linha, precisam ser exatamente os pedaços tirados e consomem dos pedaços dessa linha);
- P3: com `caixas` nil, a saída é a da R100m.
- P4 (por linha): toda linha nativa que a R100m insere está na saída da RBc. A conta usa os índices (em `linhasNativas`) que `juntarPosicionalDetalhado` devolve (8.1): para cada índice `i` ausente na R100m (a linha que a R100m insere), `i` está entre as linhas trocadas ou entre as inseridas na RBc. Os índices não são aceitos sem conferência; o teste exige também:
  - (a) a presença na R100m, recalculada sobre o texto original do OCR pelo mesmo auxiliar que `juntarOCRComNativo` usa, é igual ao vetor devolvido. O auxiliar é o primeiro laço de `juntarOCRComNativo` (`pdf_juncao.go:172-177`), extraído para uma função não exportada que as duas chamam. A extração é refatoração pura, em commit próprio, com os testes atuais de `pdf_juncao_test.go` passando sem mudança antes e depois. Um teste curto do auxiliar confere duas coisas: ele devolve o vetor também quando nenhuma linha falta, caso em que `juntarOCRComNativo` retorna antes (`pdf_juncao.go:178-179`); e cada linha que ele marca `false` aparece na saída da R100m;
  - (b) cada índice trocado ou inserido casa com uma **ocorrência** de `strings.TrimSpace(linhasNativas[i])` numa linha da saída da RBc, e o trecho casado é tirado dessa linha antes do índice seguinte (o consumo é de ocorrências de texto, não de linhas inteiras). Para tirar o trecho, ele é trocado por um único `\x00`, que não aparece no texto; assim um índice seguinte não casa atravessando o corte. Antes de começar, o teste confere a premissa: se a saída ou alguma `linhasNativas[i]` contiver `\x00`, a P4 reprova (o gerador da P4 não produz esse caractere). A busca percorre as linhas da saída na ordem da saída e fica com a primeira linha que contém o texto; dentro dela, fica com a primeira ocorrência. Os índices são processados do texto mais longo ao mais curto; no empate, pelo menor índice. O caso 8 de 7.3 (duas linhas nativas trocadas numa só linha do OCR) passa: as duas ocorrências estão em trechos disjuntos da mesma linha, e a primeira é tirada antes de a segunda ser procurada;
  - (c) as trocadas e as inseridas não se cruzam.
  Qualquer divergência reprova. Limites de (b): a ordem gulosa pode dar falso negativo num caso patológico de substring (a ocorrência escolhida para um índice, a primeira da linha, cai sobre o trecho de que outro índice precisaria, e outra escolha teria servido aos dois); aí o teste ou a medição falha de forma ruidosa e o caso é investigado. Não há falso positivo: todo índice aceito tem uma ocorrência própria na saída. Numa linha nativa sem ficha (só pontuação ou letras soltas), (b) só prova presença fraca, porque o texto curto pode casar em qualquer lugar; as fichas são cobertas pela P1. O gerador inclui os padrões dos casos 17 e 18 (a mesma ficha numa linha trocada por dobra e numa linha só do OCR; uma linha nativa com pedaço curto que repete o do campo).

### 7.4 `internal/etl`, despacho (lote falso, sem tesseract)

- Bloco sem tarefa com `geo` usa o lote de hoje; bloco com uma tarefa com `geo` usa `loteCaixas` inteiro.
- `loteCaixas` nil: comportamento de hoje.
- Bloco por `loteCaixas` cujo OCR falha (erro do lote, como hoje): refeito página a página; a tarefa com `geo` vai por `loteCaixas` de uma página, as outras pelo runner; cada página avisada uma vez no progresso.
- tsv ilegível: `loteCaixas` devolve os textos com `Caixas` nil e sem erro; o bloco não é refeito, e cada página da junção sai pela R100m.
- Caixas de página sem `geo` não chegam a `conteudoAposOCRComCaixas`.

### 7.5 Ponta a ponta sintético (pulado com `-short`, OCR real)

PDF montado no teste: uma imagem com texto fictício desenhado com `basicfont` (como `scripts/bench/pdfgen`) cobrindo uns 60% da página, e abaixo dela três linhas nativas Helvetica em português com mais de 100 bytes no total (uma com data e número), para cair em `motivoImagemDescoberta` (`fDesc ≥ 0,30`, `fTxt ≤ 0,10`) e não em isca. Exige: motivo `imagem_descoberta`; `geo` e `caixas` presentes; cada linha nativa aparece na saída exatamente uma vez e igual ao original; as palavras do texto da imagem que o OCR leu continuam lá; categoria e `Leitura` iguais às de hoje.

## 8. Medição nos ZIPs reais (roda a sessão principal)

### 8.1 Medidor

Versionado, sem o prefixo `zz_` (mudança aceita na fase de plano; antes a spec previa um `zz_rbc_medir_test.go` fora do git). O `TestMedirRBc` fica em `internal/etl/rbc_medir_test.go`, com `//go:build medir` só nesse arquivo, e roda só com a tag e a variável `EPROCIA_RBC_DIR` (`go test -tags medir ./internal/etl -run TestMedirRBc -v -timeout 0`); o gate não usa a tag. Os auxiliares e os testes deles ficam em `internal/etl/rbc_medir_aux_test.go`, sem tag, para o gate compilá-los e rodá-los com dados sintéticos. O arquivo não tem dado real. A saída (`EPROCIA_RBC_SAIDA`, ou uma pasta em `os.TempDir()`) precisa ser absoluta e não pode ter `.git` (arquivo ou pasta) nem `go.mod` nela ou em nenhum ancestral; senão o teste falha. Durante a medição, o `slog` é descartado (salvos e restaurados `slog.Default()`, `log.Writer()` e `log.Flags()`, sem `t.Parallel`). Imprime só contagens e nomes de regra: nunca texto, nome de arquivo ou caminho. Para cada PDF dos ZIPs da pasta:

1. `analisarPagina` com OCR ligado; ficam as páginas com `motivoImagemDescoberta`, cada uma com a `ocrTask` que o `ParsePages` agendaria.
2. OCR real com `RunOCRPaginasComCaixas`, em blocos como na produção; texto e tsv guardados num cache na pasta de saída (nunca no repositório), para repetir a junção sem refazer o OCR.
3. Para cada página: saída da R100m e da RBc pelo mesmo caminho da produção (`conteudoAposOCRComCaixas`, sem caixas e com elas), que passa pela reserva de OCR em branco ou ilegível e pelo despacho por motivo, e o tempo de cada junção (20 repetições).
4. Tempo de OCR: cada bloco pelo caminho de hoje (`RunOCRPaginas`, `stdout`) e pelo novo, 3 repetições alternando a ordem, mesmo modo (`normal`).
5. Conferência com o pipeline: por ZIP, numa execução de `ProcessarEntrada` com a RBc ligada e o OCR servido do cache, o conteúdo de cada página da junção (pelo gancho `aoRegistrarPagina`, 5.3) tem de ser igual ao que o medidor calculou. Uma diferença conta como divergência e reprova (8.3).

O medidor precisa que `juntarPosicional` exponha, só para ele, um resultado com: a razão da queda (enum); os índices (em `linhasNativas`) das linhas trocadas; os índices das linhas inseridas na RBc; a presença de cada linha na R100m sobre o texto original (o vetor que 3.9.2 já calcula); e, para cada pedaço do OCR tirado, o tipo do par (igual, dobra, dígito trocado), se tem dígito, no dígito trocado quantas posições diferem, e o índice da linha nativa do par. Um `juntarPosicionalDetalhado` não exportado, que `juntarPosicional` chama, resolve sem custo na produção.

Dados reais: o cache e a pasta de trabalho têm texto real de processo. Ao fim da medição, a sessão principal apaga os dois.

A linha de base (R100m) sai do medidor no commit que o cria, antes de qualquer mudança da RBc; depois da RBc, as contagens da R100m precisam dar os mesmos números (os tempos ficam fora dessa comparação).

Desvios aceitos no plano (`docs/superpowers/plans/2026-12-01-rbc-juncao-posicional.md`, seção "Divergências") que mudam o que esta spec dizia: `geo` em `metricasPagina.geo` (4); `juntarComTrocadas` com 5 argumentos e 2 retornos e o gancho `aoRegistrarPagina` (5.3); o bloco de 2 páginas de 7.1.2 num PDF gerado; a P2 pela união das linhas trocadas, com os pares declarados (7.3); `sem caixas` e `tsv ilegível` num contador só (8.2).

### 8.2 Métricas (por regra, R100m e RBc, só contagens)

- Páginas na junção; páginas em que a RBc agiu; quedas por razão (sem caixas e tsv ilegível num contador só, `queda.sem_caixas`, desvio aceito no plano porque `PaginaOCR` não diz por que `Caixas` é nil; sem geo, rotação, UserUnit, caixa não reconhecida, linhas nativas desalinhadas, OCR desalinhado do tsv).
- Linhas nativas, palavras nativas, fichas nativas, fichas nativas com dígito.
- **Palavra nativa** é todo pedaço (sequência de letras e dígitos de qualquer tamanho, em NFC, normalizado por `normalizarPalavra`). **Ficha** é como em `fichasDoTexto` (3 runas ou mais, ou com dígito); é a contagem de 2026-11-22.
- **Item** é uma palavra (pedaço) ou uma ficha, conforme a contagem; tudo se conta **por página**. A perda de um item numa página é `max(0, ocorrências no nativo − ocorrências na saída)`, e o total é a soma sobre itens e páginas.
- **Palavras nativas perdidas** (por pedaço), **fichas nativas perdidas** e **fichas nativas com dígito perdidas**, por regra.
- **Linhas inseridas pela R100m que não saem inteiras na RBc** (contador de aceite, 8.3.1): por página, os índices de linha nativa ausentes na R100m que não estão nem entre as linhas trocadas nem entre as inseridas na RBc, pelos índices que `juntarPosicionalDetalhado` devolve (8.1); a mesma conta da P4 de 7.3, com as mesmas três conferências: (a) presença na R100m recalculada sobre o texto original igual ao vetor devolvido; (b) cada índice trocado ou inserido casa com uma ocorrência de `strings.TrimSpace(linhasNativas[i])` numa linha da saída, tirada da linha antes do índice seguinte (o trecho casado é trocado por um único `\x00`, que não aparece no texto, para nenhum índice seguinte casar atravessando o corte; se a saída ou alguma `linhasNativas[i]` contiver `\x00`, a medição reprova), do texto mais longo ao mais curto e, no empate, pelo menor índice; a busca segue a ordem das linhas da saída, fica com a primeira linha que contém o texto e, dentro dela, com a primeira ocorrência; (c) trocadas e inseridas sem cruzamento. Se (a), (b) ou (c) divergir dos índices, a medição falha. Os limites de (b) são os da P4: falso negativo possível num caso patológico de substring (falha ruidosa, investigada), nenhum falso positivo, e presença só fraca nas linhas sem ficha, cujas fichas ficam a cargo da contagem de fichas perdidas.
- Informativo: pares (página, pedaço curto) em que a RBc tem menos ocorrências na saída que a R100m (3.9, "Pedaço curto"); não é critério.
- Linhas inseridas (R100m e RBc), linhas trocadas (RBc) e **inserções induzidas pela troca** (3.9.3): linhas nativas presentes na R100m e inseridas na RBc.
- Palavras repetidas: soma, por palavra, de `max(0, saída − max(nativo, OCR))`.
- Pedaços do OCR tirados, por tipo de par; destes, com dígito; com dígito diferente do nativo; os de dígito trocado divididos pela quantidade de posições que diferem (1, 2, 3 ou mais).
- **Palavras do OCR tiradas sem par** (o oráculo de 7.3 refaz o pareamento por conta própria).
- Bytes de saída das páginas da junção; páginas com saída diferente da R100m.
- Tempo da junção por página; tempo de OCR dos blocos com tsv, total e mediana por página, caminho de hoje contra o novo; tempo total de processamento de cada ZIP (`ProcessarEntrada` inteiro, OCR ligado, modo `normal`), com a RBc e sem ela (sem `loteCaixas`), 3 repetições alternando a ordem.
- Texto do `.txt` contra o `stdout`: blocos iguais e diferentes, palavras diferentes.

### 8.3 Critério de aceite

Obrigatórios (qualquer falha reprova):

1. Preservação, pela decisão d2 do dono ("Por linha + fichas zero"): na RBc, fichas nativas perdidas = 0 (absoluto; inclui as com dígito), e o contador "linhas inseridas pela R100m que não saem inteiras na RBc" (8.2) = 0. As palavras nativas perdidas por pedaço e a comparação por (página, pedaço curto) com a R100m são informativas, não critério.
2. Palavras do OCR tiradas sem par = 0. Desde 2026-12-28, com o par aproximado contado como par (11.3).
3. Texto do `.txt` igual ao do `stdout` em todos os blocos, e nenhuma divergência entre o conteúdo das páginas da junção que sai do pipeline e o do medidor (8.1, passo 5).
4. Tempo total de OCR dos blocos com tsv no máximo 3% acima do caminho de hoje, e tempo total por ZIP no máximo 3% acima do processamento sem a RBc (medianas das 3 repetições). Em 2026-11-27, os blocos ficaram em +0,9%.
5. Ganho (Q4, decidida pelo dono): palavras repetidas pelo menos 10% abaixo da R100m e bytes das páginas da junção abaixo da R100m, sempre com os dois contadores do item 1 em zero. Em 2026-11-22, −36% e −4,7%.

Informativo: páginas que caem na R100m, por razão. Se mais da metade cair, o relatório diz por quê antes de qualquer decisão.

## 9. Riscos

- **Regra reconstruída.** O código da RBc de 2026-11-22 sumiu. A regra desta spec segue a descrição da d1, com quatro mudanças para o lado conservador (pedaços curtos com par, Q3; linha invisível fora, Q5; limite de dígitos e dobra e dígito trocado só para pedaço do OCR com dígito, 3.7; presença condicionada à da R100m, 3.9.2). Os números podem sair diferentes da tabela de 2026-11-22; a medição da seção 8 decide.
- **Texto nativo errado.** Se o texto nativo visível não for o que a página mostra (fonte com `ToUnicode` errado, mas legível), o nativo prevalece sobre um OCR certo. O texto ilegível já vai ao OCR por outro motivo (`motivoIlegivel`), sem junção; o caso que sobra é a fonte com mapa errado mas com letras plausíveis. Mitigação: o pareamento exige par para todo pedaço, então só troca quando a diferença é de dobra ou de no máximo metade dos dígitos (3.7).
- **Carimbo ou data da própria imagem na faixa de uma linha nativa.** Se a imagem tem texto (um carimbo, uma data) na mesma altura de uma linha nativa sobreposta, o OCR pode ler o texto da imagem como campo dessa linha. Se todos os pedaços fizerem par (iguais, dobra ou dígito trocado dentro do limite), a leitura da imagem sai e fica o nativo: uma data da imagem diferente em um dígito some. Mitigação: o limite de dígitos (3.7), o campo inteiro precisa de par (uma palavra a mais da imagem impede a troca), e a medição conta os pares por dígito trocado pela quantidade de posições que diferem. Caso 15 de 7.3.
- **Texto nativo coberto pela imagem.** Texto desenhado antes da imagem não aparece na renderização, mas é visível para o extrator (não é `Tr 3` nem `Tr 7`). Se o OCR ler na faixa dele algo que faz par, o nativo escondido prevalece sobre o que a página mostra. Mitigação: as mesmas do item anterior; detectar a cobertura pediria comparar a ordem de pintura do texto e das imagens, fora desta spec. Caso 16 de 7.3.
- **Caixa renderizada errada.** Mitigada pela checagem do tamanho (3.3) e pelo teste real com CropBox (7.2).
- **Progresso mais grosso** nos blocos com tsv (Q1): até 20 páginas avisadas de uma vez.
- **Mudança de versão do tesseract** pode mudar o formato do tsv ou a igualdade entre `.txt` e `stdout`. O teste real de 7.1 pega as duas coisas.
- **Disco:** o tsv vai para a mesma pasta temporária do bloco, apagada no fim como hoje; cerca de 17 KB por página.

## 10. Decisões (2026-12-01)

Não há pergunta em aberto.

- **Q1. Progresso nos blocos com tsv** (orquestrador): (a) avisar as páginas do bloco quando o processo termina. Só os blocos com página da junção mudam. Descartadas: ler o `.txt` enquanto cresce; separar as páginas da junção em blocos próprios.
- **Q2. Dígito trocado faz par e o nativo prevalece** (dono): (a) sim. A revisão da rodada 1 acrescentou o limite de 3.7 (no máximo metade das posições com dígito, no mínimo 1).
- **Q3. Pedaços curtos sem dígito (`de`, `a`) no campo do OCR** (orquestrador): (a) também precisam de par.
- **Q4. Ganho mínimo para adotar** (dono): palavras repetidas pelo menos 10% abaixo da R100m e bytes das páginas da junção abaixo da R100m, sempre com a preservação de 8.3.1 (decisão d2: fichas nativas perdidas = 0 e nenhuma linha que a R100m insere fora da saída da RBc).
- **d2. O que a RBc preserva** (dono): "Por linha + fichas zero" (3.9). A contagem por pedaço curto contra a R100m é só informativa.
- **Q5. Texto nativo invisível** (orquestrador): (a) linha com trecho em `Tr 3` ou `Tr 7` não é trocada.

## 11. Adendo de 2026-12-28: a regra combinada

### 11.1 Decisão do dono

Pergunta de 2026-12-28, "RBc após as duas etapas: qual caminho levar à produção?". Resposta, ao pé da letra: "Combinada (sobra + par aproximado + geometria): 941 repetidas, aceitando par aproximado (distância 1, dígito exato) como par na 8.3.2".

A regra da RBc passa a ser a variante `combinada` do medidor da etapa 1 (`juntarVariante` com as três opções, `internal/etl/rbc_medir_variantes_test.go`). Este adendo prevalece sobre as seções 2, 3.6, 3.7, 3.9.1, 7.3 e 8.3.2 onde elas o contradizem. O resto da spec não muda: pré-condições (3.2), coordenadas (3.3), faixa (3.4), atribuição (3.5), elegibilidade (3.8), a passada da R100m sobre o texto trocado (3.9.2 a 3.9.4) e a preservação d2.

### 11.2 A regra

1. **Campo pela geometria.** O campo de `L` são todas as palavras do tsv atribuídas a `L` (3.5), na ordem do tsv. Não precisam ser contíguas nem estar numa só linha do tsv. Os itens 2 e 3 de 3.6 deixam de valer. Os itens 1 (não vazio) e 4 (pelo menos uma ficha) continuam.
2. **Pares.** As três etapas de 3.7 (igual, dobra, dígito trocado) continuam, na mesma ordem e com o mesmo consumo. Depois delas vem uma quarta, o **par aproximado**: o pedaço do OCR tem 4 runas ou mais, nenhum dos dois lados tem dígito, e a distância de edição (Levenshtein por runa, sobre os pedaços já normalizados) é no máximo 1, ou no máximo 2 quando o pedaço nativo tem 7 runas ou mais. Pedaço com dígito só faz par pelas etapas de 3.7: `50012345` contra `5001234` não faz par aproximado. Pedaço de 3 runas (`azo` contra `prazo`) também não.
3. **Troca com sobra.** O campo é trocado mesmo com pedaço do OCR sem par. Os pedaços sem par (as sequências de letras e dígitos do campo, em NFC, como estavam no OCR) ficam logo depois da linha nativa, na mesma linha, separados por espaço. Um campo sem nenhum par também é trocado: a linha nativa entra e o OCR do campo fica como sobra. O que não é letra nem dígito (pontuação, `%`, `§`, `$` e outros símbolos) sai com as palavras do campo; não é pedaço.
4. **Lugar da troca.** A linha nativa (e as sobras) entram no lugar da primeira palavra do campo. As outras palavras do campo saem das suas linhas do OCR. Uma linha do OCR que fica sem nenhuma palavra sai do texto. Com campo contíguo numa linha só, isso é a troca de 3.9.1.

"Conservador" (3.7) passa a querer dizer: nenhum pedaço do OCR sai sem par, contando o par aproximado como par. O pedaço sem par fica na saída.

### 11.3 Critério de aceite (8.3) com a regra nova

Os cinco obrigatórios de 8.3 continuam. Muda só o item 2: **palavras do OCR tiradas sem par = 0, com o par aproximado contado como par**. O oráculo de 7.3 (P2) e a chave `aceite.palavras_ocr_tiradas_sem_par` do medidor aceitam o par aproximado pela regra de 11.2.2, refeita por conta própria. Os pares aproximados saem numa chave própria, `rbc.pares_aproximados`, e os pedaços mantidos como sobra em `rbc.pedacos_mantidos`. O item 1 (fichas nativas perdidas = 0, sem tolerância, e nenhuma linha que a R100m insere fora da saída) não muda.

O medidor ganha uma conferência: em cada página avaliada, a saída da RBc de produção é igual à de `var.combinada` (`var.conferencia_combinada_divergente`; qualquer divergência reprova a rodada). Ela substitui `var.conferencia_base_divergente`, que comparava a variante sem opção com a produção: a produção deixou de ser a regra de 3.6/3.7. A variante sem opção continua presa aos casos de 7.3 por teste. As outras chaves `var.*` não mudam de definição; `var.*.palavras_ocr_tiradas_sem_par` segue pelo oráculo estrito, como na etapa 1, e `var.*.paginas_saida_diferente_rbc` passa a comparar com a combinada.

### 11.4 Números medidos (etapa 1, só contagens, `.orquestracao/rbc/medicao/etapa1-variantes.txt`)

170 páginas da junção. Rodada só de contagem: os tempos (8.3.4) ficam para a medição da produção.

| Chave | R100m | Combinada |
|---|---|---|
| palavras repetidas | 3.144 | 941 (−70%) |
| bytes | 274.973 | 261.921 (−4,7%) |
| fichas nativas perdidas | 0 | 0 |
| linhas inseridas | 534 | 308 |

Combinada, também: 599 linhas trocadas, 129 páginas em que agiu, 91 pares aproximados, 770 pedaços mantidos em 225 linhas trocadas com sobra, conferências P4 e de pedaços tirados com 0 erro. Pelo oráculo estrito da época, 91 pedaços do OCR saíram sem par: são os 91 pares aproximados, que 11.3 passa a aceitar.

### 11.5 Riscos novos

- **Par aproximado entre palavras diferentes.** `prazo` e `praza` fazem par; o nativo prevalece. A medição conta esses pares.
- **Sobra.** O pedaço do OCR sem par fica na saída depois da linha nativa, sem o que não é letra nem dígito. É repetição possível, não perda.
- **Campo pela geometria.** Uma palavra de outra linha do tsv atribuída a `L` sai do lugar dela e, se não tiver par, vai para depois da linha nativa.

