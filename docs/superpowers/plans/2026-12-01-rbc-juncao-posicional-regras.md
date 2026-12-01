# Regras comuns: RBc, junção posicional do OCR com o nativo

Valem para todo implementador e revisor de `docs/superpowers/plans/2026-12-01-rbc-juncao-posicional.md`. O despacho de cada tarefa prevalece sobre este arquivo só no que disser explicitamente. A spec (`docs/superpowers/specs/2026-12-01-rbc-juncao-posicional-design.md`) é a autoridade sobre o comportamento; o plano, sobre nomes, arquivos e ordem.

## Onde trabalhar

- Worktree `C:\Users\jonyd\Projetos\eprocia\.worktrees\rbc`, branch `specs/rbc`. Use caminhos absolutos: o cwd volta ao início entre chamadas.
- A worktree não tem `frontend/dist`. Os pacotes `internal/etl` e `internal/ocr` compilam sem ele; o `go vet ./...` e o gate da última tarefa, não. Antes do primeiro `go vet ./...`, rode em `frontend`: `npm ci` e depois `npm run build`. Se o `npm ci` falhar com `ENOTEMPTY` ou `EPERM`, outro processo pode estar mexendo em `node_modules`: espere e tente de novo uma vez; se falhar de novo, responda `BLOCKED`.
- Só os arquivos listados em **Files** da tarefa. Precisou de outro (um teste antigo que quebra pela mudança de assinatura, por exemplo), mexa e justifique no relatório.
- Pode haver um arquivo `internal/etl/zz_*_test.go` ou `internal/*/zz_*.go` que não é seu (medidor ou protótipo de outra frente). Não o edite, não o apague, não o inclua em commit. Se ele quebrar a compilação do pacote, responda `BLOCKED` com a mensagem do compilador.

## TDD

Teste primeiro: escreva o teste, rode e veja falhar pelo motivo certo, implemente o mínimo, rode e veja passar. Quando o teste novo depende de um símbolo que ainda não existe, crie primeiro o esqueleto (assinatura com corpo vazio, retorno zero ou `panic("falta")`) para a falha ser de asserção e não de compilação.

Os testes que o plano traz como código Go são literais: copie-os como estão. Se um deles não passar com uma implementação que segue a spec, não ajuste o valor esperado: pare e responda `NEEDS_CONTEXT` com o caso, a saída obtida e a esperada.

Exceção ao "ver falhar": teste que o plano marca como **guarda de regressão** fixa um comportamento que já existe e passa antes da mudança. Nesse caso, quebre a produção de propósito numa cópia local (sem commit), veja o teste falhar, desfaça e registre no relatório qual quebra ele pegou.

## Gate

Rode na raiz da worktree, com a saída em arquivo na sua pasta do scratchpad (`scratchpad/rbc-task-N/`), e leia só o trecho decisivo:

- Toda tarefa: `go vet ./...` e `go test -race ./internal/etl/... ./internal/ocr/...`.
- A suíte tem `TestModernizacao_GoFixSemDiff`: código que o `go fix` reescreveria reprova.
- Testes que rodam binários reais (pdftoppm, tesseract, pdfinfo, pdftotext embutidos) só correm sem `-short`: comece cada um com `if testing.Short() { t.Skip("roda o OCR real") }`. O gate acima roda sem `-short`, então eles rodam. Na tarefa que cria um teste real, rode também só ele, com `-run` e `-v`, e cite no relatório a linha `--- PASS`.
- O `TestMain` de `internal/etl` (`abertura_test.go`) troca `infoPDF` e `textoPDF` por falsos que falham; a partir da Task 9 ele também desliga `executarOCRComCaixas`. Teste que precisa do real o religa com `t.Cleanup`.
- Formato: o checkout usa `core.autocrlf=true`, então `gofmt -l` na cópia de trabalho lista tudo. Confira o que você escreveu com `gofmt -l <arquivos>` sobre uma cópia com LF, ou confie no hook `go-check`.
- Com outros agentes rodando, a suíte pode estourar tempo: rode de novo só o pacote ou o teste que falhou, com `-p 1`. Falha que persiste com a máquina ociosa é falha.
- Binário de teste como executável falso (Task 3): todo teste que usa `os.Args[0]` como tesseract define `EPROCIA_TESTE_FILHO=1` junto do modo, e o modo existe no `TestMain` de `internal/ocr` (`main_test.go`) antes de o teste rodar. Sem isso o filho roda a suíte inteira.
- Na última tarefa (Task 10), o gate completo: `pwsh scripts/build/gate.ps1`. Ele recusa o build se o `build\bin\eprocia.exe` da própria worktree estiver aberto, e você não pode matá-lo se não foi você quem o abriu. Nesse caso rode `pwsh scripts/build/gate.ps1 -SemBuild`, registre que build e smoke ficaram sem verificar e responda `DONE_WITH_CONCERNS`. Se o `wails build` falhar com `package "bytes" without types was imported`, rode uma vez `pwsh scripts/build/recompilar-wails.ps1` e tente de novo. O `wails build` reescreve com diferença só de fim de linha `frontend/src/wailsjs/**`, `go.mod` e `frontend/package.json.md5`: confira com `git diff --ignore-cr-at-eol --stat` e reverta o que for só ruído.

