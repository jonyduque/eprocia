# Precisão da higienização: medição em processos reais (2026-11-26)

## Como foi medido

- **Amostra:** 11 ZIPs reais do eproc, com 511 documentos (492 lidos, 19 não lidos) e 3.043 páginas, todas medidas.
- **Medidor:** `TestMedirHigienizacao` e `TestMedirCandidatos`, um teste local que nunca vai para commit. Ele passa cada ZIP pelo pipeline real (OCR ligado, modelo `normal`), guarda as páginas antes da limpeza e aplica os quatro níveis.
- **Atribuição:** cada linha removida ou alterada é atribuída à regra que a tirou, e a linha é classificada por sinais de conteúdo: dígito, data, CPF/CNPJ/CNJ, valor em reais, frase de 6 palavras ou mais, nome próprio.
- **Conferência:** o medidor reproduz exatamente a saída de produção (0 divergências), e nenhum byte ficou sem regra atribuída.
- **Revisão manual:** a sessão principal leu uma amostra de até 30 linhas por regra com sinal e 10 sem sinal, sorteadas com semente fixa.
- **Privacidade:** este relatório traz só contagens, taxas e descrições de categoria, sem nenhum trecho dos processos.

## Quanto cada nível tira

| Nível | Bytes | Redução | Tokens (estimados) | Linhas |
|---|---|---|---|---|
| Nenhuma | 5.306.617 | 0% | 1.275.531 | 137.760 |
| Básica | 5.191.933 | -2,2% | 1.255.288 | 114.965 |
| Padrão | 4.763.000 | -10,2% | 1.151.475 | 106.607 |
| Máxima | 4.748.888 | -10,5% | 1.148.096 | 92.554 |

A Máxima tira só 0,3 ponto a mais que a Padrão. A diferença vem do certificado de assinatura (24,5 mil bytes), das letras soltas (H3b) e da junção de linhas (H9), que junta linhas sem tirar texto: acrescenta 11,9 mil bytes de espaços e corta 14 mil linhas.

## Por regra (Padrão, salvo indicação)

| Regra | Linhas | Bytes removidos | Linhas com sinal | Leitura da amostra | Remoção indevida estimada |
|---|---|---|---|---|---|
| H4 borda repetida e timbre | 5.180 | 294.972 | 4.582 (88%) | Rodapés e cabeçalhos repetidos: escritórios, bancos, endereços, telefones, cabeçalho do tribunal. A primeira ocorrência fica. | baixa (0 de 40) |
| H1 espaços | 25.759 | 94.827 | 21.646 | Só espaço; o texto não muda. | nenhuma |
| H7 documento duplicado | 1.059 | 52.396 | 796 | Cópias exatas trocadas por referência. | nenhuma (0 de 40) |
| H7 página duplicada | 1.208 | 50.279 | 845 | Idem, por página. | nenhuma (0 de 40) |
| H6 chancela | 133 | 28.153 | 107 | Chancela de assinatura eletrônica. | nenhuma (0 de 40) |
| certificado (só Máxima) | 696 | 24.535 | 474 | Bloco de certificado digital. | nenhuma (0 de 40) |
| H2 linha separadora | 212 | 19.753 | 0 | Traços e sublinhados. | nenhuma |
| H3a/H3b símbolos e letra solta | 2.176 | 3.240 | 0 | Ruído de OCR. | nenhuma |
| marcador de página | 126 | 1.668 | 126 | Número de página isolado. | nenhuma |
| H9 junção de linhas (Máxima) | 12.006 junções | -11.945 | 472 junções suspeitas (58 lista, 237 tabela, 206 cabeçalho) | As junções da amostra eram parágrafos quebrados, juntados certo. | baixa: até 3,9% das junções caem em lista, tabela ou cabeçalho |

**Conclusão:** nenhuma regra atual mostrou perda de conteúdo útil na amostra. O H4 é a regra que mais tira (5,6% do texto) e a única com risco a acompanhar: um parágrafo útil que se repete idêntico na borda de várias páginas sai a partir da 2ª ocorrência. A junção de linhas pode, em 3,9% dos casos, juntar item de lista ou linha de tabela; isso não tira texto, só muda a quebra.

## Regras candidatas para a Máxima

Medidas sobre a saída atual da Máxima (4.746.917 bytes, sem o que o H7 já trocou), sem mudar a produção.

