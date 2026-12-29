# Catálogo de tipos para omitir (F-AC-13)

Data: 2026-12-28. Base lida: `origin/main` d9612bc. Ajustada no mesmo dia depois da revisão sem contexto (abertura e troca de versão, validação alinhada a `tipoDocumento`, ordem e chips à vista). Achado de origem: F-AC-13 em `docs/revisao/2026-11-10-relatorio.md:3007`. O placeholder do campo atual já foi trocado num commit à parte (seção 9).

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
3. o código passa em `CodigoRegistravel` (seção 5.3): `CodigoValido` e, além disso, sem espaço e com até 32 caracteres.

O item 3 é o único ponto em que o catálogo aceita menos do que o pipeline omite, e de propósito. Com espaço ou longo, o "código" é quase sempre um nome que alguém deu ao arquivo ("Evento 3 - Contrato de Fulano.pdf" vira `CONTRATO DE FULANO`). Gravar isso no `tipos.json` poria nome de pessoa num arquivo que não deve ter nenhum (seção 3). Esse código continua omissível: o usuário o digita no campo livre, que aceita tudo o que `tipoDocumento` produz.

Documento omitido também é registrado: ele foi visto, e o usuário precisa poder desmarcá-lo. O registro roda uma vez por execução do item.

**`vezes` conta execuções, não ZIPs distintos.** Um Reprocessar e o mesmo ZIP monitorado de novo (alterado na pasta) somam outra vez. Isso basta: `vezes` só ordena a lista, e um ZIP processado muitas vezes é, de fato, um tipo que o usuário vê muito. Identificar ZIPs distintos exigiria guardar o caminho ou um hash dele, e o arquivo não guarda nada do processo.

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
- **Quando grava:** com atraso de 1 s depois do último registro (debounce), para não pôr disco no caminho do item. `Fechar` grava o que estiver pendente e passa a recusar gravações; o `App` o chama no `shutdown`.
- **Abertura e troca de versão:** a mesma regra do histórico (`app_historico.go`), separando a leitura do gravador:
  - **Leitura** (`tipos.Carregar`) na partida, em todo processo, inclusive o `--apos-atualizar`: o antigo já fechou o arquivo antes de iniciar o novo, então o que está em disco é final.
  - **Gravador** (`tipos.NovoGravador`, que apaga os `tipos-*.tmp` que sobraram): no processo normal, na partida; no `--apos-atualizar`, só depois que o processo antigo sai, em `arranqueApos` (`app_atualizacao.go:303-309`), ao lado de `ligarHistoricoAdiado`. Antes disso, um `tipos-*.tmp` pode ser do antigo ainda gravando. Nesse intervalo a fila está retida (`Soltar` vem depois), então não há registro; se houvesse, ficaria só em memória e iria ao disco quando o gravador abrisse.
  - **Troca de versão:** o `Ambiente` do atualizador tem um só `Gravador` (`app_atualizacao.go:260`, hoje `historicoAtualizacao`). Ele passa a ser um adaptador que chama os dois na ordem: `Fechar` do histórico e depois o do catálogo, antes do reinício; no rollback, `Reabrir` de ambos (`app_historico.go:195`), que volta a aceitar gravações e agenda o que ficou em memória. Como no histórico, uma falha de escrita no `Fechar` vai ao log e devolve nil: a troca segue.
  - **Testes:** `TestTipos_AposAtualizarAdia` (no `--apos-atualizar`, um `tipos-*.tmp` do antigo continua no disco até `arranqueApos`, e só então é apagado; espelha `TestHistorico_AposAtualizarAdia`, `app_historico_test.go:298`); `TestTipos_TrocaFechaEReabre` (depois do `Fechar` um registro não grava; depois do `Reabrir` grava, com o que entrou na espera; espelha `TestHistorico_TrocaFechaEReabre`, `:325`); `TestTipos_TrocaComFalhaSegue` (falha de escrita no `Fechar` devolve nil; espelha `:389`); `TestAtualizacao_GravadorFechaOsDois` (o adaptador fecha e reabre histórico e catálogo, e uma falha num não impede o outro).
