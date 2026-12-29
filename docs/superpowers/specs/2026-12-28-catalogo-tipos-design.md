# Catálogo de tipos para omitir (F-AC-13)

Data: 2026-12-28. Base lida: `origin/main` d9612bc. Achado de origem: F-AC-13 em `docs/revisao/2026-11-10-relatorio.md:3007`. O placeholder do campo atual já foi trocado num commit à parte (seção 9).

## 1. Problema

Hoje o usuário digita os códigos a omitir num campo de texto livre (`frontend/src/components/Settings.svelte:366-382`). Ele precisa lembrar os códigos, que não aparecem em lugar nenhum da interface. O campo aceita qualquer coisa: `normalizarTipos` (`Settings.svelte:97-103`) e `config.NormalizarTipos` (`internal/config/config.go:20-29`) só separam, tiram espaços e põem em maiúsculas. "EXTRATO" ou "EXTR;COMP" é salvo sem aviso e nunca casa com nada.

Decisões do dono:

- 2026-11-09: "a lista já vem com alguns tipos, e cresce com os tipos de documento que já apareceram nos processos."
- 2026-11-18: "a direção é o catálogo de tipos que cresce com os tipos já vistos nos processos (binding novo no Go)."
- 2026-12-28: a lista vem de "Vistos + lista fixa dos códigos comuns do Eproc"; o campo livre continua, "junto do catálogo"; o catálogo fica "em um arquivo à parte" (não no `config.json`).

## 2. De onde vem o tipo

O código é o que o pipeline já usa para omitir. `tipoDocumento` (`internal/etl/formatter.go:55-60`) tira do nome do arquivo a extensão, o prefixo "Evento N - " (`eventPrefixRegex`, `formatter.go:40`) e os dígitos finais, e põe em maiúsculas: "Evento 3 - EXTR2.pdf" vira `EXTR`. `tipoOmitido` (`internal/etl/pipeline.go:285-291`) compara esse código, por igualdade, com `cfg.OmitirTipos`.

**Quando é registrado como visto.** No mesmo laço de pré-população em que o pipeline decide os omitidos (`pipeline.go:476-485`), single-threaded, antes da pré-contagem. Para cada arquivo do item, o código entra no catálogo se:

1. o arquivo não é PDF avulso (`!f.Avulso`): PDF solto não tem tipo, e a omissão também não vale para ele;
2. o nome começa com "Evento N - " (`eventPrefixRegex` casa). Sem o prefixo, `tipoDocumento` devolve o nome inteiro em maiúsculas, que não é um código do Eproc;
3. o código passa em `CodigoValido` (seção 5.3).

Documento omitido também é registrado: ele foi visto, e o usuário precisa poder desmarcá-lo. O registro roda uma vez por execução do item. Um Reprocessar conta de novo.

O pipeline não conhece o catálogo. Ele recebe um gancho, `Pipeline.AoVerTipos func(codigos []string)`, chamado uma vez por item ZIP com os códigos distintos, ainda na goroutine do item. O `App` liga o gancho ao catálogo. Assim `internal/etl` não ganha dependência nova, e o teste do pipeline confere só a lista entregue.

## 3. O arquivo à parte

Pacote folha novo, `internal/tipos` (só stdlib; não importa `etl`, `config` nem `net`), no modelo de `internal/historico`.

- **Nome:** `tipos.json`, na pasta de dados (`App.pastaDados`, `%AppData%\eprocIA`, `main.go:107`). Sem pasta de dados, o catálogo fica só em memória.
- **Formato:**
  ```json
  {"versao": 1, "tipos": [{"codigo": "EXTR", "vezes": 12, "visto_em": "2026-12-28"}]}
  ```
