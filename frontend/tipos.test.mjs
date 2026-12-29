// Catálogo de tipos para omitir (spec 2026-12-28-catalogo-tipos, plano Task 8):
// lógica pura das etiquetas (src/lib/tipos.js) e textos (src/lib/textos.js).
// Rodar com: node --test frontend/tipos.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import {
  ETIQUETAS_A_VISTA,
  MAX_CODIGO,
  normalizarCodigo,
  cortouDigitos,
  codigoValido,
  motivoInvalido,
  mesmoCodigo,
  ehAtivo,
  juntarTipos,
  tipoEtiqueta,
  iconesDaEtiqueta,
  descricaoEtiqueta,
  aVista,
  acrescentarNovos,
  depoisDaAcao,
  focoAoSumir,
  criarTrava,
  criarVisibilidade,
  executarAcao,
  entradaOutroCodigo,
  fraseComCorte,
  criarAberturas,
  aplicarAcao,
  maiusculasDoGo,
} from './src/lib/tipos.js';
import {
  TIPOS,
  DICA_CATALOGO_PROTEGIDO,
  rotuloOmitir,
  rotuloSalvarPadrao,
  rotuloExcluirPadrao,
  rotuloEsquecer,
  rotuloRemover,
  textoVisto,
  textoVerTodos,
  anuncioOmitido,
  anuncioVoltaASerLido,
  anuncioSalvoNaLista,
  anuncioExcluidoDaLista,
  anuncioEsquecido,
  anuncioRemovido,
  textoCodigoCortado,
} from './src/lib/textos.js';

const tabela = JSON.parse(
  readFileSync(fileURLToPath(new URL('../internal/tipos/testdata/codigos.json', import.meta.url)), 'utf8'),
);

const et = (codigo, padrao, vezes = 0, visto_em = '') => ({ codigo, padrao, vezes, visto_em });

test('constantes', () => {
  assert.equal(ETIQUETAS_A_VISTA, 8);
  assert.equal(MAX_CODIGO, 255);
});

test('tabela comum com o Go (R5.3.4)', () => {
  assert.ok(tabela.length >= 15);
  for (const c of tabela) {
    const nome = JSON.stringify(c.entrada.slice(0, 20));
    assert.equal(normalizarCodigo(c.entrada), c.js, `normalizar ${nome}`);
    assert.equal(codigoValido(c.js), c.valido, `válido ${nome}`);
    assert.equal(cortouDigitos(c.entrada), c.cortou_digitos, `corte ${nome}`);
    if (c.diverge) {
      assert.notEqual(c.js.toUpperCase(), c.go, `diverge ${nome}`);
    } else {
      assert.equal(c.js.toUpperCase(), c.go, `caixa ${nome}`);
    }
  }
  assert.ok(tabela.some((c) => c.diverge), 'a tabela tem um caso que diverge');
});

test('corte dos dígitos no limite de 255', () => {
  const s = 'A'.repeat(255) + '7';
  assert.equal(normalizarCodigo(s), 'A'.repeat(255));
  assert.equal(cortouDigitos(s), true);
  assert.equal(codigoValido(normalizarCodigo(s)), true);
  assert.equal(codigoValido('A'.repeat(256)), false);
  // conta em code points, não em unidades UTF-16
  assert.equal(codigoValido('𝐀'.repeat(255)), true);
});

test('motivoInvalido', () => {
  assert.equal(motivoInvalido('123'), TIPOS.erroVazio);
  assert.equal(motivoInvalido('-'), TIPOS.erroVazio);
  assert.equal(motivoInvalido(''), TIPOS.erroVazio);
  assert.equal(motivoInvalido('A'.repeat(256)), TIPOS.erroLongo);
  assert.equal(motivoInvalido('extr2'), '');
  assert.equal(TIPOS.erroVazio, 'Digite ao menos uma letra do código');
  assert.equal(TIPOS.erroLongo, 'O código pode ter até 255 caracteres.');
});

test('mesmoCodigo e ehAtivo comparam com toUpperCase', () => {
  assert.equal(mesmoCodigo('extr', 'EXTR'), true);
  assert.equal(mesmoCodigo('EXTR2', 'EXTR'), false);
  assert.equal(ehAtivo('EXTR', ['comp', 'extr']), true);
  assert.equal(ehAtivo('PET', ['comp']), false);
  assert.equal(ehAtivo('PET', undefined), false);
});