- **Arquivo corrompido:** JSON ilegível é renomeado para `tipos.json.corrompido-<data-hora>` e o catálogo começa vazio (os fixos continuam). `versao` acima de 1 ou erro de leitura que não seja "não existe": o catálogo carrega vazio e fica protegido, sem gravar por cima, até o fim da sessão. Um código que não passa em `CodigoRegistravel` dentro de um arquivo legível é descartado na carga.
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

**Junção com os vistos.** A lista mostrada é a união, sem repetição, de três fontes: os códigos de `OmitirTipos`, os fixos e os vistos. Ordem: primeiro os vistos, por `vezes` decrescente e depois alfabética; em seguida os fixos ainda não vistos, em ordem alfabética; por último os de `OmitirTipos` que não estão em nenhuma das duas, com a marca "ainda não visto". Um fixo que já apareceu ocupa a posição de visto.

**Quando a ordem é calculada.** Só quando a lista fica visível: ao montar e quando o painel ou o bloco Processamento passa de recolhido a aberto. Com a lista visível, nada reordena: nem marcar, nem o evento `tipos:catalogo`. O evento recebido com a lista visível só acrescenta os códigos novos no fim, na ordem alfabética entre eles; com a lista oculta, ele só marca que a próxima abertura recalcula (o que ela já faz). Assim um chip nunca sai de baixo do ponteiro nem do foco.

## 5. Interface e bindings

### 5.1 Bindings novos no `App`

Arquivo novo `app_tipos.go`, fino, como `app_historico.go`:

- `GetTiposConhecidos() []tipos.Tipo`, com `Tipo{Codigo string "codigo"; Fixo bool "fixo"; Vezes int "vezes"; VistoEm string "visto_em"}` (`vezes` 0 e `visto_em` vazio para fixo não visto). Devolve fixos + vistos já ordenados (seção 4). Nunca erro: sem arquivo, devolve só os fixos.
- `Catalogo.Registrar(codigos []string) (novo bool)`: `novo` é true quando algum código não estava em fixos nem em vistos. O `App` (no gancho `AoVerTipos`) emite o evento depois que `Registrar` retorna, fora do mutex do catálogo: o mutex nunca segura uma chamada ao runtime do Wails.
- Evento `tipos:catalogo`, emitido só quando `novo` é true. Contagem nova não emite. O primeiro registro de um código fixo também não emite: ele já estava na lista, e a única mudança é a posição, que vale a partir da próxima abertura (seção 4). O frontend chama `GetTiposConhecidos` de novo ao receber.

A gravação da escolha continua por `SaveConfig` com `omitir_tipos`, sem binding novo: `OmitirTipos` segue sendo a única coisa que o pipeline lê. Depois do binding, `wails generate module`.

### 5.2 Controle na tela

No bloco Processamento, no lugar do campo atual:

- `fieldset` com `legend` "Omitir documentos dos tipos" (ícone `EyeOff` e o `Salvo` como hoje) e a ajuda "O documento vira um aviso no texto e não é lido." ligada por `aria-describedby`.
- Uma lista de chips em `flex-wrap`, cada um uma caixa de seleção nativa dentro do `label` (fica nativa para o leitor de tela; a aparência de chip é CSS): altura 22 px, `--fs-meta`, raio 4 px. Marcado: `EyeOff` 12 px, fundo `--accent-soft`, borda `--accent-line`, texto `--accent-text`. Desmarcado: borda `--border-strong`. O "ainda não visto" vai no nome acessível (`.sr-only`) e num traço tracejado da borda, não só na cor. O `title` mostra "Visto N vezes, último em DD/MM".
- Marcar ou desmarcar salva na hora (`handleSave('omitir')`) e anuncia na região `role="status"` existente: "EXTR omitido" ou "EXTR volta a ser lido".
- Campo "Outro código" (`type="text"`, `aria-label` "Outro código de tipo", placeholder "Outro código") com o botão "Adicionar" (`Plus` 12 px). Enter adiciona. O código adicionado vira um chip já marcado.
- **Chips à vista:** os 8 primeiros da ordem (`CHIPS_A_VISTA = 8` em `src/lib/tipos.js`), mais os marcados que estão além deles. Os marcados não sobem de posição: aparecem depois dos 8, na ordem da lista, para o usuário ver tudo o que está omitido. O conjunto à vista é calculado junto da ordem (ao abrir) e não ao marcar: desmarcar um chip além dos 8 não o esconde até a próxima abertura. Um código acrescentado pelo campo "Outro código" entra no fim, marcado e à vista.
- **Ver todos:** com chips ocultos, o botão "Ver todos (M)", M o número de ocultos, com `aria-expanded="false"` e `aria-controls` na lista. Aberto, a lista mostra todos na mesma ordem (os marcados voltam à sua posição), o botão vira "Ver menos" com `aria-expanded="true"` e o foco fica no botão. O estado é só da sessão do painel: cada abertura volta a "Ver todos". Sem ocultos, o botão não aparece. 8 cabe em duas linhas a 280 px com códigos de 4 a 6 letras; com códigos longos, ocupa mais linhas, o que é aceitável (o número é fixo para a lista não mudar com a largura).
- Entrada de chip: `fade` em `--dur-fast`; nada com `prefers-reduced-motion`.

