# Código verificador em linha inteira (Máxima): design

> **Não entrou (2026-12-28).** A regra H11 foi implementada e medida em 11 ZIPs reais. O ganho foi de 0,074% dos bytes da Máxima, abaixo do mínimo de 0,5% da decisão a3 do dono ("com menos de 0,5% de ganho, a regra NÃO entra"). Medição e motivos no adendo de 2026-12-28 de `docs/revisao/2026-11-26-precisao-higienizacao.md`. O código não foi para a `main`; esta spec fica só como registro.

Data: 2026-12-01. Branch: `specs/codigo-verificador`, a partir de `d602cfa` mais o relatório de precisão (`c0a90ef`).

## Por quê

O relatório `docs/revisao/2026-11-26-precisao-higienizacao.md` mediu, sobre a saída da Máxima, 943 linhas e 51.550 bytes (1,1%) com código verificador, hash, URL de conferência, "Página X de Y" e folhas. A leitura da amostra mostrou que essas linhas são ruído quando estão sozinhas. A mesma leitura mostrou que "fls." dentro de frase é citação dos autos e tem de ficar.

O dono seguiu as recomendações do relatório:

- as regras atuais ficam como estão;
- deduplicação por parágrafo e modelos do eproc não entram;
- na Máxima entra só a regra de linha inteira, com esta spec, testes com dados fictícios e nova medição antes de entrar;
- "fls." dentro de frase fica.

A família F1 (código verificador ou CRC com rótulo) é a que dá nome à regra: está no título da linha 48 do relatório ("Código verificador, hash, URL de conferência, ..."), embora a coluna de recomendação cite só as outras quatro (hash, URL de conferência, "Página X de Y" e "Folha N/M"). Esta spec a inclui porque a linha só com "Código verificador: N" é o caso mais claro de ruído da linha 48.

## Objetivo

Na Máxima, apagar a linha que é só um código de conferência: código verificador ou CRC, hash, URL de conferência, "Página X de Y", "Folha N/M" ou rodapé do PJe "Num. N - Pág. P", com no máximo um rótulo curto e pontuação em volta.

## Não-objetivos

- Mudar a Padrão, a Básica ou a Nenhuma. A saída delas fica byte a byte igual.
- Tirar trecho de dentro de uma linha. A regra apaga a linha inteira ou não faz nada.
- Chave de acesso de nota fiscal: fica fora, porque é dado da nota. As outras linhas do rodapé do PJe ("Assinado eletronicamente por: ...", "Número do documento: ...") também ficam fora; só a URL dele pode sair, pela F2 (radical `consultadocumento`). O rodapé "Num. N - Pág. P" entra como F6 (decidido pelo dono em 2026-12-01, a4).
- Mudar o H6, o H7, o H9 ou o marcador de página da Padrão.
- Contagem por regra no relatório de limpeza ou na telemetria.

## Antiobjetivos

A regra fracassa, mesmo que economize bytes, se apagar:

- número de processo CNJ, CPF, CNPJ, valor, data ou competência;
- "fls." citado numa frase, ou "Fls. N" que numera as folhas de autos digitalizados;
- URL citada numa petição (lei, jurisprudência, notícia);
- hash que é prova (ata notarial, cadeia de custódia) no meio do texto;
- um marcador da higienização (`[assinado: ...]`, `[conteúdo idêntico a: ...]`).

## O que já existe e não muda

Lido em `internal/etl/higienizacao.go` e `internal/etl/formatter.go`:

- **Marcador de página (Padrão e Máxima, qualquer posição):** `marcadorPagina` (`formatter.go:24`) já apaga a linha que é só `Página 12`, `Pág. 3/10` ou `Página 12 de 35` (`pageMarkerRegex`, `formatter.go:20`). A família "Página X de Y" desta spec cobre só as variantes que ele deixa: com pontuação ou traço em volta, com dois-pontos, ou junto de outro código na mesma linha.
- **H6 (Padrão e Máxima, só na borda):** `chancelas` (`higienizacao.go:129`) já tira, nas últimas 8 e nas primeiras 5 linhas, a chancela do eproc até "código CRC X" (inclusive o bloco do HTML com "código verificador N e do código CRC X", spec de 2026-11-08, linha 89), o "Para conferir o original, acesse o site ..." do e-SAJ e "Você pode conferir a autenticidade do documento em URL com o código X". O que o H6 tira nunca chega à regra nova. A regra nova pega o que sobra: código ou URL em linha própria, fora dessas frases, ou no meio da página.
- **H4 (bordas repetidas):** já tira, a partir da 2ª página, a linha de borda que se repete em 60% das páginas com os dígitos trocados por `#`. Um "Folha 3/12" repetido em todas as páginas já sai do documento, menos na primeira página. A regra nova tira também essa primeira e as que não se repetem (documento de 1 página, por exemplo).
- **H7:** compara as páginas depois da Básica, antes das regras de borda (`formatter.go:549-564`). Não muda: duas cópias que diferem só pelo código continuam diferentes para o H7, como na Padrão.

## A regra (H11)

Nome: **H11, código de conferência em linha inteira**. Só na Máxima.

### Onde ela olha

- Nas linhas básicas da página (`linhasBasicas`), já aparadas e com espaços colapsados.
- Uma linha com mais de 300 bytes nunca casa (`conferenciaMaxBytes`).
- Pré-filtro barato antes de qualquer regex: a linha precisa ter um dígito, ou conter `://`, `www.` ou `crc` (sem diferenciar caixa). Toda família tem dígito ou URL, menos o CRC só com letras hexadecimais (`CRC: ABCDEFAB`), que passa pelo `crc`. Motivo: o achado B-EF-04 (regex em toda linha sem pré-filtro custou cerca de 20% do formatador na Máxima).
- `linhaMarcador` verdadeira (começa com `[` e termina com `]`) nunca casa.

### "Sozinho na linha"

A linha casa quando, inteira, tem esta forma:

```
[abertura] segmento [separador segmento]... [fecho]
```

- **abertura:** zero ou mais de `-`, `–`, `—`, `|`, `•`, `·`, `*`, `(`, com espaços.
- **fecho:** zero ou mais de `.`, `,`, `;`, `:`, `-`, `–`, `—`, `|`, `)`, com espaços.
- **separador** entre segmentos: ` - `, ` – `, ` — `, ` | ` ou `; ` (com os espaços). A vírgula não separa, porque aparece no rótulo "Para conferir o original, acesse".
- **segmento:** um item de uma das famílias abaixo, com o rótulo que a família aceita.
- Qualquer outra palavra na linha, fora do rótulo da família, faz a linha ficar.