- **O que guarda, e só isso:** o código; `vezes`, quantas execuções de ZIP o tinham (ordena a lista, os mais frequentes primeiro); `visto_em`, a data local da última vez, sem hora (decide quem sai quando o limite estoura). Nenhum nome de arquivo, processo ou parte. Os códigos fixos não são gravados; eles vêm da constante.
- **Limite:** 300 códigos. Ao passar, saem os de `visto_em` mais antigo (empate: menor `vezes`, depois ordem alfabética). Um código marcado em `OmitirTipos` nunca é cortado da tela, porque a tela junta o catálogo com a config (seção 5.1).
- **Gravação atômica:** temporário `tipos-*.tmp` na mesma pasta, `Sync`, `Close` e rename por cima, com uma nova tentativa do rename após 200 ms, como `historico.Gravador.escreverLocked` (`internal/historico/gravador.go:218-256`). Falhando, apaga o temporário. A abertura apaga `tipos-*.tmp` que tenham sobrado.
- **Quando grava:** com atraso de 1 s depois do último registro (debounce), para não pôr disco no caminho do item. `Fechar` grava o que estiver pendente; o `App` o chama no `shutdown` e antes da troca de versão, junto do histórico.
- **Arquivo corrompido:** JSON ilegível é renomeado para `tipos.json.corrompido-<data-hora>` e o catálogo começa vazio (os fixos continuam). `versao` acima de 1 ou erro de leitura que não seja "não existe": o catálogo carrega vazio e fica protegido, sem gravar por cima, até o fim da sessão. Um código inválido dentro de um arquivo legível é descartado na carga.
- **Falha de gravação:** vai só ao log (`slog`, sem caminho de usuário). O catálogo é uma conveniência; perder um registro não afeta nenhum TXT. Não há aviso na tela.
- **Concorrência:** a fila processa um item por vez (`etl.Queue`), mas o binding de leitura roda em outra goroutine do Wails. O catálogo tem um `sync.Mutex` próprio. `Registrar` só atualiza o mapa em memória e agenda a gravação; nunca bloqueia em disco nem chama a fila. `Listar` devolve uma cópia. Não há lock compartilhado com `q.emitMu` nem com o histórico.

## 4. A lista fixa

Constante no Go, `tipos.Fixos`, com os códigos que a documentação do projeto já cita como códigos do Eproc:

| Código | Fonte no repositório |
|---|---|
| `INIC` | `PRD.md:93` e `:103` (exemplo "Evento 1 - INIC1", petição inicial) |
| `EXTR` | `docs/superpowers/specs/2026-11-08-higienizacao-design.md:135` |
| `COMP` | mesma linha |
| `PRONT` | mesma linha |

Nenhum outro código entra sem fonte: os nomes dos testes (`SENT`, `PET`, `PROC`, `LAUDO`, `DESPADEC`, `OUT`...) são fictícios e não provam que o Eproc os usa. A lista e as descrições são pergunta ao dono (p1, p2).

**Junção com os vistos.** A lista mostrada é a união, sem repetição, de três fontes: os códigos de `OmitirTipos`, os fixos e os vistos. Ordem: primeiro os vistos, por `vezes` decrescente e depois alfabética; em seguida os fixos ainda não vistos, em ordem alfabética; por último os de `OmitirTipos` que não estão em nenhuma das duas, com a marca "ainda não visto". Um fixo que já apareceu ocupa a posição de visto. A ordem não muda enquanto o painel está aberto: ela é calculada ao montar e ao receber o evento do catálogo, nunca ao marcar.

## 5. Interface e bindings

### 5.1 Bindings novos no `App`

Arquivo novo `app_tipos.go`, fino, como `app_historico.go`:

- `GetTiposConhecidos() []tipos.Tipo`, com `Tipo{Codigo string "codigo"; Fixo bool "fixo"; Vezes int "vezes"; VistoEm string "visto_em"}` (`vezes` 0 e `visto_em` vazio para fixo não visto). Devolve fixos + vistos já ordenados (seção 4). Nunca erro: sem arquivo, devolve só os fixos.
- Evento `tipos:catalogo`, emitido quando um registro acrescenta um código que não estava na lista (só contagem nova não emite). O frontend chama `GetTiposConhecidos` de novo ao receber.