### 5.3 Código digitado

A regra acompanha o que o pipeline consegue omitir: todo código que `tipoDocumento` produz pode ser digitado.

- **Normalização** (`tipos.NormalizarCodigo` em Go, `normalizarCodigo` em `src/lib/tipos.js`): `TrimSpace` e maiúsculas, como `config.NormalizarTipos` (`internal/config/config.go:20-29`) faz ao carregar `OmitirTipos`; depois, como `tipoDocumento` (`formatter.go:58-59`), corta os dígitos do fim e os ` -_.` que sobrarem à direita. Espaço interno, acento e hífen ficam: `tipoDocumento` os mantém, e o código só casa se ficar igual. O `normalizarTipos` atual do frontend, que apaga todo espaço (`Settings.svelte:100`), sai junto com o campo de texto.
- **`CodigoValido`:** depois de normalizado, não vazio e com até 255 caracteres (o limite de um nome de arquivo, que `tipoDocumento` não passa). Sem outra restrição. `CodigoRegistravel` (seção 2) é `CodigoValido` mais "sem espaço e até 32 caracteres".
- Os dois lados usam uma tabela de casos comum aos testes Go e JS, que inclui acento (`PETIÇÃO`), hífen, espaço interno, uma letra só, dígito no fim e 255/256 caracteres. Onde `strings.ToUpper` e `toUpperCase` divergem (por exemplo `ß`, que o JS expande para `SS`), vale o Go, que é quem casa com `tipoDocumento`. Por isso o frontend só corta dígitos e pontuação do fim e tira os espaços das pontas, sem mudar a caixa, e manda o resultado no `SaveConfig`; o `config.NormalizarTipos` põe em maiúsculas. O chip mostra o código já em maiúsculas pelo `toUpperCase`, que só difere do Go nesses casos raros; a tabela os documenta.
- **Corte dos dígitos:** quando a normalização muda o que foi digitado, a ajuda do campo mostra "Os números no fim do código são ignorados: EXTR2 vale como EXTR." (com os códigos do caso), texto em `src/lib/textos.js` (`textoCodigoCortado(digitado, codigo)`).
- **Inválido** (vazio depois de normalizar, como "123" ou "-", ou acima de 255): recusado, não salva. O campo ganha `aria-invalid="true"` e a ajuda dele diz o motivo ("Digite ao menos uma letra do código"), também em `textos.js`.
- **Válido e fora do catálogo:** aceito e salvo, com a ajuda "Ainda não apareceu em nenhum processo; será omitido quando aparecer.". Justificativa: o dono pediu o campo livre justamente "para um tipo que ainda não apareceu"; recusar o tiraria de uso, e salvar calado repetiria o problema do F-AC-13 (o usuário não saberia que o código nunca casou).
- **Config antiga que nunca casa** ("EXTR;COMP", "EXTR2", que `tipoDocumento` nunca produz porque corta os dígitos): `config.NormalizarTipos` não muda na carga, para não perder a escolha. "EXTR;COMP" passa em `CodigoValido` e aparece como chip "ainda não visto", o que é verdade. "EXTR2" aparece marcado com a frase do corte dos dígitos e o usuário o troca. Não há migração.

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

