# Catálogo de tipos para omitir (F-AC-13): plano de implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** trocar o campo de texto livre "Omitir documentos dos tipos" por etiquetas que ligam e desligam a omissão, vindas de uma lista padrão editável (semente de 15 códigos) e dos tipos já vistos nos processos, guardadas em `tipos.json`, com o campo "Outro código" para o resto.

**Architecture:** pacote folha novo `internal/tipos` (códigos, formato, `Carregar`, o `Catalogo` em memória e o `Gravador` com debounce, escrita atômica e gerações), que não importa `etl`, `config` nem `net`. `internal/etl` só ganha o gancho `Pipeline.AoVerTipos`, chamado no laço de pré-população com os códigos do item. `app_tipos.go` liga tudo: carrega na partida, adia o gravador no processo `--apos-atualizar`, expõe os quatro bindings e emite `tipos:catalogo`; o `Ambiente` do atualizador passa a fechar e reabrir histórico e catálogo. No frontend, a lógica pura fica em `src/lib/tipos.js` e os textos em `src/lib/textos.js`; o componente novo `EtiquetasTipos.svelte` toma o lugar do campo no bloco Processamento de `Settings.svelte`.

**Tech Stack:** Go 1.27 (Wails v2), Svelte 5 em sintaxe legada, `node --test`, Playwright (capturas).

**Spec:** `docs/superpowers/specs/2026-12-28-catalogo-tipos-design.md` (commit cffd690). Os ids `R…` abaixo apontam para seção e item dela.

**Regras comuns dos implementadores:** `docs/superpowers/plans/2026-12-29-catalogo-tipos-regras.md` (worktree, TDD, gate, commit, relatório). Cada tarefa as segue.

## Requisitos da spec (ids usados nas tarefas)

| Id | Seção | Requisito |
|---|---|---|
| R2.1 | §2 | Registro no laço de pré-população (`pipeline.go:476-485`), em thread única, antes da pré-contagem. |
| R2.2 | §2 item 1 | PDF avulso (`f.Avulso`) não é registrado. |
| R2.3 | §2 item 2 | Só nome que casa `eventPrefixRegex` ("Evento N - "). |
| R2.4 | §2 item 3 | Só código que passa em `CodigoRegistravel`. |
| R2.5 | §2 | Documento omitido também é registrado. |
| R2.6 | §2 | Uma vez por execução do item; `vezes` conta execuções (Reprocessar soma). |
| R2.7 | §2 | Gancho `Pipeline.AoVerTipos func(codigos []string)`, códigos distintos, na goroutine do item; `etl` sem dependência nova; o `App` liga. |
| R3.1 | §3 | Pacote folha `internal/tipos`, só stdlib, sem `etl`, `config` nem `net`. |
| R3.2 | §3 | `tipos.json` em `App.pastaDados`; sem pasta de dados, só memória. |
| R3.3 | §3 | Formato `{"versao":1,"padrao":[...],"tipos":[{"codigo","vezes","visto_em"}]}`; nada além disso; `visto_em` é data local sem hora. |
| R3.4 | §3 | `padrao` ausente (ou arquivo ausente) = `tipos.Semente`; presente, mesmo `[]`, vale como está. |
| R3.5 | §3 | Limites: 300 vistos (corte por `visto_em` mais antigo, depois menor `vezes`, depois alfabética; não toca a lista padrão) e 100 na lista padrão (`SalvarTipoPadrao` recusa). |
| R3.6 | §3 | Gravação atômica: `tipos-*.tmp` na pasta, `Sync`, `Close`, rename por cima, nova tentativa após 200 ms, temporário apagado na falha; a abertura do gravador apaga `tipos-*.tmp` que sobraram. |
| R3.7 | §3 | Vistos gravam com debounce de 1 s; salvar, excluir e esquecer gravam na hora (cancelam o debounce, gravam tudo); `Fechar` grava o pendente e passa a recusar; o `App` chama `Fechar` no `shutdown`. |
| R3.8 | §3 | `tipos.Carregar` na partida em todo processo; `tipos.NovoGravador` no processo normal na partida e no `--apos-atualizar` só em `arranqueApos`, ao lado de `ligarHistoricoAdiado`; registro feito antes fica em memória e vai ao disco quando o gravador abre. |
| R3.9 | §3 | Troca de versão: um adaptador no `Ambiente.Gravador` fecha o histórico e depois o catálogo, e no rollback reabre os dois; falha de escrita no `Fechar` vai ao log e devolve nil. |
| R3.10 | §3 | Testes `TestTipos_AposAtualizarAdia`, `TestTipos_TrocaFechaEReabre`, `TestTipos_TrocaComFalhaSegue`, `TestAtualizacao_GravadorFechaOsDois`. |
| R3.11 | §3 | Corrompido: renomeado para `tipos.json.corrompido-<data-hora>`, semente, sem vistos. `versao` acima de 1 ou erro de leitura que não seja "não existe": semente, sem vistos, protegido (não grava) até o fim da sessão. Na carga, descarta visto que não passa em `CodigoRegistravel` e código da lista padrão que não passa em `CodigoValido`. |
| R3.12 | §3 | Falha de gravação dos vistos: só `slog`, sem caminho de usuário, sem aviso na tela. |
| R3.13 | §3 | Falha de salvar, excluir ou esquecer: desfaz só a própria mudança, por código e geração; o visto esquecido volta só se não houve `Registrar` dele no meio; a falha reagenda o debounce; erro de texto fixo. |
| R3.14 | §3 | Concorrência: `sync.Mutex` próprio; `Registrar` e `Listar` nunca esperam disco; `Listar` devolve cópia; cópia sob o mutex, escrita sob `escritaMu`; cópia de geração menor que a da última gravação terminada é descartada; a operação descartada devolve o resultado da primeira gravação terminada de geração maior ou igual (descartadas não contam); resultados guardados até serem lidos; nenhum lock compartilhado com `q.emitMu` nem com o histórico. |
| R4.1 | §4 | `tipos.Semente`: `COMP`, `PET`, `DOCUMENTACAO`, `DESPADEC`, `ATOORD`, `PROC`, `RG`, `INIC`, `CONTR`, `DECL`, `END`, `REPLICA`, `CTPS`, `CONTES`, `EMENDAINIC`. |
| R4.2 | §4, p2 | A etiqueta mostra só o código. |
| R4.3 | §4 | Excluir na etiqueta da lista padrão: `ExcluirTipoPadrao`; visto fica como visto; nunca visto inativo some; nunca visto ativo vira "ainda não visto". |
| R4.4 | §4 | Excluir na etiqueta de visto fora da lista padrão: `EsquecerTipo`; inativo some; ativo vira "ainda não visto". |
| R4.5 | §4 | Excluir na etiqueta só de `OmitirTipos`: tira de `OmitirTipos` por `SaveConfig` e some; não mexe no `tipos.json`. |
| R4.6 | §4 | Excluir da lista padrão e esquecer não mudam `OmitirTipos`. |
| R4.7 | §4 | Esquecido volta com `Registrar`: `vezes` 1, `novo` true e evento `tipos:catalogo`. |
| R4.8 | §4 | Junção sem repetição e ordem: lista padrão alfabética; vistos fora dela por `vezes` decrescente e alfabética; só `OmitirTipos` alfabética, com "ainda não visto". |
| R4.9 | §4 | Ordem calculada só quando a lista fica visível (montar; painel ou bloco Processamento passa de recolhido a aberto); nada reordena com ela visível; evento com a lista visível acrescenta os novos no fim, alfabéticos entre eles, à vista até a próxima abertura; com ela oculta, só marca o recálculo. |
| R4.10 | §4 | Etiqueta que some (sem nada no catálogo e inativa, ou removida) só some depois de o binding voltar sem erro; na falha nada some; o foco vai à etiqueta seguinte, à anterior ou ao campo "Outro código". |
| R5.1.1 | §5.1 | `app_tipos.go` fino; `GetTiposConhecidos() tipos.Visao` com `Tipos` (posições 1 e 2 da ordem) e `Protegido`; nunca erro; sem arquivo, a semente. |
| R5.1.2 | §5.1 | `SalvarTipoPadrao(codigo) error`: normaliza, valida, põe na lista padrão e grava na hora; já na lista: nil, sem gravar. |
| R5.1.3 | §5.1 | `ExcluirTipoPadrao(codigo) error`: fora da lista: nil, sem gravar; não toca `OmitirTipos` nem vistos. |
| R5.1.4 | §5.1 | `EsquecerTipo(codigo) error`: só vistos; o código da lista padrão continua nela; fora dos vistos: nil, sem gravar; não toca `OmitirTipos`. |
| R5.1.5 | §5.1 | Erros fixos pt-BR em constantes de `app_tipos.go` (inválido, cheio, protegido, gravador não aberto ou fechado, escrita no salvar/excluir, escrita no esquecer); erro completo só no `slog`. |
| R5.1.6 | §5.1 | `Catalogo.Registrar(codigos) (novo bool)`; o `App` emite depois de `Registrar` voltar, fora do mutex. |
| R5.1.7 | §5.1 | Evento `tipos:catalogo` só com `novo`; não com contagem nova, nem no primeiro registro de código da lista padrão, nem em salvar, excluir ou esquecer; o frontend relê `GetTiposConhecidos`. |
| R5.1.8 | §5.1 | A escolha continua em `SaveConfig` (`omitir_tipos`); `wails generate module` depois dos bindings. |
| R5.2.1 | §5.2 | `div role="group"` com `aria-labelledby` no rótulo "Omitir documentos dos tipos" (`EyeOff`, `Salvo`) e a ajuda "O documento vira um aviso no texto e não é lido." por `aria-describedby`. |
| R5.2.2 | §5.2 | Etiquetas em `flex-wrap`; moldura `span` sem papel; até três botões nativos na ordem código, salvar, excluir. |
| R5.2.3 | §5.2 | Botão do código: `type="button"`, `aria-pressed`, `aria-label="Omitir X"` fixo; descrição ("Ainda não visto", "Visto N vezes, último em DD/MM") num `.sr-only` por `aria-describedby` e no `title`; cada clique grava `OmitirTipos` por `handleSave('omitir')`. |
| R5.2.4 | §5.2 | Ícones `lucide-svelte` de 12 px em alvo de 24x24 px, `title` igual ao nome acessível; `BookmarkPlus` ("Salvar X na lista padrão") fora da lista padrão; `X` em toda etiqueta ("Excluir X da lista padrão", "Esquecer X", "Remover X"). |
| R5.2.5 | §5.2 | Em curso: do clique ao retorno do binding (inclusive o `SaveConfig`), a etiqueta inteira fica `aria-disabled="true"` e ignora clique, Enter e Espaço; as outras seguem livres. |
| R5.2.6 | §5.2 | Foco depois do retorno: salvar vai ao excluir; excluir que muda de efeito vai ao salvar; etiqueta que some vai à seguinte, à anterior ou ao campo; falha fica no ícone; nunca no `body`. |
| R5.2.7 | §5.2 | Catálogo protegido: salvar, excluir da lista padrão e esquecer com `aria-disabled="true"` (focáveis), `DICA_CATALOGO_PROTEGIDO` no `title` e no `aria-describedby`, sem chamar binding; ativar, desativar e "Remover" funcionam. |
| R5.2.8 | §5.2 | Código longo: etiqueta até 256 px; texto com `min-width: 0`, `overflow: hidden`, `white-space: nowrap`, `text-overflow: ellipsis`; ícones `flex: none`; `aria-label` e `title` com o código inteiro. |
| R5.2.9 | §5.2 | Aparência: 24 px de altura, `--fs-meta`, raio 4 px, borda 1px; ativa com `EyeOff` 12 px, `--accent-soft`, `--accent-line`, `--accent-text` 600; inativa `--border-strong` e `--text-primary`; divisória 1px `--border`; "ainda não visto" com borda tracejada. |
| R5.2.10 | §5.2 | Confirmação: ativar/desativar fazem o `Salvo` e anunciam "X omitido"/"X volta a ser lido"; salvar, excluir e esquecer usam o `Salvo` do campo `padrao` ("Lista padrão") só depois do retorno sem erro e anunciam as frases da spec; "Remover" anuncia "X removido; volta a ser lido"; erro volta o estado e vai ao aviso do pé; textos em `textos.js`. |
| R5.2.11 | §5.2 | Teclado: Tab passa por código e ícones de cada etiqueta, depois "Ver todos", campo e "Adicionar"; anel `2px` `--focus-ring` com `outline-offset: -2px` dentro da etiqueta; sem tabindex móvel. |
| R5.2.12 | §5.2 | Campo "Outro código" (`type="text"`, `aria-label` "Outro código de tipo", placeholder "Outro código") e botão "Adicionar" (`Plus` 12 px); Enter adiciona; o código entra ativo, fora da lista padrão. |
| R5.2.13 | §5.2 | À vista: as 8 primeiras (`ETIQUETAS_A_VISTA = 8` em `src/lib/tipos.js`) mais as ativas além delas, na ordem; conjunto calculado ao abrir; adicionados pelo campo ou pelo evento entram no fim e ficam à vista até a próxima abertura. |
| R5.2.14 | §5.2 | "Ver todos (M)" com `aria-expanded="false"` e `aria-controls` no grupo; aberto mostra todas na ordem, vira "Ver menos" (`aria-expanded="true"`), foco fica no botão; volta a "Ver todos" a cada abertura; some sem ocultas. |
| R5.2.15 | §5.2 | Entrada de etiqueta com `fade` em `--dur-fast`; nada com `prefers-reduced-motion`. |
| R5.3.1 | §5.3 | `tipos.NormalizarCodigo` (Go: `TrimSpace`, maiúsculas, corta dígitos do fim, depois ` -_.` à direita) e `normalizarCodigo` (JS: o mesmo sem mudar a caixa). |
| R5.3.2 | §5.3 | `CodigoValido`: normalizado, não vazio e até 255 caracteres. |
| R5.3.3 | §5.3 | `CodigoRegistravel`: `^[A-Z]{2,12}$`, com os casos recusados e aceitos da spec. |
| R5.3.4 | §5.3 | Tabela de casos comum aos testes Go e JS (acento, hífen, espaço interno, uma letra, dígito no fim, 255/256 caracteres, `ß`). |
| R5.3.5 | §5.3 | A etiqueta mostra o código gravado (o de `GetConfig` ou `GetTiposConhecidos`); junção e presença comparam com `toUpperCase`. |
| R5.3.6 | §5.3 | Frase `textoCodigoCortado(digitado, codigo)` só quando dígitos do fim foram cortados, na ajuda do campo (`aria-describedby`), anunciada junto de "X omitido", some ao digitar. |
| R5.3.7 | §5.3 | Inválido: não salva, `aria-invalid="true"`, ajuda com o motivo ("Digite ao menos uma letra do código"). |
| R5.3.8 | §5.3, p4 | Válido fora do catálogo: aceito sem aviso; entra ativo, "ainda não visto". |
| R5.3.9 | §5.3 | Config antiga ("EXTR;COMP", "EXTR2"): sem migração; etiqueta ativa "ainda não visto"; sem frase de corte. |
| R5.4.1 | §5.4 | Só botões nativos; ARIA só `aria-pressed`, `aria-expanded`, `aria-describedby`, `aria-invalid` e `aria-disabled`. |
| R5.4.2 | §5.4 | `frontend/contraste.test.mjs` confere os pares novos (ativa, inativa, ícone sobre os dois fundos, divisória) nos dois temas. |
| R5.4.3 | §5.4 | 800x600 com painel de 280 px conferido no gate visual (semente inativa e ativa). |
| R6.1 | §6 | Não mudam: `OmitirTipos` como entrada do pipeline, `tipoOmitido`, o marcador `[documento omitido: ...]`, PDF avulso não omitido, `config.NormalizarTipos` e o overlay, telemetria (só `TiposOmitidos`), histórico; nenhuma rede. |
| R7.1 | §7 | Testes Go listados na spec. |
| R7.2 | §7 | Testes de frontend listados na spec, inclusive a troca dos testes que citam `id="omitir-tipos"` e o de `limpeza-niveis.test.mjs:41`. |
| R7.3 | §7 | Gates: `gate.ps1`, `svelte-check`, `npm run build`, o glob `frontend/*.test.mjs`, capturas antes/depois em 800x600 e 1024x768, claro e escuro. |
| R7.4 | §7 | Cada guarda nova tem um teste que falha quando ela é removida. |
| R9.1 | §9 | `PLACEHOLDER_OMITIR_TIPOS` e `frontend/omitir-tipos.test.mjs` saem junto com o campo de texto. |
| RD | brief | Docs: `CLAUDE.md`, `DESIGN.md`, `PRD.md`, `README.md`. |

