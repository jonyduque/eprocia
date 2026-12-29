# Regras comuns: H11, código de conferência em linha inteira

> **Não entrou (2026-12-28).** Ganho medido de 0,074% na Máxima, abaixo do mínimo de 0,5% (decisão a3). Ver o adendo de 2026-12-28 de `docs/revisao/2026-11-26-precisao-higienizacao.md`. Arquivo mantido só como registro.

Valem para todo implementador e revisor de `docs/superpowers/plans/2026-12-01-higienizacao-verificador.md`. O texto da tarefa prevalece sobre este arquivo só no que ele disser explicitamente. A spec (`docs/superpowers/specs/2026-12-01-higienizacao-verificador-design.md`) é a autoridade sobre o comportamento; o plano, sobre nomes, arquivos e ordem.

## Onde trabalhar

- Worktree `C:\Users\jonyd\Projetos\eprocia\.worktrees\verificador`, branch `specs/codigo-verificador`. Use caminhos absolutos: o cwd volta ao início entre chamadas. Não use `cd` para fora da worktree.
- A worktree não tem `frontend/dist`. Antes do primeiro `go vet ./...` ou do gate, rode em `frontend`: `npm ci` e depois `npm run build`. Sem isso `main.go` não compila. Se o `npm ci` falhar com `ENOTEMPTY` ou `EPERM`, espere e tente de novo uma vez; se falhar de novo, responda `BLOCKED`. Os comandos só de `./internal/etl/...` não precisam do `dist`.
- Só os arquivos listados em **Files** da tarefa. Precisou de outro (um teste antigo que quebra, por exemplo), mexa e justifique no relatório.
- Saída descartável (logs de teste, binários de benchmark, mensagem de commit) vai para `C:\Users\jonyd\AppData\Local\Temp\claude\726f2d22b912b591\73d70bbb-4636-411c-b236-40dc17e69d2d\scratchpad\verificador-task<N>\`, nunca para a raiz do scratchpad. Nada que precise sobreviver fica só lá.
- Nunca apague, mova nem limpe arquivos fora da worktree e da sua pasta do scratchpad.

## Dados

- Todo dado de teste é fictício (`FULANO DE TAL`, `4000123456`, `https://exemplo.jus.br/...`, CNJ `0001234-56.2026.8.21.0001`).
- ZIPs, PDFs e `.txt` reais estão fora do seu alcance. **Nenhum implementador roda o medidor com `EPROCIA_MEDIR_ZIPS` definido.** Quem roda o medidor em dado real é a sessão principal.
- Não defina `EPROCIA_LOG`, `EPROCIA_BENCH_DIR`, `EPROCIA_MEDIR_ZIPS` nem `EPROCIA_MEDIR_SAIDA` fora de `t.Setenv`.

## TDD

Teste primeiro: escreva o teste, rode e veja falhar pelo motivo certo (asserção, não erro de compilação de outra coisa), implemente o mínimo, rode e veja passar. Quando o teste depende de um símbolo que ainda não existe, crie antes o esqueleto (assinatura com corpo que devolve o valor zero) para a falha ser de asserção.

Exceção: o teste que o plano marca como **guarda de regressão** fixa um comportamento que já existe e passa antes da mudança. Nesse caso, quebre a produção de propósito numa cópia local (sem commit), veja o teste falhar, desfaça e registre no relatório qual quebra ele pegou.

## Gate de cada tarefa

Na raiz da worktree, com a saída em arquivo na sua pasta do scratchpad (leia só o trecho decisivo):

- `go vet ./internal/etl/...` e `go vet -tags medir ./internal/etl/...` (o medidor tem de continuar compilando depois de toda tarefa a partir da Task 1).
- `go test -race ./internal/etl/...`.
- A suíte tem `TestModernizacao_GoFixSemDiff`: código que o `go fix` reescreveria reprova.
- `TestGenerateConsolidatedOutput_SaidaFixada` (`internal/etl/formatter_bench_test.go:88`) mantém os 4 hashes. Hash diferente quer dizer que a H11 pegou algo indevido: a correção é na regra, **nunca no hash**.
- Formato: antes do commit, rode `gofmt -w` em todo arquivo Go que a tarefa criou ou mudou. O checkout usa `core.autocrlf=true`, então `gofmt -l` na cópia de trabalho lista tudo; depois do commit, confira com `git show HEAD:<arquivo> | gofmt -l` (Git Bash; vazio = ok).
- A Task 11 roda o gate completo: `pwsh scripts/build/gate.ps1`. Se o `build\bin\eprocia.exe` da worktree estiver aberto por outro processo, rode `pwsh scripts/build/gate.ps1 -SemBuild`, registre que build e smoke ficaram sem verificar e responda `DONE_WITH_CONCERNS`.
- Com outros agentes rodando, a suíte pode estourar tempo: rode de novo só o que falhou, com `-p 1`. Falha que persiste é falha.

## Commit

- Um commit por tarefa, com a mensagem indicada na tarefa, corpo curto em pt-BR, terminando com:

```
Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_01YKHKdzvxGBDhYx5JAnxJoZ
```

- Crie o arquivo da mensagem com a ferramenta Write na sua pasta do scratchpad e use `git -C <worktree> commit -F <caminho>`: heredoc e `$(...)` podem ser recusados.
- `git add` só com os caminhos explícitos da tarefa. Nunca `git add -A`, `git add .` nem `git commit -a`.
- Nunca inclua `zz_*_test.go`, `*.zip`, `*.pdf`, `.txt` de saída, `*.gob`, `*.log`, `*.jsonl` nem `contagens.json`. `README.md` e a spec de 2026-11-08 só entram na Task 9.

## Proibido

- `git push`, merge, rebase, tag ou release.
- Despachar subagentes.
- Acrescentar dependência ao `go.mod` (`golang.org/x/text` já está lá).
- Mudar a saída da Nenhuma, da Básica ou da Padrão.
- Editar `frontend/src/wailsjs/**`, `frontend/dist/**`, `internal/ocr/embed/**` ou `build/bin/**`.
- Matar processo que você não iniciou. O que você subir (o exe do gate), encerre pelo PID antes de responder.

## Relatório

- Relatório completo em `C:\Users\jonyd\Projetos\eprocia\.orquestracao\verificador\relatorio-task<N>.txt` (nunca `.md`): o que mudou por arquivo, os testes novos com a falha vista antes e o resultado depois, a saída decisiva do gate, desvios do plano e por quê, e preocupações.
- Resposta final em no máximo 15 linhas: status (`DONE`, `DONE_WITH_CONCERNS`, `NEEDS_CONTEXT` ou `BLOCKED`), hash do commit, uma linha de testes, preocupações e o caminho do relatório.
- Faltou informação para decidir: pare e responda `NEEDS_CONTEXT` com a pergunta exata. Travou: `BLOCKED` com o motivo.