A F6 (rodapé do PJe) é a exceção: ela é testada antes, contra a linha inteira, porque o ` - ` dela seria lido como separador. Ela não se combina com outros segmentos.

Uma linha com dois ou mais segmentos ("Página 1 de 3 | Código verificador: 4000123456") casa se cada segmento casar. Se um dos segmentos for "só na borda", a linha inteira só sai na borda.

O token de uma URL perde a pontuação final (`.`, `,`, `;`, `:`, `)`, repetidos ou não) antes de a linha ser lida como fecho e separadores. Assim, em `Confira em https://exemplo.jus.br/conferencia; Código CRC 1A2B3C4D.`, a URL é `https://exemplo.jus.br/conferencia`, o `; ` é o separador e os dois segmentos casam: F2 com rótulo fraco e radical, que só vale na borda, e F1. A linha inteira, então, só sai na borda. Sem essa regra, o `;` ficaria colado na URL e não sobraria separador.

### Posição

- **Qualquer posição:** código com rótulo (F1), URL de conferência com rótulo forte (forma curta só com URL de radical; ver F2), "Página X de Y" (F3) e "Folha N/M" com a palavra inteira (F4a).
- **Só na borda:** URL de conferência que casou só pelo radical, sem rótulo ou com rótulo fraco (F2); hash (F5); folha abreviada "Fl."/"Fls." (F4b). A URL só pelo radical fica restrita à borda porque, no miolo, ela pode ser o fim de uma citação quebrada: a linha de cima diz "Disponível em:" e a URL desce para a linha seguinte; tirá-la deixaria a citação órfã. Borda é a mesma janela do H6: as primeiras `chancelaJanelaTopo` (5) e as últimas `chancelaJanelaFim` (8) linhas da página, contadas nas linhas básicas. Página com até 13 linhas é toda borda. *(decidido pelo dono em 2026-12-01, a1)*
- **F6 (rodapé do PJe):** qualquer posição, com a primeira ocorrência de cada documento preservada (ver F6).

Motivo: o desenho de 2026-11-08 (linha 40) diz que regra que apaga linha inteira só olha a borda. A exceção vale onde o item não é conteúdo em lugar nenhum da página: um código com o rótulo "Código verificador" é sempre a autenticação do próprio documento, e "Página 2 de 3" já sai em qualquer posição pela Padrão. Hash sem rótulo e "Fls. 12/13" podem ser prova e citação no meio de uma peça, e a URL sem rótulo pode ser o fim de uma citação.

### Famílias

Todas sem diferenciar caixa, menos onde dito. `\d` é dígito ASCII.

**F1. Código verificador ou CRC, com rótulo obrigatório.**
- Rótulo, de uma lista fechada: `Código verificador`, `Código de verificação`, `Código de autenticidade`, `Código de autenticação`, `Código de validação`, `Código de conferência`, `Código CRC`, `CRC`. Aceita `Codigo` sem acento, e também a segunda palavra sem acento (`verificacao`, `autenticacao`, `validacao`, `conferencia`; decisão do orquestrador em 2026-12-01, no plano), e, depois do rótulo, `nº`, `n.º`, `n°`, `no.` ou `n.` opcionais e `:` opcional.
- Código: um token de 4 a 128 caracteres de `[0-9A-Za-z.\-]`, começando por letra ou dígito, com pelo menos 1 dígito. O teto de 128 cabe um hash SHA-512 com rótulo (`Código de verificação: <128 hexadecimais>`). Para o rótulo CRC, vale também um token de 4 a 16 dígitos hexadecimais sem dígito decimal (`ABCDEFAB`).
- Pode repetir dentro do segmento: `Código verificador 4000123456 e código CRC 1A2B3C4D`, com ` e ` ou `, ` entre os pares rótulo-código.
- Sem código depois do rótulo, não casa.

**F2. URL de conferência.**
- URL: um token que começa por `http://`, `https://` ou `www.` e vai até o próximo espaço, com no mínimo um ponto no host. A pontuação final do token sai antes da leitura (ver "Sozinho na linha").
- Radical: a URL contém, em qualquer parte, um destes radicais: `confer`, `autentic`, `valid`, `verific`, `consultadocumento`. Exemplos: o `consulta_autenticidade` do eproc, o `abrirConferenciaDocumento` do e-SAJ, o `ConsultaDocumento` do PJe, o validador do ITI.
- Rótulo, opcional, antes da URL. Tem até 60 runas, nenhum dígito, nenhuma URL, e termina em `:`, `em`, `acesse`, `site` ou na própria palavra. Começa por uma destas palavras, com ou sem acento (`Conferencia`, `Verificacao`, `Validacao`, `Autenticacao` valem):
  `Para conferir`, `Para verificar`, `Para validar`, `Confira`, `Conferência`, `Verifique`, `Verificação`, `Valide`, `Validação`, `Autenticidade`, `Autenticação`, `Consulte`, `Acesse`.
  - **rótulo forte:** o rótulo **inteiro**, depois de normalizado, tem a forma

    ```
    <frase da lista> [" do documento" | " deste documento"] [final]
    ```

    - Normalização: minúsculas, sem acento, espaços colapsados num só e aparados nas pontas. Só para a comparação; o texto da linha não muda.
    - Frases da lista fechada (10):
      - `Para conferir o original`
      - `Para conferir a autenticidade`
      - `Para verificar a autenticidade`
      - `Verifique a autenticidade`
      - `Autenticidade do documento`
      - `Autenticação do documento`
      - `Conferência do documento`
      - `Validação do documento`
      - `Verificação do documento`
      - `Autenticidade:`
    - O complemento `do documento` ou `deste documento` é opcional e vale só para as frases que ainda não terminam em `documento` nem em `:`.
    - `final` é um de: `:`, ` em`, ` em:`, `, acesse`, `, acesse o site`, `, acesse:`. A frase `Autenticidade:` não aceita complemento nem final.
    - A frase termina em limite de palavra, e o rótulo termina onde a forma termina. Qualquer palavra a mais, antes, no meio ou depois, deixa o rótulo fraco. "Para conferir o original da escritura em:" é fraco por causa de "da escritura".
    - **Forma curta exige radical.** As cinco frases que não falam de documento (`Para conferir o original`, `Para conferir a autenticidade`, `Para verificar a autenticidade`, `Verifique a autenticidade`, `Autenticidade:`), usadas sem o complemento `do documento`/`deste documento`, só fazem o rótulo forte quando a URL tem radical; aí a linha sai em qualquer posição. Sem radical, a linha fica: "Para conferir o original, acesse: https://www.instagram.com/p/AbC123" pode ser uma peça apontando a prova.
    - **Forma longa basta.** Com o complemento, ou nas cinco frases que já terminam em `do documento`, o rótulo é forte mesmo sem radical, em qualquer posição.

    Não há gatilho por palavra solta. Exemplos fortes: `Para conferir o original, acesse o site` (com URL de radical), `Verifique a autenticidade em:` (com URL de radical), `Verifique a autenticidade do documento em:`, `Autenticacao do documento:`, `Conferência do documento em:`, `Para conferir a autenticidade deste documento, acesse:`.
  - **rótulo fraco:** qualquer outro rótulo que comece por uma palavra da lista de palavras iniciais, inclusive `Para validar`, `Confira`, `Verifique`, `Valide`, `Consulte` e `Acesse` com quaisquer outras palavras, e as frases da lista com palavras a mais. São construções comuns em petição ("Confira a cópia autenticada da procuração em", "Verifique o original do contrato em", "Para validar a tese, confira o acórdão em", "Verifique a autenticidade da nota fiscal em", "Para conferir a autenticidade da CNH do autor, acesse").
  - A lista de rótulos fortes só cresce por medição: um rótulo novo entra quando o quase-caso "rótulo fraco" (ver "Nova medição") mostra que ele é de conferência e que não aparece em citação. Palavras soltas como `original`, `autentic*` ou `documento` não tornam um rótulo forte: foi o que gerou falso positivo nas rodadas anteriores desta spec.
