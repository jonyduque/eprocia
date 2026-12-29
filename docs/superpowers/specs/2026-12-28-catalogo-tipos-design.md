# Catálogo de tipos para omitir (F-AC-13)

Data: 2026-12-28. Base lida: `origin/main` d9612bc. Ajustada no mesmo dia depois da revisão sem contexto (abertura e troca de versão, validação alinhada a `tipoDocumento`, ordem e etiquetas à vista) e, em seguida, com o pedido do dono de etiquetas e lista padrão editável. Achado de origem: F-AC-13 em `docs/revisao/2026-11-10-relatorio.md:3007`. O placeholder do campo atual já foi trocado num commit à parte (seção 9).

## 1. Problema

Hoje o usuário digita os códigos a omitir num campo de texto livre (`frontend/src/components/Settings.svelte:366-382`). Ele precisa lembrar os códigos, que não aparecem em lugar nenhum da interface. O campo aceita qualquer coisa: `normalizarTipos` (`Settings.svelte:97-103`) e `config.NormalizarTipos` (`internal/config/config.go:20-29`) só separam, tiram espaços e põem em maiúsculas. "EXTRATO" ou "EXTR;COMP" é salvo sem aviso e nunca casa com nada.

Decisões do dono:

- 2026-11-09: "a lista já vem com alguns tipos, e cresce com os tipos de documento que já apareceram nos processos."
- 2026-11-18: "a direção é o catálogo de tipos que cresce com os tipos já vistos nos processos (binding novo no Go)."
- 2026-12-28: a lista vem de "Vistos + lista fixa dos códigos comuns do Eproc"; o campo livre continua, "junto do catálogo"; o catálogo fica "em um arquivo à parte" (não no `config.json`).
- 2026-12-28, pedido seguinte: "Quero que os tipos sejam mostrados como etiquetas, que podem ser ativadas ou desativadas. Nas etiquetas que não sejam da lista padrão deve ter um botão em formato de ícone para salvar o tipo, assim como os tipos da lista padrão deve ter um para excluir dela."

## 2. De onde vem o tipo

O código é o que o pipeline já usa para omitir. `tipoDocumento` (`internal/etl/formatter.go:55-60`) tira do nome do arquivo a extensão, o prefixo "Evento N - " (`eventPrefixRegex`, `formatter.go:40`) e os dígitos finais, e põe em maiúsculas: "Evento 3 - EXTR2.pdf" vira `EXTR`. `tipoOmitido` (`internal/etl/pipeline.go:285-291`) compara esse código, por igualdade, com `cfg.OmitirTipos`.

**Quando é registrado como visto.** No mesmo laço de pré-população em que o pipeline decide os omitidos (`pipeline.go:476-485`), single-threaded, antes da pré-contagem. Para cada arquivo do item, o código entra no catálogo se:

1. o arquivo não é PDF avulso (`!f.Avulso`): PDF solto não tem tipo, e a omissão também não vale para ele;
2. o nome começa com "Evento N - " (`eventPrefixRegex` casa). Sem o prefixo, `tipoDocumento` devolve o nome inteiro em maiúsculas, que não é um código do Eproc;
3. o código passa em `CodigoRegistravel` (seção 5.3): só letras ASCII `A-Z`, de 2 a 12 caracteres.

O item 3 é o único ponto em que o catálogo aceita menos do que o pipeline omite, e de propósito. Com espaço, sublinhado, hífen, acento, dígito no meio ou mais de 12 letras, o "código" é quase sempre um nome que alguém deu ao arquivo ("Evento 3 - Contrato de Fulano.pdf" vira `CONTRATO DE FULANO`; "Evento 4 - JOAO_SILVA.pdf", `JOAO_SILVA`; "Evento 5 - Fulano-Tal.pdf", `FULANO-TAL`). Gravar isso no `tipos.json` poria nome de pessoa num arquivo que não deve ter nenhum (seção 3). Esse código continua omissível: o usuário o digita no campo livre, que aceita tudo o que `tipoDocumento` produz.

Documento omitido também é registrado: ele foi visto, e o usuário precisa poder desmarcá-lo. O registro roda uma vez por execução do item.

**`vezes` conta execuções, não ZIPs distintos.** Um Reprocessar e o mesmo ZIP monitorado de novo (alterado na pasta) somam outra vez. Isso basta: `vezes` só ordena a lista, e um ZIP processado muitas vezes é, de fato, um tipo que o usuário vê muito. Identificar ZIPs distintos exigiria guardar o caminho ou um hash dele, e o arquivo não guarda nada do processo.