## Global Constraints

- `internal/tipos` importa só a biblioteca padrão (nada de `eprocia/...`, nem `net`). `internal/etl` não importa `internal/tipos`.
- Arquivo `tipos.json` em `filepath.Join(a.pastaDados, "tipos.json")`, UTF-8 sem BOM, JSON indentado com dois espaços, chaves exatas `versao`, `padrao`, `tipos`, `codigo`, `vezes`, `visto_em`. `visto_em` no formato `2006-01-02`, data local.
- Constantes: `VersaoFormato = 1`, `MaxVistos = 300`, `MaxPadrao = 100`, `MaxCodigo = 255` (contado em runas no Go e em `[...s].length` no JS), atraso do debounce 1 s, nova tentativa do rename após 200 ms.
- Evento Wails `tipos:catalogo`, sem dados.
- Textos exatos de erro (Go, `app_tipos.go`):
  - `msgTipoInvalido = "Código de tipo inválido."`
  - `msgPadraoCheio = "A lista padrão já tem 100 tipos; exclua algum antes de salvar outro."`
  - `msgCatalogoProtegido = "O arquivo de tipos não pôde ser lido ou é de uma versão mais nova; o catálogo de tipos fica só de leitura nesta sessão."`
  - `msgCatalogoIndisponivel = "O catálogo de tipos fica disponível depois que o eprocIA terminar de atualizar."`
  - `msgPadraoNaoGravado = "Não foi possível salvar a lista padrão."`
  - `msgTipoNaoEsquecido = "Não foi possível esquecer o tipo."`
- Textos exatos da interface (em `frontend/src/lib/textos.js`, objeto `TIPOS` mais as funções e a constante nomeadas pela spec): rótulo "Omitir documentos dos tipos"; ajuda "O documento vira um aviso no texto e não é lido."; "Omitir X"; "Salvar X na lista padrão"; "Excluir X da lista padrão"; "Esquecer X"; "Remover X"; "Ainda não visto"; "Visto 1 vez, último em DD/MM" e "Visto N vezes, último em DD/MM"; "X omitido"; "X volta a ser lido"; "X salvo na lista padrão"; "X excluído da lista padrão"; "X esquecido; volta se aparecer em outro processo"; "X removido; volta a ser lido"; "Lista padrão"; "Ver todos (M)"; "Ver menos"; "Outro código"; "Outro código de tipo"; "Adicionar"; "Digite ao menos uma letra do código"; "Os números no fim do código são ignorados: EXTR2 vale como EXTR."; `DICA_CATALOGO_PROTEGIDO` igual a `msgCatalogoProtegido`.
- Nenhum nome de arquivo, processo ou parte vai ao `tipos.json`, ao log do catálogo ou à telemetria. Logs do pacote em pt-BR e sem caminho (`slog.Warn("não foi possível gravar o catálogo de tipos", "erro", err)` passa pelo registro, que troca o perfil por `%USERPROFILE%`; não acrescente o caminho como atributo).

## Review Focus

1. Gerações: duas operações juntas cobertas por uma gravação que falha devolvem as duas o erro e desfazem as duas mudanças, e uma operação nunca mostra "Salvo" para o que não está no disco (Task 4).
2. Processo `--apos-atualizar`: o `tipos-*.tmp` do antigo fica até `arranqueApos`; `SalvarTipoPadrao` antes disso devolve `msgCatalogoIndisponivel`; um `Registrar` antes disso chega ao disco depois (Task 7).
3. Código do campo livre com caixa ou acento ("extr2", "petição"): grava `EXTR` / `PETIÇÃO` no `config.json` e o pipeline omite já na sessão, sem reabrir (Task 6, divergência D1).
4. Etiqueta em curso: dois cliques rápidos no excluir de uma etiqueta da lista padrão vista fazem uma chamada só (Task 8 e Task 9).
5. Painel recolhido com o evento `tipos:catalogo`: a lista não muda; ao reabrir, recalcula a ordem e volta a "Ver todos" (Task 9).

## Divergências e decisões do plano

Itens que a spec não decide ou que o código atual contradiz. Os marcados "a confirmar" vão no relatório do plano para o dono; o plano segue a opção indicada.

- **D1. `SaveConfig` não normaliza `OmitirTipos` (a confirmar).** A spec diz que o frontend manda o código sem mudar a caixa e que `config.NormalizarTipos` põe em maiúsculas. Hoje `NormalizarTipos` só roda na carga (`internal/config/config.go:150`); `App.SaveConfig` (`app.go:351-391`) grava e passa à fila a lista como veio. Sem mudança, "extr" digitado não omitiria nada até reabrir. O plano faz `SaveConfig` aplicar `config.NormalizarTipos(cfg.OmitirTipos)` antes do `config.Save` (Task 6). `NormalizarTipos` e o overlay não mudam (R6.1).
- **D2. Quem aplica `CodigoRegistravel`.** A spec põe os três filtros no registro, mas o gancho fica em `etl`, que não importa `tipos`. O plano: o pipeline aplica os filtros 1 e 2 (avulso e prefixo) e entrega os códigos distintos; `Catalogo.Registrar` aplica o 3 e ignora o que não passa. O teste do `etl` confere a lista entregue; o do `tipos`, o filtro.
- **D3. Gancho sem códigos.** A spec diz "uma vez por item ZIP". O plano chama o gancho uma vez por execução quando a lista de códigos não está vazia (em ZIP ou em item de PDF, onde ela é sempre vazia pelo filtro de avulso). Não há diferença observável, e assim a remoção do filtro de avulso faz um teste falhar.
- **D4. Sem pasta de dados (a confirmar).** A spec diz que o catálogo fica só em memória, mas não diz o que os bindings devolvem. O plano: o catálogo nasce num modo só de memória (`Opcoes.SoMemoria`); salvar, excluir e esquecer mudam a memória e devolvem nil; nada grava; `slog.Warn` uma vez na partida.
- **D5. Ordem dos erros.** Em `SalvarPadrao`: inválido, protegido, gravador não aberto ou fechado, já na lista (nil), cheio. Em `ExcluirPadrao`: inválido, protegido, gravador, fora da lista (nil). Em `Esquecer`: protegido, gravador, fora dos vistos (nil); o código é só normalizado (sem erro de inválido, como a spec diz).
- **D6. Empate no corte de 300.** Saem primeiro os de `visto_em` mais antigo; no empate, os de menor `vezes`; no empate, o de código alfabeticamente menor.
- **D7. Etiqueta da semente nunca vista (a confirmar).** A spec dá a marca "ainda não visto" (texto e borda tracejada) ao grupo 3 e ao que fica sem nada no catálogo. Para um código da lista padrão com `vezes` 0, o plano não põe descrição nem borda tracejada: numa instalação nova as 15 etiquetas sairiam tracejadas.
- **D8. Código acima de 255 caracteres (a confirmar).** A spec só dá o motivo do vazio. O plano usa "O código pode ter até 255 caracteres." para o longo.
- **D9. "Outro código" já presente.** A spec não decide. O plano não duplica: se o código (por `toUpperCase`) já está na lista, a etiqueta existente é ativada (se inativa, gravando) e fica à vista; o foco vai para o botão do código dela.
- **D10. Contraste.** O plano exige 4,5:1 para o texto da ativa e da inativa, 3:1 para o ícone (WCAG 1.4.11) sobre os dois fundos e 3:1 para a borda da inativa (`--border-strong`, já coberto). A divisória (`--border`) é decorativa: o teste só confere o token. A borda da ativa (`--accent-line`) não é medida: o estado vem do fundo, do `EyeOff` e do peso.
- **D11. Componente próprio.** A spec fala em convenções "no `Settings.svelte`". O plano põe o controle em `frontend/src/components/EtiquetasTipos.svelte`, montado no lugar do campo; os testes de convenção leem esse arquivo, e os testes que conferem a ordem do painel procuram `<EtiquetasTipos` em `Settings.svelte`.
- **D12. Visibilidade.** `Settings.svelte` não sabe se o painel está aberto. O plano acrescenta a prop `painelAberto` (o `App.svelte` passa `!sidebarCollapsed`); a lista está visível quando `painelAberto && !recolhidas.processamento`.
- **D13. Leitura e gravador separados.** A spec cita `tipos.Carregar` e `tipos.NovoGravador`. Como o registro precisa de memória antes do gravador (processo `--apos-atualizar`), o plano separa `Catalogo` (memória, criado da carga) e `Gravador` (arquivo, ligado por `Catalogo.LigarGravador`).

---

### Task 1: Pacote tipos: códigos, semente e tabela comum

**Cobre:** R3.1, R4.1, R5.3.1 (Go), R5.3.2, R5.3.3, R5.3.4 (lado Go e o arquivo da tabela), R6.1 (sem rede), R7.1, R7.4.

**Files:**
- Create: `internal/tipos/codigos.go`
- Create: `internal/tipos/testdata/codigos.json`
- Test: `internal/tipos/codigos_test.go`, `internal/etl/tipos_tabela_test.go`

**Interfaces:**
- Produces:
  - `const MaxCodigo = 255`
  - `var Semente = []string{"ATOORD", "COMP", "CONTES", "CONTR", "CTPS", "DECL", "DESPADEC", "DOCUMENTACAO", "EMENDAINIC", "END", "INIC", "PET", "PROC", "REPLICA", "RG"}` (os 15 da spec, em ordem alfabética; quem usa copia, nunca altera).
  - `func NormalizarCodigo(s string) string`: `strings.ToUpper(strings.TrimSpace(s))`, depois corta `\d+$`, depois `strings.TrimRight(_, " -_.")`. Mesma ordem de `etl.tipoDocumento` (`internal/etl/formatter.go:55-60`).
  - `func CodigoValido(c string) bool`: `c != "" && utf8.RuneCountInString(c) <= MaxCodigo`. Recebe o código já normalizado.
  - `func CodigoRegistravel(c string) bool`: `regexp.MustCompile("^[A-Z]{2,12}$")`.

- [ ] **Step 1: Tabela comum.** Crie `internal/tipos/testdata/codigos.json`, um array de objetos `{"entrada": "...", "go": "...", "js": "...", "valido": bool, "registravel": bool, "cortou_digitos": bool, "diverge": bool}`. `diverge` marca os casos raros em que `js.toUpperCase()` difere de `go` (ex.: `ß`). `go` é o `NormalizarCodigo`; `js` é o `normalizarCodigo` do frontend (Task 8: aparar as pontas, cortar dígitos do fim, cortar ` -_.` do fim, sem mudar a caixa); `valido` e `registravel` valem sobre `go`; `cortou_digitos` diz se dígitos do fim foram cortados (Task 8). Casos mínimos:
  - `"EXTR"` → go `EXTR`, js `EXTR`, válido, registrável, sem corte.
  - `"  extr2 "` → go `EXTR`, js `extr`, válido, registrável, com corte.
  - `"EXTR2-"` → go `EXTR2`, js `EXTR2`, válido, não registrável (dígito), sem corte.
  - `"extr-"` → go `EXTR`, js `extr`, sem corte.
  - `"PETIÇÃO"` → válido, não registrável (acento).
  - `"JOAO_SILVA"`, `"FULANO-TAL"`, `"CONTRATO DE FULANO"` → válidos, não registráveis.
  - `"A"` → válido, não registrável; `"ABCDEFGHIJKLM"` (13) → válido, não registrável; `"ABCDEFGHIJKL"` (12) → registrável; `"DOCUMENTACAO"` → registrável.
  - `"123"` e `"-"` → go `""`, js `""`, inválidos.
  - 255 `A` → válido; 256 `A` → inválido (no JSON, escreva as strings por extenso; gere o arquivo com um script se preferir, mas o arquivo versionado tem as strings literais).
  - `"straße"` → go conforme `strings.ToUpper` do Go (rode e anote o valor real), js `straße`, `diverge: true` se `"straße".toUpperCase()` (`STRASSE`) não for igual ao valor do Go; vale o Go.