const visao = {
  protegido: false,
  tipos: [et('COMP', true), et('PET', true, 3, '2026-12-20'), et('INIC', false, 5, '2026-12-28'), et('ATOORD', false, 2, '2026-12-01'), et('EXTR', false, 2, '2026-12-02')],
};

test('juntarTipos: ordem e sem repetição (R4.8, R5.3.9)', () => {
  const lista = juntarTipos(visao, ['EXTR', 'ZZZ', 'extr2', 'AAA']);
  assert.deepEqual(
    lista.map((x) => x.codigo),
    ['COMP', 'PET', 'INIC', 'ATOORD', 'EXTR', 'AAA', 'ZZZ', 'extr2'],
  );
  const aaa = lista.find((x) => x.codigo === 'AAA');
  assert.deepEqual(aaa, et('AAA', false));
  const comp = lista.find((x) => x.codigo === 'COMP');
  assert.deepEqual(comp, et('COMP', true));
});

test('juntarTipos: reordena a visão fora de ordem e ignora repetição dentro de OmitirTipos', () => {
  const desordenada = { tipos: [et('ATOORD', false, 2, '2026-12-01'), et('PET', true), et('INIC', false, 5, '2026-12-28'), et('COMP', true), et('EXTR', false, 2, '2026-12-02')] };
  // 'comp' e 'inic' já estão na visão com outra caixa: não repetem.
  const lista = juntarTipos(desordenada, ['zzz', 'ZZZ', 'comp', 'inic']);
  assert.deepEqual(lista.map((x) => x.codigo), ['COMP', 'PET', 'INIC', 'ATOORD', 'EXTR', 'zzz']);
  assert.deepEqual(juntarTipos(null, null), []);
});

test('tipoEtiqueta, iconesDaEtiqueta e descricaoEtiqueta (D7)', () => {
  const padraoNunca = et('COMP', true);
  const padraoVisto = et('PET', true, 3, '2026-12-20');
  const visto = et('INIC', false, 1, '2026-12-28');
  const soOmitir = et('ZZZ', false);
  assert.equal(tipoEtiqueta(padraoNunca), 'padrao');
  assert.equal(tipoEtiqueta(padraoVisto), 'padrao');
  assert.equal(tipoEtiqueta(visto), 'visto');
  assert.equal(tipoEtiqueta(soOmitir), 'so-omitir');
  assert.deepEqual(iconesDaEtiqueta(padraoNunca), { salvar: false, excluir: 'excluir-padrao' });
  assert.deepEqual(iconesDaEtiqueta(visto), { salvar: true, excluir: 'esquecer' });
  assert.deepEqual(iconesDaEtiqueta(soOmitir), { salvar: true, excluir: 'remover' });
  assert.equal(descricaoEtiqueta(padraoNunca), '');
  assert.equal(descricaoEtiqueta(padraoVisto), 'Visto 3 vezes, último em 20/12');
  assert.equal(descricaoEtiqueta(visto), 'Visto 1 vez, último em 28/12');
  assert.equal(descricaoEtiqueta(soOmitir), TIPOS.aindaNaoVisto);
  assert.equal(textoVisto(1, '2026-12-28'), 'Visto 1 vez, último em 28/12');
  assert.equal(textoVisto(12, '2026-01-05'), 'Visto 12 vezes, último em 05/01');
});

test('textos fixos', () => {
  assert.equal(TIPOS.rotulo, 'Omitir documentos dos tipos');
  assert.equal(TIPOS.ajuda, 'O documento vira um aviso no texto e não é lido.');
  assert.equal(TIPOS.aindaNaoVisto, 'Ainda não visto');
  assert.equal(TIPOS.listaPadrao, 'Lista padrão');
  assert.equal(TIPOS.verMenos, 'Ver menos');
  assert.equal(TIPOS.outroCodigo, 'Outro código');
  assert.equal(TIPOS.outroCodigoRotulo, 'Outro código de tipo');
  assert.equal(TIPOS.adicionar, 'Adicionar');
  assert.equal(rotuloOmitir('EXTR'), 'Omitir EXTR');
  assert.equal(rotuloSalvarPadrao('COMP'), 'Salvar COMP na lista padrão');
  assert.equal(rotuloExcluirPadrao('COMP'), 'Excluir COMP da lista padrão');
  assert.equal(rotuloEsquecer('COMP'), 'Esquecer COMP');
  assert.equal(rotuloRemover('COMP'), 'Remover COMP');
  assert.equal(textoVerTodos(7), 'Ver todos (7)');
  assert.equal(anuncioOmitido('EXTR'), 'EXTR omitido');
  assert.equal(anuncioVoltaASerLido('EXTR'), 'EXTR volta a ser lido');
  assert.equal(anuncioSalvoNaLista('COMP'), 'COMP salvo na lista padrão');
  assert.equal(anuncioExcluidoDaLista('COMP'), 'COMP excluído da lista padrão');
  assert.equal(anuncioEsquecido('COMP'), 'COMP esquecido; volta se aparecer em outro processo');
  assert.equal(anuncioRemovido('COMP'), 'COMP removido; volta a ser lido');
});