- Quando a URL é de conferência, e onde sai:
  - rótulo forte de forma longa, com ou sem radical: é de conferência e sai em qualquer posição. Exemplo: `Conferência do documento em: https://exemplo.com/x`;
  - rótulo forte de forma curta: só com radical, e então sai em qualquer posição. `Para conferir o original, acesse o site https://esaj.exemplo.jus.br/pastadigital/pg/abrirConferenciaDocumento.do` sai (radical `confer`); sem radical, a linha fica;
  - rótulo fraco: só com radical, e então conta como "só pelo radical": sai só na borda. `Acesse: https://exemplo.jus.br/conferencia` sai na borda; `Acesse: https://www.inss.gov.br` e `Confira a íntegra da decisão em: https://www.stf.jus.br/noticia` ficam;
  - sem rótulo: só com radical, e só na borda.
- Domínio: qualquer um. Não há lista de domínios: os tribunais mudam de host e a lista ficaria velha. O radical ou o rótulo é que decidem.
- URL sem radical e sem rótulo fica (`https://www.planalto.gov.br/ccivil_03/leis/l8078.htm`). Rótulo fora da lista também fica (`Disponível em: ...`, `Fonte: ...`): é o padrão de citação.

**F3. "Página X de Y".**
- `p[áa]g(?:ina|\.)?`, `:` opcional, X, então `de`, `/` ou `of`, então Y. X e Y com 1 a 5 dígitos, 1 ≤ X ≤ Y.
- O "Página X" sem total, sozinho, já sai pela Padrão. Com pontuação em volta (`- 4 -`, `Página 4.`), fica: não é desta spec.

**F4. "Folha N/M".**
- F4a, palavra inteira: `Folha` ou `Folhas`, `:` opcional, N, então `/` ou `de`, então M. Qualquer posição.
- F4b, abreviada: `Fl.`, `Fls.`, `Fl` ou `Fls`, mesmo formato. Só na borda, porque `fls. 12/13` também é a citação de um intervalo de folhas.
- N e M com 1 a 5 dígitos, 1 ≤ N ≤ M.
- Competência fica: se M está entre 1900 e 2099 e N entre 1 e 12, a linha é mês/ano de folha de pagamento (`Folha 03/2026`) e não casa.
- "Fls. 45" e "Folha 45" sem o total ficam: em processo físico digitalizado, é o número carimbado que as peças citam ("conforme fls. 45"), e o modelo precisa dele para achar a folha. *(decidido pelo dono em 2026-12-01, a2)*

**F5. Hash.**
- Um token de dígitos hexadecimais com exatamente 32, 40, 64 ou 128 caracteres (MD5, SHA-1, SHA-256, SHA-512), todo em minúsculas ou todo em maiúsculas, com pelo menos 1 letra e pelo menos 1 dígito.
- Rótulo opcional: `Hash`, `Hash SHA-256` (e as outras variantes), `SHA-1`, `SHA1`, `SHA-256`, `SHA256`, `SHA-512`, `SHA512`, `MD5`, `Resumo criptográfico`, seguido de `:` opcional. F1 também aceita um hash como código; nesse caso a posição é a de F1.
- Só na borda (decidido pelo dono em 2026-12-01, a1).
- Hash quebrado em dois tokens, ou com um caractere trocado pelo OCR (`O` no lugar de `0`, `l` no lugar de `1`), não casa e fica. A falha é segura: sobra ruído, não some conteúdo.

**F6. Rodapé do PJe "Num. N - Pág. P".** *(incluída por decisão do dono em 2026-12-01, a4)*
- Padrão, contra a linha inteira já básica: `^Num\.\s?(\d{5,12})\s[-–]\s(?:P[áa]g\.|P[áa]gina)\s?(\d{1,5})\.?$`. Diferencia caixa no `Num.` e no `Pág.`/`Página` (só a inicial maiúscula), porque o PJe escreve sempre assim e a forma fixa é o que torna a família segura.
- N é o id do documento no PJe (5 a 12 dígitos) e P é a página (1 a 5 dígitos, P ≥ 1).
- Sem abertura nem fecho além do `.` final: a linha que começa por `(` ou `[`, ou termina em `)`, fica. Uma peça que cita outra costuma pôr a referência entre parênteses ("(Num. 41234567 - Pág. 3)"); o rodapé nunca vem assim.
- Não se combina com outros segmentos (ver "Sozinho na linha").
- **Primeira ocorrência fica.** Por documento, a primeira linha F6 com cada N fica no texto; as seguintes com o mesmo N saem. Motivo: no PJe, as peças citam os documentos pelo id ("Id. 41234567"), e o rodapé é o único lugar do `.txt` que liga esse id ao documento. Sem ele, o modelo não acha o documento citado. *(decidido pelo dono em 2026-12-01, a5)*
  - Estado novo em `ctxDocumento`: `pjeVistos map[string]bool`, com o N. Com `ctx` nulo, a F6 não tira nada (falha segura).
  - Página duplicada (H7) **não** avança `pjeVistos`. `cleanLinhas` roda nela de qualquer jeito (`formatter.go:625-628`) e o texto é trocado pela referência; se ela gravasse o id, a primeira ocorrência ficaria numa página que não aparece no `.txt`, e a página seguinte perderia o rodapé. Para isso, o formatter consulta `h7.paginas` antes de chamar `cleanLinhas` e marca `ctx.paginaDuplicada = true` só durante essa chamada; com a marca, `saiPorConferencia` não grava id novo em `pjeVistos` (o resultado da página é descartado de qualquer jeito). O `jaVistas` do H4 continua avançando na duplicada, como hoje, menos a linha da F6 que fica como primeira ocorrência (ver F6, "A primeira ocorrência não passa pelo H4"); o `assinados` do H6 também continua avançando.