- [ ] **Step 2: Testes** em `codigos_test.go` (pacote `tipos`):
  - `TestCodigos_TabelaComum`: lê `testdata/codigos.json` e, para cada caso, confere `NormalizarCodigo(entrada) == go`, `CodigoValido(go) == valido`, `CodigoRegistravel(go) == registravel`.
  - `TestCodigoRegistravel_Recusa`: em tabela, `JOAO_SILVA`, `FULANO-TAL`, `PETIÇÃO`, `CONTRATO DE FULANO`, `A`, `ABCDEFGHIJKLM` dão false; `EXTR` e `ABCDEFGHIJKL` dão true (R5.3.3).
  - `TestSemente`: 15 códigos, sem repetição, em ordem alfabética, iguais ao conjunto da spec, todos com `CodigoRegistravel`.
  - `TestNormalizar_IgualTipoDocumento`: para os nomes `Evento 3 - EXTR2.pdf`, `Evento 1 - EXTR2-.pdf`, `Evento 4 - Contrato de Fulano.pdf`, a regra de `tipoDocumento` (copiada no teste como função local, com o comentário de que espelha `internal/etl/formatter.go:55-60`) e `NormalizarCodigo` do nome sem prefixo e sem extensão dão o mesmo.
  - `TestTipos_SoStdlib`: `go/parser` lê os `.go` do pacote (fora `_test.go`) e falha se algum import começa com `eprocia/`, se é `net` ou `net/...`, ou se o primeiro elemento do caminho tem ponto (`github.com/...`, `golang.org/x/...`: não é stdlib) (R3.1, R6.1).
  - `internal/etl/tipos_tabela_test.go`, `TestTipoDocumento_TabelaComum` (pacote `etl`): lê `../tipos/testdata/codigos.json` e, para cada caso com `entrada` sem `/`, `\` nem `:`, confere `tipoDocumento("Evento 1 - " + entrada + ".pdf") == go`. Esse teste amarra a tabela à função real do pipeline, além da cópia local de `TestNormalizar_IgualTipoDocumento`. Casos que não cabem num nome de arquivo ficam de fora, com um comentário no teste. Um caso com espaços nas pontas (`"  extr2 "`) também passa pela regra, porque `tipoDocumento` apara antes de cortar. Se algum caso divergir, pare e responda `NEEDS_CONTEXT` com o caso.
- [ ] **Step 3: Rodar e ver falhar.** Esqueleto com `panic("falta")`; `go test ./internal/tipos -run 'TestCodigo|TestSemente|TestNormalizar|TestTipos_SoStdlib' -v` com saída em arquivo. Esperado: FAIL por `panic: falta` (o `TestTipos_SoStdlib` pode passar já: é guarda, quebre-o pondo `import _ "net"` à mão).
- [ ] **Step 4: Implementar** `codigos.go`.
- [ ] **Step 5: Rodar e ver passar.** Mesmo comando. Gate Go das regras.
- [ ] **Guardas:** tire o `^`/`$` ou troque `{2,12}` por `{2,}` na regex e veja `TestCodigoRegistravel_Recusa` falhar; troque a ordem (maiúsculas depois do corte não muda nada, mas tirar o `TrimRight` deve fazer `TestCodigos_TabelaComum` falhar no `EXTR2-`/`extr-`).
- [ ] **Step 6: Commit.** `git add internal/tipos/codigos.go internal/tipos/codigos_test.go internal/tipos/testdata/codigos.json internal/etl/tipos_tabela_test.go`; mensagem `feat(tipos): códigos, semente e tabela comum do catálogo de tipos`.

---

### Task 2: Pacote tipos: carga e catálogo em memória

**Cobre:** R2.4, R2.6, R3.3, R3.4, R3.5 (corte de 300), R3.11, R4.7 (lado do catálogo), R4.8 (posições 1 e 2), R5.1.1 (`Listar`), R5.1.6, R5.1.7 (regra do `novo`), R3.14 (mutex, `Listar` com cópia), R7.1, R7.4.

**Files:**
- Create: `internal/tipos/arquivo.go`, `internal/tipos/catalogo.go`
- Test: `internal/tipos/arquivo_test.go`, `internal/tipos/catalogo_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - `const VersaoFormato = 1`, `const MaxVistos = 300`, `const MaxPadrao = 100`.
  - `type Visto struct { Codigo string \`json:"codigo"\`; Vezes int \`json:"vezes"\`; VistoEm string \`json:"visto_em"\` }`.
  - `type Dados struct { Padrao []string; Vistos []Visto }` (o que a carga devolve; `Padrao` nunca nil depois da carga).
  - `var ErrVersaoNova = errors.New("catálogo de tipos gravado por uma versão mais nova do eprocIA")`.
  - `func Carregar(arquivo string) (Dados, error)`.
  - `type Tipo struct { Codigo string \`json:"codigo"\`; Padrao bool \`json:"padrao"\`; Vezes int \`json:"vezes"\`; VistoEm string \`json:"visto_em"\` }`.
  - `type Visao struct { Tipos []Tipo \`json:"tipos"\`; Protegido bool \`json:"protegido"\` }`.
  - `type Opcoes struct { Protegido bool; SoMemoria bool; Agora func() time.Time; Atraso time.Duration }` (`Agora` nil = `time.Now`; `Atraso` zero = 1 s; `Atraso` e `SoMemoria` só são usados na Task 3).
  - `func NovoCatalogo(d Dados, o Opcoes) *Catalogo`.
  - `func (c *Catalogo) Registrar(codigos []string) (novo bool)`.
  - `func (c *Catalogo) Listar() Visao`.

- [ ] **Step 1: Testes de `Carregar`** (`arquivo_test.go`, `t.TempDir()`, JSON escrito à mão com `os.WriteFile`):
  - `TestCarregar_SemArquivo`: devolve `Padrao` igual a `Semente` (cópia: mudar o slice devolvido não muda `Semente`), sem vistos, `err == nil`.
  - `TestCarregar_Valido`: `{"versao":1,"padrao":["COMP","PET"],"tipos":[{"codigo":"EXTR","vezes":3,"visto_em":"2026-12-28"}]}` volta igual.
  - `TestCarregar_PadraoVazio`: `"padrao": []` devolve `Padrao` vazio e não nil, sem a semente (R3.4; guarda "semente que não volta depois de excluída").
  - `TestCarregar_SemCampoPadrao`: arquivo sem a chave `padrao` devolve a semente. Use um campo `Padrao *[]string` no struct de leitura (ou `json.RawMessage`) para distinguir ausente de vazio.
  - `TestCarregar_Corrompido`: conteúdo `{"versao":1,"tipos":[` devolve semente, sem vistos, `nil`; `tipos.json` some e há exatamente um `tipos.json.corrompido-????????-??????` na pasta (formato `20060102-150405`, hora local). Mesmo resultado com 0 bytes e com `versao` ausente ou 0.
  - `TestCarregar_ComBOM`: arquivo válido precedido de `EF BB BF` carrega.
  - `TestCarregar_VersaoNova`: `versao: 2` devolve semente, sem vistos, `errors.Is(err, ErrVersaoNova)`; os bytes do arquivo não mudam.
  - `TestCarregar_Ilegivel`: `tipos.json` como pasta (`os.Mkdir`) devolve semente, sem vistos e `err != nil` que não é `ErrVersaoNova` nem `fs.ErrNotExist`; a pasta continua lá.
  - `TestCarregar_Descarta`: um visto `JOAO_SILVA`, um `A`, um `EXTR`; padrão com `""`, 256 `A`, `PETIÇÃO`, `COMP`, `COMP` repetido: ficam o visto `EXTR` e o padrão `PETIÇÃO`, `COMP` (sem repetição) (R3.11). Visto repetido: fica o primeiro.
  - `TestCarregar_Limites`: 301 vistos à mão carregam 300 (pela regra do corte, D6); 101 no padrão carregam os 100 primeiros.
- [ ] **Step 2: Testes do `Catalogo`** (`catalogo_test.go`; relógio injetado `Agora: func() time.Time { return hoje }`, com `hoje := time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local)`):
  - `TestRegistrar_Novo`: catálogo com padrão `["COMP"]` e visto `EXTR`: `Registrar([]string{"COMP"})` → false (primeiro registro de código da lista padrão); `Registrar([]string{"EXTR"})` → false (contagem nova); `Registrar([]string{"PET"})` → true; `Registrar([]string{"JOAO_SILVA", "CONTRATO DE FULANO"})` → false e nenhum dos dois aparece em `Listar` (guarda do filtro 3, R2.4).
  - `TestRegistrar_SomaEData`: `EXTR` com `vezes` 3 e `visto_em` `2026-12-01`; `Registrar([]string{"EXTR"})` duas vezes dá `vezes` 5 e `visto_em` `2026-12-29`. Código repetido na mesma chamada conta uma vez (`Registrar([]string{"PET","PET"})` dá `vezes` 1).
  - `TestRegistrar_Corte300`: 300 vistos (`visto_em` de `2026-01-01` a datas crescentes) e padrão `["AAAA"]`; registrar um novo deixa 300 vistos, sem o de `visto_em` mais antigo; com dois empatados na data mais antiga, sai o de menor `vezes`; empatados também em `vezes`, sai o alfabeticamente menor; `AAAA` continua no padrão (R3.5).
  - `TestListar_Ordem`: padrão `["PET","COMP"]`; vistos `EXTR` (2), `INIC` (5), `COMP` (9), `ATOORD` (2): `Listar().Tipos` dá `COMP` (padrão, `vezes` 9), `PET` (padrão, 0, `visto_em` vazio), `INIC`, `ATOORD`, `EXTR` (R4.8).
  - `TestListar_Copia`: mudar o slice devolvido não muda o próximo `Listar`.
  - `TestListar_Protegido`: `Opcoes{Protegido: true}` dá `Visao.Protegido == true`.
  - `TestCatalogo_Concorrente` (`-race`): 8 goroutines chamam `Registrar` com códigos distintos e 2 chamam `Listar` em laço por 200 ms; nenhuma corrida e o total de `vezes` bate.
- [ ] **Step 3: Rodar e ver falhar.** `go test -race ./internal/tipos -run 'TestCarregar|TestRegistrar|TestListar|TestCatalogo_' -v`. Esperado: FAIL por `panic: falta`.
- [ ] **Step 4: Implementar.** `arquivo.go`: struct de leitura `{Versao int; Padrao *[]string; Tipos []Visto}`; tira BOM; `os.ReadFile` com `fs.ErrNotExist` → semente; outro erro → semente + erro; JSON inválido ou `Versao < 1` → `os.Rename(arquivo, arquivo+".corrompido-"+time.Now().Format("20060102-150405"))`, `slog.Warn("catálogo de tipos corrompido; recomeça com a lista padrão inicial")`, semente, nil; `Versao > VersaoFormato` → semente + `ErrVersaoNova`, sem tocar no arquivo; depois a validação e os limites. `catalogo.go`: `Catalogo{mu sync.Mutex; padrao map[string]bool; vistos map[string]*Visto; protegido bool; agora func() time.Time; ...}`; `Registrar` filtra por `CodigoRegistravel`, deduplica, soma `vezes`, grava `visto_em = agora().Format("2006-01-02")`, aplica o corte e devolve `novo`; nada de disco aqui (a Task 3 acrescenta o agendamento). `Listar` monta a `Visao` sob o mutex e devolve cópias.
- [ ] **Step 5: Rodar e ver passar.** Mesmo comando; gate Go.
- [ ] **Guardas:** tire o filtro `CodigoRegistravel` de `Registrar` (falha `TestRegistrar_Novo`); troque `*[]string` por `[]string` (falha `TestCarregar_PadraoVazio` ou `SemCampoPadrao`); tire o descarte da carga (falha `TestCarregar_Descarta`); tire o teste de `versao` (falha `TestCarregar_VersaoNova`).
- [ ] **Step 6: Commit.** `git add internal/tipos/arquivo.go internal/tipos/catalogo.go internal/tipos/arquivo_test.go internal/tipos/catalogo_test.go`; mensagem `feat(tipos): carga do tipos.json e catálogo em memória`.

---

### Task 3: Pacote tipos: gravador, operações da lista padrão e Fechar

**Cobre:** R3.5 (lista padrão cheia), R3.6, R3.7 (no pacote), R3.11 (protegido não grava), R3.12, R5.1.2, R5.1.3, R5.1.4 (no pacote), R4.6 (no pacote), R4.7, D4, D5, R7.1, R7.4.

**Files:**
- Create: `internal/tipos/gravador.go`
- Modify: `internal/tipos/catalogo.go` (agendamento no `Registrar`, operações)
- Test: `internal/tipos/gravador_test.go`

**Interfaces:**
- Consumes: Tasks 1 e 2.
- Produces:
  - `var ErrCodigoInvalido`, `ErrPadraoCheio`, `ErrProtegido`, `ErrSemGravador` (`errors.New` com textos internos em pt-BR; o `App` os traduz).
  - `type Gravador struct` (privado por dentro) e `func NovoGravador(arquivo string) *Gravador`, que apaga os `tipos-*.tmp` da pasta do arquivo (falha ao apagar vai ao `slog`).
  - `func (c *Catalogo) LigarGravador(g *Gravador)`: passa a gravar; se a memória tem mudança não gravada (registro feito antes), agenda o debounce.
  - `func (c *Catalogo) SalvarPadrao(codigo string) error`, `ExcluirPadrao(codigo string) error`, `Esquecer(codigo string) error`, `Fechar() error`, `Reabrir() error`.
  - Variáveis de pacote trocáveis em teste: `renomear = os.Rename`, `esperaRenomear = 200 * time.Millisecond`, `aoGravarTeste func()` (nil; chamado depois de cada rename bem-sucedido).

Nesta tarefa a gravação é serial e simples: sob o mutex do catálogo, muda a memória e tira a cópia; solta o mutex; grava a cópia sob `escritaMu`. As gerações, a cópia descartada e o desfazer por código ficam na Task 4; aqui a falha de escrita desfaz a mudança da própria operação de forma direta (sem gerações), o que basta para os testes desta tarefa.

