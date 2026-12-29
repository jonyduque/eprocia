// Catálogo de tipos (F-AC-13): o componente EtiquetasTipos.svelte no lugar do
// campo de texto "Omitir documentos dos tipos" (spec 2026-12-28, seção 5.2).
// Rodar com: node --test frontend/etiquetas-tipos.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import * as textos from './src/lib/textos.js';

const raiz = dirname(fileURLToPath(import.meta.url));
const ler = (...p) => readFileSync(join(raiz, ...p), 'utf8').replace(/\r\n/g, '\n');
const caminhoEtiquetas = join(raiz, 'src', 'components', 'EtiquetasTipos.svelte');
const etiquetas = existsSync(caminhoEtiquetas) ? ler('src', 'components', 'EtiquetasTipos.svelte') : '';
const settings = ler('src', 'components', 'Settings.svelte');
const app = ler('src', 'App.svelte');

function script(f) {
  return f.slice(f.indexOf('<script>'), f.indexOf('</script>'));
}

function marcacao(f) {
  const i = f.indexOf('</script>');
  const fim = f.indexOf('<style>', i);
  return f.slice(i + '</script>'.length, fim < 0 ? undefined : fim);
}

// A tag de abertura que contém a marca (do '<' anterior até o '>' que a fecha,
// pulando os '>' dentro de chaves).
function tag(f, marca) {
  const i = f.indexOf(marca);
  assert.ok(i >= 0, `${marca} não encontrado`);
  const ini = f.lastIndexOf('<', i);
  let prof = 0;
  for (let j = ini; j < f.length; j++) {
    if (f[j] === '{') prof++;
    else if (f[j] === '}') prof--;
    else if (f[j] === '>' && prof === 0) return f.slice(ini, j + 1);
  }
  throw new Error(`tag de ${marca} sem fim`);
}

// Corpo de uma função (do '{' que abre até o '}' que o fecha).
function corpo(f, assinatura) {
  const i = f.indexOf(assinatura);
  assert.ok(i >= 0, `${assinatura} não encontrado`);
  const ini = f.indexOf('{', i);
  let prof = 0;
  for (let j = ini; j < f.length; j++) {
    if (f[j] === '{') prof++;
    else if (f[j] === '}' && --prof === 0) return f.slice(ini, j + 1);
  }
  throw new Error(`${assinatura} sem fim`);
}

function botoesDaEtiqueta() {
  const m = marcacao(etiquetas);
  return ['codigo', 'salvar', 'excluir'].map((p) => {
    const marcas = [...m.matchAll(new RegExp(`data-papel="${p}"`, 'g'))];
    assert.ok(marcas.length > 0, `botão ${p} não encontrado`);
    return marcas.map((x) => tagEm(m, x.index));
  });
}

function tagEm(f, i) {
  const ini = f.lastIndexOf('<', i);
  let prof = 0;
  for (let j = ini; j < f.length; j++) {
    if (f[j] === '{') prof++;
    else if (f[j] === '}') prof--;
    else if (f[j] === '>' && prof === 0) return f.slice(ini, j + 1);
  }
  throw new Error('tag sem fim');
}

test('componente existe', () => {
  assert.ok(existsSync(caminhoEtiquetas), 'EtiquetasTipos.svelte ausente');
});

test('Settings sem o campo de texto e com <EtiquetasTipos> ligado', () => {
  for (const s of ['id="omitir-tipos"', 'normalizarTipos', 'omitirTexto', 'omitirCarregado', 'PLACEHOLDER_OMITIR_TIPOS']) {
    assert.ok(!settings.includes(s), `Settings ainda tem ${s}`);
  }
  const t = tag(settings, '<EtiquetasTipos');
  assert.match(t, /bind:config\b/);
  assert.match(t, /visivel=\{painelAberto && !recolhidas\.processamento\}/);
  for (const p of ['gravarOmitir=', 'confirmarPadrao=', 'avisar=', 'recarregarConfig=']) assert.ok(t.includes(p), p);
  assert.match(settings, /import EtiquetasTipos from '\.\/EtiquetasTipos\.svelte'/);
  assert.match(settings, /export let painelAberto\b/);
  assert.match(tag(app, '<Settings'), /painelAberto=\{!sidebarCollapsed\}/);
  assert.equal('PLACEHOLDER_OMITIR_TIPOS' in textos, false);
});