A gravação da escolha continua por `SaveConfig` com `omitir_tipos`, sem binding novo: `OmitirTipos` segue sendo a única coisa que o pipeline lê. Depois do binding, `wails generate module`.

### 5.2 Controle na tela

No bloco Processamento, no lugar do campo atual:

- `fieldset` com `legend` "Omitir documentos dos tipos" (ícone `EyeOff` e o `Salvo` como hoje) e a ajuda "O documento vira um aviso no texto e não é lido." ligada por `aria-describedby`.
- Uma lista de chips em `flex-wrap`, cada um uma caixa de seleção nativa dentro do `label` (fica nativa para o leitor de tela; a aparência de chip é CSS): altura 22 px, `--fs-meta`, raio 4 px. Marcado: `EyeOff` 12 px, fundo `--accent-soft`, borda `--accent-line`, texto `--accent-text`. Desmarcado: borda `--border-strong`. O "ainda não visto" vai no nome acessível (`.sr-only`) e num traço tracejado da borda, não só na cor. O `title` mostra "Visto N vezes, último em DD/MM".
- Marcar ou desmarcar salva na hora (`handleSave('omitir')`) e anuncia na região `role="status"` existente: "EXTR omitido" ou "EXTR volta a ser lido".
- Campo "Outro código" (`type="text"`, `aria-label` "Outro código de tipo", placeholder "Outro código") com o botão "Adicionar" (`Plus` 12 px). Enter adiciona. O código adicionado vira um chip já marcado.
- Até duas linhas de chips à vista; passando disso, botão "Ver todos (N)" com `aria-expanded`, que mostra o resto. Os marcados ficam sempre à vista, mesmo além das duas linhas, para o usuário ver o que está omitido.
- Entrada de chip: `fade` em `--dur-fast`; nada com `prefers-reduced-motion`.

### 5.3 Código digitado

`CodigoValido`: de 2 a 16 caracteres, só `A-Z` e `0-9`, começando por letra, depois de normalizado (maiúsculas, sem espaços). A mesma regra existe em Go (`tipos.CodigoValido`) e em JS (`src/lib/tipos.js`), com uma tabela de casos comum aos dois testes. Dígitos no fim são cortados antes, como faz `tipoDocumento` ("EXTR2" vira `EXTR`), e o campo diz isso.

- **Inválido** (vírgula, ponto e vírgula, acento, tamanho): recusado, não salva. O campo ganha `aria-invalid="true"` e a ajuda dele diz o motivo ("Use só letras e números, sem espaço").
- **Válido e fora do catálogo:** aceito e salvo, com a ajuda "Ainda não apareceu em nenhum processo; será omitido quando aparecer.". Justificativa: o dono pediu o campo livre justamente "para um tipo que ainda não apareceu"; recusar o tiraria de uso, e salvar calado repetiria o problema do F-AC-13 (o usuário não saberia que o código nunca casou).
- **Config antiga com código inválido** ("EXTR;COMP"): `config.NormalizarTipos` continua tolerante na carga, para não perder a escolha. A tela mostra o chip marcado com a marca "código inválido; nunca casa" e o usuário o desmarca. Não há migração.

### 5.4 Acessibilidade e 800x600

- Teclado: Tab passa pelos chips (caixas nativas, Espaço marca), pelo "Ver todos", pelo campo e pelo botão. Anel de foco `2px` `--focus-ring` afastado `2px`.
- Contraste conferido por `frontend/contraste.test.mjs` para os pares novos do chip, nos dois temas.
- Em 800x600 o painel tem 280 px (`DESIGN.md` 5.3). Um chip de 4 a 6 letras em `--fs-meta` mede uns 50 px; cabem 4 por linha, 8 em duas linhas. O painel já rola na altura mínima; o "Ver todos" evita que o bloco Processamento cresça sem fim. A captura de 800x600 entra no gate visual, antes e depois.

## 6. O que não muda