- [ ] **Step 1: Testes** (`gravador_test.go`; `Atraso: 50 * time.Millisecond`; `esperaRenomear = time.Millisecond` no teste; contador de escritas por `aoGravarTeste`):
  - `TestGravador_ApagaTemporarios`: `tipos-1.tmp` e `tipos-2.tmp` na pasta e um `outro.tmp`: `NovoGravador` apaga os dois primeiros e mantém `outro.tmp`.
  - `TestRegistrar_Debounce`: com gravador ligado, quatro `Registrar` em menos de 50 ms geram uma escrita, e o arquivo (lido por `Carregar`) tem os quatro.
  - `TestRegistrar_SemGravadorFicaEmMemoria`: sem `LigarGravador`, `Registrar` não cria arquivo em 3 × `Atraso`; depois de `LigarGravador`, o arquivo aparece com o registro em até 3 × `Atraso` (R3.8 no pacote).
  - `TestSalvarPadrao_GravaNaHora`: `SalvarPadrao("  extr2 ")` grava `EXTR` no `padrao` antes de voltar (o arquivo já tem o código quando a chamada retorna), e um `Registrar` pendente feito antes vai na mesma escrita (cancela o debounce: o contador não sobe de novo depois de 3 × `Atraso`).
  - `TestSalvarPadrao_JaNaLista`: devolve nil e o contador de escritas não muda.
  - `TestSalvarPadrao_Invalido`: `"123"` e 256 `A` devolvem `ErrCodigoInvalido` sem gravar.
  - `TestSalvarPadrao_Cheio`: com 100 no padrão, o 101º devolve `ErrPadraoCheio` sem gravar (R3.5).
  - `TestExcluirPadrao_MantemVisto`: `COMP` no padrão e nos vistos: `ExcluirPadrao("COMP")` grava; `Listar` tem `COMP` com `Padrao == false` e as mesmas `vezes`. Fora da lista: nil sem gravar.
  - `TestExcluirPadrao_SementeNaoVolta`: excluir os 15 da semente e reabrir com `Carregar` + `NovoCatalogo`: `padrao` vazio (guarda da semente, R3.4).
  - `TestEsquecer_SoVistos`: `COMP` no padrão e nos vistos: `Esquecer("COMP")` tira dos vistos, `COMP` segue no padrão (com `vezes` 0); `EXTR` só nos vistos some; fora dos vistos: nil sem gravar. Depois, `Registrar([]string{"EXTR"})` devolve true com `vezes` 1 (R4.7).
  - `TestOperacoes_Protegido`: `Opcoes{Protegido: true}` sobre um arquivo `versao: 2`: `SalvarPadrao`, `ExcluirPadrao`, `Esquecer` devolvem `ErrProtegido`; `Registrar` + 3 × `Atraso` + `Fechar` não mudam os bytes do arquivo.
  - `TestOperacoes_SemGravador`: antes de `LigarGravador` e depois de `Fechar`, as três devolvem `ErrSemGravador` (o `SalvarPadrao` com código válido; código inválido continua `ErrCodigoInvalido`, D5).
  - `TestOperacoes_SoMemoria`: `Opcoes{SoMemoria: true}`: as três devolvem nil, mudam o `Listar`, e nada é gravado (D4).
  - `TestGravador_RenameFalha`: com `renomear` sempre falhando, `SalvarPadrao("EXTR")` devolve erro, `EXTR` não está no `Listar`, o `tipos.json` anterior fica com os bytes de antes e não sobra `tipos-*.tmp`. Com `renomear` falhando só na primeira chamada, a escrita dá certo (a nova tentativa).
  - `TestEsquecer_FalhaDevolveVisto`: `EXTR` com `vezes` 4 e `visto_em` `2026-12-01`; `renomear` falhando: `Esquecer("EXTR")` devolve erro e `EXTR` volta com 4 e `2026-12-01`.
  - `TestFalha_ReagendaDebounce`: `Registrar([]string{"PET"})`, depois `SalvarPadrao("EXTR")` com `renomear` falhando; volte `renomear` a `os.Rename`: em até 3 × `Atraso` o arquivo tem `PET` nos vistos (a falha reagendou) e não tem `EXTR` no padrão.
  - `TestRegistrar_FalhaSoNoLog`: com `renomear` falhando, o debounce de um `Registrar` não entra em pânico nem trava, e um `slog` de teste (handler que guarda as linhas; siga a regra de restaurar `slog.Default()`, `log.Writer()` e `log.Flags()`) recebe uma linha `Warn` sem o caminho da pasta temporária do teste (R3.12).
  - `TestFechar`: `Registrar` pendente e `Fechar()`: o arquivo tem o registro na hora; depois `Registrar` não grava (3 × `Atraso`) e `SalvarPadrao` devolve `ErrSemGravador`; um segundo `Fechar` devolve nil sem gravar; `Reabrir()` volta a aceitar e grava, em até 3 × `Atraso`, o `Registrar` feito com o catálogo fechado. Caso novo, sem gravador ligado: `Registrar` e `Fechar()` devolvem nil, não criam arquivo e deixam o catálogo fechado (`SalvarPadrao` devolve `ErrSemGravador`). Um `LigarGravador` depois disso não grava até o `Reabrir`.
  - `TestGravador_CriaPasta`, `TestGravador_SemBOM`: o gravador cria a pasta que falta; o arquivo não começa com BOM e tem `"versao": 1`.
- [ ] **Step 2: Rodar e ver falhar.** `go test -race ./internal/tipos -run 'TestGravador|TestRegistrar_Debounce|TestRegistrar_Sem|TestSalvarPadrao|TestExcluirPadrao|TestEsquecer|TestOperacoes|TestFalha|TestRegistrar_Falha|TestFechar' -v`. Esperado: FAIL por `panic: falta`.
- [ ] **Step 3: Implementar.** Escrita como `historico.Gravador.escreverLocked` (`internal/historico/gravador.go:218-256`): `MkdirAll`, `os.CreateTemp(pasta, "tipos-*.tmp")`, JSON indentado de `{versao, padrao (ordem alfabética), tipos (ordem de Listar)}`, `Sync`, `Close`, `renomear` com uma nova tentativa após `esperaRenomear`, `os.Remove` do temporário na falha. Debounce com `time.AfterFunc(c.atraso, ...)`, reiniciado a cada `Registrar`; o disparo tira a cópia sob o mutex e grava fora dele. Operação imediata: sob o mutex valida, muda, para o timer, tira a cópia; fora dele grava; na falha, sob o mutex desfaz a própria mudança e reagenda o debounce, e devolve o erro de escrita. `Fechar`: para o timer, grava o pendente (se não está protegido nem em `SoMemoria`), marca fechado mesmo com erro e devolve o erro. Nenhuma chamada ao disco com `c.mu` travado.
- [ ] **Step 4: Rodar e ver passar.** Mesmo comando, depois `go test -race ./internal/tipos` e o gate Go.
- [ ] **Guardas:** tire o teste de protegido de uma operação (falha `TestOperacoes_Protegido`); tire o limite de 100 (falha `TestSalvarPadrao_Cheio`); tire o desfazer da falha (falha `TestGravador_RenameFalha`/`TestEsquecer_FalhaDevolveVisto`); tire o reagendamento (falha `TestFalha_ReagendaDebounce`); tire a limpeza de `tipos-*.tmp` (falha `TestGravador_ApagaTemporarios`).
- [ ] **Step 5: Commit.** `git add internal/tipos/gravador.go internal/tipos/catalogo.go internal/tipos/gravador_test.go`; mensagem `feat(tipos): gravador com debounce e operações da lista padrão`.

---

### Task 4: Pacote tipos: gerações, cópia descartada e desfazer por código

**Cobre:** R3.13, R3.14, R7.1 (os testes nomeados da spec), R7.4.

**Files:**
- Modify: `internal/tipos/catalogo.go`, `internal/tipos/gravador.go`
- Test: `internal/tipos/geracoes_test.go`

**Interfaces:**
- Consumes: Task 3.
- Produces (internas, sem mudança de API pública):
  - Contador `c.geracao uint64`, incrementado sob o mutex a cada mudança de memória (`Registrar`, `SalvarPadrao`, `ExcluirPadrao`, `Esquecer`, desfazer). Cada cópia leva a geração do momento em que foi tirada.
  - Por código: `mudPadrao map[string]uint64` (geração da última operação que pôs ou tirou o código da lista padrão; vale para código dentro ou fora dela) e `mudVisto map[string]uint64` (geração do último `Registrar` ou `Esquecer` do código).
  - No gravador, sob `escritaMu`: `terminada uint64` (maior geração cuja gravação terminou, bem ou com erro), a lista `resultados []resultado{ger uint64; err error}` na ordem em que as gravações terminaram, e `pendentes map[uint64]int` (operações que ainda vão ler um resultado, por geração).
  - Gancho de teste `antesDaEscrita func(ger uint64)` (nil em produção), chamado depois de tirar a cópia e antes de travar `escritaMu`.

Registro do pendente: a operação imediata (`SalvarPadrao`, `ExcluirPadrao`, `Esquecer`) põe a sua geração em `pendentes` (`pendentes[ger]++`) sob o mutex do catálogo, no mesmo trecho em que tira a cópia. Assim, nenhuma poda feita entre a cópia e a escrita apaga um resultado de que ela vai precisar. Para isso, `pendentes` fica protegido pelo mutex do catálogo, ou por um terceiro mutex pequeno travado dentro dele. Nunca trave `escritaMu` com o mutex do catálogo travado. Diga no relatório qual opção usou.

Regra da escrita (sob `escritaMu`): se `ger < terminada`, a cópia é descartada (não grava); o resultado da operação é o da primeira entrada de `resultados`, na ordem de término, com `ger' >= ger` (ela existe, porque `terminada > ger`). Senão grava, acrescenta `{ger, err}` a `resultados`, atualiza `terminada` e devolve `err`. Depois de ler, a operação tira sua geração de `pendentes`; entradas de `resultados` com `ger'` menor que a menor geração pendente são apagadas. Com `pendentes` vazio, a poda apaga `resultados` inteiro: nenhuma operação vai ler. As gravações seguintes descartam por `terminada`, que nunca é podado. Um disparo do debounce também grava por essa regra, mas não registra pendente.

Regra do desfazer (sob o mutex do catálogo, quando o resultado da operação é erro): o salvar de X na geração g tira X se X está na lista e `mudPadrao[X] == g`; o excluir põe X de volta se X está fora e `mudPadrao[X] == g`; o esquecer devolve o visto (com `vezes` e `visto_em` guardados pela operação) se X não está nos vistos e `mudVisto[X] == g`. Desfazer conta como mudança (incrementa `geracao`) e reagenda o debounce.

- [ ] **Step 1: Testes** (`geracoes_test.go`; `renomear` e `antesDaEscrita` trocados com `t.Cleanup`; canais para segurar e soltar; nenhum `time.Sleep` como sincronização principal, só como prazo de "não voltou ainda" de no máximo 100 ms):
  - `TestTipos_RegistrarEListarNaoEsperamDisco` (**guarda de regressão**: a Task 3 já grava fora do mutex, então este teste passa antes desta tarefa; para ver a falha, quebre à mão gravando com `c.mu` travado): `renomear` bloqueia num canal; `SalvarPadrao("EXTR")` em goroutine fica preso; com ele preso, `Registrar` e `Listar` voltam em menos de 100 ms (R3.14).
  - `TestTipos_CopiaVelhaNaoSobrescreve`: `antesDaEscrita` segura a geração da primeira operação (`SalvarPadrao("AAA")`); `SalvarPadrao("BBB")` grava; solte a primeira: o arquivo tem `AAA` e `BBB` (a cópia velha, sem `BBB`, não foi escrita) e o contador de escritas subiu uma vez só.
  - `TestTipos_CopiaDescartadaEsperaAGravacaoQueACobriu`, em tabela para as três operações (`SalvarPadrao(X)`, `ExcluirPadrao(X)` com X no padrão, `Esquecer(X)` com X nos vistos), cada linha com os subtestes:
    - "gravação boa": a primeira operação (X) fica presa em `antesDaEscrita`; a segunda (Y, mesma operação) grava e volta nil; a primeira, solta, só volta depois disso e devolve nil; o arquivo tem o efeito das duas.
    - "gravação mais nova falha": igual, mas `renomear` falha na gravação de Y; as duas devolvem erro e as duas mudanças são desfeitas em memória (`Listar`).
    - "cadeia de 3, a do meio descartada": as operações de g1 e g2 presas em `antesDaEscrita`; a de g3 grava bem; soltas, as de g1 e g2 devolvem o resultado da gravação de g3 (nil).
    - "cadeia de 3, g1 descartada, g2 falha, g3 grava": g1 presa; g2 grava com `renomear` falhando; g3 grava bem; solta, a de g1 recebe o erro de g2 e desfaz a sua mudança; a de g2 recebe o erro e desfaz; só a de g3 devolve nil e o efeito dela está no arquivo.
  - `TestTipos_DesfazerPorCodigo`, em tabela:
    - `SalvarPadrao(X)` e `SalvarPadrao(Y)` cobertos pela mesma gravação que falha (X preso em `antesDaEscrita`, Y grava com falha): X e Y saem da lista e os dois devolvem erro.
    - O mesmo com dois `ExcluirPadrao`: os dois códigos voltam.
    - `SalvarPadrao(X)` com a escrita presa no rename (`renomear` bloqueado); enquanto preso, `ExcluirPadrao(X)` e `SalvarPadrao(X)` mudam a memória (e esperam `escritaMu`); a escrita presa falha: X fica na lista, porque `mudPadrao[X]` já não é a geração do salvar que falhou; as duas operações seguintes gravam bem e devolvem nil.
  - `TestTipos_EsquecerFalhaComRegistrarNoMeio`: `EXTR` com `vezes` 7; `Esquecer("EXTR")` com o rename preso; `Registrar([]string{"EXTR"})` no meio; a escrita falha: `EXTR` fica com `vezes` 1 e `visto_em` de hoje, não 7.
  - `TestTipos_ResultadosNaoVazam`: depois de 50 operações concorrentes (`-race`) terminadas, o tamanho interno de `resultados` e de `pendentes` é 0 (teste do pacote, lendo os campos sob `escritaMu`).
- [ ] **Step 1b: Esqueleto.** Antes de rodar, declare em `gravador.go` a variável `var antesDaEscrita func(ger uint64)` e chame-a, quando não for nil, no ponto da escrita (ainda sem gerações: passe 0). Declare também os campos `resultados` e `pendentes` que `TestTipos_ResultadosNaoVazam` lê. Assim os testes compilam e o Step 2 falha por asserção.
- [ ] **Step 2: Rodar e ver falhar.** `go test -race ./internal/tipos -run 'TestTipos_' -v`. Esperado: FAIL nas asserções (a Task 3 desfaz sem geração e grava cópia velha). `TestTipos_RegistrarEListarNaoEsperamDisco` passa (guarda de regressão).
- [ ] **Step 3: Implementar** as regras acima. Guarde em cada operação a geração da sua mudança e, no esquecer, o `Visto` removido.
- [ ] **Step 4: Rodar e ver passar.** `go test -race -count=5 ./internal/tipos` (repetido para pegar intermitência) e o gate Go.
- [ ] **Guardas:** compare só com o último resultado em vez da lista (falha a linha "g1 descartada, g2 falha, g3 grava"); tire a checagem `mudPadrao[X] == g` (falha a terceira linha de `TestTipos_DesfazerPorCodigo`); tire a checagem de `mudVisto` (falha `TestTipos_EsquecerFalhaComRegistrarNoMeio`); tire o descarte por geração (falha `TestTipos_CopiaVelhaNaoSobrescreve`).
- [ ] **Step 5: Commit.** `git add internal/tipos/catalogo.go internal/tipos/gravador.go internal/tipos/geracoes_test.go`; mensagem `feat(tipos): gerações, cópia descartada e desfazer por código`.

---

### Task 5: Pipeline: gancho AoVerTipos

**Cobre:** R2.1, R2.2, R2.3, R2.5, R2.6, R2.7, R6.1 (`tipoOmitido` e marcador intactos), D2, D3, R7.1, R7.4.