test('Settings: handleSave devolve true/false, gravarOmitir e confirmarPadrao', () => {
  const s = script(settings);
  assert.match(s, /async function handleSave\(campo, frase = null\)/);
  const hs = corpo(s, 'async function handleSave(');
  assert.match(hs, /anunciar\(frase \?\? ROTULO_CAMPO\[campo\] \+ ': salvo'\)/);
  assert.match(hs, /return true;/);
  assert.match(hs, /await aoFalharSalvar\(\);\s*return false;/);
  assert.match(corpo(s, 'function gravarOmitir('), /config\.omitir_tipos = lista;\s*return handleSave\('omitir', frase\);/);
  const cp = corpo(s, 'function confirmarPadrao(');
  assert.match(cp, /confirmacao\.mostrar\('padrao'\)/);
  assert.match(cp, /anunciar\(frase\)/);
  assert.match(s, /padrao: TIPOS\.listaPadrao/);
});

test('grupo, rótulo e ajuda', () => {
  const m = marcacao(etiquetas);
  const g = tag(m, 'id="etiquetas-tipos"');
  assert.match(g, /^<div/);
  assert.match(g, /role="group"/);
  assert.match(g, /aria-labelledby="rotulo-omitir"/);
  assert.match(g, /aria-describedby="ajuda-omitir"/);
  const i = m.indexOf('<span id="rotulo-omitir" class="rotulo-campo">');
  assert.ok(i >= 0, 'rótulo');
  const rotulo = m.slice(i, m.indexOf('</span>\n', m.indexOf('<Salvo campo="padrao"', i)));
  assert.match(rotulo, /<Icone icone=\{EyeOff\} tamanho=\{14\}/);
  assert.match(rotulo, /\{TIPOS\.rotulo\}/);
  assert.match(rotulo, /<Salvo campo="omitir" \{confirmado\} \/>/);
  assert.match(rotulo, /<Salvo campo="padrao" \{confirmado\} \/>/);
  assert.match(m, /<p class="help-text" id="ajuda-omitir">\{TIPOS\.ajuda\}<\/p>/);
});

test('botão do código', () => {
  const [[b]] = botoesDaEtiqueta();
  assert.match(b, /^<button/);
  assert.match(b, /type="button"/);
  assert.match(b, /aria-pressed=\{ehAtivo\(et\.codigo, config\.omitir_tipos\)\}/);
  assert.match(b, /aria-label=\{rotuloOmitir\(et\.codigo\)\}/);
  assert.match(b, /title=/);
  assert.match(b, /aria-describedby=/);
  // Ids das descrições pelo índice, nunca pelo código (que pode ter espaço).
  assert.match(marcacao(etiquetas), /<span class="sr-only" id="desc-tipo-\{i\}">\{descricaoEtiqueta\(et\)\}<\/span>/);
  assert.doesNotMatch(marcacao(etiquetas), /id="[^"]*\{et\.codigo/);
});