O pipeline não conhece o catálogo. Ele recebe um gancho, `Pipeline.AoVerTipos func(codigos []string)`, chamado uma vez por item ZIP com os códigos distintos, ainda na goroutine do item. O `App` liga o gancho ao catálogo. Assim `internal/etl` não ganha dependência nova, e o teste do pipeline confere só a lista entregue.

## 3. O arquivo à parte

Pacote folha novo, `internal/tipos` (só stdlib; não importa `etl`, `config` nem `net`), no modelo de `internal/historico`.

- **Nome:** `tipos.json`, na pasta de dados (`App.pastaDados`, `%AppData%\eprocIA`, `app.go:84-85`). Sem pasta de dados, o catálogo fica só em memória.
- **Formato:**
  ```json
  {"versao": 1, "padrao": ["COMP", "EXTR", "INIC", "PRONT"], "tipos": [{"codigo": "EXTR", "vezes": 12, "visto_em": "2026-12-28"}]}
  ```
- **O que guarda, e só isso:** `padrao`, a lista padrão do usuário (seção 4); em `tipos`, os vistos: o código, `vezes`, quantas execuções de ZIP o tinham (ordena a lista, os mais frequentes primeiro), e `visto_em`, a data local da última vez, sem hora (decide quem sai quando o limite estoura). Um código pode estar nas duas listas. Nenhum nome de arquivo, processo ou parte.
- **`padrao` ausente** (arquivo que não existe, ou que não tem o campo): a lista padrão é a semente, `tipos.Semente`. `padrao` presente, mesmo vazio (`[]`), vale como está: um código da semente que o usuário excluiu não volta.
- **Limite:** 300 vistos e 100 na lista padrão. Ao passar de 300, saem os vistos de `visto_em` mais antigo (empate: menor `vezes`, depois ordem alfabética); o corte não toca a lista padrão. A lista padrão cheia recusa `SalvarTipoPadrao` (seção 5.1). Um código ativo em `OmitirTipos` nunca é cortado da tela, porque a tela junta o catálogo com a config (seção 4).
- **Gravação atômica:** temporário `tipos-*.tmp` na mesma pasta, `Sync`, `Close` e rename por cima, com uma nova tentativa do rename após 200 ms, como `historico.Gravador.escreverLocked` (`internal/historico/gravador.go:218-256`). Falhando, apaga o temporário. A abertura apaga `tipos-*.tmp` que tenham sobrado.
- **Quando grava:** o registro de vistos, com atraso de 1 s depois do último (debounce), para não pôr disco no caminho do item. Salvar ou excluir da lista padrão grava na hora (cancela o debounce pendente e grava tudo), porque a tela só mostra "Salvo" depois que o arquivo foi escrito. `Fechar` grava o que estiver pendente e passa a recusar gravações; o `App` o chama no `shutdown`.
- **Abertura e troca de versão:** a mesma regra do histórico (`app_historico.go`), separando a leitura do gravador:
  - **Leitura** (`tipos.Carregar`) na partida, em todo processo, inclusive o `--apos-atualizar`: o antigo já fechou o arquivo antes de iniciar o novo, então o que está em disco é final.
  - **Gravador** (`tipos.NovoGravador`, que apaga os `tipos-*.tmp` que sobraram): no processo normal, na partida; no `--apos-atualizar`, só depois que o processo antigo sai, em `arranqueApos` (`app_atualizacao.go:303-309`), ao lado de `ligarHistoricoAdiado`. Antes disso, um `tipos-*.tmp` pode ser do antigo ainda gravando. Nesse intervalo a fila está retida (`Soltar` vem depois), então não há registro; se houvesse, ficaria só em memória e iria ao disco quando o gravador abrisse.
  - **Troca de versão:** o `Ambiente` do atualizador tem um só `Gravador` (`app_atualizacao.go:260`, hoje `historicoAtualizacao`). Ele passa a ser um adaptador que chama os dois na ordem: `Fechar` do histórico e depois o do catálogo, antes do reinício; no rollback, `Reabrir` de ambos (`app_historico.go:195`), que volta a aceitar gravações e agenda o que ficou em memória. Como no histórico, uma falha de escrita no `Fechar` vai ao log e devolve nil: a troca segue.
  - **Testes:** `TestTipos_AposAtualizarAdia` (no `--apos-atualizar`, um `tipos-*.tmp` do antigo continua no disco até `arranqueApos`, e só então é apagado; espelha `TestHistorico_AposAtualizarAdia`, `app_historico_test.go:298`); `TestTipos_TrocaFechaEReabre` (depois do `Fechar` um registro não grava; depois do `Reabrir` grava, com o que entrou na espera; espelha `TestHistorico_TrocaFechaEReabre`, `:325`); `TestTipos_TrocaComFalhaSegue` (falha de escrita no `Fechar` devolve nil; espelha `:389`); `TestAtualizacao_GravadorFechaOsDois` (o adaptador fecha e reabre histórico e catálogo, e uma falha num não impede o outro).