| Candidata | Linhas | Bytes | % da Máxima | Linhas com sinal | Leitura da amostra | Recomendação |
|---|---|---|---|---|---|---|
| Parágrafo ou janela de 3 linhas repetida no ZIP | 14.568 | 812.653 | 17,1% | 11.524 (79%) | Quase tudo é linha idêntica dentro de extrato bancário, prontuário, prescrição e evolução médica. Cada repetição ali é um lançamento ou uma dose diferente; a repetição é o conteúdo. Só 43 mil bytes são quase-iguais (similaridade ≥ 0,9) e não idênticos. | Não adotar. Se for retomada, só para parágrafo de prosa longo (40 palavras ou mais), com nova medição. |
| Modelos do eproc (certidão, ato ordinatório, juntada, protocolo) como marcador | 1.264 | 92.506 | 1,9% | 914 (72%) | O detector pegou petições, relatórios de decisão e cabeçalhos de processo, não só modelos. 708 das linhas vieram de "ato ordinatório". | Não adotar: as regexes por frase-modelo erram demais. |
| Código verificador, hash, URL de conferência, "Página X de Y", folhas | 943 | 51.550 | 1,1% | 899 | Hash, URL de validação, "Página X de Y" e "Folha N/M" em linha própria são ruído. "fls." dentro de frase é citação dos autos e é útil. | Adotar só a parte de linha inteira: hash, URL de conferência, "Página X de Y" e "Folha N/M" sozinhos na linha. Ganho perto de 1%. |
| Qualificação de parte repetida | 23 | 1.991 | 0,04% | 23 | Qualificações iguais com RG e CPF. | Não adotar: ganho desprezível e tira identificação. |
| Cláusulas fixas de procuração | 11 | 889 | 0,02% | 7 | Cláusulas ad judicia repetidas. | Não adotar: ganho desprezível. |

## Próximos passos propostos

1. Manter as regras atuais como estão.
2. Para a Máxima, só a regra de código verificador em linha inteira (cerca de 1% a menos), com spec própria, testes com dados fictícios e nova medição antes de entrar.
3. Não seguir com a deduplicação por parágrafo nem com os modelos do eproc: o ganho é aparente, porque o que se repete em extratos e prontuários é conteúdo.

## Adendo de 2026-12-28: a regra de código de conferência (H11) medida

**Veredito: a H11 não entra.** O ganho medido foi de 0,074% dos bytes da Máxima, contra o mínimo de 0,5% do critério de aceite. A regra do dono para esse caso é a decisão a3, ao pé da letra: "com menos de 0,5% de ganho, a regra NÃO entra". Só a documentação vai para a `main`: este adendo, a spec (`docs/superpowers/specs/2026-12-01-higienizacao-verificador-design.md`) e o plano, marcados "Não entrou". O código da H11 e o medidor com a build tag `medir` ficaram na branch `specs/codigo-verificador`, que foi apagada depois; os commits citados abaixo não existem mais no repositório.

### Como foi medido

- **Código:** a linha de base é o commit baec106 (sem a H11); a medição "depois" é o commit 8ddfbb3 (H11 com as duas rodadas de otimização). As duas rodaram nos mesmos 11 ZIPs reais (zip01 a zip11), com a mesma pasta de saída e o mesmo cache de páginas, então o texto antes da limpeza é idêntico nos dois lados.
- **Medidor:** `internal/etl/medir_higienizacao_test.go` (na branch apagada), que atribui cada linha tirada pela Máxima a uma regra, agora com a `H11_conferencia`, e confere a saída contra a produção.
- **Base própria:** os números abaixo vêm dessa nova linha de base, não das tabelas de 2026-11-26 acima. Os totais das duas medições não são comparáveis entre si, porque o medidor foi refeito; a comparação vale entre as duas fases desta medição.
- **Privacidade:** como no resto do relatório, só contagens, taxas e categorias. Os textos, a amostra e os rótulos encontrados ficam fora do repositório.

### Critério de aceite

| Critério | Resultado | Situação |
|---|---|---|
| 1. 0 divergências entre medidor e produção, 0 linhas sem regra, Padrão byte a byte igual | 0 divergências e 0 linhas sem regra na Padrão e na Máxima; `padrao_linhas_diferentes` = 0 | passa |
| 2. 0 linhas de conteúdo na leitura humana da amostra | não feita: o critério 3 já reprova | não avaliado |
| 3. Ganho de pelo menos 0,5% dos bytes da Máxima | 0,074% (0,072% sobre o texto) | **reprova** |
| 4. Benchmark da Máxima sem piora acima de 5% | +1,0% nas medianas, sem diferença significativa (p = 0,075), depois de duas rodadas de otimização | passa |

### Comparação com a linha de base (Máxima, 11 ZIPs)

| Medida | Base (baec106) | Com H11 (8ddfbb3) | Diferença |
|---|---|---|---|
| Bytes depois da limpeza | 4.836.517 | 4.832.927 | -3.590 (-0,074%) |
| Bytes do texto final | 4.954.339 | 4.950.749 | -3.590 (-0,072%) |
| Tokens (estimados) | 1.199.313 | 1.198.419 | -894 |
| Linhas | 99.928 | 99.726 | -202 |
| Linhas tiradas pelo H4 | 5.116 (294.719 bytes) | 5.102 (294.564 bytes) | -14 linhas, -155 bytes |
| Junções do H9 | 12.006 | 11.997 | -9 |

A Padrão não mudou: 4.864.682 bytes nas duas fases, linha por linha. As outras regras da Máxima (H3a, H3b, H6, certificado, marcador de página) tiraram as mesmas linhas e os mesmos bytes nas duas fases.

A H11 tirou 225 linhas e 3.534 bytes (879 tokens estimados). A conta por regra não inclui a quebra de linha; somadas as 225 quebras e descontado o que o H4 já tirava sem a H11 (14 linhas, 155 bytes e as quebras delas), o ganho líquido fica nos 3.590 bytes da tabela.