test('aVista: as 8 primeiras mais as ativas além delas, sem subir (R5.2.13)', () => {
  const codigos = ['A1', 'B1', 'C1', 'D1', 'E1', 'F1', 'G1', 'H1', 'I1', 'J1', 'K1', 'L1'];
  const lista = codigos.map((c) => et(c, true));
  // ativas nas posições 2 e 10 (base 1): B1 e J1
  const omitir = ['b1', 'J1'];
  assert.deepEqual(aVista(lista, omitir), ['A1', 'B1', 'C1', 'D1', 'E1', 'F1', 'G1', 'H1', 'J1']);
  assert.deepEqual(aVista(lista, omitir, 3), ['A1', 'B1', 'C1', 'J1']);
  assert.deepEqual(aVista(lista.slice(0, 4), []), ['A1', 'B1', 'C1', 'D1']);
});

test('acrescentarNovos: novos no fim, alfabéticos; os de antes no lugar com dados novos (R4.9)', () => {
  const lista = [et('COMP', true), et('PET', true)];
  const nova = { tipos: [et('COMP', true, 4, '2026-12-29'), et('PET', true), et('ZZZ', false, 3, '2026-12-29'), et('BBB', false, 1, '2026-12-29')] };
  const r = acrescentarNovos(lista, nova, []);
  assert.deepEqual(r.lista.map((x) => x.codigo), ['COMP', 'PET', 'BBB', 'ZZZ']);
  assert.deepEqual(r.novos, ['BBB', 'ZZZ']);
  assert.equal(r.lista[0].codigo, 'COMP');
  assert.equal(r.lista[0].vezes, 4);
  assert.equal(r.lista[0].visto_em, '2026-12-29');
  // a lista de entrada não é alterada
  assert.equal(lista[0].vezes, 0);
  assert.equal(lista.length, 2);
});

test('acrescentarNovos: código da lista que saiu do catálogo fica onde está', () => {
  const lista = [et('ZZZ', false), et('COMP', true)];
  const r = acrescentarNovos(lista, { tipos: [et('COMP', true)] }, []);
  assert.deepEqual(r.lista.map((x) => x.codigo), ['ZZZ', 'COMP']);
  assert.deepEqual(r.novos, []);
});

test('depoisDaAcao em tabela (R4.3, R4.4, R4.5, R5.2.6)', () => {
  const casos = [
    { nome: 'salvar', et: et('INIC', false, 2, '2026-12-28'), acao: 'salvar', ativo: false, tipo: 'padrao', foco: 'excluir' },
    { nome: 'excluir padrão visto', et: et('PET', true, 3, '2026-12-20'), acao: 'excluir-padrao', ativo: false, tipo: 'visto', foco: 'salvar', excluir: 'esquecer' },
    { nome: 'excluir padrão nunca visto ativo', et: et('COMP', true), acao: 'excluir-padrao', ativo: true, tipo: 'so-omitir', foco: 'salvar', excluir: 'remover' },
    { nome: 'excluir padrão nunca visto inativo', et: et('COMP', true), acao: 'excluir-padrao', ativo: false, some: true },
    { nome: 'esquecer visto ativo', et: et('INIC', false, 2, '2026-12-28'), acao: 'esquecer', ativo: true, tipo: 'so-omitir', foco: 'salvar', excluir: 'remover' },
    { nome: 'esquecer inativo', et: et('INIC', false, 2, '2026-12-28'), acao: 'esquecer', ativo: false, some: true },
    { nome: 'remover', et: et('ZZZ', false), acao: 'remover', ativo: true, some: true },
  ];
  for (const c of casos) {
    const r = depoisDaAcao(c.et, c.acao, c.ativo);
    if (c.some) {
      assert.equal(r.etiqueta, null, c.nome);
      assert.equal(r.foco, 'sumiu', c.nome);
      continue;
    }
    assert.equal(r.etiqueta.codigo, c.et.codigo, c.nome);
    assert.equal(tipoEtiqueta(r.etiqueta), c.tipo, c.nome);
    assert.equal(r.foco, c.foco, c.nome);
    if (c.excluir) assert.equal(iconesDaEtiqueta(r.etiqueta).excluir, c.excluir, c.nome);
  }
  // o visto que sai da lista padrão guarda as vezes e a data
  const pet = depoisDaAcao(et('PET', true, 3, '2026-12-20'), 'excluir-padrao', false).etiqueta;
  assert.equal(pet.vezes, 3);
  assert.equal(pet.visto_em, '2026-12-20');
  // o esquecido ativo perde o registro de visto
  const inic = depoisDaAcao(et('INIC', false, 2, '2026-12-28'), 'esquecer', true).etiqueta;
  assert.equal(descricaoEtiqueta(inic), TIPOS.aindaNaoVisto);
});