- **Arquivo corrompido:** JSON ilegível é renomeado para `tipos.json.corrompido-<data-hora>` e o catálogo começa sem vistos e com a semente como lista padrão (a lista do usuário se perde; o arquivo renomeado fica para quem quiser recuperar). `versao` acima de 1 ou erro de leitura que não seja "não existe": o catálogo carrega com a semente e sem vistos e fica protegido, sem gravar por cima, até o fim da sessão. Na carga, um visto que não passa em `CodigoRegistravel` e um código da lista padrão que não passa em `CodigoValido` são descartados.
- **Falha de gravação dos vistos:** vai só ao log (`slog`, sem caminho de usuário). Perder um registro não afeta nenhum TXT. Não há aviso na tela.
- **Falha ao salvar ou excluir da lista padrão:** o usuário pediu a ação e espera vê-la gravada. O binding desfaz a mudança da lista padrão em memória (sob o mutex do catálogo, só se nada a mudou de novo nesse meio-tempo) e devolve um erro de texto fixo. Como a gravação que falhou levava também os vistos pendentes e tinha cancelado o debounce, a falha reagenda o debounce, para que os vistos ainda cheguem ao disco. O erro (seção 5.1) vai para o aviso do pé do painel, como os outros erros de configuração.
- **Concorrência:** a fila processa um item por vez (`etl.Queue`), mas o binding de leitura roda em outra goroutine do Wails. O catálogo tem um `sync.Mutex` próprio. `Registrar` só atualiza o mapa em memória e agenda a gravação; nunca bloqueia em disco nem chama a fila. `Listar` devolve uma cópia. Nenhuma escrita em disco acontece com o mutex do catálogo travado. Toda gravação (debounce, `SalvarPadrao`, `ExcluirPadrao`, `Fechar`) segue os mesmos passos: sob o mutex do catálogo, muda o estado em memória e tira uma cópia dele; solta o mutex; grava a cópia sob um segundo mutex, só de escrita (`escritaMu`), que serializa as gravações entre si, incluindo a espera de 200 ms do rename. Assim `Registrar` e `Listar` nunca esperam disco. Uma cópia mais velha nunca sobrescreve uma mais nova: cada cópia leva um número de geração, e a escrita descarta a cópia cuja geração é menor que a da última gravada. Não há lock compartilhado com `q.emitMu` nem com o histórico.

## 4. A lista padrão

A lista padrão é do usuário e fica no `tipos.json` (`padrao`). Ele a monta com os ícones das etiquetas (seção 5.2): põe nela um tipo visto ou digitado e tira dela qualquer tipo. Ela parte de uma semente, a constante `tipos.Semente`, usada só enquanto o arquivo não tem `padrao` (seção 3). A semente traz os códigos que a documentação do projeto já cita como códigos do Eproc:

| Código | Fonte no repositório |
|---|---|
| `INIC` | `PRD.md:93` e `:103` (exemplo "Evento 1 - INIC1", petição inicial) |
| `EXTR` | `docs/superpowers/specs/2026-11-08-higienizacao-design.md:135` |
| `COMP` | mesma linha |
| `PRONT` | mesma linha |

Nenhum outro código entra sem fonte: os nomes dos testes (`SENT`, `PET`, `PROC`, `LAUDO`, `DESPADEC`, `OUT`...) são fictícios e não provam que o Eproc os usa. A semente é só o ponto de partida; o próprio dono monta a lista dele (p1). Descrições são a p2.

**Excluir não é esquecer.** Tirar um tipo da lista padrão não apaga o que se sabe dele:

- se ele já apareceu num processo (está nos vistos), continua na tela como visto, com o ícone de salvar;
- se nunca apareceu e está inativo, some da tela;
- se nunca apareceu e está ativo (omitido), continua omitido e visível, como "ainda não visto", com o ícone de salvar. Excluir da lista padrão não muda `OmitirTipos`: tirar da lista e deixar de omitir são decisões separadas, e a etiqueta ativa precisa continuar à vista para o usuário poder desativá-la. Quando ele a desativa, ela some na próxima abertura (regra da ordem, abaixo).

**Junção.** A lista mostrada é a união, sem repetição, de três fontes: a lista padrão, os vistos e os códigos de `OmitirTipos`. Ordem:

1. a lista padrão, em ordem alfabética;
2. os vistos fora da lista padrão, por `vezes` decrescente e depois alfabética;
3. os de `OmitirTipos` que não estão em nenhuma das duas, com a marca "ainda não visto", em ordem alfabética.