- **Posição: qualquer uma.** O formato é fixo e não aparece em prosa como linha própria sem parênteses. E o rodapé nem sempre fica na borda das linhas extraídas: a ordenação por Y pode pô-lo no meio, quando a página tem notas, colunas ou carimbo lateral. Se a F6 fosse só de borda, perderia essas ocorrências, que são justamente as que o H4 também perde.
- **Convivência com o H4.** Com os dígitos trocados por `#`, "Num. 41234567 - Pág. 1" e "Num. 41234567 - Pág. 2" viram a mesma chave, e o H4 já tira a linha da 2ª página em diante quando ela está na janela de 5 linhas da borda em 60% das páginas; a primeira fica (`jaVistas`). A F6 faz o mesmo que o H4 nessas linhas (fica a primeira, saem as outras) e acrescenta o que o H4 não alcança: a ocorrência fora da janela de 5 linhas, o documento em que o rodapé aparece em menos de 60% das páginas e a linha que o OCR leu com um dígito a mais ou a menos (a chave do H4 muda; a F6 compara só o N). Na ordem do laço, a F6 roda antes do H4, então uma linha que ela tira nunca chega ao H4.
  - **A primeira ocorrência não passa pelo H4.** Dois ids do mesmo tamanho no mesmo documento ("Num. 41234567 - Pág. 1" e, numa peça juntada, "Num. 47654321 - Pág. 1") dão a mesma chave em `normalizeEdgeLine`. O H4 deixaria a primeira linha da chave, que é a do primeiro id, e tiraria a primeira linha do segundo id. Por isso, na Máxima, a linha que a F6 deixou como primeira ocorrência de um id entra direto no texto, sem a consulta ao H4, e não grava a chave em `jaVistas`. As linhas seguintes do mesmo id saem pela F6.
  - **Na Padrão, o limite existe hoje e fica.** Sem a F6, o H4 tira a primeira linha do segundo id quando ela está na janela de borda e a chave é repetida. A Padrão não muda nesta spec.

### Exemplos fictícios

Saem (na Máxima; `‹borda›` = só nas janelas de borda):

| Linha | Família |
|---|---|
| `Código verificador: 4000123456` | F1 |
| `Código verificador 4000123456 e código CRC 1A2B3C4D.` | F1 |
| `CRC: ABCDEFAB` | F1 |
| `https://eproc.exemplo.jus.br/eproc/externo_controlador.php?acao=consulta_autenticidade_documentos` ‹borda› | F2 só pelo radical |
| `Acesse: https://exemplo.jus.br/conferencia` ‹borda› | F2, rótulo fraco com radical |
| `Para conferir o original, acesse https://esaj.exemplo.jus.br/pastadigital/pg/abrirConferenciaDocumento.do` | F2, rótulo forte de forma curta com radical (`confer`, o caminho do e-SAJ) |
| `Verifique a autenticidade em: https://validar.exemplo.gov.br` | F2, rótulo forte |
| `Autenticacao do documento: https://exemplo.jus.br/doc.` | F2, rótulo forte sem acento; o `.` final sai do token |
| `Conferência do documento em: https://exemplo.com/x` | F2, rótulo forte sem radical |
| `Confira em https://exemplo.jus.br/conferencia; Código CRC 1A2B3C4D.` ‹borda› | F2 (rótulo fraco com radical) + F1 |
| `- Página 2 de 3 -` | F3 |
| `Página: 2/3` | F3 |
| `Folha 5/12` | F4a |
| `Folha 5 de 12.` | F4a |
| `Fls. 5/12` ‹borda› | F4b |
| `3f2a…` (64 caracteres hexadecimais) ‹borda› | F5 |
| `SHA-256: 3f2a…` ‹borda› | F5 |
| `Página 1 de 3 \| Código verificador: 4000123456` | F3 + F1 |
| `Num. 41234567 - Pág. 2`, depois de `Num. 41234567 - Pág. 1` no mesmo documento | F6 (a 2ª ocorrência do id em diante) |
| `Num.41234567 – Pág. 3.` (sem espaço, travessão, ponto final), depois da primeira | F6 |

Ficam:

| Linha | Por quê |
|---|---|
| `0001234-56.2026.8.21.0001` | CNJ: sem rótulo F1; não é hexadecimal puro |
| `Processo 0001234-56.2026.8.21.0001` | idem |
| `123.456.789-00` e `12.345.678/0001-90` | CPF e CNPJ: nenhuma família |
| `R$ 1.234,56` | valor |
| `01/02/2026` | data: sem rótulo de folha nem de página |
| `Folha 03/2026` | competência (M entre 1900 e 2099, N até 12) |
| `Conforme fls. 12, o autor juntou o contrato.` | "fls." em frase |
| `Fls. 45` | folha carimbada sem total (a2) |
| `Num. 41234567 - Pág. 1`, a primeira com esse id no documento | F6 deixa a primeira (a5) |
| `(Num. 41234567 - Pág. 3)` | citação entre parênteses |
| `Conforme Num. 41234567 - Pág. 3, o laudo concluiu...` | F6 em frase |
| `Num. 41234567` | sem a página (o OCR partiu a linha): falha segura |
| `Num. 1234 - Pág. 1` | id com menos de 5 dígitos |
| `NUM. 41234567 - PÁG. 1` | caixa diferente da do PJe |
| `Id. 41234567` | citação de id, não é rodapé |
| `Número do documento: 21012712345678900000012345678` | fora da F6 |
| `Fls. 12/13` no meio da página | F4b só na borda |
| `https://www.planalto.gov.br/ccivil_03/leis/l8078.htm` | URL sem radical nem rótulo |
| `https://exemplo.jus.br/conferencia` no meio da página | só pelo radical: só na borda (pode ser o fim de uma citação quebrada) |
| `Acesse: https://www.inss.gov.br` | rótulo fraco sem radical |
| `Consulte https://exemplo.jus.br/jurisprudencia` | rótulo fraco sem radical |
| `Confira a íntegra da decisão em: https://www.stf.jus.br/noticia` | rótulo fraco (fora da lista de rótulos fortes) e sem radical |
| `Confira a cópia autenticada da procuração em: https://exemplo.com/x` | rótulo fraco: "autenticada" não torna o rótulo forte; a URL não tem radical |
| `Verifique o original do contrato em: https://exemplo.com/x` | rótulo fraco: "original" não torna o rótulo forte; a URL não tem radical |
| `Para validar a tese, confira o acórdão em: https://exemplo.com/x` | rótulo fraco: "Para validar" não está na lista; a URL não tem radical |
| `Verifique a autenticidade da nota fiscal em: https://exemplo.com/x` | rótulo fraco: frase da lista com palavras a mais ("da nota fiscal") |
| `Para conferir a autenticidade da CNH do autor, acesse: https://exemplo.com/x` | rótulo fraco: palavras a mais ("da CNH do autor") |
| `Para conferir o original da escritura em: https://exemplo.com/x` | rótulo fraco: palavras a mais ("da escritura") |
| `Para conferir o original, acesse: https://www.instagram.com/p/AbC123` | forma curta sem radical: pode ser a peça apontando a prova |
| `Verifique o documento em: https://exemplo.com/x` | rótulo fraco; a URL não tem radical |
| `Consulte o documento em: https://drive.google.com/file/d/xyz` | rótulo fraco; a URL não tem radical |
| `Acesse o documento juntado em https://exemplo.com/x` | rótulo fraco; a URL não tem radical |
| `Disponível em: https://www.exemplo.jus.br/noticias/verificacao-de-prazos` | rótulo de citação, fora da lista (o radical na URL não basta quando há rótulo de outro tipo) |
| `O documento pode ser conferido em https://exemplo.jus.br/autenticidade` | frase com sujeito: palavras fora do rótulo |
| `Código verificador` | rótulo sem código |
| `Código verificador: ABCDEFGH` | código sem dígito (e o rótulo não é CRC) |
| 63 caracteres hexadecimais | comprimento fora da lista |
| hash de 64 caracteres no meio da página | F5 só na borda (a1) |
| `[assinado: FULANO DE TAL]` | marcador |
| linha de 301 bytes com URL de conferência | passa do limite de tamanho |

Regra do rótulo, para a linha `Disponível em:`: se há texto antes da URL, esse texto tem de ser um rótulo da lista de F2. Rótulo fora da lista faz a linha ficar, mesmo com radical na URL.

## Ordem das regras

Em `cleanLinhas` (`formatter.go:177`):

0. Certificado de plataforma (`paginaCertificado`, `formatter.go:181`, só na Máxima): roda antes de tudo, sobre a página inteira. Se a página for certificado, ela vira `[certificado de assinatura eletrônica]` e nenhuma regra de linha roda, a H11 inclusive. A H11 não muda isso: um hash ou URL de conferência numa página de certificado já some com a página.

Depois, por linha:

1. H6 (`planoChancelas`): a linha que o H6 tira não passa pela H11.
2. Marcador de página, só símbolos, letra solta (H3b) e **H11**, na mesma condição da linha `formatter.go:214`: `level == NivelMaximo` e o `sai` de `saiPorConferencia(line, pos, len(lines), ctx)` (ver "Código"). A posição `pos` é a mesma que o H4 e o H6 usam.
3. H4 (bordas repetidas e timbre). Uma linha que a H11 tirou não entra em `jaVistas`. Isso não muda nada para o H4, porque ela também sairia nas páginas seguintes pela H11. A primeira ocorrência da F6, que a H11 deixa, não passa pelo H4 (ver F6).
4. H9 (`refluir`) sobre o que sobrou.

Pontos de contato:

- **H6, cauda:** hoje a cauda que o H6 deixa depois do marcador entra no texto sem filtro (`formatter.go:209-211`). Na Máxima, ela passa a passar pela H11 com a posição da última linha da chancela (ver "Código"). Se casar, sai. Exemplo: `... código CRC 1A2B3C4D. https://exemplo.jus.br/autenticidade` vira só o marcador. Na Padrão, a cauda continua entrando como hoje.
- **H6, marcador:** o marcador `[assinado: ...]` nunca casa (`linhaMarcador`).
- **H9:** a linha tirada não separa mais os vizinhos. Se a linha de cima e a de baixo forem do mesmo parágrafo, o H9 as junta. A junção resultante é medida (métrica de junções novas do H9, na medição abaixo). As regras do H9 continuam as mesmas (lista, tabela e marcador não juntam).
- **H7:** não muda. A página que a H11 esvaziou e que é duplicata continua virando referência, como hoje.
- **Página vazia:** se a H11 tirar todas as linhas, a página não emite `<pag>` (comportamento atual, `formatter.go:640`). A leitura do documento (`Leitura`) é decidida no pipeline e não muda.

## Fontes

A H11 vale para PDF nativo, OCR e HTML, porque `cleanLinhas` roda por página sem olhar a origem.

- **HTML do eproc:** o bloco de assinatura com "código verificador N e do código CRC X" já é do H6. A H11 pega só código ou URL em linha própria.
- **OCR:** um código lido errado não casa (comprimento, alfabeto, espaço no meio) e fica. Não há tolerância a erro de OCR: ela traria falso positivo.

## Relatório de limpeza e telemetria

`models.LimpezaRelatorio` (`internal/models/relatorio.go:7`) só tem bytes e tokens antes e depois, sem contagem por regra. A H11 entra nesses totais e em nada mais. A telemetria e o painel não mudam. A medição por família fica no medidor, que é local.

## Interface e documentos

- O texto da Máxima na interface ("Padrão + ruído de OCR e parágrafos contínuos") não muda: código de conferência é ruído e cabe na frase.
- O `README.md` (linhas 56 e 233) ganha "e códigos de conferência" na descrição da Máxima.
- O desenho de 2026-11-08 ganha um parágrafo na seção Máxima apontando para esta spec.

## Código

- Em `internal/etl/higienizacao.go`:
  - `familiaConferencia(l string, borda bool) string`, sem estado, que devolve `""` quando a linha não casa, ou o id da família (`codigo`, `url`, `url_radical`, `pagina`, `folha`, `hash`, `pje`; `misto` para mais de um segmento). `url_radical` é a URL que casou só pelo radical. Para `pje`, diz só que a linha tem a forma do rodapé, sem decidir se é a primeira.
  - `rodapePJe(l string) (id string, ok bool)`, que devolve o N da F6.
  - `saiPorConferencia(l string, pos, n int, ctx *ctxDocumento) (sai, primeiraPJe bool)`: calcula `borda` pela janela do H6 e chama `familiaConferencia`. Para `pje`, consulta `ctx.pjeVistos` com o id: sai se o id já foi visto no documento; na primeira vez, deixa a linha, devolve `primeiraPJe = true` e grava o id, menos quando `ctx.paginaDuplicada` (ver F6, "Página duplicada (H7) não avança `pjeVistos`"). Com `ctx` nulo, `pje` não sai e `primeiraPJe` é falso.
  - No laço de `cleanLinhas`, com `primeiraPJe`, a linha entra em `cleanedLines` e o laço segue para a próxima, sem a consulta ao H4 (ver F6, "A primeira ocorrência não passa pelo H4").