test('focoAoSumir', () => {
  assert.deepEqual(focoAoSumir(['A', 'B', 'C'], 1), { codigo: 'C' });
  assert.deepEqual(focoAoSumir(['A', 'B', 'C'], 2), { codigo: 'B' });
  assert.equal(focoAoSumir(['A'], 0), 'campo');
});

function bindingsFalsos({ falhar = false, gravarOk = true } = {}) {
  const chamadas = [];
  const binding = (nome) => async (codigo) => {
    chamadas.push([nome, codigo]);
    if (falhar) throw 'Não foi possível salvar a lista padrão.';
  };
  return {
    chamadas,
    SalvarTipoPadrao: binding('SalvarTipoPadrao'),
    ExcluirTipoPadrao: binding('ExcluirTipoPadrao'),
    EsquecerTipo: binding('EsquecerTipo'),
    gravarOmitir: async (lista, frase) => {
      chamadas.push(['gravarOmitir', lista, frase]);
      return gravarOk;
    },
  };
}

test('executarAcao: cada ação chama só o binding certo', async () => {
  let b = bindingsFalsos();
  let r = await executarAcao(et('INIC', false, 2, '2026-12-28'), 'salvar', { protegido: false, omitir: [], ...b });
  assert.deepEqual(b.chamadas, [['SalvarTipoPadrao', 'INIC']]);
  assert.equal(r.ok, true);
  assert.equal(r.foco, 'excluir');
  assert.equal(r.frase, anuncioSalvoNaLista('INIC'));
  assert.equal(tipoEtiqueta(r.etiqueta), 'padrao');

  b = bindingsFalsos();
  r = await executarAcao(et('COMP', true), 'excluir', { protegido: false, omitir: ['COMP'], ...b });
  assert.deepEqual(b.chamadas, [['ExcluirTipoPadrao', 'COMP']]);
  assert.equal(r.frase, anuncioExcluidoDaLista('COMP'));
  assert.equal(tipoEtiqueta(r.etiqueta), 'so-omitir');
  assert.equal(r.foco, 'salvar');

  b = bindingsFalsos();
  r = await executarAcao(et('INIC', false, 2, '2026-12-28'), 'excluir', { protegido: false, omitir: [], ...b });
  assert.deepEqual(b.chamadas, [['EsquecerTipo', 'INIC']]);
  assert.equal(r.frase, anuncioEsquecido('INIC'));
  assert.equal(r.etiqueta, null);
  assert.equal(r.foco, 'sumiu');

  b = bindingsFalsos();
  r = await executarAcao(et('ZZZ', false), 'excluir', { protegido: false, omitir: ['EXTR', 'zzz'], ...b });
  assert.deepEqual(b.chamadas, [['gravarOmitir', ['EXTR'], anuncioRemovido('ZZZ')]]);
  assert.equal(r.ok, true);
  assert.equal(r.frase, anuncioRemovido('ZZZ'));
  assert.equal(r.etiqueta, null);

  b = bindingsFalsos();
  r = await executarAcao(et('PET', true), 'alternar', { protegido: false, omitir: ['EXTR'], ...b });
  assert.deepEqual(b.chamadas, [['gravarOmitir', ['EXTR', 'PET'], anuncioOmitido('PET')]]);
  assert.equal(r.ok, true);
  assert.equal(r.frase, anuncioOmitido('PET'));
  assert.deepEqual(r.etiqueta, et('PET', true));

  b = bindingsFalsos();
  r = await executarAcao(et('PET', true), 'alternar', { protegido: false, omitir: ['EXTR', 'pet'], ...b });
  assert.deepEqual(b.chamadas, [['gravarOmitir', ['EXTR'], anuncioVoltaASerLido('PET')]]);
  assert.equal(r.frase, anuncioVoltaASerLido('PET'));
});