**Quando a ordem é calculada.** Só quando a lista fica visível: ao montar e quando o painel ou o bloco Processamento passa de recolhido a aberto. Com a lista visível, nada reordena: nem ativar, nem salvar ou excluir da lista padrão (a etiqueta fica no lugar e só troca o ícone), nem o evento `tipos:catalogo`. O evento recebido com a lista visível só acrescenta os códigos novos no fim, na ordem alfabética entre eles, e eles ficam à vista até a próxima abertura, mesmo além das 8 etiquetas (seção 5.2); com a lista oculta, ele só marca que a próxima abertura recalcula (o que ela já faz). Assim uma etiqueta nunca sai de baixo do ponteiro nem do foco. A única exceção é a etiqueta excluída que nunca apareceu e está inativa: ela some na hora, como o dono pediu, e o foco vai para a etiqueta seguinte (ou a anterior, ou o campo "Outro código", se era a única).

## 5. Interface e bindings

### 5.1 Bindings novos no `App`

Arquivo novo `app_tipos.go`, fino, como `app_historico.go`:

- `GetTiposConhecidos() tipos.Visao`, com `Visao{Tipos []Tipo "tipos"; Protegido bool "protegido"}` e `Tipo{Codigo string "codigo"; Padrao bool "padrao"; Vezes int "vezes"; VistoEm string "visto_em"}` (`vezes` 0 e `visto_em` vazio para tipo da lista padrão nunca visto). `Protegido` desliga os ícones (seção 5.2). Em `Tipos`, a lista padrão + vistos, já nas posições 1 e 2 da ordem (seção 4); a posição 3 o frontend junta com a config. Nunca erro: sem arquivo, devolve a semente.
- `SalvarTipoPadrao(codigo string) error`: normaliza (`NormalizarCodigo`), confere `CodigoValido`, põe na lista padrão e grava na hora. Código já na lista: nil, sem gravar.
- `ExcluirTipoPadrao(codigo string) error`: tira da lista padrão e grava na hora. Código fora da lista: nil, sem gravar. Não toca `OmitirTipos` nem os vistos.
- Erros dos dois, em texto fixo pt-BR, constantes em `app_tipos.go`; o erro completo vai só ao `slog`:
  - código inválido: "Código de tipo inválido.";
  - lista padrão cheia (100): "A lista padrão já tem 100 tipos; exclua algum antes de salvar outro.";
  - catálogo protegido (`versao` mais nova ou arquivo ilegível que não seja "não existe", seção 3): "O arquivo de tipos não pôde ser lido ou é de uma versão mais nova; a lista padrão fica só de leitura nesta sessão." Um texto só, neutro, em vez de dois motivos na `Visao`: o que o usuário pode fazer é o mesmo nos dois casos (nada nesta sessão; ativar e desativar seguem funcionando), e dois motivos dariam mais um campo no contrato e mais um ramo na tela e nos testes sem mudar a ação. O motivo exato vai ao `slog`;
  - gravador ainda não aberto (`--apos-atualizar` antes do antigo sair) ou fechado pela troca de versão: "A lista padrão fica disponível depois que o eprocIA terminar de atualizar.";
  - falha de escrita: "Não foi possível salvar a lista padrão." (a mudança em memória é desfeita).
- `Catalogo.Registrar(codigos []string) (novo bool)`: `novo` é true quando algum código não estava na lista padrão nem nos vistos. O `App` (no gancho `AoVerTipos`) emite o evento depois que `Registrar` retorna, fora do mutex do catálogo: o mutex nunca segura uma chamada ao runtime do Wails.
- Evento `tipos:catalogo`, emitido só quando `novo` é true. Contagem nova não emite. O primeiro registro de um código da lista padrão também não emite: ele já estava na tela, e só ganha `vezes`. Salvar e excluir não emitem: quem pediu foi a própria tela, que já atualizou o estado. O frontend chama `GetTiposConhecidos` de novo ao receber.

A gravação da escolha continua por `SaveConfig` com `omitir_tipos`, sem binding novo: `OmitirTipos` segue sendo a única coisa que o pipeline lê. Depois do binding, `wails generate module`.

### 5.2 Controle na tela

No bloco Processamento, no lugar do campo atual:

- Um grupo (`div role="group"`, `aria-labelledby` no rótulo "Omitir documentos dos tipos", com o ícone `EyeOff` e o `Salvo` como hoje) e a ajuda "O documento vira um aviso no texto e não é lido." ligada por `aria-describedby`.
- **Etiquetas**, em `flex-wrap`, uma por tipo. Cada etiqueta é uma moldura (`span`, sem papel) com dois botões nativos lado a lado:
  - **Ativar/desativar:** `<button type="button" aria-pressed="true|false">` com o código visível. Ativa quer dizer omitido; cada clique grava em `OmitirTipos` como antes (`handleSave('omitir')`). Nome acessível `aria-label="Omitir EXTR"`, fixo nos dois estados (o estado vem do `aria-pressed`; o texto visível "EXTR" está contido no nome, WCAG 2.5.3). "Ainda não visto" e "Visto N vezes, último em DD/MM" vão num `.sr-only` ligado por `aria-describedby`; o mesmo texto no `title`. Substitui a caixa de seleção da versão anterior desta spec.
  - **Ícone da lista padrão**, do `lucide-svelte`, o pacote que o frontend já usa (`ProcessList.svelte:3-12`): `BookmarkPlus` nas etiquetas fora da lista padrão (vistos e digitados), `aria-label="Salvar EXTR na lista padrão"`, que chama `SalvarTipoPadrao`; `BookmarkX` nas da lista padrão, `aria-label="Excluir EXTR da lista padrão"`, que chama `ExcluirTipoPadrao`. O `title` repete o nome. Ícone de 12 px num alvo de 24x24 px, o mesmo alvo do botão de monitoramento do rodapé (`DESIGN.md` 5.4) e o mínimo da WCAG 2.5.8. Depois do clique o botão continua no mesmo lugar e com o foco; só troca ícone e nome. Com o catálogo protegido (`versao` mais nova ou arquivo ilegível, seção 3; `GetTiposConhecidos` passa a devolver também `protegido`), os ícones ficam com `aria-disabled="true"` (continuam focáveis), a dica fixa `DICA_LISTA_PADRAO_PROTEGIDA` de `textos.js` ("O arquivo de tipos não pôde ser lido ou é de uma versão mais nova; a lista padrão fica só de leitura nesta sessão.", o mesmo texto do erro) no `title` e no `aria-describedby`, e o clique não chama o binding. Ativar e desativar continuam funcionando: gravam no `config.json`.
- **Aparência:** etiqueta de 24 px de altura (a do alvo do ícone), `--fs-meta`, raio 4 px, borda `1px`. Ativa: `EyeOff` 12 px antes do código, fundo `--accent-soft`, borda `--accent-line`, texto `--accent-text` em 600. Inativa: borda `--border-strong`, texto `--text-primary`. Divisória `1px` `--border` entre o código e o ícone. Da lista padrão: o ícone `BookmarkX` já diz; não há outra cor. "Ainda não visto": borda tracejada, além do texto acessível (não só cor).
- **Confirmação:** ativar ou desativar faz o `Salvo` do rótulo, como hoje, e anuncia na região `role="status"` existente: "EXTR omitido" ou "EXTR volta a ser lido". Salvar ou excluir da lista padrão usa o mesmo `Salvo` (campo `padrao`, com o rótulo "Lista padrão" em `textos.js` para o anúncio) só depois que o binding volta sem erro, e anuncia "EXTR salvo na lista padrão" ou "EXTR excluído da lista padrão". Erro: o estado da etiqueta volta ao anterior e a mensagem fixa vai ao aviso do pé do painel. Textos em `textos.js`.
- **Teclado:** Tab passa pelo botão do código e pelo ícone de cada etiqueta, depois pelo "Ver todos", pelo campo e pelo "Adicionar". Enter e Espaço acionam (nativo do botão). Anel de foco `2px` `--focus-ring`; dentro da etiqueta, afastado para dentro (`outline-offset: -2px`), como os botões da linha da fila. São dois pontos de Tab por etiqueta; com 8 à vista, 16. Navegação por setas (tabindex móvel) fica fora desta versão: é mais código e foco para testar, e o bloco é recolhível.
- Campo "Outro código" (`type="text"`, `aria-label` "Outro código de tipo", placeholder "Outro código") com o botão "Adicionar" (`Plus` 12 px). Enter adiciona. O código adicionado vira uma etiqueta já ativa, fora da lista padrão (com `BookmarkPlus`): digitar decide omitir, e salvar na lista é outro clique.
- **Etiquetas à vista:** as 8 primeiras da ordem (`ETIQUETAS_A_VISTA = 8` em `src/lib/tipos.js`), mais as ativas que estão além delas. As ativas não sobem de posição: aparecem depois das 8, na ordem da lista, para o usuário ver tudo o que está omitido. O conjunto à vista é calculado junto da ordem (ao abrir) e não ao ativar: desativar uma etiqueta além das 8 não a esconde até a próxima abertura. Um código acrescentado pelo campo "Outro código" entra no fim, ativo e à vista. Um código acrescentado pelo evento `tipos:catalogo` com a lista visível também entra no fim e fica à vista até a próxima abertura, mesmo além das 8, para não aparecer e sumir. O número 8 e o "Ver todos" são a p5.
- **Ver todos:** com etiquetas ocultas, o botão "Ver todos (M)", M o número de ocultas, com `aria-expanded="false"` e `aria-controls` no grupo. Aberto, o grupo mostra todas na mesma ordem (as ativas voltam à sua posição), o botão vira "Ver menos" com `aria-expanded="true"` e o foco fica no botão. O estado é só da sessão do painel: cada abertura volta a "Ver todos". Sem ocultas, o botão não aparece. Com códigos de 4 a 6 letras, uma etiqueta mede uns 80 px (código, divisória e alvo de 24 px); cabem 3 por linha a 280 px e 8 ocupam 3 linhas. Códigos longos ocupam mais; o número é fixo para a lista não mudar com a largura.
- Entrada de etiqueta: `fade` em `--dur-fast`; nada com `prefers-reduced-motion`.