**Files:**
- Modify: `internal/etl/pipeline.go` (`Pipeline`, laço de `pipeline.go:476-485`)
- Create: `internal/etl/tipos_vistos.go`
- Test: `internal/etl/tipos_vistos_test.go`

**Interfaces:**
- Produces:
  - Campo `AoVerTipos func(codigos []string)` em `Pipeline` (`pipeline.go:329`, hoje `struct{}`), com comentário: chamado na goroutine do item, uma vez por execução, com os códigos distintos em ordem alfabética, só quando há algum; o `App` o define antes de a fila processar.
  - `func codigosVistos(files []models.ProcessFile) []string`: para cada arquivo com `!f.Avulso` e `eventPrefixRegex.MatchString(f.DocName)`, `tipoDocumento(f.DocName)` não vazio; distintos, ordenados.

- [ ] **Step 1: Testes** (`tipos_vistos_test.go`, com os ajudantes que já existem: `isolarTemp`, `gravarZip`, `entradaZip`, `pdfComTexto`, `cfgSemOCR`, `processarAvulso`, `cfgAvulso`, `gravarArquivo`):
  - `TestCodigosVistos`: lista de `models.ProcessFile` montada à mão por `ParseNome` (`Evento 1 - INIC1.pdf`, `Evento 2 - EXTR1.pdf`, `Evento 3 - EXTR2.pdf`, `Evento 4 - Contrato de Fulano.pdf`, `anexo.pdf`, `Evento 5 - CERT1.html`, e um `Evento 6 - PROC1.pdf` com `Avulso = true`) dá `["CERT", "CONTRATO DE FULANO", "EXTR", "INIC"]`.
  - `TestPipeline_AoVerTiposNoZip`: ZIP fictício com `Evento 1 - INIC1.pdf`, `Evento 2 - EXTR1.pdf`, `Evento 3 - EXTR2.pdf`, `anexo.pdf`; `cfg.OmitirTipos = []string{"EXTR"}`; `p := NewPipeline(); p.AoVerTipos = func(c []string) { chamadas = append(chamadas, c) }`; `ProcessZip`: uma chamada só, com `["EXTR", "INIC"]` (o omitido incluído, R2.5); o TXT continua com `[documento omitido: EXTR, 1 página]` (R6.1). Processar o mesmo ZIP de novo gera a segunda chamada (R2.6).
  - `TestPipeline_AoVerTiposAntesDaPreContagem`: `atv := NovaAtividade("x")` passado a `ProcessZipComAtividade`. A `Atividade` só ganha os documentos, com as páginas pré-contadas, em `atv.iniciar` (`pipeline.go:599`), depois da pré-contagem. Dentro do gancho, o teste guarda `len(atv.Instantaneo().Docs)`, que deve ser 0. Depois do processamento, `Instantaneo().Docs` tem os documentos com `Paginas > 0`. Assim fica provado que o registro vem antes da pré-contagem (R2.1). Se `Instantaneo()` devolver nil antes de `iniciar`, trate nil como 0 documentos e diga isso no relatório.
  - `TestPipeline_AoVerTiposAvulso`: item de PDF `Evento 1 - PROC1.pdf` (por `processarAvulso`, com `AoVerTipos` definido no pipeline usado por ele; se o ajudante não aceitar pipeline, crie o pipeline no teste e chame `ProcessarEntrada` direto): o gancho não é chamado (R2.2).
  - `TestPipeline_AoVerTiposNil`: `AoVerTipos` nil não quebra (guarda de regressão do caminho atual).
- [ ] **Step 2: Rodar e ver falhar.** `go test -race ./internal/etl -run 'TestCodigosVistos|TestPipeline_AoVerTipos' -v`. Esperado: FAIL (crie antes o campo e a função vazia).
- [ ] **Step 3: Implementar.** No laço de `tiposOmitidos` (`pipeline.go:480-485`), logo depois dele e antes de `inicioFase = time.Now()`: `if p.AoVerTipos != nil { if c := codigosVistos(files); len(c) > 0 { p.AoVerTipos(c) } }`. Não mexa em `tipoOmitido` nem em `tipoDocumento`.
- [ ] **Step 4: Rodar e ver passar.** `go test -race ./internal/etl` (sem `-short`) e o gate Go.
- [ ] **Guardas:** tire `!f.Avulso` de `codigosVistos` (falha `TestCodigosVistos` e `TestPipeline_AoVerTiposAvulso`); tire o `eventPrefixRegex.MatchString` (falha `TestCodigosVistos`, que passaria a ter `ANEXO`); mova a chamada para depois de `atv.iniciar` (falha `TestPipeline_AoVerTiposAntesDaPreContagem`).
- [ ] **Step 5: Commit.** `git add internal/etl/pipeline.go internal/etl/tipos_vistos.go internal/etl/tipos_vistos_test.go`; mensagem `feat(etl): gancho AoVerTipos com os códigos de tipo do item`.

---

### Task 6: App: catálogo na partida, bindings, evento e caixa do OmitirTipos

**Cobre:** R2.7 (o `App` liga), R3.2, R3.7 (`shutdown`), R3.8 (processo normal), R4.6, R4.7 (evento), R5.1.1 a R5.1.8, D1, D4, D5, R3.14 (sem lock com `emitMu`), R7.1, R7.4.

**Files:**
- Create: `app_tipos.go`
- Test: `app_tipos_test.go`
- Modify: `app.go` (campos de `App`, `shutdown`, `SaveConfig`), `app_atualizacao.go` (`iniciarFila`: chamada de `iniciarTipos` logo depois de `a.pipeline = etl.NewPipeline()`)
- Generated: `frontend/src/wailsjs/go/main/App.js`, `App.d.ts`, `frontend/src/wailsjs/go/models.ts`

**Interfaces:**
- Consumes: Tasks 2 a 5.
- Produces:
  - Constantes de erro dos Global Constraints e `const eventoTiposCatalogo = "tipos:catalogo"`.
  - Campos de `App`: `tiposMu sync.Mutex` (protege `tiposAdiado`, usado na Task 7), `tipos *tipos.Catalogo`, `tiposArquivo string`, `tiposAdiado bool`. Não há marca de "fechado pela troca" no `App`. O estado fechado é do próprio `Catalogo` (Task 3), e não existe interruptor que crie gravador nesse intervalo, como `historicoFechadoTroca` faz no histórico.
  - `func (a *App) arquivoTipos() string` (`""` sem `pastaDados`).
  - `func (a *App) iniciarTipos()`: `Carregar` (com `pastaDados` vazia: `tipos.Dados{Padrao: semente}` e `Opcoes{SoMemoria: true}`, `slog.Warn` uma vez); `protegido := err != nil` (com `slog.Warn` do motivo, sem caminho); `NovoCatalogo`; com `a.apos == 0`, `LigarGravador(tipos.NovoGravador(arquivo))`, senão `tiposAdiado = true`; `a.pipeline.AoVerTipos = a.aoVerTipos`.
  - `func (a *App) aoVerTipos(codigos []string)`: `if a.tipos.Registrar(codigos) { a.emitirEm(a.ctx, eventoTiposCatalogo) }`.
  - Bindings: `func (a *App) GetTiposConhecidos() tipos.Visao`, `SalvarTipoPadrao(codigo string) error`, `ExcluirTipoPadrao(codigo string) error`, `EsquecerTipo(codigo string) error`. Cada um traduz o erro do pacote com `errors.Is` (`ErrCodigoInvalido` → `msgTipoInvalido`, `ErrPadraoCheio` → `msgPadraoCheio`, `ErrProtegido` → `msgCatalogoProtegido`, `ErrSemGravador` → `msgCatalogoIndisponivel`, qualquer outro → `msgPadraoNaoGravado` ou, no esquecer, `msgTipoNaoEsquecido`), registra o erro original com `slog.Warn` e devolve `errors.New(<constante>)`. Com `a.tipos` nil (antes do startup), `GetTiposConhecidos` devolve a semente e os outros, `msgCatalogoIndisponivel`.
  - `shutdown` (`app.go:236-251`): depois de `a.queue.Shutdown()`, `if a.tipos != nil { if err := a.tipos.Fechar(); err != nil { slog.Warn(...) } }`.
  - `SaveConfig` (`app.go:351`): primeira linha depois do lock, `cfg.OmitirTipos = config.NormalizarTipos(cfg.OmitirTipos)` (D1).