test('executarAcao: catálogo protegido não chama binding do catálogo (R5.2.7)', async () => {
  for (const [e, omitir] of [[et('INIC', false, 2, '2026-12-28'), []], [et('COMP', true), ['COMP']]]) {
    for (const acao of ['salvar', 'excluir']) {
      if (acao === 'salvar' && e.padrao) continue;
      const b = bindingsFalsos();
      const r = await executarAcao(e, acao, { protegido: true, omitir, ...b });
      assert.deepEqual(b.chamadas, [], `${e.codigo} ${acao}`);
      assert.equal(r.ok, false);
      assert.equal(r.ignorada, true);
    }
  }
  let b = bindingsFalsos();
  let r = await executarAcao(et('PET', true), 'alternar', { protegido: true, omitir: [], ...b });
  assert.equal(b.chamadas.length, 1);
  assert.equal(b.chamadas[0][0], 'gravarOmitir');
  assert.equal(r.ok, true);
  b = bindingsFalsos();
  r = await executarAcao(et('ZZZ', false), 'excluir', { protegido: true, omitir: ['ZZZ'], ...b });
  assert.deepEqual(b.chamadas, [['gravarOmitir', [], anuncioRemovido('ZZZ')]]);
  assert.equal(r.ok, true);
});

test('executarAcao: na falha, estado de antes e foco no clicado', async () => {
  const antes = et('PET', true, 3, '2026-12-20');
  let b = bindingsFalsos({ falhar: true });
  let r = await executarAcao(antes, 'excluir', { protegido: false, omitir: [], ...b });
  assert.equal(r.ok, false);
  assert.equal(r.erro, 'Não foi possível salvar a lista padrão.');
  assert.deepEqual(r.etiqueta, antes);
  assert.equal(r.foco, 'clicado');

  b = bindingsFalsos({ falhar: true });
  r = await executarAcao(et('INIC', false, 1, '2026-12-28'), 'salvar', { protegido: false, omitir: [], ...b });
  assert.equal(r.ok, false);
  assert.equal(r.foco, 'clicado');
  assert.equal(tipoEtiqueta(r.etiqueta), 'visto');

  b = bindingsFalsos({ falhar: true });
  const visto = et('INIC', false, 1, '2026-12-28');
  const p = executarAcao(visto, 'excluir', { protegido: false, omitir: [], ...b, EsquecerTipo: async () => { throw new Error('Não foi possível esquecer o tipo.'); } });
  await assert.doesNotReject(p);
  r = await p;
  assert.equal(r.erro, 'Não foi possível esquecer o tipo.');
  assert.strictEqual(r.etiqueta, visto);
  assert.equal(r.foco, 'clicado');

  b = bindingsFalsos({ gravarOk: false });
  r = await executarAcao(et('ZZZ', false), 'excluir', { protegido: false, omitir: ['ZZZ'], ...b });
  assert.equal(r.ok, false);
  assert.deepEqual(r.etiqueta, et('ZZZ', false));
  assert.equal(r.foco, 'clicado');

  b = bindingsFalsos({ gravarOk: false });
  r = await executarAcao(et('PET', true), 'alternar', { protegido: false, omitir: [], ...b });
  assert.equal(r.ok, false);
  assert.equal(r.foco, 'clicado');
});