### 5.3 Código digitado

A regra acompanha o que o pipeline consegue omitir: todo código que `tipoDocumento` produz pode ser digitado.

- **Normalização** (`tipos.NormalizarCodigo` em Go, `normalizarCodigo` em `src/lib/tipos.js`): `TrimSpace` e maiúsculas, como `config.NormalizarTipos` (`internal/config/config.go:20-29`) faz ao carregar `OmitirTipos`; depois, como `tipoDocumento` (`formatter.go:58-59`), corta os dígitos do fim e os ` -_.` que sobrarem à direita. Espaço interno, acento e hífen ficam: `tipoDocumento` os mantém, e o código só casa se ficar igual. O `normalizarTipos` atual do frontend, que apaga todo espaço (`Settings.svelte:100`), sai junto com o campo de texto.
- **`CodigoValido`:** depois de normalizado, não vazio e com até 255 caracteres (o limite de um nome de arquivo, que `tipoDocumento` não passa). Sem outra restrição.
- **`CodigoRegistravel`** (seção 2), só para o registro automático: `^[A-Z]{2,12}$` sobre o código já normalizado. A tabela de testes cobre, como recusados, `JOAO_SILVA` (sublinhado), `FULANO-TAL` (hífen), `PETIÇÃO` (acento), `CONTRATO DE FULANO` (espaço), `A` (1 letra) e `ABCDEFGHIJKLM` (13 letras), e, como aceitos, `EXTR` e `ABCDEFGHIJKL` (12). O campo livre não usa essa regra.
- Os dois lados usam uma tabela de casos comum aos testes Go e JS, que inclui acento (`PETIÇÃO`), hífen, espaço interno, uma letra só, dígito no fim e 255/256 caracteres. Onde `strings.ToUpper` e `toUpperCase` divergem (por exemplo `ß`, que o JS expande para `SS`), vale o Go, que é quem casa com `tipoDocumento`. Por isso o frontend só corta dígitos e pontuação do fim e tira os espaços das pontas, sem mudar a caixa, e manda o resultado no `SaveConfig`; o `config.NormalizarTipos` põe em maiúsculas. A etiqueta mostra o código gravado (`omitir_tipos` como o Go o devolveu em `GetConfig`, ou o `codigo` de `GetTiposConhecidos`), não o texto digitado. Para juntar as três fontes sem repetir e para saber se um código já está na tela, a comparação usa `toUpperCase` dos dois lados; a tabela documenta os casos raros em que isso difere do Go.
- **Corte do fim:** a normalização repete a ordem de `tipoDocumento` (`formatter.go:58-59`): primeiro corta os dígitos do fim, depois os ` -_.` que sobram à direita. Por isso um código pode terminar em dígito: "Evento 1 - EXTR2-.pdf" dá `EXTR2` (o hífen impede o corte dos dígitos, e depois sai). Digitar "EXTR2" grava `EXTR`; digitar "EXTR2-" grava `EXTR2`. Só quando dígitos do fim foram de fato cortados ("EXTR2" vira `EXTR`; não quando a mudança foi só de caixa, de espaços nas pontas ou de ` -_.` no fim, como "extr-" para `EXTR`), a frase "Os números no fim do código são ignorados: EXTR2 vale como EXTR." (com os códigos do caso; `textoCodigoCortado(digitado, codigo)` em `src/lib/textos.js`) aparece na ajuda do campo "Outro código", ligada a ele por `aria-describedby`, e é anunciada na região `role="status"` junto de "EXTR omitido". Ela some ao digitar de novo.
- **Inválido** (vazio depois de normalizar, como "123" ou "-", ou acima de 255): recusado, não salva. O campo ganha `aria-invalid="true"` e a ajuda dele diz o motivo ("Digite ao menos uma letra do código"), também em `textos.js`.
- **Válido e fora do catálogo:** aceito e salvo, com a ajuda "Ainda não apareceu em nenhum processo; será omitido quando aparecer.". Justificativa: o dono pediu o campo livre justamente "para um tipo que ainda não apareceu"; recusar o tiraria de uso, e salvar calado repetiria o problema do F-AC-13 (o usuário não saberia que o código nunca casou).
- **Config antiga com código raro** ("EXTR;COMP", ou "EXTR2", que só casa com um nome como "EXTR2-.pdf"): `config.NormalizarTipos` não muda na carga, para não perder a escolha. Os dois passam em `CodigoValido` e aparecem como etiqueta ativa "ainda não visto", com o código gravado, o que é verdade. Não há frase de corte para eles, que não foram digitados nesta sessão. Não há migração.