- Em `ctxDocumento` (`higienizacao.go:19`), dois campos novos: `pjeVistos map[string]bool`, criado sob demanda como `assinados`, e `paginaDuplicada bool`, que o formatter liga só durante o `cleanLinhas` de uma página que `h7.paginas` marca como duplicata.
- Em `cleanLinhas`, o laço de `formatter.go:198-226` ganha um desvio novo no trecho da cauda (`formatter.go:209-211`): só quando `level == NivelMaximo`, a cauda `c` de `caudas[pos]` só entra se o `sai` de `saiPorConferencia(c, pos, len(lines), ctx)` for falso. Aqui `pos` é o `t.fim` da troca do H6, a última linha da chancela, que fica sempre dentro da janela de borda. Na Padrão, o trecho fica como está.
- Regexes compiladas uma vez, no pacote, como as de `chancelas`.
- O medidor chama `familiaConferencia` direto: assim mede o código de produção, sem copiar regex.

## Testes (todos com dados fictícios)

Em `internal/etl/higienizacao_test.go`, no estilo de `TestLinhaLetraSolta` e `TestMaxima_TiraLetraSolta`:

1. `TestFamiliaConferencia`: tabela com as duas listas de exemplos acima, cada linha com a família esperada (ou `""`), com `borda` verdadeiro e falso.
2. `TestMaxima_TiraCodigoConferencia`: página com conteúdo e, no miolo, F1, F2 com rótulo forte (`Conferência do documento em: https://exemplo.com/x`, sem radical), F3 e F4a; a Máxima tira as quatro linhas e mantém o resto. As 10 frases da lista são cobertas no miolo, com e sem acento e em caixa alta:
   - forma longa, 13 linhas, cada uma com URL sem radical (`https://exemplo.com/x`), saem:
     - as 5 frases que terminam em `documento` (`Autenticidade do documento`, `Autenticação do documento`, `Conferência do documento`, `Validação do documento`, `Verificação do documento`);
     - as 4 frases curtas que aceitam complemento (`Para conferir o original`, `Para conferir a autenticidade`, `Para verificar a autenticidade`, `Verifique a autenticidade`), cada uma com `do documento` e com `deste documento` (4 × 2 = 8 linhas). `Autenticidade:` não aceita complemento;
   - as cinco de forma curta sem complemento, cada uma com URL de radical (`https://exemplo.jus.br/conferencia`): saem;
   - as mesmas cinco de forma curta com URL sem radical (`https://exemplo.com/x`): ficam.

   O caso do e-SAJ, `Para conferir o original, acesse o site https://esaj.exemplo.jus.br/pastadigital/pg/abrirConferenciaDocumento.do`, sai no miolo (radical `confer`).
3. `TestPadrao_NaoTiraCodigoConferencia`: a mesma página na Padrão sai igual à de hoje (só o marcador de página antigo atua).
4. `TestMaxima_SoNaBorda`: numa página de 20 linhas, cada item "só na borda" fica na linha 7 (miolo) e sai na penúltima linha: hash sem rótulo, `Fls. 5/12`, URL de conferência sem rótulo (`https://exemplo.jus.br/conferencia`) e URLs com rótulo fraco e radical (`Acesse: https://exemplo.jus.br/conferencia` e `Verifique o original do contrato em: https://exemplo.jus.br/conferencia`, que tem "original" mas fica fraco). Controle: a mesma URL com rótulo forte (`Verifique a autenticidade em: https://exemplo.jus.br/conferencia`) sai também na linha 7. Outro caso: `Disponível em:` na linha 6 e `https://exemplo.jus.br/conferencia` na linha 7; as duas ficam.
5. `TestMaxima_ConferenciaFalsoPositivo`: página com CNJ, CPF, CNPJ, valor, data, competência, "fls." em frase, `Fls. 45`, URL de lei, URL citada com "Disponível em:", e as cinco linhas de rótulo fraco sem radical da tabela "Ficam" (`Confira a íntegra da decisão em: https://www.stf.jus.br/noticia`, `Confira a cópia autenticada da procuração em: https://exemplo.com/x`, `Verifique o original do contrato em: https://exemplo.com/x`, `Verifique o documento em: https://exemplo.com/x`, `Consulte o documento em: https://drive.google.com/file/d/xyz`), `Acesse o documento juntado em https://exemplo.com/x` e os quatro rótulos com palavras a mais (`Para validar a tese, confira o acórdão em:`, `Verifique a autenticidade da nota fiscal em:`, `Para conferir a autenticidade da CNH do autor, acesse:`, `Para conferir o original da escritura em:`, cada um seguido de `https://exemplo.com/x`), `Para conferir o original, acesse: https://www.instagram.com/p/AbC123`, todas repetidas também na borda; a Máxima não tira nenhuma (fora o que H3b e H9 já fazem).
6. `TestMaxima_ConferenciaNaoTocaMarcador`: `[assinado: ...]` e `[conteúdo idêntico a: ...]` ficam.
7. `TestMaxima_ConferenciaDepoisDaChancela`: chancela do eproc na borda seguida de URL de conferência na linha de baixo; sai o marcador `[assinado: ...]` e a URL some. Caso da cauda: a chancela termina em "código CRC 1A2B3C4D." e a mesma linha segue com `https://exemplo.jus.br/autenticidade`; na Máxima sai só o marcador; na Padrão sai o marcador seguido da URL, como hoje. Controle: uma cauda de texto comum ("Intime-se.") fica nos dois níveis.
8. `TestMaxima_ConferenciaJuntaParagrafo`: linha longa sem ponto final, `Código verificador: 4000123456`, linha com minúscula; a saída é um parágrafo só.
9. `TestMaxima_ConferenciaLinhaLonga`: linha de 301 bytes com URL de conferência e rótulo fica.
10. `TestGerarSaida_ConferenciaReduzLimpeza`: duas entradas fictícias, A e B. A é um documento de 2 páginas de prosa com uma linha `Código verificador: 4000123456` e uma linha `Folha 1/2` em cada página. A prosa não repete nenhuma linha entre as páginas, para que o H4 não atue e o teste meça só a H11. B é A sem essas quatro linhas. Na Máxima, `GerarSaida(A).Limpeza.BytesDepois` é igual a `GerarSaida(B).Limpeza.BytesDepois`, e os dois iguais a um valor fixo escrito no teste. `BytesAntes` de A excede o de B pelos bytes das quatro linhas mais as quatro quebras de linha (`\n`) que as separavam. Na Padrão, `BytesDepois` de A é maior que o de B (a Padrão não tira as linhas).
11. `TestMaxima_PaginaSoDeCodigos`: em `GenerateConsolidatedOutput`, a página só com códigos não emite `<pag>`.
12. `TestMaxima_RodapePJe`: em `GenerateConsolidatedOutput`, um documento fictício de 4 páginas de 20 linhas. As páginas 1 a 3 terminam em `Num. 41234567 - Pág. N`; na página 4, o rodapé está na linha 7 de 20 (fora da janela do H4) e o OCR o leu como `Num. 41234567 - Pág. 40`. A Máxima deixa só o rodapé da página 1 e tira os outros três, inclusive o do miolo. Um segundo documento com o mesmo id começa do zero: a primeira ocorrência dele fica (estado por documento). Na página 2, no miolo, `(Num. 41234567 - Pág. 3)` e `Conforme Num. 41234567 - Pág. 3, o laudo concluiu.` ficam. Dois ids (F6, "A primeira ocorrência não passa pelo H4"): a página 3 tem, na linha 2 (borda do topo), `Num. 47654321 - Pág. 1`, de uma peça juntada; ele tem o mesmo número de dígitos do primeiro id e dá a mesma chave no H4. A Máxima deixa essa linha (primeira ocorrência do segundo id).
13. `TestPadrao_RodapePJeComoHoje`: o mesmo processo na Padrão sai byte a byte igual à saída de antes da H11: o H4 tira os rodapés das páginas 2 e 3 e deixa o da página 4 (miolo) e o da página 1. A linha `Num. 47654321 - Pág. 1` da página 3 também sai, pelo H4: é o limite de hoje, que a Padrão mantém.
14. `TestMaxima_RodapePJeNaoContaDuplicada` (F6, "Página duplicada (H7) não avança `pjeVistos`"): o evento 1 tem um documento cuja página 1 (200 runas ou mais) termina em `Num. 41234567 - Pág. 1`. O evento 2 tem um documento cuja página 1 é idêntica a essa (vira `[conteúdo idêntico a: ...]` pelo H7) e cuja página 2, de prosa própria, termina em `Num. 41234567 - Pág. 2`. Na Máxima, o rodapé da página 2 do evento 2 fica: a página duplicada não gravou o id.
15. `TestMaxima_RodapePJeSemCtx`: `cleanPage` com `ctx` nulo não tira o rodapé do PJe (falha segura) e continua tirando as outras famílias.