## Dados

- Todo dado de teste é sintético e fictício (`FULANO DE TAL`, `5000000-00.2026.8.26.0001`, perfil `C:\Users\fulano`). PDFs são montados no teste (`buildPDF`, `paginaComXObjects`, `scripts/bench/pdfgen`) ou vêm de `scripts/bench/fixtures/`.
- ZIPs, PDFs e `.txt` reais de processo estão fora do seu alcance. **Nenhum implementador roda o medidor** (`internal/etl/rbc_medir_test.go`, que só compila com `-tags medir`) em dado real nem define `EPROCIA_RBC_DIR`: isso é com a sessão principal. Você escreve o medidor e o testa com dados sintéticos.
- Nunca defina `EPROCIA_LOG` fora de um teste. Teste que troca `slog.Default()` guarda e restaura `slog.Default()`, `log.Writer()` e `log.Flags()` no `t.Cleanup` e não roda com `t.Parallel()`.

## Commit

- Um commit por tarefa (a Task 1 é um commit só de refatoração), com a mensagem indicada, corpo curto em pt-BR, terminando com:

```
Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_01YKHKdzvxGBDhYx5JAnxJoZ
```

- `git add` só com os caminhos explícitos da tarefa. Nunca `git add -A`, `git add .` nem `git commit -a`.
- Nunca inclua `zz_*`, `*.zip`, `*.pdf` (fora de `scripts/bench/fixtures/`), `.txt` de saída, `*.log` nem `*.jsonl`. `CLAUDE.md` só entra na Task 10.
- Crie o arquivo da mensagem com a ferramenta Write na sua pasta do scratchpad e use `git commit -F <caminho>`: heredoc e `$(...)` podem ser recusados.

## Proibido

- `git push`, merge, rebase, tag ou release.
- Despachar subagentes.
- Acrescentar dependência a `go.mod`; mexer em `go.sum`, `internal/ocr/embed/**`, `frontend/**` ou `build/bin/**`.
- Mudar a R100m: `juntarOCRComNativo` dá a mesma saída, byte a byte, que hoje; `casosJuntar`, `TestJuntar_NuncaPerdeLinhaNativa` e `TestJuntar_EntradaHostil` passam sem mudança.
- Mudar o formato do `.txt`, categorias, `Leitura`, `motivo_ocr`, `ocr_aviso`, `ocr_erro`, `ocr_prazo`, `ocr_sem_ganho`, relatório, telemetria, histórico ou logs (spec, seção 6). Nenhum campo novo, nenhum log novo.
- Mexer em `%TEMP%\eprocIA_bin` ou matar processo que você não iniciou.

## Relatório

- Relatório completo em arquivo `.txt` no caminho que o despacho indicar (nunca `.md`): o que mudou por arquivo, os testes novos com a falha vista antes e o resultado depois, a saída decisiva do gate, desvios do plano e por quê, e preocupações.
- Resposta final em no máximo 15 linhas: status (`DONE`, `DONE_WITH_CONCERNS`, `NEEDS_CONTEXT` ou `BLOCKED`), hash do commit, uma linha de testes, preocupações e o caminho do relatório.
- Faltou informação para decidir: pare e responda `NEEDS_CONTEXT` com a pergunta exata. Travou: `BLOCKED` com o motivo.