### 5.4 Acessibilidade e 800x600

- Papel, nome, estado e teclado das etiquetas: seção 5.2. Todo controle é botão nativo; não há ARIA manual além de `aria-pressed`, `aria-expanded`, `aria-describedby`, `aria-invalid` e `aria-disabled`.
- Contraste conferido por `frontend/contraste.test.mjs` para os pares novos da etiqueta (ativa, inativa, ícone sobre os dois fundos, divisória), nos dois temas.
- Em 800x600 o painel tem 280 px (`DESIGN.md` 5.3). Com 3 etiquetas por linha, as 8 à vista ocupam 3 linhas de 24 px com 4 px de intervalo, uns 80 px. O painel já rola na altura mínima; o "Ver todos" evita que o bloco Processamento cresça sem fim. A captura de 800x600 entra no gate visual, antes e depois.

## 6. O que não muda

- `OmitirTipos` (`models.Config`, `config.json`) continua sendo o que o pipeline lê; `tipoOmitido` e o marcador `[documento omitido: ...]` não mudam.
- PDF avulso continua não omitido e não é registrado.
- `config.NormalizarTipos` e o overlay de `LoadFromFile` não mudam.
- A telemetria não recebe códigos (só a contagem `TiposOmitidos`, `internal/telemetria/telemetria.go:176`, como hoje). O histórico não muda.
- Nenhuma chamada de rede.

## 7. Testes e gates

Go:

- `internal/tipos`: carga sem arquivo (semente), com arquivo válido, com `padrao: []` (semente não volta), sem o campo `padrao` (semente), corrompido (renomeado, semente e sem vistos), `versao` 2 (protegido, não grava), visto que não passa em `CodigoRegistravel` e código da lista padrão que não passa em `CodigoValido` descartados; `Registrar` devolve `novo` só para código fora da lista padrão e dos vistos (código da lista padrão e contagem nova: false), soma `vezes` e atualiza `visto_em` (relógio injetado); corte a 300 pelo mais antigo, sem tocar a lista padrão; ordem de `Listar` (lista padrão alfabética, depois vistos por `vezes`); salvar e excluir da lista padrão gravam na hora, repetir é nil sem gravar, cheio (100) recusa, falha de escrita desfaz em memória e reagenda o debounce (um visto registrado antes do salvar que falhou chega ao disco no debounce seguinte); `Registrar` e `Listar` não esperam enquanto uma escrita está presa no rename (`renomear` trocável que bloqueia), e uma cópia de geração menor não sobrescreve a mais nova; quando a cópia de um `SalvarPadrao` ou `ExcluirPadrao` é descartada por geração menor, o binding devolve nil, porque a cópia mais nova já levou a mudança (`TestTipos_SalvarComCopiaDescartadaDevolveNil`: dois salvares concorrentes com a escrita do primeiro presa no rename; os dois devolvem nil e o arquivo tem os dois códigos); excluir mantém o visto; debounce e `Fechar`; temporário apagado quando o rename falha (`renomear` trocável, como no histórico); `-race` com `Registrar` e `Listar` concorrentes.
- `internal/etl`: o gancho recebe os códigos de um ZIP fictício sem repetição, sem PDF avulso, sem nome fora do padrão "Evento N - ", com os omitidos incluídos.
- `app_tipos_test.go`: `GetTiposConhecidos` com `pastaDados` em `t.TempDir()`; com um `tipos.json` de `versao` 2, devolve `Protegido` true e a semente, e o arquivo não muda; o evento só sai com código novo, e não sai em salvar nem excluir; `SalvarTipoPadrao` e `ExcluirTipoPadrao` devolvem cada erro fixo da seção 5.1 (inválido, cheio, protegido, antes de o gravador abrir no `--apos-atualizar`, depois do `Fechar` da troca, escrita) e nenhum deles contém caminho; `ExcluirTipoPadrao` não muda `OmitirTipos`.
- `NormalizarCodigo`, `CodigoValido` e `CodigoRegistravel`: tabela comum com o JS (seção 5.3); a regra `^[A-Z]{2,12}$` do registro tem teste que falha sem ela, com os casos da seção 5.3 (sublinhado, hífen, acento, espaço, 1 letra, 13 letras).