test('criarTrava: etiqueta em curso não chama binding de novo (R5.2.5)', { timeout: 5000 }, async () => {
  const trava = criarTrava();
  const pendentes = [];
  const soltarBinding = () => pendentes.forEach((res) => res());
  let chamadas = 0;
  const deps = {
    protegido: false,
    omitir: [],
    ExcluirTipoPadrao: () => {
      chamadas++;
      return new Promise((res) => { pendentes.push(res); });
    },
    SalvarTipoPadrao: async () => { chamadas++; },
    EsquecerTipo: async () => { chamadas++; },
    gravarOmitir: async () => true,
  };
  const pet = et('PET', true, 3, '2026-12-20');
  const clicar = async (e, acao) => {
    if (!trava.tentar(e.codigo)) return null;
    try {
      return await executarAcao(e, acao, deps);
    } finally {
      trava.soltar(e.codigo);
    }
  };
  const primeiro = clicar(pet, 'excluir');
  assert.equal(trava.travada('PET'), true);
  // o binding é chamado de forma síncrona dentro de executarAcao: a contagem
  // já vale aqui, sem esperar o segundo clique (que, sem trava, nunca voltaria)
  const segundo = clicar(pet, 'excluir');
  assert.equal(chamadas, 1);
  // outra etiqueta segue livre
  assert.equal(trava.travada('INIC'), false);
  await clicar(et('INIC', false, 1, '2026-12-28'), 'salvar');
  assert.equal(chamadas, 2);
  soltarBinding();
  assert.equal(await segundo, null);
  const r = await primeiro;
  assert.equal(r.ok, true);
  assert.equal(trava.travada('PET'), false);
  assert.equal(trava.tentar('PET'), true);
});

test('criarVisibilidade: só a passagem de oculta para visível (R4.9)', () => {
  const v = criarVisibilidade();
  assert.deepEqual([false, true, true, false, true].map((x) => v.mudou(x)), [false, true, false, false, true]);
  const w = criarVisibilidade();
  assert.equal(w.mudou(true), true);
  assert.equal(w.mudou(true), false);
});

test('cortouDigitos e textoCodigoCortado (R5.3.6)', () => {
  assert.equal(cortouDigitos('EXTR2'), true);
  assert.equal(cortouDigitos('extr-'), false);
  assert.equal(cortouDigitos('EXTR2-'), false);
  assert.equal(textoCodigoCortado('EXTR2', 'EXTR'), 'Os números no fim do código são ignorados: EXTR2 vale como EXTR.');
});

test('DICA_CATALOGO_PROTEGIDO igual a msgCatalogoProtegido do Go', () => {
  const fonte = readFileSync(fileURLToPath(new URL('../app_tipos.go', import.meta.url)), 'utf8');
  const m = fonte.match(/msgCatalogoProtegido\s*=\s*"([^"]+)"/);
  assert.ok(m, 'msgCatalogoProtegido em app_tipos.go');
  assert.equal(DICA_CATALOGO_PROTEGIDO, m[1]);
});

test('entradaOutroCodigo: inválido, novo e já presente (D9)', () => {
  const lista = [
    { codigo: 'COMP', padrao: true, vezes: 0, visto_em: '' },
    { codigo: 'EXTR', padrao: false, vezes: 2, visto_em: '2026-12-28' },
  ];
  const omitir = ['EXTR'];
  assert.deepEqual(entradaOutroCodigo('123', lista, omitir), { acao: 'invalido', motivo: TIPOS.erroVazio });
  assert.deepEqual(entradaOutroCodigo('A'.repeat(256), lista, omitir), { acao: 'invalido', motivo: TIPOS.erroLongo });
  // Fora da lista: entra como veio (sem mudar a caixa), com a frase do corte quando cortou dígitos.
  assert.deepEqual(entradaOutroCodigo(' pet2 ', lista, omitir), {
    acao: 'novo', codigo: 'pet', corte: textoCodigoCortado('pet2', 'pet'),
  });
  assert.deepEqual(entradaOutroCodigo('DECL', lista, omitir), { acao: 'novo', codigo: 'DECL', corte: '' });
  // Já presente por toUpperCase: não duplica; inativa é ativada, ativa só recebe o foco.
  assert.deepEqual(entradaOutroCodigo('comp', lista, omitir), { acao: 'existente', codigo: 'COMP', ativar: true, emCurso: false, corte: '' });
  assert.deepEqual(entradaOutroCodigo('extr2', lista, omitir), {
    acao: 'existente', codigo: 'EXTR', ativar: false, emCurso: false, corte: textoCodigoCortado('extr2', 'extr'),
  });
  // Etiqueta travada (ação em curso): não ativa de novo; o componente só limpa o campo e põe o foco.
  const travada = (c) => mesmoCodigo(c, 'COMP');
  assert.deepEqual(entradaOutroCodigo('comp', lista, omitir, travada), { acao: 'existente', codigo: 'COMP', ativar: false, emCurso: true, corte: '' });
  assert.deepEqual(entradaOutroCodigo('extr', lista, omitir, travada), { acao: 'existente', codigo: 'EXTR', ativar: false, emCurso: false, corte: '' });
});

