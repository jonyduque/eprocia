# Regras comuns: catálogo de tipos para omitir (F-AC-13)

Valem para todo implementador e revisor de `docs/superpowers/plans/2026-12-29-catalogo-tipos.md`. O brief de cada tarefa prevalece sobre este arquivo só no que ele disser explicitamente. A spec (`docs/superpowers/specs/2026-12-28-catalogo-tipos-design.md`) é a autoridade sobre o comportamento; o plano, sobre nomes, arquivos e ordem. Achou conflito entre os dois, ou um caso que nenhum dos dois decide: pare e responda `NEEDS_CONTEXT` com a pergunta exata.

## Onde trabalhar

- Worktree `<repo>\.worktrees\catalogo`, branch `feat/catalogo-tipos`. `<repo>` é a raiz do checkout principal; o despacho dá o caminho absoluto. Use caminhos absolutos: o cwd volta ao início entre chamadas. Não use `cd` para fora da worktree e não mexa no checkout principal.
- Nunca apague, mova nem limpe arquivos fora da worktree e da pasta de relatório que o despacho indicar (`Remove-Item`, `rm`, `git clean`, limpeza de temporários).
- A worktree não tem `frontend/dist`. Antes do primeiro `go test`, `go vet` ou `wails generate module`, rode em `<worktree>\frontend`: `npm ci` e depois `npm run build`. Sem isso `main.go` não compila. Se o `npm ci` falhar com `ENOTEMPTY` ou `EPERM`, outro processo pode estar mexendo em `node_modules`: espere e tente de novo uma vez; se falhar de novo, responda `BLOCKED`.
- Só os arquivos listados em **Files** da tarefa. Precisou de outro (um teste antigo que quebra pela mudança), mexa e justifique no relatório.
- Pode haver um arquivo `internal/etl/zz_*_test.go` de outra frente. Não o edite, não o apague, não o inclua em commit. Se ele quebrar a compilação, responda `BLOCKED` com a mensagem do compilador.
- Script com escapes, regex ou caminhos Windows: crie o arquivo com Write no scratchpad (`<scratchpad>\catalogo-task-N\`) e rode depois. Não use heredoc nem `$(...)` no Bash. Não abra REPL interativo.

## Bindings do Wails

- Mudou a assinatura de um método exportado de `App` (ou acrescentou um)? Rode `wails generate module` na raiz da worktree e inclua no commit só os arquivos de `frontend/src/wailsjs/go/main/` (`App.js`, `App.d.ts`) e `frontend/src/wailsjs/go/models.ts` que mudaram de fato. Nunca edite esses arquivos à mão (o hook `proteger-gerados` bloqueia).
- Se o `wails generate module` falhar com `package "bytes" without types was imported`, rode uma vez `pwsh scripts/build/recompilar-wails.ps1` e tente de novo. Se continuar falhando, responda `BLOCKED`.
- O `wails generate module` e o `wails build` costumam reescrever arquivos só com diferença de fim de linha (CRLF): `frontend/src/wailsjs/**`, `go.mod`, `frontend/package.json.md5`. Antes do commit, `git diff --ignore-cr-at-eol --stat` mostra o que mudou de verdade; reverta (`git checkout -- <arquivo>`) o que for só ruído.

## TDD

Teste primeiro: escreva o teste, rode e veja falhar pelo motivo certo (asserção, não erro de compilação de outra coisa), implemente o mínimo, rode e veja passar. Quando o teste novo depende de um símbolo que ainda não existe, crie primeiro o esqueleto (assinatura com corpo vazio ou `panic("falta")`) para a falha ser de asserção.

Cada guarda ou regra nova precisa de um teste que falhe quando ela é removida. Antes do commit, quebre a regra à mão (sem commit), veja o teste falhar, desfaça e registre no relatório qual quebra cada teste pegou. As tarefas listam as guardas em **Guardas**.

Teste que o plano marca como **guarda de regressão** fixa um comportamento que já existe e passa antes da mudança. Nesse caso, quebre a produção de propósito numa cópia local, veja o teste falhar, desfaça e registre no relatório.

## Gate por tarefa

Rode na raiz da worktree, com a saída em arquivo no scratchpad (leia só o trecho decisivo):

- Tarefa que mexe em Go: `go vet ./...`; `go test -race` do pacote mexido (sem `-short`); e, antes do commit, `go test -race -short ./...` para ver que nada mais quebrou.
- A suíte tem `TestModernizacao_GoFixSemDiff`: código que o `go fix` reescreveria reprova.
- Formato: o checkout usa `core.autocrlf=true`, então `gofmt -l` na cópia de trabalho lista tudo. Para conferir o que você escreveu, rode `gofmt -d` numa cópia com LF do arquivo (ou `git show :<arquivo> | gofmt -d` depois do `git add`) ou confie no hook `go-check`.
- Tarefa que mexe em `frontend/`: `node --test frontend/*.test.mjs` (Git Bash), `npx svelte-check` e `npm run build` em `frontend`.
- Tarefa que mexe em `.claude/` ou `scripts/visual/`: `node --test .claude/hooks/hooks.test.mjs .claude/statusline.test.mjs .claude/workflows/workflows.test.mjs scripts/visual/estados.test.mjs`.
- Com outros agentes rodando, a suíte pode estourar tempo: rode de novo só os pacotes ou arquivos que falharam, com `-p 1` (Go) ou `--test-concurrency=1` (node). Falha que persiste com a máquina ociosa é falha.

## Gate do fim do plano

Só na última tarefa: `pwsh scripts/build/gate.ps1` (vet, `test -race`, `wails build`, 5 s de smoke do exe). O `gate.ps1` recusa o build se o `build\bin\eprocia.exe` da própria worktree estiver aberto, e você não pode matá-lo se não foi você quem o abriu. Nesse caso rode `pwsh scripts/build/gate.ps1 -SemBuild`, registre que build e smoke ficaram sem verificar e responda `DONE_WITH_CONCERNS`.

## Dados, pastas e log nos testes

- Só dados fictícios: códigos de tipo (`EXTR`, `COMP`, `PET`), nomes `Evento 3 - EXTR2.pdf`, `Evento 4 - Contrato de Fulano.pdf`, processo `5000000-00.2026.8.26.0001`, perfil `C:\Users\fulano`. Nada de PDF, ZIP, log ou TXT real; não defina `EPROCIA_BENCH_DIR`.
- Nenhum teste grava em `%AppData%\eprocIA` de verdade: a pasta de dados e o arquivo `tipos.json` são parâmetros, e o teste passa `t.TempDir()` (e `t.Setenv("APPDATA", t.TempDir())` onde `SaveConfig` roda).
- Nunca defina `EPROCIA_LOG` fora de um teste (`setx`, perfil do shell, variável do processo do agente). Nos testes, `t.Setenv`.
- Teste que troca `slog.Default()` ou o pacote `log` guarda antes `slog.Default()`, `log.Writer()` e `log.Flags()` e restaura os três no `t.Cleanup` (`slog.SetDefault`, depois `log.SetOutput` e `log.SetFlags`); não roda com `t.Parallel()`.
- Variáveis de pacote trocadas por teste (`renomear`, `esperaRenomear`, `antesDaEscrita`) voltam ao valor original no `t.Cleanup`, e esses testes não usam `t.Parallel()`.

## Commit

- Um commit por tarefa, com a mensagem indicada na tarefa, corpo curto em pt-BR, terminando com uma linha em branco e:

```
Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
```

  Sem linha `Claude-Session` nem link de sessão. Nada de caminho com o usuário do Windows, id de sessão ou de máquina em arquivo versionado: use `%USERPROFILE%`, `<repo>`, `<worktree>`, `<scratchpad>`.
- Crie o arquivo da mensagem com Write no scratchpad e use `git -C <worktree> commit -F <arquivo>`.
- `git add` só com os caminhos explícitos da tarefa. Nunca `git add -A`, `git add .` nem `git commit -a`.
- Nunca inclua `zz_*_test.go`, `*.zip`, `*.pdf`, `.txt` de saída, `*.log` nem `*.jsonl`. Capturas (`.png`) só na tarefa que as pede.

## Proibido

- `git push`, merge, rebase da `main`, tag, PR ou release.
- Rodar `install.ps1` (nem com `-DryRun`).
- Matar `eprocia.exe` ou qualquer processo que você não iniciou; mexer em `%TEMP%\eprocIA_bin`. Processo que você subir (Vite, navegador, o exe do gate), encerre pelo PID antes de responder.
- Editar à mão `frontend/src/wailsjs/**`, `frontend/dist/**`, `internal/ocr/embed/**` ou `build/bin/**`.
- Acrescentar dependência a `go.mod` ou `frontend/package.json`.
- Despachar subagentes.

## Relatório

- Relatório completo em arquivo `.txt` no caminho que o despacho indicar (nunca `.md`): o que mudou por arquivo, os testes novos com a falha vista antes e o resultado depois, a quebra feita à mão para cada guarda e o teste que a pegou, a saída decisiva do gate, desvios do brief e por quê, e preocupações.
- Resposta final em no máximo 15 linhas: status (`DONE`, `DONE_WITH_CONCERNS`, `NEEDS_CONTEXT` ou `BLOCKED`), hash do commit, uma linha de testes, preocupações e o caminho do relatório.