### Por família

O medidor separa a origem só por ZIP, não por família. A divisão abaixo foi derivada ZIP a ZIP: na maioria deles, cada família tirada é de uma só origem; no zip05, que mistura hash, URL e "Página X de Y", a única linha de OCR (11 bytes) só cabe em "Página X de Y", porque a de hash tem 64 bytes e a de URL, 147. A divisão fecha com os totais por origem (209 linhas e 3.324 bytes de texto nativo, 16 linhas e 210 bytes de OCR, nenhuma de HTML).

| Família | Linhas | Bytes | Nativa (linhas / bytes) | OCR (linhas / bytes) | ZIPs com ocorrência |
|---|---|---|---|---|---|
| F1 código verificador ou CRC | 0 | 0 | - | - | nenhum |
| F2 URL de conferência, rótulo forte | 0 | 0 | - | - | nenhum |
| F2 URL só pelo radical (borda) | 3 | 208 | 3 / 208 | 0 / 0 | 2 |
| F3 "Página X de Y" | 33 | 393 | 18 / 198 | 15 / 195 | 5 |
| F4 "Folha N/M" (inteira e abreviada) | 175 | 1.755 | 174 / 1.740 | 1 / 15 | 3 |
| F5 hash (borda) | 14 | 1.178 | 14 / 1.178 | 0 / 0 | 3 |
| F6 rodapé do PJe | 0 | 0 | - | - | nenhum |
| Linha mista (mais de uma família) | 0 | 0 | - | - | nenhum |
| **Total** | **225** | **3.534** | **209 / 3.324** | **16 / 210** | 8 de 11 |

- **Concentração:** dois ZIPs respondem por 174 das 175 linhas de "Folha N/M" (87 cada); três ZIPs não tiveram nenhuma linha tirada.
- **Posição:** 219 linhas (3.460 bytes) na borda e 6 (74 bytes) no miolo, todas do miolo "Página X de Y" lidas por OCR.
- **Sobreposição com o H4:** 14 linhas, todas de "Página X de Y", também sairiam pelo H4.
- **Sinais de conteúdo:** nenhuma linha tirada teve sinal de conteúdo (CNJ, CPF/CNPJ, valor, data, frase longa ou nome próprio).
- **Efeitos colaterais:** nenhuma página esvaziada, nenhum documento ficou sem texto, e a H11 causou 1 junção nova do H9.
- **F6:** nenhum documento dos 11 ZIPs tem o rodapé do PJe, então todas as contagens da F6 (primeiras ocorrências, tiradas na borda e no miolo, ids citados) ficaram em zero.

### Por que o ganho ficou longe do 1% esperado

A estimativa de 2026-11-26 (943 linhas, 51.550 bytes, 1,1%) vinha de um detector que tirava o trecho de dentro da linha. A H11 só tira a linha inteira, e as linhas que o detector antigo pegava e ela não pega se distribuem assim:

| Motivo do quase-caso | Linhas |
|---|---|
| Palavra fora do rótulo (a linha tem outro texto além do código) | 510 |
| Hash de comprimento ou alfabeto fora da lista | 87 |
| Linha com mais de 120 caracteres | 57 |
| "Fls. N" sem o total (fica por decisão a2) | 25 |
| Rótulo fora da lista | 5 |
| Fora da borda | 4 |
| Rótulo fraco | 1 |
| URL sem radical | 1 |

A maior parte dos quase-casos é linha com outras palavras além do rótulo e do código, que a H11, por desenho, não toca: tirar só o trecho mudaria a frase. O que aparece sozinho na linha é pouco.

### Rótulos fracos

O medidor achou 4 rótulos fracos distintos em URLs de conferência: 10 ocorrências em linhas que ficaram por não terem radical ou estarem fora da borda, e 1 quase-caso. Como a regra não entra, nenhum rótulo foi promovido à lista de rótulos fortes; a lista com os textos fica só na pasta local do medidor.

### Benchmark

`BenchmarkGenerateConsolidatedOutput` (`internal/etl`), 10 rodadas alternadas de base e versão nova por medição, comparadas com benchstat:

| Rodada | Commit | Máxima (sec/op) | Máxima (B/op, allocs/op) | Padrão |
|---|---|---|---|---|
| 1 | ac1bbcf | +49,7% (p = 0,001) | +16,8%, +85,5% | sem diferença |
| 2 | a895f83 | +6,3% (p < 0,001) | sem diferença | sem diferença |
| 3 | 8ddfbb3 | +1,0% nas medianas, sem diferença significativa (p = 0,075) | sem diferença | sem diferença |

As saídas do benchstat ficam fora do git, em `.orquestracao/verificador/task11/`, `task11b/` e `task11c/` (`benchstat.txt` em cada uma).

### O que fica

- A H11 não entra na Máxima. As regras atuais seguem como estão.
- O código da H11 não vai para a `main`. Se a ideia voltar, o ponto de partida são a spec, o plano e esta tabela de quase-casos: o volume está nas linhas em que o código vem dentro de uma frase, e uma regra que tire só o trecho precisaria de spec e medição próprias.