test('ícones: imports, 12 px, nomes e ordem código, salvar, excluir', () => {
  assert.match(etiquetas, /import BookmarkPlus from 'lucide-svelte\/icons\/bookmark-plus'/);
  assert.match(etiquetas, /import X from 'lucide-svelte\/icons\/x'/);
  assert.match(etiquetas, /import Plus from 'lucide-svelte\/icons\/plus'/);
  assert.match(etiquetas, /import EyeOff from 'lucide-svelte\/icons\/eye-off'/);
  const m = marcacao(etiquetas);
  assert.match(m, /<Icone icone=\{BookmarkPlus\} tamanho=\{12\} \/>/);
  assert.match(m, /<Icone icone=\{X\} tamanho=\{12\} \/>/);
  for (const f of ['rotuloSalvarPadrao', 'rotuloExcluirPadrao', 'rotuloEsquecer', 'rotuloRemover']) {
    assert.match(m, new RegExp(`aria-label=\\{[^}]*${f}\\(`), `${f} no aria-label`);
    assert.match(m, new RegExp(`title=\\{[^}]*${f}\\(`), `${f} no title`);
  }
  const ic = m.indexOf('data-papel="codigo"');
  const is = m.indexOf('data-papel="salvar"');
  const ie = m.indexOf('data-papel="excluir"');
  assert.ok(ic < is && is < ie, 'ordem código, salvar, excluir');
  assert.match(m, /\{#if iconesDaEtiqueta\(et\)\.salvar\}/);
});

test('trava: aria-disabled com travada( nos três botões; handler começa por trava.tentar(', () => {
  for (const grupo of botoesDaEtiqueta()) {
    for (const b of grupo) {
      assert.match(b, /aria-disabled=\{[^}]*trava\.travada\(et\.codigo\)/, b);
      assert.doesNotMatch(b, /\sdisabled[=\s>]/, b);
    }
  }
  const h = corpo(script(etiquetas), 'async function acionar(');
  assert.match(h, /^\{\s*if \(!trava\.tentar\(et\.codigo\)\) return false;/);
  assert.match(h, /trava\.soltar\(et\.codigo\)/);
  assert.match(h, /executarAcao\(/);
  assert.match(h, /focoAoSumir\(/);
  assert.match(h, /await tick\(\)/);
});

test('protegido: ícones de catálogo com aria-disabled, dica no title e no describedby; Remover não depende dele', () => {
  const m = marcacao(etiquetas);
  const [, salvar, excluir] = botoesDaEtiqueta();
  assert.match(salvar[0], /aria-disabled=\{[^}]*visao\.protegido/);
  assert.match(salvar[0], /title=\{visao\.protegido \? DICA_CATALOGO_PROTEGIDO :/);
  assert.match(salvar[0], /aria-describedby=\{visao\.protegido \? 'dica-catalogo-protegido' : undefined\}/);
  // O ramo do "Remover" vem primeiro e não cita protegido; o outro, sim.
  const ini = m.indexOf("{#if iconesDaEtiqueta(et).excluir === 'remover'}");
  assert.ok(ini >= 0, 'ramo do remover');
  const senao = m.indexOf('{:else}', ini);
  const fim = m.indexOf('{/if}', senao);
  const remover = m.slice(ini, senao);
  const catalogo = m.slice(senao, fim);
  assert.match(remover, /rotuloRemover\(/);
  assert.doesNotMatch(remover, /protegido/);
  assert.equal(excluir.length, 2);
  assert.match(catalogo, /aria-disabled=\{[^}]*visao\.protegido/);
  assert.match(catalogo, /title=\{visao\.protegido \? DICA_CATALOGO_PROTEGIDO :/);
  assert.match(catalogo, /aria-describedby=\{visao\.protegido \? 'dica-catalogo-protegido' : undefined\}/);
  assert.match(m, /<span class="sr-only" id="dica-catalogo-protegido">\{DICA_CATALOGO_PROTEGIDO\}<\/span>/);
  assert.match(corpo(script(etiquetas), 'async function acionar('), /protegido: visao\.protegido/);
});

test('evento e visibilidade: abrir só na transição', () => {
  const s = script(etiquetas);
  assert.match(s, /import \{[^}]*criarVisibilidade[^}]*\} from '\.\.\/lib\/tipos\.js'/);
  assert.match(s, /const visibilidade = criarVisibilidade\(\);/);
  assert.match(s, /\$: if \(visibilidade\.mudou\(visivel\)\) abrir\(\);/);
  assert.match(s, /EventsOn\('tipos:catalogo', aoCatalogo\)/);
  assert.match(s, /import \{ EventsOn \} from '\.\.\/wailsjs\/runtime\/runtime\.js'/);
  assert.match(corpo(s, 'onDestroy('), /cancelarCatalogo/);
  const ab = corpo(s, 'async function abrir(');
  assert.match(ab, /GetTiposConhecidos\(\)/);
  assert.match(ab, /verTodos = false/);
  assert.match(ab, /juntarTipos\(/);
  assert.match(ab, /aVista\(/);
  // Duas aberturas em curso: o retorno da mais antiga é descartado antes de
  // tocar em visao, lista e aVistaAgora.
  assert.match(s, /const aberturas = criarAberturas\(\);/);
  assert.match(s, /import \{[^}]*criarAberturas[^}]*\} from '\.\.\/lib\/tipos\.js'/);
  assert.match(ab, /^\{\s*const abertura = aberturas\.nova\(\);\s*const v = await lerVisao\(\(\) => GetTiposConhecidos\(\)\);/);
  const descarte = ab.indexOf('if (!aberturas.vale(abertura)) return;');
  assert.ok(descarte > 0, 'abrir sem descarte da abertura antiga');
  for (const atrib of ['visao = v', 'lista = ', 'aVistaAgora = ', 'verTodos = false']) {
    assert.ok(ab.indexOf(atrib) > descarte, `${atrib} antes do descarte`);
  }
  // Nenhum outro $: chama abrir (mudar a config com a lista visível não reordena).
  const reativos = s.split('\n').filter((l) => /^\s*\$:/.test(l));
  assert.equal(reativos.filter((l) => l.includes('abrir(')).length, 1);
  const ac = corpo(s, 'async function aoCatalogo(');
  assert.match(ac, /if \(!visivel\) return;/);
  assert.match(ac, /acrescentarNovos\(/);
  assert.match(marcacao(etiquetas), /ehAtivo\(et\.codigo, config\.omitir_tipos\)/);
});

test('Ver todos', () => {
  const m = marcacao(etiquetas);
  assert.match(m, /\{#if ocultas > 0 \|\| verTodos\}/);
  const b = tag(m, 'aria-controls="etiquetas-tipos"');
  assert.match(b, /aria-expanded=\{verTodos\}/);
  assert.match(m, /textoVerTodos\(ocultas\)/);
  assert.match(m, /TIPOS\.verMenos/);
});

test('campo "Outro código" e Adicionar', () => {
  const m = marcacao(etiquetas);
  const c = tag(m, 'type="text"');
  assert.match(c, /^<input/);
  assert.match(c, /aria-label=\{TIPOS\.outroCodigoRotulo\}/);
  assert.match(c, /placeholder=\{TIPOS\.outroCodigo\}/);
  assert.match(c, /aria-invalid=/);
  assert.match(c, /aria-describedby="ajuda-outro-codigo"/);
  assert.match(c, /on:keydown=\{[^}]*'Enter'/);
  assert.match(c, /on:input=/);
  assert.match(m, /<p class="help-text" id="ajuda-outro-codigo">/);
  const i = m.indexOf('{TIPOS.adicionar}');
  assert.ok(i > 0, 'botão Adicionar');
  const botao = m.slice(m.lastIndexOf('<button', i), i);
  assert.match(botao, /<Icone icone=\{Plus\} tamanho=\{12\} \/>/);
  const ad = corpo(script(etiquetas), 'async function adicionar(');
  assert.match(ad, /entradaOutroCodigo\(texto, lista, config\.omitir_tipos, \(c\) => trava\.travada\(c\)\)/);
  assert.match(ad, /gravarOmitir\(/);
  assert.match(ad, /recarregarConfig\(\)/);
});

test('D9: "Outro código" já presente ativa a etiqueta existente, sem duplicar', () => {
  const ad = corpo(script(etiquetas), 'async function adicionar(');
  const i = ad.indexOf("if (entrada.acao === 'existente') {");
  assert.ok(i >= 0, 'ramo do existente');
  const ramo = corpo(ad.slice(i), "if (entrada.acao === 'existente')");
  // Vai antes da gravação, termina com return e não grava OmitirTipos por conta própria.
  assert.ok(i < ad.indexOf('gravarOmitir('), 'existente depois do gravarOmitir');
  assert.match(ramo, /return;\s*\}$/);
  assert.doesNotMatch(ramo, /gravarOmitir\(|lista = \[/);
  assert.match(ramo, /porAVista\(existente\.codigo\)/);
  // Etiqueta travada (ação em curso): limpa o campo e põe o foco nela, sem
  // chamar o binding de novo (o acionar devolveria false e o texto ficaria).
  const j = ramo.indexOf('if (entrada.emCurso) {');
  assert.ok(j >= 0, 'ramo do emCurso');
  const emCurso = corpo(ramo.slice(j), 'if (entrada.emCurso)');
  assert.ok(j < ramo.indexOf('await acionar('), 'emCurso depois do acionar');
  assert.doesNotMatch(emCurso, /acionar\(|gravarOmitir\(|SalvarTipoPadrao|ExcluirTipoPadrao|EsquecerTipo/);
  assert.match(emCurso, /texto = '';/);
  assert.match(emCurso, /botaoDe\(existente\.codigo, 'codigo'\)\?\.focus\(\);/);
  assert.match(emCurso, /return;\s*\}$/);
  assert.match(ramo, /if \(entrada\.ativar\) ok = await acionar\(existente, 'alternar', botaoDe\(existente\.codigo, 'codigo'\), corte\);/);
  assert.match(ramo, /botaoDe\(existente\.codigo, 'codigo'\)\?\.focus\(\);/);
  // Já ativa: não há "omitido"; anuncia só a frase do corte (spec §5.3).
  assert.match(ramo, /if \(corte\) anunciar\(fraseComCorte\('', corte\)\);/);
  // O campo só é limpo depois de gravar; na falha, o texto digitado fica.
  assert.equal((ramo.match(/texto = ''/g) || []).length, 2);
  assert.match(ramo, /if \(ok\) \{\s*texto = '';\s*fraseCorte = corte;\s*\}/);
});

test('D9 e campo: a frase do corte entra no anúncio do "omitido"', () => {
  const s = script(etiquetas);
  assert.match(s, /export let anunciar = /);
  assert.match(tag(settings, '<EtiquetasTipos'), /anunciar=\{anunciar\}/);
  const h = corpo(s, 'async function acionar(');
  assert.match(s, /async function acionar\(et, acao, botao, corte = ''\)/);
  assert.match(h, /gravarOmitir: \(lista, frase\) => gravarOmitir\(lista, fraseComCorte\(frase, corte\)\)/);
  assert.match(h, /return true;/);
  assert.match(h, /if \(!r\.ok\) \{[\s\S]*?return false;/);
  const ad = corpo(s, 'async function adicionar(');
  // O anúncio usa o código que o Go devolveu (EXTR, não extr): o gravarOmitir
  // não anuncia (frase ''), e o "omitido" vai depois do recarregarConfig.
  assert.match(ad, /gravarOmitir\(\[\.\.\.\(config\.omitir_tipos \?\? \[\]\), codigo\], ''\)/);
  const k = ad.indexOf('const gravado = ');
  assert.ok(k > ad.indexOf('await recarregarConfig()'), 'gravado antes do recarregarConfig');
  const anuncio = ad.indexOf('anunciar(fraseComCorte(anuncioOmitido(gravado), corte));');
  assert.ok(anuncio > k, 'anúncio do omitido sem o código gravado');
  assert.doesNotMatch(etiquetas, /maiusculasDoGo/);
  // Código novo: o campo só é limpo depois do gravarOmitir que deu certo.
  const i = ad.indexOf('if (!ok) return;');
  assert.ok(i > 0, 'adicionar sem "if (!ok) return;"');
  assert.ok(ad.lastIndexOf("texto = ''") > i, "o campo é limpo antes de conferir o gravarOmitir");
});

test('ARIA só a permitida (R5.4.1)', () => {
  const m = marcacao(etiquetas);
  const papeis = [...m.matchAll(/role="([^"]*)"/g)].map((x) => x[1]);
  assert.deepEqual(papeis, ['group']);
  const permitidos = new Set(['aria-pressed', 'aria-expanded', 'aria-describedby', 'aria-labelledby', 'aria-controls',
    'aria-invalid', 'aria-disabled', 'aria-label', 'aria-hidden']);
  for (const [a] of m.matchAll(/aria-[a-z]+/g)) assert.ok(permitidos.has(a), a);
  assert.doesNotMatch(m, /tabindex/);
});

test('textos vêm de textos.js: nenhum literal entre > e < no markup', () => {
  let m = marcacao(etiquetas).replace(/<!--[\s\S]*?-->/g, '');
  // Tira as expressões {…} (de dentro para fora): sobram só tags e texto solto.
  for (let antes = ''; antes !== m; ) {
    antes = m;
    m = m.replace(/\{[^{}]*\}/g, '');
  }
  assert.ok(m.includes('<button'), 'markup vazio');
  const soltos = [...m.matchAll(/>([^<>]*)</g)].map((x) => x[1].trim()).filter(Boolean);
  assert.deepEqual(soltos, []);
});

// --- Task 10: aparência, código longo, foco e entrada (spec 5.2) -------------

// Ajudantes copiados de densidade.test.mjs.
function estilo(texto) {
  const i = texto.indexOf('<style>');
  return texto.slice(i, texto.indexOf('</style>', i));
}

function regra(texto, seletor) {
  const esc = seletor.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const m = texto.match(new RegExp(`(?:^|[\\s}])${esc}\\s*\\{([^}]*)\\}`));
  assert.ok(m, `${seletor} ausente`);
  return m[1];
}

const px = (bloco, prop) => {
  const m = bloco.match(new RegExp(`(?:^|[\\s;])${prop}:\\s*([^;]+);`));
  return m ? m[1].trim() : null;
};

test('aparência da etiqueta: 24 px, até 256 px, raio 4, borda forte, --fs-meta', () => {
  const r = regra(estilo(etiquetas), '.etiqueta');
  assert.equal(px(r, 'height'), '24px');
  assert.equal(px(r, 'max-width'), '256px');
  assert.equal(px(r, 'border-radius'), '4px');
  assert.equal(px(r, 'border'), '1px solid var(--border-strong)');
  assert.equal(px(r, 'font-size'), 'var(--fs-meta)');
  assert.equal(px(r, 'color'), 'var(--text-primary)');
});

test('etiqueta ativa: fundo, borda e texto de destaque em 600', () => {
  const r = regra(estilo(etiquetas), '.etiqueta.ativa');
  assert.equal(px(r, 'background-color'), 'var(--accent-soft)');
  assert.equal(px(r, 'border-color'), 'var(--accent-line)');
  assert.equal(px(r, 'color'), 'var(--accent-text)');
  assert.equal(px(r, 'font-weight'), '600');
});

test('"ainda não visto" com borda tracejada, além do texto acessível', () => {
  assert.equal(px(regra(estilo(etiquetas), '.etiqueta.nao-visto'), 'border-style'), 'dashed');
});

test('código longo: só o desenho é cortado; aria-label e title levam o código inteiro', () => {
  const s = estilo(etiquetas);
  const t = regra(s, '.codigo-texto');
  assert.equal(px(t, 'min-width'), '0');
  assert.equal(px(t, 'overflow'), 'hidden');
  assert.equal(px(t, 'white-space'), 'nowrap');
  assert.equal(px(t, 'text-overflow'), 'ellipsis');
  // O botão do código também encolhe; os ícones nunca.
  assert.equal(px(regra(s, '.etiqueta-codigo'), 'min-width'), '0');
  const m = marcacao(etiquetas);
  for (const marca of ['data-papel="codigo"', 'data-papel="salvar"', 'data-papel="excluir"']) {
    for (const x of m.matchAll(new RegExp(marca, 'g'))) {
      const b = tag(m.slice(m.lastIndexOf('<button', x.index)), marca);
      assert.match(b, /aria-label=\{rotulo\w+\(et\.codigo\)|aria-label=\{et\.padrao \? rotuloExcluirPadrao\(et\.codigo\) : rotuloEsquecer\(et\.codigo\)\}/, marca);
      assert.match(b, /title=\{/, marca);
      assert.doesNotMatch(b, /slice|substring|substr\b|truncar|abreviar/, marca);
    }
  }
  assert.doesNotMatch(m, /et\.codigo\.(slice|substring|substr)\b/);
  assert.doesNotMatch(script(etiquetas), /truncar|abreviar/);
});

test('ícone num alvo de 24x24 px que não encolhe, com divisória --border depois do código', () => {
  const s = estilo(etiquetas);
  const r = regra(s, '.etiqueta-icone');
  assert.equal(px(r, 'width'), '24px');
  assert.equal(px(r, 'height'), '24px');
  assert.equal(px(r, 'flex'), 'none');
  assert.equal(px(r, 'margin'), '-1px 0');
  // O botão do código também tem 24 px de alvo: a borda de 1 px da etiqueta
  // tiraria 2 px de um height: 100% (22 px), e a margem negativa a compensa.
  const c = regra(s, '.etiqueta-codigo');
  assert.equal(px(c, 'height'), '24px');
  assert.equal(px(c, 'margin'), '-1px 0');
  // Toda etiqueta tem ao menos o excluir: a borda à direita do código fica
  // sempre entre ele e o primeiro ícone, e só ali (uma divisória só).
  assert.equal(px(regra(s, '.etiqueta-codigo'), 'border-right'), '1px solid var(--border)');
  assert.equal(px(r, 'border-left'), null);
});

test('foco: anel global de --focus-ring, afastado para dentro na etiqueta', () => {
  const r = regra(estilo(etiquetas), '.etiqueta button:focus-visible');
  assert.equal(px(r, 'outline-offset'), '-2px');
  // O outline vem da regra global (style.css), não de uma cor própria.
  assert.equal(px(r, 'outline'), null);
  assert.equal(px(r, 'outline-color'), null);
});

test('cantos de fora do código e do último ícone com raio de 3 px: anel e :active não passam da moldura', () => {
  // A moldura tem raio 4 e borda 1: dentro dela o canto é de 3 px. O anel de
  // foco e o realce de :active (box-shadow inset global) seguem o raio do botão.
  const s = estilo(etiquetas);
  assert.equal(px(regra(s, '.etiqueta-codigo'), 'border-radius'), '3px 0 0 3px');
  // Toda etiqueta termina no excluir: o último botão é sempre um ícone.
  assert.equal(px(regra(s, '.etiqueta button:last-of-type'), 'border-radius'), '0 3px 3px 0');
  assert.equal(px(regra(s, '.etiqueta-icone'), 'border-radius'), null, 'raio só no último ícone');
});

test('catálogo protegido: salvar, excluir da lista padrão e esquecer aparecem desativados; Remover e código normais', () => {
  // Convenção do projeto para aria-disabled (ProcessList.svelte, ReprocessarItem.svelte):
  // opacity 0.6, sem hover.
  const m = marcacao(etiquetas);
  const salvar = tag(m, 'data-papel="salvar"');
  assert.match(salvar, /class:protegido=\{visao\.protegido\}/);
  const excluir = [...m.matchAll(/data-papel="excluir"/g)].map((x) => tagEm(m, x.index));
  assert.equal(excluir.length, 2);
  const [remover, catalogo] = excluir;
  assert.match(remover, /rotuloRemover/);
  assert.doesNotMatch(remover, /protegido/, 'Remover segue normal');
  assert.match(catalogo, /class:protegido=\{visao\.protegido\}/);
  assert.doesNotMatch(tag(m, 'data-papel="codigo"'), /protegido/, 'código segue normal');
  const s = estilo(etiquetas);
  assert.equal(px(regra(s, '.etiqueta .etiqueta-icone.protegido'), 'opacity'), '0.6');
  assert.match(s, /\.etiqueta-icone:not\(\[aria-disabled="true"\]\):hover/);
});

test('entrada da etiqueta com fade em --dur-fast, zerado com movimento reduzido', () => {
  const sc = script(etiquetas);
  assert.match(sc, /import \{ fade \} from 'svelte\/transition';/);
  assert.match(sc, /import \{[^}]*\bDUR_FAST\b[^}]*\bduracaoMovimento\b[^}]*\} from '\.\.\/lib\/aviso\.js';|import \{[^}]*\bduracaoMovimento\b[^}]*\bDUR_FAST\b[^}]*\} from '\.\.\/lib\/aviso\.js';/);
  const moldura = tag(marcacao(etiquetas), 'class="etiqueta"');
  assert.match(moldura, /in:fade=\{\{ duration: duracaoMovimento\(DUR_FAST\) \}\}/);
});

test('acionar: o resultado vale sobre a etiqueta atual da lista (tipos:catalogo no meio)', () => {
  const h = corpo(script(etiquetas), 'async function acionar(');
  assert.match(h, /const ap = aplicarAcao\(lista, et\.codigo, efeito, ehAtivo\(et\.codigo, config\.omitir_tipos\)\);/);
  // Nada da etiqueta capturada no clique volta à lista.
  assert.doesNotMatch(h, /r\.etiqueta/);
  assert.match(h, /lista = ap\.lista;/);
  assert.match(h, /if \(!ap\.etiqueta\) \{/);
  assert.match(h, /if \(ap\.foco === 'sumiu'\)/);
  assert.doesNotMatch(h, /r\.foco/);
  // O aplicarAcao roda depois do retorno do binding, não antes.
  assert.ok(h.indexOf('await executarAcao(') < h.indexOf('aplicarAcao('));
});