Frontend (`frontend/*.test.mjs`): `src/lib/tipos.js` (junção, ordem com a lista padrão primeiro, etiquetas à vista com as ativas além das 8, excluir que some só quando nunca visto e inativo, para onde vai o foco, validação, motivo do erro); convenções no `Settings.svelte` por regex (`role="group"` com `aria-labelledby`, `aria-pressed` no botão do código, `aria-label` "Omitir X", "Salvar X na lista padrão" e "Excluir X da lista padrão", ícones `BookmarkPlus`/`BookmarkX` em `icones.test.mjs`, `aria-disabled` e `DICA_LISTA_PADRAO_PROTEGIDA` nos ícones com `protegido`, sem chamada ao binding, `aria-describedby`, `aria-invalid`, `aria-expanded` no "Ver todos", textos em `textos.js`); alvo de 24 px no CSS do ícone; contraste dos pares novos. Os testes atuais que citam `id="omitir-tipos"` (`densidade.test.mjs:140`, `icones.test.mjs:116`, `painel.test.mjs:183`, `omitir-tipos.test.mjs:15`) acompanham a troca; o último, do placeholder (seção 9), sai junto com o campo de texto. `limpeza-niveis.test.mjs:41` é afetado pelo handler, não pelo id: ele exige `omitirCarregado = false` depois de `aoFalharSalvar()`, isto é, que o campo releia a config gravada quando o salvamento falha. Com as etiquetas, a mesma garantia passa a ser "as etiquetas voltam à config gravada", e o teste muda de regex junto.

Gates: `pwsh scripts/build/gate.ps1`, `svelte-check`, `npm run build`, o glob `frontend/*.test.mjs` e capturas antes/depois (skill `eprocia-visual`) em 800x600 e 1024x768, claro e escuro. Cada guarda nova (filtro de avulso, de prefixo, de código inválido, proteção da `versao`, semente que não volta depois de excluída, limite da lista padrão, desfazer na falha de escrita) com um teste que falha quando ela é removida.

## 8. Perguntas ao dono

- **p1. Semente da lista padrão.** A semente só vale na primeira abertura; depois, o usuário monta a lista dele pelos ícones. O repositório só cita `INIC`, `EXTR`, `COMP` e `PRONT` como códigos do Eproc. (a) Semente com esses quatro; (b) o dono passa os códigos comuns que ele vê, para a semente; (c) semente vazia, a lista padrão nasce vazia. Recomendada: (a); (b) só se o dono quiser que um usuário novo já comece com mais.
- **p2. Descrição na etiqueta.** (a) Só o código; (b) código e descrição curta ("EXTR: extrato") para os da semente, com o texto dado pelo dono; (c) descrição também para os outros, digitada pelo usuário. Recomendada: (a) agora, (b) se p1 trouxer as descrições.
- **p3. Esquecer um tipo visto.** Com o ícone de excluir, a lista padrão já se desfaz; o que sobra são os vistos, que só têm códigos. (a) Não há como esquecer um visto; (b) excluir de uma etiqueta que não é da lista padrão também a esquece (terceiro ícone); (c) botão "Esquecer tipos vistos" no bloco. Recomendada: (a): o arquivo não tem dado de processo, e os vistos raros já ficam além das 8 etiquetas à vista.
- **p4. Código digitado fora do catálogo.** (a) Aceitar e avisar (seção 5.3); (b) recusar; (c) aceitar calado. Recomendada: (a). Seguida nesta spec, a confirmar.
- **p5. Quantas etiquetas à vista.** (a) 8 à vista, mais as ativas, com "Ver todos" (seção 5.2); (b) todas à vista sempre, sem "Ver todos". Recomendada: (a): com muitos vistos, (b) empurra Sistema e Atualizações para longe e alonga o Tab. Seguida nesta spec, a confirmar.

## 9. Já feito

Commit do placeholder: o campo vazio mostrava "EXTR, COMP", o mesmo exemplo da ajuda, e parecia já configurado (item 3 do F-AC-13). Agora mostra "Códigos separados por vírgula" (`PLACEHOLDER_OMITIR_TIPOS` em `frontend/src/lib/textos.js`), que diz o formato sem imitar um valor; o exemplo fica só na ajuda. Teste em `frontend/omitir-tipos.test.mjs`. O catálogo substitui esse campo; o placeholder vale até lá.