- `internal/tipos`: carga sem arquivo, com arquivo válido, corrompido (renomeado, começa vazio), `versao` 2 (protegido, não grava), código que não passa em `CodigoRegistravel` descartado; `Registrar` devolve `novo` só para código fora de fixos e vistos (fixo e contagem nova: false), soma `vezes` e atualiza `visto_em` (relógio injetado); corte a 300 pelo mais antigo; ordem de `Listar` (vistos, fixos, alfabética); debounce e `Fechar`; temporário apagado quando o rename falha (`renomear` trocável, como no histórico); `-race` com `Registrar` e `Listar` concorrentes.
- `internal/etl`: o gancho recebe os códigos de um ZIP fictício sem repetição, sem PDF avulso, sem nome fora do padrão "Evento N - ", com os omitidos incluídos.
- `app_tipos_test.go`: `GetTiposConhecidos` com `pastaDados` em `t.TempDir()`; o evento só sai com código novo.
- `NormalizarCodigo`, `CodigoValido` e `CodigoRegistravel`: tabela comum com o JS (seção 5.3); o filtro de espaço e de 32 caracteres no registro tem teste que falha sem ele.

Frontend (`frontend/*.test.mjs`): `src/lib/tipos.js` (junção, ordem, validação, motivo do erro); convenções no `Settings.svelte` por regex (`fieldset`/`legend`, `aria-describedby`, `aria-invalid`, `aria-expanded` no "Ver todos", textos em `textos.js`); contraste dos pares novos. Os testes atuais que citam `id="omitir-tipos"` (`densidade.test.mjs:140`, `icones.test.mjs:116`, `painel.test.mjs:183`) acompanham a troca. `limpeza-niveis.test.mjs:41` é afetado pelo handler, não pelo id: ele exige `omitirCarregado = false` depois de `aoFalharSalvar()`, isto é, que o campo releia a config gravada quando o salvamento falha. Com os chips, a mesma garantia passa a ser "os chips voltam à config gravada", e o teste muda de regex junto.

Gates: `pwsh scripts/build/gate.ps1`, `svelte-check`, `npm run build`, o glob `frontend/*.test.mjs` e capturas antes/depois (skill `eprocia-visual`) em 800x600 e 1024x768, claro e escuro. Cada guarda nova (filtro de avulso, de prefixo, de código inválido, proteção da `versao`) com um teste que falha quando ela é removida.

## 8. Perguntas ao dono

- **p1. Lista fixa.** O repositório só cita `INIC`, `EXTR`, `COMP` e `PRONT` como códigos do Eproc. (a) Ficar com esses quatro; (b) o dono passa a lista dos códigos comuns que ele vê; (c) lista fixa vazia, só os vistos. Recomendada: (b), com (a) até a lista chegar.
- **p2. Descrição no chip.** (a) Só o código; (b) código e descrição curta ("EXTR: extrato") para os fixos, com o texto dado pelo dono; (c) descrição também para os vistos, digitada pelo usuário. Recomendada: (a) agora, (b) quando p1 trouxer as descrições.
- **p3. Esquecer os vistos.** (a) Sem botão; (b) botão "Esquecer tipos vistos" no bloco, que apaga o `tipos.json`; (c) apagar junto com "Limpar tudo" da fila. Recomendada: (a): o arquivo só tem códigos, nenhum dado de processo.
- **p4. Código digitado fora do catálogo.** (a) Aceitar e avisar (seção 5.3); (b) recusar; (c) aceitar calado. Recomendada: (a). Seguida nesta spec, a confirmar.

## 9. Já feito

Commit do placeholder: o campo vazio mostrava "EXTR, COMP", o mesmo exemplo da ajuda, e parecia já configurado (item 3 do F-AC-13). Agora mostra "Códigos separados por vírgula" (`PLACEHOLDER_OMITIR_TIPOS` em `frontend/src/lib/textos.js`), que diz o formato sem imitar um valor; o exemplo fica só na ajuda. Teste em `frontend/omitir-tipos.test.mjs`. O catálogo substitui esse campo; o placeholder vale até lá.