Os testes 1 e 5 ganham as linhas da F6 das tabelas de exemplos.

Benchmark: o `BenchmarkGenerateConsolidatedOutput/aggressive` (`internal/etl/formatter_bench_test.go:161`), antes e depois, com `-count=10` e benchstat. Aceita se o tempo do formatter não piorar mais que 5%. O `processoSintetico` (`formatter_bench_test.go`) não tem linha que case a H11: o "Página N de M" dele já sai pelo marcador de página, e o "fl. N" não tem total. O bench mede, portanto, o caminho de rejeição (pré-filtro e regex que não casam), que é o caso comum.

Saída fixada: o `TestGenerateConsolidatedOutput_SaidaFixada` (`formatter_bench_test.go:88`) tem de manter os 4 hashes, inclusive o da Máxima. Como o processo sintético não tem linha de conferência, um hash diferente quer dizer que a H11 pegou algo indevido; a correção é na regra, nunca no hash.

## Nova medição nos ZIPs reais (sessão principal)

O medidor é versionado: `internal/etl/medir_higienizacao_test.go`, com a build tag `medir`, fora do `go test ./...` (decisão do brief do plano, 2026-12-01; substitui o `zz_` local, que se perdeu). As saídas dele (cache, textos, contagens e amostra) ficam fora do repositório e nunca vão para commit. A sessão principal roda nos mesmos 11 ZIPs do relatório de 2026-11-26, com o cache `paginas.gob`, na branch com a H11 pronta e antes do merge.

### O que o medidor precisa expor

- Uma regra nova `H11_conferencia` em `cleanLinhasMedido`, atribuída por linha, chamando `familiaConferencia` de produção.
- A conferência atual continua: 0 divergências entre o medidor e `cleanLinhas` de produção, e nenhum byte sem regra.
- A Padrão medida antes e depois, que tem de dar os mesmos bytes, linha por linha.

### Métricas (só contagens, nenhum texto em `contagens.json`)

- Linhas e bytes tirados pela H11, no total e em % dos bytes da Máxima atual; tokens estimados.
- Por família (`codigo`, `url`, `pagina`, `folha`, `hash`, `pje`, `misto`), por posição (borda, miolo) e por origem da página (nativa, OCR, HTML).
- **Sobreposição com o H4**, por família, só informativa: das linhas que a H11 tirou, quantas o H4 também tiraria. Para isso o medidor mantém, por documento, uma cópia de `jaVistas` que evolui como se a H11 não existisse (simula o H4 sozinho); a linha conta como "o H4 tiraria" quando a chave está em `ctx.repetidas`, a linha está na janela de borda e a chave já está nessa cópia.
- **A única conta de ganho** é a diferença de bytes da Máxima, antes e depois da H11, sobre os mesmos ZIPs. Ela já é líquida (o que o H4 tirava sai dos dois lados) e é a que o critério 3 usa.
- Na F6, à parte: rodapés que ficaram por serem a primeira ocorrência do id no documento; dessas, quantas o H4 tiraria sem a proteção descrita em F6, "A primeira ocorrência não passa pelo H4" (chave repetida, na borda e já na cópia de `jaVistas`); rodapés tirados na borda e no miolo; documentos com rodapé do PJe; e, para acompanhar a decisão a5, quantos ids de rodapé aparecem citados ("Id." ou "Num." seguido do mesmo número) em outro documento do mesmo processo.
- Em `url`, à parte: quantas casaram com rótulo forte e quantas casaram só pelo radical (sem rótulo ou com rótulo fraco). Para isso, `familiaConferencia` devolve `url_radical` no segundo caso; o produto conta as duas como `url`.
- Linhas tiradas com sinal de conteúdo, pelos sinais do relatório anterior, exceto "dígito" (todo código tem dígito): CNJ, CPF/CNPJ, valor em reais, data, frase de 6 palavras ou mais, nome próprio. "Nome próprio" entra só aqui, na métrica, e na amostra de 30 por família; fica fora da leitura sem teto (ver a amostra), porque rótulos com maiúscula ("Código Verificador", "Para conferir o Original") o acionariam em quase toda linha.
- Páginas que a H11 esvaziou e documentos que ficaram sem nenhuma página com texto.
- Junções novas do H9 causadas pela linha tirada (vizinhos que antes ficavam separados).
- **Quase-casos**, para entender a distância até os 51.550 bytes do detector antigo: linhas que o detector `codigo_verificador` do relatório pegava e a H11 não pega, por motivo: linha com mais de 120 runas (o antigo tirava trecho), palavra fora do rótulo, rótulo fora da lista, fora da borda, hash de comprimento ou alfabeto fora da lista, URL sem radical, rótulo fraco, "Fls. N" sem total, competência. O detector antigo rodava depois do H9, então parte das linhas que ele via juntadas a H11 vê separadas: o quase-caso compara pela linha antes do H9.
- **Quase-caso "rótulo fraco"**: URL com rótulo fraco que ficou (sem radical, ou com radical fora da borda). O medidor agrega esses rótulos já normalizados (minúsculas, sem acento, espaços colapsados) e conta quantas vezes cada um aparece, para mostrar quais valem entrar na lista de rótulos fortes. A lista agregada vai para um arquivo local da pasta de saída, fora do `contagens.json` e de qualquer commit, porque o rótulo é texto do processo e pode trazer nome ("da CNH do autor"). No relatório entram só as contagens; um rótulo só entra na lista por decisão tomada depois dessa leitura.