- `OmitirTipos` (`models.Config`, `config.json`) continua sendo o que o pipeline lê; `tipoOmitido` e o marcador `[documento omitido: ...]` não mudam.
- PDF avulso continua não omitido e não é registrado.
- `config.NormalizarTipos` e o overlay de `LoadFromFile` não mudam.
- A telemetria não recebe códigos (só a contagem `TiposOmitidos`, `internal/telemetria/telemetria.go:176`, como hoje). O histórico não muda.
- Nenhuma chamada de rede.

## 7. Testes e gates

Go:

- `internal/tipos`: carga sem arquivo, com arquivo válido, corrompido (renomeado, começa vazio), `versao` 2 (protegido, não grava), código inválido descartado; `Registrar` soma `vezes` e atualiza `visto_em` (relógio injetado); corte a 300 pelo mais antigo; ordem de `Listar` (vistos, fixos, alfabética); debounce e `Fechar`; temporário apagado quando o rename falha (`renomear` trocável, como no histórico); `-race` com `Registrar` e `Listar` concorrentes.
- `internal/etl`: o gancho recebe os códigos de um ZIP fictício sem repetição, sem PDF avulso, sem nome fora do padrão "Evento N - ", com os omitidos incluídos.
- `app_tipos_test.go`: `GetTiposConhecidos` com `pastaDados` em `t.TempDir()`; o evento só sai com código novo.
- `CodigoValido`: tabela comum com o JS.

Frontend (`frontend/*.test.mjs`): `src/lib/tipos.js` (junção, ordem, validação, motivo do erro); convenções no `Settings.svelte` por regex (`fieldset`/`legend`, `aria-describedby`, `aria-invalid`, `aria-expanded` no "Ver todos", textos em `textos.js`); contraste dos pares novos. Os testes atuais que citam `id="omitir-tipos"` (`densidade.test.mjs:140`, `icones.test.mjs:116`, `painel.test.mjs:183`, `limpeza-niveis.test.mjs:41`) acompanham a troca.

Gates: `pwsh scripts/build/gate.ps1`, `svelte-check`, `npm run build`, o glob `frontend/*.test.mjs` e capturas antes/depois (skill `eprocia-visual`) em 800x600 e 1024x768, claro e escuro. Cada guarda nova (filtro de avulso, de prefixo, de código inválido, proteção da `versao`) com um teste que falha quando ela é removida.

## 8. Perguntas ao dono

- **p1. Lista fixa.** O repositório só cita `INIC`, `EXTR`, `COMP` e `PRONT` como códigos do Eproc. (a) Ficar com esses quatro; (b) o dono passa a lista dos códigos comuns que ele vê; (c) lista fixa vazia, só os vistos. Recomendada: (b), com (a) até a lista chegar.
- **p2. Descrição no chip.** (a) Só o código; (b) código e descrição curta ("EXTR: extrato") para os fixos, com o texto dado pelo dono; (c) descrição também para os vistos, digitada pelo usuário. Recomendada: (a) agora, (b) quando p1 trouxer as descrições.
- **p3. Esquecer os vistos.** (a) Sem botão; (b) botão "Esquecer tipos vistos" no bloco, que apaga o `tipos.json`; (c) apagar junto com "Limpar tudo" da fila. Recomendada: (a): o arquivo só tem códigos, nenhum dado de processo.
- **p4. Código digitado fora do catálogo.** (a) Aceitar e avisar (seção 5.3); (b) recusar; (c) aceitar calado. Recomendada: (a). Seguida nesta spec, a confirmar.

## 9. Já feito

Commit do placeholder: o campo vazio mostrava "EXTR, COMP", o mesmo exemplo da ajuda, e parecia já configurado (item 3 do F-AC-13). Agora mostra "Códigos separados por vírgula" (`PLACEHOLDER_OMITIR_TIPOS` em `frontend/src/lib/textos.js`), que diz o formato sem imitar um valor; o exemplo fica só na ajuda. Teste em `frontend/omitir-tipos.test.mjs`. O catálogo substitui esse campo; o placeholder vale até lá.