test('fraseComCorte: a frase do corte vai junto do anúncio, ou sozinha (spec §5.3)', () => {
  const corte = textoCodigoCortado('EXTR2', 'EXTR');
  assert.equal(fraseComCorte(anuncioOmitido('EXTR'), corte), `${anuncioOmitido('EXTR')}. ${corte}`);
  assert.equal(fraseComCorte(anuncioOmitido('EXTR'), ''), anuncioOmitido('EXTR'));
  // Etiqueta já ativa: não há "omitido"; anuncia só o corte.
  assert.equal(fraseComCorte('', corte), corte);
  assert.equal(fraseComCorte('', ''), '');
});

test('criarAberturas: só a abertura mais nova vale', () => {
  const ab = criarAberturas();
  const a = ab.nova();
  assert.equal(ab.vale(a), true);
  const b = ab.nova();
  assert.equal(ab.vale(a), false, 'a antiga, que volta depois da nova, é descartada');
  assert.equal(ab.vale(b), true);
  assert.equal(criarAberturas().vale(a), false, 'contadores independentes');
});

test('depoisDaAcao: remover de etiqueta que virou vista ou padrão a mantém inativa (spec §4)', () => {
  for (const atual of [et('ZZZ', false, 1, '2026-12-29'), et('ZZZ', true)]) {
    const r = depoisDaAcao(atual, 'remover', false);
    assert.strictEqual(r.etiqueta, atual);
    assert.equal(r.foco, 'clicado');
  }
});

test('aplicarAcao: o resultado vale sobre a etiqueta atual da lista, não a do clique', () => {
  // O "Remover" de ZZZ (só OmitirTipos) voltou depois de um tipos:catalogo que o
  // fez visto: a etiqueta fica, inativa, com os dados novos.
  const vista = et('ZZZ', false, 1, '2026-12-29');
  let r = aplicarAcao([et('COMP', true), vista], 'zzz', 'remover', false);
  assert.deepEqual(r.lista.map((x) => x.codigo), ['COMP', 'ZZZ']);
  assert.strictEqual(r.etiqueta, vista);
  assert.equal(tipoEtiqueta(r.etiqueta), 'visto');
  assert.equal(r.foco, 'clicado');
  // Sem mudança no meio: some, como antes.
  r = aplicarAcao([et('COMP', true), et('ZZZ', false)], 'ZZZ', 'remover', false);
  assert.deepEqual(r.lista.map((x) => x.codigo), ['COMP']);
  assert.equal(r.etiqueta, null);
  assert.equal(r.foco, 'sumiu');
  // Salvar: guarda as vezes que o evento trouxe.
  r = aplicarAcao([et('INIC', false, 5, '2026-12-29')], 'INIC', 'salvar', false);
  assert.deepEqual(r.etiqueta, et('INIC', true, 5, '2026-12-29'));
  assert.equal(r.foco, 'excluir');
  // Excluir da lista padrão de um nunca visto que o evento fez visto: fica como visto.
  r = aplicarAcao([et('COMP', true, 2, '2026-12-29')], 'COMP', 'excluir-padrao', false);
  assert.equal(tipoEtiqueta(r.etiqueta), 'visto');
  assert.equal(r.etiqueta.vezes, 2);
  // Alternar não muda a etiqueta: a da lista fica como está.
  const atual = et('PET', true, 3, '2026-12-29');
  const lista = [atual];
  r = aplicarAcao(lista, 'PET', 'alternar', true);
  assert.strictEqual(r.lista, lista);
  assert.strictEqual(r.etiqueta, atual);
  assert.equal(r.foco, 'clicado');
});

test('maiusculasDoGo: maiúsculas como o strings.ToUpper do Go (anúncio do Adicionar)', () => {
  assert.equal(maiusculasDoGo('extr'), 'EXTR');
  assert.equal(maiusculasDoGo('Petição'), 'PETIÇÃO');
  // O toUpperCase faz ß virar SS; o Go guarda ß.
  assert.equal(maiusculasDoGo('straße'), 'STRAßE');
  assert.equal(anuncioOmitido(maiusculasDoGo('extr')), anuncioOmitido('EXTR'));
});