### Amostra para leitura humana

- **Todas** as linhas tiradas que tiverem sinal de conteúdo (CNJ, CPF/CNPJ, valor, data, frase de 6 palavras ou mais), sem teto. "Nome próprio" não conta para esta leitura: sozinho, ele faria a amostra explodir com rótulos em maiúscula.
- **Todas** as URLs tiradas no miolo por rótulo forte, sem teto: é a única via pela qual uma URL sai fora da borda, e o falso positivo dela é uma citação.
- Das linhas tiradas sem esses sinais (com ou sem nome próprio), até 30 por família (`url` e `url_radical` contadas à parte), sorteadas com semente fixa. Na F6, até 30 tiradas no miolo à parte das 30 da borda, porque a posição livre é o ponto novo dela.
- Até 20 quase-casos por motivo, com a mesma semente.
- Tudo num `.jsonl` local da pasta de saída do medidor. O arquivo nunca entra em commit nem no relatório.
- A sessão principal lê a amostra e classifica cada linha: ruído ou conteúdo.

### Critério de aceite

A H11 entra se tudo isto valer:

1. 0 divergências entre medidor e produção, e a Padrão byte a byte igual.
2. 0 linhas de conteúdo entre as linhas tiradas lidas: todas as que têm sinal de conteúdo, todas as URLs tiradas no miolo por rótulo forte e a amostra das sem sinal, em todas as famílias.
3. Ganho de pelo menos 0,5% dos bytes da Máxima (o relatório esperava perto de 1%). Abaixo disso, a H11 **não entra**, mesmo sem falso positivo *(decidido pelo dono em 2026-12-01, a3)*. O ganho é o da regra inteira, todas as famílias somadas.
4. O benchmark do formatter na Máxima sem piora acima de 5%.

Uma linha de conteúdo na amostra derruba a família dela: ajusta-se o padrão e mede-se de novo, ou a família sai da regra.

O resultado vai como adendo ao relatório de precisão, com as mesmas regras de privacidade: só contagens, taxas e descrições de categoria.

## Riscos

- **Ganho menor que o esperado.** O detector antigo tirava trecho de linha longa e contava "fls." solto. A H11 só tira linha inteira, então o ganho pode ficar abaixo de 1%. Por outro lado, ela roda antes do H9 e vê separadas linhas que o detector antigo viu juntadas. A medição decide.
- **Rótulo fechado demais.** Um tribunal com outro rótulo ("Chave de autenticação") fica de fora. É falha segura; o quase-caso "rótulo fraco" mostra quais rótulos valem a pena incluir.
- **Rótulo forte em citação.** Uma peça pode escrever, sozinha na linha, "Verifique a autenticidade em: <URL>" para mandar o juiz conferir um documento de terceiro; como o rótulo forte vale em qualquer posição, essa linha sairia. Mitigação: o rótulo forte é o rótulo inteiro, numa forma fixa de 10 frases, e qualquer palavra a mais ("da nota fiscal", "da CNH do autor") o deixa fraco; e toda URL tirada no miolo por rótulo forte vai para leitura humana sem teto, e uma só com conteúdo derruba a família.
- **Radical na URL.** Uma URL citada numa petição, sozinha na linha e com `valid` ou `verific` no caminho, sairia. Por isso a URL só pelo radical sai só na borda, onde a citação quebrada ("Disponível em:" numa linha, a URL na seguinte) é rara. Mesmo na borda pode acontecer, por exemplo numa nota de rodapé; a contagem à parte de `url_radical` e a amostra dela mostram se acontece.
- **Competência.** A exceção de 1900-2099 cobre a folha de pagamento; um "Folha 5/1999" de processo grande seria lido como competência e ficaria. Falha segura.
- **Desempenho.** Mais uma regex por linha na Máxima. O pré-filtro e o limite de 300 bytes seguram o custo; o benchmark confere.
- **F6 com pouco ganho.** O H4 já tira a maior parte dos rodapés repetidos, e a F6 deixa a primeira ocorrência. O ganho dela é só o que o H4 não alcança (miolo, documentos com menos de 60% de rodapé, dígito do OCR). A métrica de sobreposição com o H4, por família, mostra quanto é.
- **F6 e o id do documento.** Se a F6 tirasse todas as ocorrências, o `.txt` perderia a ligação entre o id que as peças citam e o documento. A primeira ocorrência fica por isso (a5).

## Decisões do dono (2026-12-01)

- **a1.** Hash sem rótulo e folha abreviada (`Fls. 5/12`) saem só nas bordas da página.
- **a2.** "Fls. 45" sozinho, sem total, fica.
- **a3.** Ganho abaixo de 0,5% sem falso positivo: a regra não entra.
- **a4.** O rodapé do PJe "Num. N - Pág. P" entra, como F6.
- **a5.** Na F6, a primeira ocorrência de cada id no documento fica; as seguintes saem.

## Fora do escopo

Plano de implementação, código de produção, mudança na Padrão e qualquer outra regra nova.