- [ ] **Step 1: Testes** (`app_tipos_test.go`, pacote `main`, sobre a montagem `novoAppAtualizacao` de `app_atualizacao_test.go`, com `t.Setenv("APPDATA", t.TempDir())`; o `tipos.json` é escrito à mão em `m.app.pastaDados`; os eventos em `m.f.emitidos`):
  - `TestTipos_GetSemArquivo`: depois de `m.iniciar()`, `GetTiposConhecidos()` tem os 15 da semente com `Padrao` true e `Protegido` false.
  - `TestTipos_GetVersaoNova`: `tipos.json` com `versao: 2`: `Protegido` true, a semente, e o arquivo com os mesmos bytes e `ModTime` depois de `m.iniciar()`, de um `aoVerTipos([]string{"EXTR"})`, 1,5 s e `a.shutdown(nil)`.
  - `TestTipos_Evento`: `aoVerTipos([]string{"PET"})` (semente) não emite; `aoVerTipos([]string{"EXTR"})` emite um `tipos:catalogo`; de novo `EXTR` não emite; `SalvarTipoPadrao("EXTR")`, `ExcluirTipoPadrao("EXTR")` e `EsquecerTipo("EXTR")` não emitem; depois do esquecer, `aoVerTipos([]string{"EXTR"})` emite de novo (R4.7).
  - `TestTipos_Erros`, em tabela, cada linha conferindo o texto exato e que ele não contém `\`, `:/` nem o `t.TempDir()`:
    - `SalvarTipoPadrao("123")` e `ExcluirTipoPadrao("-")` → `msgTipoInvalido`.
    - `SalvarTipoPadrao` do 101º → `msgPadraoCheio`.
    - Os três com `versao: 2` → `msgCatalogoProtegido` (o `ExcluirTipoPadrao` com um código da semente, o `EsquecerTipo` com qualquer código).
    - Os três na montagem `cenario{apos: 4242}` antes de `arranqueApos` → `msgCatalogoIndisponivel`.
    - Os três depois de `a.tipos.Fechar()` → `msgCatalogoIndisponivel`.
    - Escrita: `tipos.json` trocado por uma pasta de mesmo nome depois do `m.iniciar()` (o rename falha): `SalvarTipoPadrao("EXTR")` e `ExcluirTipoPadrao("COMP")` → `msgPadraoNaoGravado`; `EsquecerTipo` de um visto → `msgTipoNaoEsquecido`. Nenhum erro do `EsquecerTipo` contém "lista padrão".
  - `TestTipos_NaoMudamOmitirTipos`: com `OmitirTipos = ["COMP", "EXTR"]` na config e `EXTR` visto, `ExcluirTipoPadrao("COMP")` e `EsquecerTipo("EXTR")` deixam `GetConfig().OmitirTipos` igual (R4.6).
  - `TestTipos_ShutdownGravaPendente`: `aoVerTipos([]string{"EXTR"})` e logo `a.shutdown(nil)`: o arquivo tem `EXTR`.
  - `TestTipos_SemPastaDados`: com `pastaDados` vazia, `iniciarTipos` não cria arquivo e `SalvarTipoPadrao("EXTR")` devolve nil e aparece em `GetTiposConhecidos` (D4).
  - `TestTipos_GanchoLigado`: depois de `m.iniciar()`, `a.pipeline.AoVerTipos != nil`, e chamá-lo com `[]string{"EXTR"}` faz `GetTiposConhecidos` ter `EXTR` com `vezes` 1 (o caminho do pipeline até o gancho já é coberto na Task 5).
  - `TestSaveConfig_NormalizaOmitirTipos`: `SaveConfig` com `OmitirTipos = ["extr", " comp ", "EXTR"]` deixa `GetConfig().OmitirTipos == ["EXTR", "COMP"]` e o `config.json` com isso (D1; guarda: tire a linha e veja falhar).
- [ ] **Step 2: Rodar e ver falhar.** `go test -race . -run 'TestTipos_|TestSaveConfig_Normaliza' -v` com saída em arquivo. Esperado: FAIL nas asserções (esqueletos antes).
- [ ] **Step 3: Implementar** conforme as Interfaces. O `aoVerTipos` não segura lock do `App` nem do catálogo ao emitir. `iniciarTipos` roda antes de `a.iniciarHistorico` e antes de a fila receber item.
- [ ] **Step 4: Rodar e ver passar.** Mesmo comando; depois `go vet ./...` e `go test -race -short ./...`.
- [ ] **Step 5: Bindings.** `wails generate module`; `git diff --ignore-cr-at-eol --stat` mostra `App.js`/`App.d.ts` com os quatro métodos e `models.ts` com `tipos.Visao` e `tipos.Tipo`; reverta o ruído de fim de linha.
- [ ] **Guardas:** emita o evento sem conferir `novo` (falha `TestTipos_Evento`); tire o `Fechar` do `shutdown` (falha `TestTipos_ShutdownGravaPendente`); devolva o erro do pacote sem traduzir (falha `TestTipos_Erros`).
- [ ] **Step 6: Commit.** `git add app_tipos.go app_tipos_test.go app.go app_atualizacao.go frontend/src/wailsjs/go/main/App.js frontend/src/wailsjs/go/main/App.d.ts frontend/src/wailsjs/go/models.ts`; mensagem `feat(app): catálogo de tipos na partida, bindings e evento tipos:catalogo`.

---

### Task 7: App: gravador adiado e troca de versão com os dois gravadores

**Cobre:** R3.8 (`--apos-atualizar`), R3.9, R3.10, R7.1, R7.4.

**Files:**
- Modify: `app_tipos.go`, `app_historico.go` (só se precisar expor algo ao adaptador), `app_atualizacao.go` (`arranqueApos` em `:303-309`; `Gravador:` em `:260`)
- Test: `app_tipos_test.go`

**Interfaces:**
- Consumes: Task 6; `historicoAtualizacao` (`app_historico.go:180-238`); `atualizacao.Gravador { Fechar() error; Reabrir() error }` (`internal/atualizacao/atualizador.go:22-38`).
- Produces:
  - `func (a *App) ligarTiposAdiado()`: sob `tiposMu`, se `tiposAdiado`, zera e faz `a.tipos.LigarGravador(tipos.NovoGravador(a.tiposArquivo))` (com `SoMemoria`, nada). Chamada em `arranqueApos` logo depois de `a.ligarHistoricoAdiado()` e antes de `a.queue.Soltar()`.
  - `type tiposAtualizacao struct{ a *App }` com `Fechar() error` (chama `a.tipos.Fechar()`, manda o erro só ao `slog.Warn("atualização: o catálogo de tipos não foi gravado", "erro", err)` e devolve nil) e `Reabrir() error` (chama `a.tipos.Reabrir()`, erro só no log, devolve nil). Os dois não marcam nada no `App`. Com `a.tipos` nil, os dois devolvem nil.
  - `type gravadoresTroca struct{ a *App }` com `Fechar()` chamando `historicoAtualizacao{a}.Fechar()` e depois `tiposAtualizacao{a}.Fechar()`, e `Reabrir()` chamando os dois `Reabrir` na mesma ordem; cada passo roda mesmo que o anterior devolva erro; devolve nil (os dois já só logam). `app_atualizacao.go:260` passa a ser `Gravador: gravadoresTroca{a}`.

- [ ] **Step 1: Testes** (`app_tipos_test.go`; espelham `app_historico_test.go:298`, `:325`, `:389` e `:658`):
  - `TestTipos_AposAtualizarAdia`: `cenario{apos: 4242, travaLivre: true}`; `tipos-123.tmp` na pasta de dados; `m.iniciar()`; `GetTiposConhecidos` já carrega (leitura na partida); `aoVerTipos([]string{"EXTR"})` não cria `tipos.json` e o `.tmp` continua em 500 ms; `m.app.domPronto(nil)`, `close(m.f.liberaSair)`: em até 3 s o `.tmp` some e o `tipos.json` aparece com `EXTR` (o registro em memória foi ao disco).
  - `TestTipos_TrocaFechaEReabre`: processo normal; `aoVerTipos([]string{"EXTR"})`; `tiposAtualizacao{m.app}.Fechar()` devolve nil e o arquivo já tem `EXTR`; com o catálogo fechado, `aoVerTipos([]string{"CERT"})`: 1,5 s depois o arquivo não tem `CERT`; `SalvarTipoPadrao("CERT")` devolve `msgCatalogoIndisponivel`; `Reabrir()` sozinho deixa o arquivo com `CERT` em até 1,5 s; `SalvarTipoPadrao("CERT")` volta a gravar.
  - `TestTipos_TrocaComFalhaSegue`: como em `app_historico_test.go:389`. Depois de `m.iniciar()`, apague o `tipos.json`, se houver, e crie uma pasta com o mesmo nome, para o rename falhar. Faça um `aoVerTipos([]string{"EXTR"})` pendente. Com um handler de `slog` de teste (regra de restaurar `slog.Default()`, `log.Writer()` e `log.Flags()`), `tiposAtualizacao{m.app}.Fechar()` devolve nil. O handler recebeu a linha `atualização: o catálogo de tipos não foi gravado`, o que prova que a escrita foi tentada.
  - `TestAtualizacao_GravadorFechaOsDois`: com `GuardarHistorico` ligado, um item concluído na fila (`adicionarETerminar` de `app_historico_test.go`) e `EXTR` registrado, `gravadoresTroca{m.app}.Fechar()` grava os dois arquivos e fecha os dois. Um `RemoveQueueItem` e um `aoVerTipos`, seguidos de 1,5 s, não mudam nenhum dos dois. `Reabrir()` faz os dois voltarem a gravar. Nos dois subtestes de falha, a pasta substitui o arquivo depois de `m.iniciar()`, como no teste anterior, e o handler de `slog` de teste confere que a escrita que falhou foi tentada. Com o `historico.json` trocado por uma pasta, o histórico falha, aparece a linha `atualização: o histórico não foi gravado`, e mesmo assim `Fechar()` grava e fecha o catálogo. Com o `tipos.json` trocado por uma pasta, aparece a linha do catálogo e o histórico continua gravado.
  - `TestAtualizacao_AmbienteUsaOsDois`: o `Ambiente` montado por `iniciarAtualizacao` tem `Gravador` do tipo `gravadoresTroca` (asserção de tipo; guarda de que a ligação não ficou só no histórico).
  - Os testes de histórico que já existem (`TestHistorico_TrocaFechaEReabre`, `TestHistorico_TrocaPeloAtualizador`, `TestHistorico_InterruptorDuranteATroca`) continuam passando sem mudança.
- [ ] **Step 2: Rodar e ver falhar.** `go test -race . -run 'TestTipos_AposAtualizar|TestTipos_Troca|TestAtualizacao_' -v`. Esperado: FAIL.
- [ ] **Step 3: Implementar** conforme as Interfaces.
- [ ] **Step 4: Rodar e ver passar.** `go test -race . -run 'TestTipos_|TestHistorico_|TestAtualizacao_' -v`, depois `go test -race ./...` (inclui `internal/atualizacao`) e `go vet ./...`.
- [ ] **Guardas:** ligue o gravador na partida mesmo com `apos > 0` (falha `TestTipos_AposAtualizarAdia`); faça o `Fechar` do adaptador parar no erro do histórico (falha `TestAtualizacao_GravadorFechaOsDois`); volte `Gravador: historicoAtualizacao{a}` (falha `TestAtualizacao_AmbienteUsaOsDois`).
- [ ] **Step 5: Commit.** `git add app_tipos.go app_tipos_test.go app_atualizacao.go` (e `app_historico.go` se mudou); mensagem `feat(app): catálogo de tipos adiado no processo novo e fechado na troca de versão`.

---

### Task 8: Frontend: lógica das etiquetas e textos

**Cobre:** R4.3, R4.4, R4.5, R4.8 (posição 3 e junção), R4.9 e R4.10 (lógica), R5.2.3 (textos e descrição), R5.2.5 (trava), R5.2.6 (foco), R5.2.7 (lógica), R5.2.10 (textos), R5.2.13, R5.3.1 (JS), R5.3.2, R5.3.4 (lado JS), R5.3.5, R5.3.6, R5.3.7, R5.3.9, D7, D8, D9, R7.2, R7.4.

**Files:**
- Create: `frontend/src/lib/tipos.js`
- Modify: `frontend/src/lib/textos.js` (objeto `TIPOS` e exportações nomeadas)
- Test: `frontend/tipos.test.mjs`

**Interfaces:**
- Produces em `textos.js`:
  - `export const TIPOS = { rotulo, ajuda, aindaNaoVisto, listaPadrao, verMenos, outroCodigo, outroCodigoRotulo, adicionar, erroVazio, erroLongo }` com os textos dos Global Constraints (`erroLongo` = "O código pode ter até 255 caracteres.", D8).
  - `export function rotuloOmitir(c)`, `rotuloSalvarPadrao(c)`, `rotuloExcluirPadrao(c)`, `rotuloEsquecer(c)`, `rotuloRemover(c)`, `textoVisto(vezes, vistoEm)` ("Visto 1 vez, último em 28/12"; `vistoEm` no formato `AAAA-MM-DD`), `textoVerTodos(m)`, `anuncioOmitido(c)`, `anuncioVoltaASerLido(c)`, `anuncioSalvoNaLista(c)`, `anuncioExcluidoDaLista(c)`, `anuncioEsquecido(c)`, `anuncioRemovido(c)`, `textoCodigoCortado(digitado, codigo)`.
  - `export const DICA_CATALOGO_PROTEGIDO` (texto igual a `msgCatalogoProtegido`).
- Produces em `tipos.js` (sem importar Svelte nem bindings; as dependências chegam por parâmetro):
  - `export const ETIQUETAS_A_VISTA = 8`, `export const MAX_CODIGO = 255`.
  - `normalizarCodigo(texto)`, `cortouDigitos(texto)`, `codigoValido(c)`, `motivoInvalido(texto)` (`''`, `TIPOS.erroVazio` ou `TIPOS.erroLongo`), `mesmoCodigo(a, b)` (`toUpperCase` dos dois lados), `ehAtivo(codigo, omitir)`.
  - `juntarTipos(visao, omitir)`: devolve `[{codigo, padrao, vezes, visto_em}]` na ordem R4.8, sem repetição por `mesmoCodigo`; o grupo 3 vem de `omitir` (o código como está na config), alfabético.
  - `tipoEtiqueta(et)`: `'padrao'` se `et.padrao`, `'visto'` se `et.vezes > 0`, senão `'so-omitir'`.
  - `iconesDaEtiqueta(et)`: `{ salvar: !et.padrao, excluir: 'excluir-padrao' | 'esquecer' | 'remover' }`.
  - `descricaoEtiqueta(et)`: `textoVisto(...)` com `vezes > 0`; `TIPOS.aindaNaoVisto` para `'so-omitir'`; `''` para padrão nunca visto (D7).
  - `aVista(lista, omitir, n = ETIQUETAS_A_VISTA)`: os códigos das `n` primeiras mais os ativos além delas, na ordem da lista.
  - `acrescentarNovos(lista, visao, omitir)`: devolve `{ lista, novos }` com os códigos de `juntarTipos(visao, omitir)` que não estão em `lista`, acrescentados no fim em ordem alfabética entre eles; os que já estão ficam com os dados novos (`vezes`, `padrao`) sem mudar de posição.
  - `depoisDaAcao(et, acao, ativo)`: `acao` em `'salvar' | 'excluir-padrao' | 'esquecer' | 'remover'`; devolve `{ etiqueta, foco }`, com `etiqueta` null quando some e `foco` em `'excluir' | 'salvar' | 'sumiu'`, pelas regras de R4.3, R4.4, R4.5 e R5.2.6.
  - `focoAoSumir(codigosAVista, indice)`: `{ codigo }` da seguinte, senão da anterior, senão `'campo'`.
  - `criarTrava()`: `{ tentar(codigo) → boolean, soltar(codigo), travada(codigo) → boolean }`.
  - `criarVisibilidade()`: `{ mudou(visivel) → boolean }`. Devolve true só na transição de oculta para visível; a primeira chamada com `visivel` true conta como transição, porque cobre a montagem com a lista visível. Uma chamada repetida com true, a passagem para false e qualquer outra chamada devolvem false. O componente chama `abrir()` só quando `mudou` devolve true (R4.9).
  - `async executarAcao(et, acao, { protegido, omitir, SalvarTipoPadrao, ExcluirTipoPadrao, EsquecerTipo, gravarOmitir })`: `acao` em `'alternar' | 'salvar' | 'excluir'`; `excluir` vira `excluir-padrao`, `esquecer` ou `remover` por `tipoEtiqueta`. Com `protegido` e ação de catálogo, não chama nada e devolve `{ ok: false, ignorada: true }`. `alternar` e `remover` chamam `gravarOmitir(novaLista, frase)` (que devolve boolean). Devolve `{ ok, erro, etiqueta, foco, frase }` (`frase` é o anúncio).

- [ ] **Step 1: Testes** (`frontend/tipos.test.mjs`, `node:test`):
  - Tabela comum: lê `../internal/tipos/testdata/codigos.json` (caminho por `fileURLToPath(new URL(...))`) e confere `normalizarCodigo(entrada) === js`, `codigoValido(js) === valido` e `cortouDigitos(entrada) === cortou_digitos`, e que `js.toUpperCase() === go` em todo caso sem `diverge` e difere em todo caso com `diverge` (R5.3.4). Um caso de pelo menos 255 `A` mais um dígito confere o corte no limite.
  - `motivoInvalido`: `'123'` e `'-'` dão `TIPOS.erroVazio`; 256 `A` dá `TIPOS.erroLongo`; `'extr2'` dá `''`.
  - `juntarTipos`: visão com padrão `COMP`, `PET` e vistos `INIC` (5), `ATOORD` (2), `EXTR` (2); `omitir` `['EXTR', 'ZZZ', 'extr2', 'AAA']`: ordem `COMP, PET, INIC, ATOORD, EXTR, AAA, ZZZ, extr2` (o `EXTR` da config não repete; `extr2` fica como está, sem frase de corte, R5.3.9).
  - `iconesDaEtiqueta` e `descricaoEtiqueta` para os três tipos, inclusive padrão nunca visto sem descrição (D7) e `textoVisto(1, '2026-12-28') === 'Visto 1 vez, último em 28/12'`.
  - `aVista`: 12 etiquetas com as ativas nas posições 2 e 10: as 8 primeiras mais a da posição 10, nessa ordem; a 10 não sobe.
  - `acrescentarNovos`: lista visível `[COMP, PET]`; visão nova com `ZZZ` e `BBB` vistos: `lista` termina em `BBB, ZZZ` e `COMP` fica na posição 0 mesmo que suas `vezes` mudem.
  - `depoisDaAcao`, em tabela (R7.2): salvar (vira padrão, foco no excluir); excluir da lista padrão um visto (vira visto, foco no salvar, excluir vira `esquecer`); excluir da lista padrão um nunca visto e ativo (vira `so-omitir`, foco no salvar, excluir vira `remover`); excluir da lista padrão um nunca visto e inativo (some); esquecer um visto ativo (vira `so-omitir`, foco no salvar); esquecer um inativo (some); remover (some).
  - `focoAoSumir`: no meio vai à seguinte; a última vai à anterior; a única vai a `'campo'`.
  - `executarAcao` com bindings falsos que contam chamadas e podem falhar: cada ação chama só o binding certo; `remover` chama `gravarOmitir` sem o código e nenhum binding do catálogo; com `protegido`, salvar, excluir da lista padrão e esquecer não chamam nada, e `alternar` e `remover` chamam `gravarOmitir`; na falha, `ok` false, `etiqueta` igual à de antes e `foco` `'clicado'`; as frases são as de `textos.js`.
  - `criarTrava`: com uma ação em curso numa etiqueta (binding falso que só resolve quando o teste manda), um segundo `executarAcao` na mesma etiqueta, protegido por `trava.tentar`, não chama binding (R5.2.5); outra etiqueta segue livre; depois de resolver, a etiqueta volta a aceitar.
  - `criarVisibilidade`: a sequência `false, true, true, false, true` dá `false, true, false, false, true`, e a sequência `true` na primeira chamada dá `true`. Isso prova que a ordem só é recalculada ao abrir e que mudanças de config com a lista visível não recalculam (R4.9).
  - `cortouDigitos('EXTR2') === true`, `cortouDigitos('extr-') === false`, `cortouDigitos('EXTR2-') === false`, e `textoCodigoCortado('EXTR2', 'EXTR') === 'Os números no fim do código são ignorados: EXTR2 vale como EXTR.'`.
  - `DICA_CATALOGO_PROTEGIDO` igual ao texto de `msgCatalogoProtegido` lido de `app_tipos.go` por regex (as duas pontas não se separam).
- [ ] **Step 2: Rodar e ver falhar.** `node --test frontend/tipos.test.mjs` (Git Bash). Esperado: FAIL.
- [ ] **Step 3: Implementar** `tipos.js` e os textos.
- [ ] **Step 4: Rodar e ver passar.** `node --test frontend/*.test.mjs`, `npx svelte-check` e `npm run build` em `frontend`.
- [ ] **Guardas:** em `executarAcao`, deixe o `protegido` passar para o binding (falha o caso protegido); tire o `mesmoCodigo` da junção (falha a repetição de `EXTR`); faça `aVista` subir as ativas (falha `aVista`); faça `mudou` devolver true com `visivel` true repetido (falha `criarVisibilidade`).
- [ ] **Step 5: Commit.** `git add frontend/src/lib/tipos.js frontend/src/lib/textos.js frontend/tipos.test.mjs`; mensagem `feat(frontend): lógica e textos das etiquetas de tipos`.

---

### Task 9: Frontend: componente das etiquetas no painel

**Cobre:** R4.2, R4.9, R4.10, R5.1.7 (frontend relê), R5.1.8, R5.2.1 a R5.2.7, R5.2.10 a R5.2.14, R5.3.5 a R5.3.9, R5.4.1, R9.1, D9, D11, D12, R7.2, R7.4.

**Files:**
- Create: `frontend/src/components/EtiquetasTipos.svelte`
- Modify: `frontend/src/components/Settings.svelte` (tira o campo de texto, `normalizarTipos`, `omitirTexto`, `omitirCarregado`, `handleSalvarOmitir` e o import de `PLACEHOLDER_OMITIR_TIPOS`; `handleSave(campo, frase)` devolve `true`/`false`; monta `<EtiquetasTipos>`; prop nova `painelAberto`), `frontend/src/App.svelte` (passa `painelAberto={!sidebarCollapsed}`), `frontend/src/lib/textos.js` (tira `PLACEHOLDER_OMITIR_TIPOS`)
- Delete: `frontend/omitir-tipos.test.mjs` (R9.1)
- Modify (testes antigos): `frontend/densidade.test.mjs:140` (troca `id="omitir-tipos"` por `<EtiquetasTipos` na ordem), `frontend/icones.test.mjs:111-125` (o rótulo do `EyeOff` passa a ser o `span id="rotulo-omitir"` em `EtiquetasTipos.svelte`), `frontend/painel.test.mjs:183-193` (o par `etiquetas-tipos`/`ajuda-omitir` lido do componente), `frontend/limpeza-niveis.test.mjs:39-43` (nova regex, abaixo)
- Test: `frontend/etiquetas-tipos.test.mjs` (novo, regex sobre `EtiquetasTipos.svelte` e `Settings.svelte`)

**Interfaces:**
- Consumes: Task 8; bindings da Task 6 (`GetTiposConhecidos`, `SalvarTipoPadrao`, `ExcluirTipoPadrao`, `EsquecerTipo` de `../wailsjs/go/main/App.js`); `EventsOn` de `../wailsjs/runtime/runtime.js`.
- Produces: `EtiquetasTipos.svelte` com as props `config` (bind), `visivel` (boolean), `confirmado`, `gravarOmitir(lista, frase) → Promise<boolean>`, `confirmarPadrao(frase)`, `avisar(texto, tipo)`, `recarregarConfig()`.

Comportamento do componente:
- Estrutura: `<span id="rotulo-omitir" class="rotulo-campo">` com `<Icone icone={EyeOff} tamanho={14} />`, o texto `TIPOS.rotulo`, `<Salvo campo="omitir" {confirmado} />` e `<Salvo campo="padrao" {confirmado} />`; `<div id="etiquetas-tipos" role="group" aria-labelledby="rotulo-omitir" aria-describedby="ajuda-omitir" class="etiquetas">`; `<p class="help-text" id="ajuda-omitir">{TIPOS.ajuda}</p>`; o botão "Ver todos"; o campo e o "Adicionar"; a ajuda do campo `<p class="help-text" id="ajuda-outro-codigo">` (frase do corte ou motivo do erro).
- Cada etiqueta: `<span class="etiqueta" class:ativa class:nao-visto>`, com, na ordem, o botão do código (`type="button"`, `aria-pressed`, `aria-label={rotuloOmitir(et.codigo)}`, `title`, `aria-describedby` para um `<span class="sr-only" id=...>` com `descricaoEtiqueta(et)` quando não vazia, e `EyeOff` 12 px antes do texto quando ativa), o salvar (`BookmarkPlus`, só com `iconesDaEtiqueta(et).salvar`) e o excluir (`X`), cada ícone dentro de `<Icone tamanho={12}>`; `aria-disabled` de cada um é `trava.travada(et.codigo)` ou, nos ícones de catálogo, `visao.protegido`; com protegido, o `title` e o `aria-describedby` dos ícones de catálogo apontam para `DICA_CATALOGO_PROTEGIDO` (um `.sr-only` único com `id="dica-catalogo-protegido"`). Os ids das descrições usam o índice da etiqueta, não o código (o código pode ter espaço).
- Cliques passam por `acionar(et, acao, botao)`: `if (!trava.tentar(et.codigo)) return;` → `executarAcao` → atualiza a lista (`etiqueta` nova ou remoção depois do retorno sem erro) → `await tick()` → foco pelo `foco` devolvido (o elemento pelo `data-codigo` e `data-papel="codigo|salvar|excluir"`; `'sumiu'` usa `focoAoSumir`; `'campo'` foca o input) → `trava.soltar`. Erro do catálogo vai a `avisar(erro, 'error')`; sucesso de salvar, excluir e esquecer chama `confirmarPadrao(frase)`.
- Ordem e conjunto à vista: `const visibilidade = criarVisibilidade();` e `$: if (visibilidade.mudou(visivel)) abrir();`. A transição fica na função pura da Task 8, sem estado de transição no componente. `abrir()` chama `GetTiposConhecidos()`, faz `lista = juntarTipos(visao, config.omitir_tipos)`, `aVistaAgora = aVista(...)`, `verTodos = false`. Ativo é sempre `ehAtivo(et.codigo, config.omitir_tipos)` no markup, para refletir a config relida depois de uma falha.
- Evento: no `onMount`, `EventsOn('tipos:catalogo', aoCatalogo)` (guardando o cancelamento para o `onDestroy`); `aoCatalogo` com `visivel` relê `GetTiposConhecidos` e aplica `acrescentarNovos`, pondo os novos no conjunto à vista; sem `visivel`, não faz nada (a próxima abertura recalcula).
- Campo: `on:input` limpa a frase do corte e o erro; Enter ou "Adicionar": `motivoInvalido` não vazio → `aria-invalid="true"` e o motivo na ajuda, nada salvo; senão `codigo = normalizarCodigo(texto)`; já presente (D9) → ativa a existente se inativa e foca; senão `gravarOmitir([...omitir, codigo], frase)` (frase "X omitido" e, com `cortouDigitos`, a frase do corte junto), depois `recarregarConfig()`, acrescenta a etiqueta no fim (com o código como veio da config, por `mesmoCodigo`) e no conjunto à vista, mostra a frase do corte na ajuda e limpa o campo.
- `Settings.svelte`: `handleSave(campo, frase = null)` anuncia `frase ?? ROTULO_CAMPO[campo] + ': salvo'` e devolve `true`; no `catch`, depois de `await aoFalharSalvar();`, `return false;`. `gravarOmitir(lista, frase)` faz `config.omitir_tipos = lista; return handleSave('omitir', frase);`. `confirmarPadrao(frase)` faz `confirmacao.mostrar('padrao'); anunciar(frase);`. `ROTULO_CAMPO.padrao = TIPOS.listaPadrao`. `visivel={painelAberto && !recolhidas.processamento}`; `recarregarConfig={aoFalharSalvar}`.

- [ ] **Step 0: Capturas de antes.** Antes de mudar qualquer arquivo: `node scripts/visual/capturar.mjs --saida docs/revisao/capturas/2026-12-29-catalogo-tipos/antes --estados configuracoes` (o estado mostra o campo de texto atual). Confira que terminou com `[visual] N capturas em ...` e encerre o Vite pelo PID se o script não o fizer. Estas capturas entram no commit da Task 11.
- [ ] **Step 1: Testes** (`frontend/etiquetas-tipos.test.mjs`):
  - `Settings.svelte` não tem mais `id="omitir-tipos"`, `normalizarTipos`, `omitirTexto`, `omitirCarregado` nem `PLACEHOLDER_OMITIR_TIPOS`; monta `<EtiquetasTipos` com `bind:config`, `visivel={painelAberto && !recolhidas.processamento}`, `gravarOmitir=`, `confirmarPadrao=`, `avisar=` e `recarregarConfig=`; `export let painelAberto`; `App.svelte` passa `painelAberto={!sidebarCollapsed}`; `textos.js` não exporta `PLACEHOLDER_OMITIR_TIPOS`.
  - Grupo: `role="group"` com `aria-labelledby="rotulo-omitir"` e `aria-describedby="ajuda-omitir"`; o `span id="rotulo-omitir"` com `EyeOff` 14 px, `TIPOS.rotulo` e dois `<Salvo campo=` (`omitir` e `padrao`).
  - Botão do código: `type="button"`, `aria-pressed=`, `aria-label={rotuloOmitir(`, `title=`, `aria-describedby=`, `data-papel="codigo"`.
  - Ícones: `import BookmarkPlus from 'lucide-svelte/icons/bookmark-plus'`, `import X from 'lucide-svelte/icons/x'`, `import Plus from 'lucide-svelte/icons/plus'`; os dois ícones com `tamanho={12}`, `data-papel="salvar"` e `data-papel="excluir"`, `aria-label` e `title` vindos de `rotuloSalvarPadrao`, `rotuloExcluirPadrao`, `rotuloEsquecer` e `rotuloRemover` (os quatro aparecem); a ordem no markup é código, salvar, excluir.
  - Trava: os três botões da etiqueta têm `aria-disabled` que inclui `travada(`; o handler começa por `trava.tentar(`; nenhum usa o atributo `disabled`.
  - Protegido: os ícones de catálogo têm `aria-disabled` com `protegido`, `DICA_CATALOGO_PROTEGIDO` no `title` e `aria-describedby="dica-catalogo-protegido"`; o "Remover" não depende de `protegido` (a regex do ramo `remover` não tem `protegido`).
  - Evento e visibilidade: `EventsOn('tipos:catalogo'`; o cancelamento no `onDestroy`; `$: if (visibilidade.mudou(visivel)) abrir();` com `criarVisibilidade` importado de `../lib/tipos.js`; o corpo de `function abrir` (do `{` até o `}` que o fecha) contém `GetTiposConhecidos()` e `verTodos = false`; `abrir(` não aparece em nenhum outro `$:`; `ehAtivo(et.codigo, config.omitir_tipos)` no markup.
  - Ver todos: `aria-expanded=`, `aria-controls="etiquetas-tipos"`, `textoVerTodos(` e `TIPOS.verMenos`; só aparece com ocultas (`{#if ocultas > 0 || verTodos}`).
  - Campo: `type="text"`, `aria-label={TIPOS.outroCodigoRotulo}`, `placeholder={TIPOS.outroCodigo}`, `aria-invalid=`, `aria-describedby="ajuda-outro-codigo"`, Enter (`on:keydown` com `'Enter'`) e o botão `TIPOS.adicionar` com `Plus` 12 px.
  - ARIA (R5.4.1): em `EtiquetasTipos.svelte` não há `role=` além de `role="group"` nem `aria-` fora de `aria-pressed`, `aria-expanded`, `aria-describedby`, `aria-labelledby`, `aria-controls`, `aria-invalid`, `aria-disabled`, `aria-label`, `aria-hidden`.
  - Textos: nenhum literal em pt-BR entre `>` e `<` no markup do componente (tudo vem de `textos.js`).
- [ ] **Step 2: Ajustar os testes antigos:**
  - `densidade.test.mjs:140`: na ordem, `'id="omitir-tipos"'` vira `'<EtiquetasTipos'`.
  - `icones.test.mjs`: o par `['omitir-tipos', 'EyeOff', 'eye-off']` sai da tabela de `<label for=...>` e entra um teste próprio que lê `EtiquetasTipos.svelte` e confere o `EyeOff` de 14 px dentro do `span id="rotulo-omitir"`; acrescente `BookmarkPlus` (`bookmark-plus`), `X` (`x`) e `Plus` (`plus`) às conferências de import do componente.
  - `painel.test.mjs:183-193`: o par do omitir passa a conferir, em `EtiquetasTipos.svelte`, `id="etiquetas-tipos"` com `aria-describedby="ajuda-omitir"` e o `<p class="help-text" id="ajuda-omitir">`.
  - `limpeza-niveis.test.mjs:39-43`: o teste passa a se chamar "etiquetas de tipos voltam à config gravada quando o salvamento falha" e confere, em `Settings.svelte`, `/await aoFalharSalvar\(\);\s*return false;/` e, em `EtiquetasTipos.svelte`, `/ehAtivo\(et\.codigo, config\.omitir_tipos\)/`.
  - Apague `frontend/omitir-tipos.test.mjs` (R9.1).
- [ ] **Step 3: Rodar e ver falhar.** `node --test frontend/etiquetas-tipos.test.mjs frontend/densidade.test.mjs frontend/icones.test.mjs frontend/painel.test.mjs frontend/limpeza-niveis.test.mjs`. Esperado: FAIL.
- [ ] **Step 4: Implementar** o componente e as mudanças em `Settings.svelte`, `App.svelte` e `textos.js`. CSS mínimo para o build e o uso (a aparência fina é da Task 10): `.etiquetas { display: flex; flex-wrap: wrap; gap: 4px; }` e `.etiqueta { display: inline-flex; align-items: center; }`.
- [ ] **Step 5: Rodar e ver passar.** `node --test frontend/*.test.mjs`, `npx svelte-check` (sem aviso novo) e `npm run build` em `frontend`.
- [ ] **Guardas:** tire o `trava.tentar` do handler (falha o teste de trava); ponha `protegido` no ramo do "Remover" (falha o teste de protegido); tire `verTodos = false` de `abrir` (falha a regex do corpo de `abrir`); chame `abrir()` num `$:` que dependa de `config` (falha a regex que proíbe `abrir(` em outro `$:`). A lógica da transição tem guarda própria na Task 8.
- [ ] **Step 6: Commit.** `git add frontend/src/components/EtiquetasTipos.svelte frontend/src/components/Settings.svelte frontend/src/App.svelte frontend/src/lib/textos.js frontend/etiquetas-tipos.test.mjs frontend/densidade.test.mjs frontend/icones.test.mjs frontend/painel.test.mjs frontend/limpeza-niveis.test.mjs` e `git rm frontend/omitir-tipos.test.mjs`; mensagem `feat(frontend): etiquetas de tipos no lugar do campo de texto`. As capturas de antes ficam fora deste commit.

---

### Task 10: Frontend: aparência, código longo, foco e contraste das etiquetas

**Cobre:** R5.2.4 (alvo de 24 px), R5.2.8, R5.2.9, R5.2.11 (anel de foco), R5.2.15, R5.4.2, D10, R7.2, R7.4.

**Files:**
- Modify: `frontend/src/components/EtiquetasTipos.svelte` (bloco `<style>` e a transição)
- Modify: `frontend/contraste.test.mjs`
- Test: `frontend/etiquetas-tipos.test.mjs`

**Interfaces:**
- Consumes: Task 9. Tokens de `frontend/src/assets/css/style.css` (`--fs-meta` 11 px, `--accent-soft`, `--accent-line`, `--accent-text`, `--border-strong`, `--border`, `--text-primary`, `--focus-ring`, `--dur-fast`). O fundo do painel é o de `.sidebar` em `App.svelte` (`--surface`; confira antes de escrever o teste).

- [ ] **Step 1: Testes** (acrescente a `etiquetas-tipos.test.mjs`, com os ajudantes `estilo`/`regra`/`px` copiados de `densidade.test.mjs`):
  - `.etiqueta`: `height: 24px`, `max-width: 256px`, `border-radius: 4px`, `border: 1px solid var(--border-strong)`, `font-size: var(--fs-meta)`, `color: var(--text-primary)`.
  - `.etiqueta.ativa`: `background-color: var(--accent-soft)`, `border-color: var(--accent-line)`, `color: var(--accent-text)`, `font-weight: 600`.
  - `.etiqueta.nao-visto`: `border-style: dashed`.
  - Texto do código (`.codigo-texto`): `min-width: 0`, `overflow: hidden`, `white-space: nowrap`, `text-overflow: ellipsis`.
  - Ícone (`.etiqueta-icone`): `width: 24px`, `height: 24px`, `flex: none`; divisória (`.etiqueta-icone:first-of-type` ou o seletor escolhido) com `border-left: 1px solid var(--border)`.
  - Foco: os botões da etiqueta com `outline-offset: -2px` em `:focus-visible` (e o `outline` vindo da regra global de `--focus-ring`).
  - Entrada: `in:fade` com `duracaoMovimento(DUR_FAST)` (de `../lib/aviso.js`, que já zera com `prefers-reduced-motion`).
  - Código longo: um teste de renderização sem navegador não existe; confira por regex que o `aria-label` e o `title` usam `et.codigo` inteiro (sem `slice`/`truncar`).
- [ ] **Step 2: Contraste** (`contraste.test.mjs`): acrescente `[etiquetas, '.etiqueta.ativa', ['--surface']]` à tabela `TEXTOS` (texto `--accent-text` sobre `--accent-soft` composto, 4,5:1), um teste para `.etiqueta` (`--text-primary` sobre `--surface`, 4,5:1), um para a cor do ícone (`.etiqueta-icone`, cor `--text-secondary` ou a escolhida) sobre `--surface` e sobre `--accent-soft` composto, 3:1, nos dois temas, e um que confere que a divisória usa `--border` (D10). Se algum par não passar, troque a cor na etiqueta (nunca o token global) e registre no relatório.
- [ ] **Step 3: Rodar e ver falhar.** `node --test frontend/etiquetas-tipos.test.mjs frontend/contraste.test.mjs`. Esperado: FAIL.
- [ ] **Step 4: Implementar** o CSS e a transição.
- [ ] **Step 5: Rodar e ver passar.** `node --test frontend/*.test.mjs`, `npx svelte-check` e `npm run build`.
- [ ] **Guardas:** tire o `text-overflow: ellipsis` (falha o teste do código longo); troque `24px` por `20px` no ícone (falha o alvo).
- [ ] **Step 6: Commit.** `git add frontend/src/components/EtiquetasTipos.svelte frontend/contraste.test.mjs frontend/etiquetas-tipos.test.mjs`; mensagem `feat(frontend): aparência, foco e contraste das etiquetas de tipos`.

---

### Task 11: Capturas: estados novos e gate visual

**Cobre:** R5.4.3, R7.3 (capturas antes/depois em 800x600 e 1024x768, claro e escuro), R7.2 (estado visual), R7.4.

**Files:**
- Modify: `scripts/visual/estados.mjs`, `scripts/visual/estados.test.mjs`, `scripts/visual/capturar.mjs`, `.claude/skills/eprocia-visual/SKILL.md` (contagem de capturas do `--rapido`)
- Create: capturas em `docs/revisao/capturas/2026-12-29-catalogo-tipos/antes/` (as do Step 0 da Task 9) e `.../depois/`

**Interfaces:**
- Consumes: Tasks 9 e 10.

- [ ] **Step 1: Testes do estado visual** (`estados.test.mjs`): a lista de estados esperada ganha `'configuracoes-tipos'`, `'configuracoes-tipos-ativas'` e `'configuracoes-tipos-protegido'`; um teste novo confere que cada um tem `tipos` com o formato de `tipos.Visao` (`{tipos: [{codigo, padrao, vezes, visto_em}], protegido}`), que os códigos são fictícios (só `[A-Z ]` e os da semente, mais um código longo de 40 letras `A` a `Z` repetidas), e que `configuracoes-tipos-ativas` tem as 8 primeiras da semente em `omitir_tipos`. O stub padrão de `instalarStubs` passa a ter `GetTiposConhecidos: estado.tipos ?? <semente inativa>` (todos os estados abrem sem erro).
- [ ] **Step 2: Rodar e ver falhar.** `node --test scripts/visual/estados.test.mjs`. Esperado: FAIL.
- [ ] **Step 3: Implementar.**
  - `estados.mjs`: `configuracoes-tipos` (semente; três vistos fora dela, um com 9 vezes, um com 1, um com o código longo; `omitir_tipos` com `COMP`, um visto e um código só da config, `EXTR2`, para a marca "ainda não visto"); `configuracoes-tipos-ativas` (as 8 primeiras da ordem ativas, o pior caso de 5 linhas da spec §5.4); `configuracoes-tipos-protegido` (`protegido: true`). Os três com `categorias: { monitoramento: true, processamento: false, sistema: true }` para o bloco Processamento ficar à vista.
  - `capturar.mjs`: para os nomes que começam com `configuracoes-tipos`, role `#etiquetas-tipos` até o centro antes de salvar, salve também com o painel em 280 px (`arrastarDivisor(page, 20)`, sufixo `-280`), como o caso `configuracoes-log`.
  - `SKILL.md`: atualize o número de capturas que o `--rapido` imprime (rode e copie o número real).
- [ ] **Step 4: Capturar.** `node --test .claude/hooks/hooks.test.mjs .claude/statusline.test.mjs .claude/workflows/workflows.test.mjs scripts/visual/estados.test.mjs` passa; `node scripts/visual/capturar.mjs --saida docs/revisao/capturas/2026-12-29-catalogo-tipos/depois --estados configuracoes,configuracoes-tipos,configuracoes-tipos-ativas,configuracoes-tipos-protegido` termina com `[visual] N capturas em ...`. Encerre o Vite pelo PID se o script não o fizer. Apague do `depois` as capturas de 1440x900 e 1920x1080 só se o dono não as quiser (mantenha por padrão).
- [ ] **Step 5: Conferir** nas imagens de 800x600 e 1024x768, claro e escuro, e nas `-280`, e escreva no relatório o que viu: as 8 da semente inativas em 3 linhas e ativas em até 5; o "Ver todos (7)" na instalação nova; o código longo com reticências e os dois ícones inteiros; a borda tracejada do `EXTR2`; os ícones de catálogo apagados no protegido; nada passa de 256 px nem corta palavra a 280 px; a altura do bloco cabe na faixa de 80 a 220 px mais a linha do "Ver todos" (§5.4). Se 8 não couber bem, não mude a constante: registre no relatório para o dono decidir.
- [ ] **Guardas:** tire o `GetTiposConhecidos` do stub padrão (falha o teste de formato, e o estado `configuracoes` abre sem etiquetas).
- [ ] **Step 6: Commit.** `git add scripts/visual/estados.mjs scripts/visual/estados.test.mjs scripts/visual/capturar.mjs .claude/skills/eprocia-visual/SKILL.md` e as `.png` de `docs/revisao/capturas/2026-12-29-catalogo-tipos/antes/` e `.../depois/` (só `.png`); mensagem `test(visual): estados e capturas das etiquetas de tipos`.

---

### Task 12: Documentação e gate final

**Cobre:** RD, R6.1 (registro do que não muda), R7.3 (`gate.ps1`).

**Files:**
- Modify: `CLAUDE.md`, `DESIGN.md`, `PRD.md`, `README.md`

**Interfaces:**
- Consumes: Tasks 1 a 11.

- [ ] **Step 1: Documentação.**
  - `CLAUDE.md`, parágrafo **Config**: `tipos.json` na mesma pasta, o catálogo de tipos (`internal/tipos`, pacote folha sem `etl`, `config` nem `net`): lista padrão (`padrao`, semente `tipos.Semente` enquanto o campo falta) e vistos (código, `vezes`, `visto_em`, sem nome de arquivo), limites 300 e 100; `Catalogo` em memória e `Gravador` (debounce de 1 s dos vistos, gravação na hora de salvar, excluir e esquecer, gerações com desfazer por código); corrompido renomeado, `versao` mais nova ou ilegível protegido; no `--apos-atualizar`, lido na partida e gravado só depois que o antigo sai (`ligarTiposAdiado`); a troca de versão fecha e reabre histórico e catálogo (`gravadoresTroca`). No item 1 do pipeline (pré-população): `Pipeline.AoVerTipos` recebe os códigos dos nomes "Evento N - " (sem PDF avulso), e `Registrar` só guarda os que passam em `CodigoRegistravel` (`^[A-Z]{2,12}$`), para não gravar nome de pessoa. `SaveConfig` normaliza `OmitirTipos` (D1). No parágrafo **Frontend**: `EtiquetasTipos.svelte` e `src/lib/tipos.js`.
  - `DESIGN.md`: seção 4 (ícones `BookmarkPlus` e `X` de 12 px na etiqueta, `Plus` no "Adicionar"); seção 5.3, um item **Omitir tipos** com etiquetas (estrutura, estados, aparência, ícones, foco, "Ver todos", campo "Outro código", catálogo protegido), seguindo a spec §5.2; seção 2 (Anúncios), as frases de confirmação.
  - `PRD.md`: requisito novo no próximo número livre depois de `RF11` ("Omitir tipos de documento": etiquetas da lista padrão e dos tipos já vistos, lista padrão editável, campo para outro código, tudo local) e um item de privacidade (RNF, próximo livre depois de `RNF07`): o `tipos.json` guarda só códigos, contagens e datas, sem nome de arquivo nem de pessoa, nunca sai da máquina e sai com `install.ps1 -Uninstall -Purge`.
  - `README.md`: em Configurações, as etiquetas e a lista padrão; em Privacidade, o `tipos.json` (o que guarda, onde, que o `-Purge` apaga). Confirme no `install.ps1` que o `-Purge` apaga a pasta `%APPDATA%\eprocIA` inteira (o comentário de `install.ps1:477`); se apagar só arquivos nomeados, não mude o `install.ps1`: registre no relatório.
- [ ] **Step 2: Gate final.** `node --test frontend/*.test.mjs`, `npx svelte-check`, `npm run build` em `frontend`; `node --test .claude/hooks/hooks.test.mjs .claude/statusline.test.mjs .claude/workflows/workflows.test.mjs scripts/visual/estados.test.mjs`; `pwsh scripts/build/gate.ps1` com a saída em arquivo (regras, "Gate do fim do plano"). Reverta o ruído de fim de linha que o `wails build` deixar.
- [ ] **Step 3: Commit.** `git add CLAUDE.md DESIGN.md PRD.md README.md`; mensagem `docs: catálogo de tipos no CLAUDE.md, DESIGN, PRD e README`.

---

## Cobertura da spec

| Requisito | Tarefas |
|---|---|
| R2.1 | 5 |
| R2.2 | 5 |
| R2.3 | 5 |
| R2.4 | 1, 2 |
| R2.5 | 5 |
| R2.6 | 2, 5 |
| R2.7 | 5, 6 |
| R3.1 | 1 |
| R3.2 | 6 |
| R3.3 | 2, 3 |
| R3.4 | 2, 3 |
| R3.5 | 2, 3 |
| R3.6 | 3 |
| R3.7 | 3, 6 |
| R3.8 | 3, 6, 7 |
| R3.9 | 7 |
| R3.10 | 7 |
| R3.11 | 2, 3, 6 |
| R3.12 | 3 |
| R3.13 | 3, 4 |
| R3.14 | 2, 4, 6 |
| R4.1 | 1 |
| R4.2 | 9 |
| R4.3 | 3, 8, 9 |
| R4.4 | 3, 8, 9 |
| R4.5 | 8, 9 |
| R4.6 | 3, 6, 8 |
| R4.7 | 3, 6 |
| R4.8 | 2, 8 |
| R4.9 | 8, 9 |
| R4.10 | 8, 9 |
| R5.1.1 | 2, 6 |
| R5.1.2 | 3, 6 |
| R5.1.3 | 3, 6 |
| R5.1.4 | 3, 6 |
| R5.1.5 | 6 |
| R5.1.6 | 2, 6 |
| R5.1.7 | 2, 6, 9 |
| R5.1.8 | 6, 9 |
| R5.2.1 | 9 |
| R5.2.2 | 9 |
| R5.2.3 | 8, 9 |
| R5.2.4 | 9, 10 |
| R5.2.5 | 8, 9 |
| R5.2.6 | 8, 9 |
| R5.2.7 | 8, 9 |
| R5.2.8 | 10 |
| R5.2.9 | 10 |
| R5.2.10 | 8, 9 |
| R5.2.11 | 9, 10 |
| R5.2.12 | 9 |
| R5.2.13 | 8, 9 |
| R5.2.14 | 9 |
| R5.2.15 | 10 |
| R5.3.1 | 1, 8 |
| R5.3.2 | 1, 8 |
| R5.3.3 | 1 |
| R5.3.4 | 1, 8 |
| R5.3.5 | 8, 9 |
| R5.3.6 | 8, 9 |
| R5.3.7 | 8, 9 |
| R5.3.8 | 9 |
| R5.3.9 | 8, 9 |
| R5.4.1 | 9 |
| R5.4.2 | 10 |
| R5.4.3 | 11 |
| R6.1 | 1, 5, 12 |
| R7.1 | 1 a 7 |
| R7.2 | 8, 9, 10, 11 |
| R7.3 | 9, 11, 12 |
| R7.4 | todas (passo **Guardas**) |
| R9.1 | 9 |
| RD | 12 |
