// Catálogo de tipos para omitir: lógica pura das etiquetas do bloco
// Processamento (spec 2026-12-28-catalogo-tipos, seções 4 e 5). Sem Svelte nem
// bindings: o componente passa as dependências por parâmetro.
import {
  TIPOS,
  textoVisto,
  anuncioOmitido,
  anuncioVoltaASerLido,
  anuncioSalvoNaLista,
  anuncioExcluidoDaLista,
  anuncioEsquecido,
  anuncioRemovido,
  textoCodigoCortado,
} from './textos.js';

export const ETIQUETAS_A_VISTA = 8;
export const MAX_CODIGO = 255;

// Mesma ordem de tipos.NormalizarCodigo (Go) e de etl.tipoDocumento: apara as
// pontas, corta os dígitos do fim e depois os " -_." que sobram à direita. Não
// muda a caixa: quem põe em maiúsculas é o config.NormalizarTipos do Go, que
// difere do toUpperCase em casos raros (ß).
const DIGITOS_FIM = /\d+$/;
const PONTUACAO_FIM = /[ \-_.]+$/;

export function normalizarCodigo(texto) {
  return String(texto ?? '').trim().replace(DIGITOS_FIM, '').replace(PONTUACAO_FIM, '');
}

// Diz se a normalização cortou dígitos do fim (não conta caixa, espaços nem
// pontuação do fim). Decide a frase textoCodigoCortado.
export function cortouDigitos(texto) {
  return DIGITOS_FIM.test(String(texto ?? '').trim());
}

// Recebe o código já normalizado por normalizarCodigo (R5.3.2); não normaliza
// de novo. O limite conta code points, como o
// utf8.RuneCountInString do Go.
export function codigoValido(c) {
  return typeof c === 'string' && c !== '' && [...c].length <= MAX_CODIGO;
}

export function motivoInvalido(texto) {
  const c = normalizarCodigo(texto);
  if (c === '') return TIPOS.erroVazio;
  if ([...c].length > MAX_CODIGO) return TIPOS.erroLongo;
  return '';
}

// Maiúsculas como o strings.ToUpper do Go (config.NormalizarTipos), para
// anunciar o código como ele vai ser guardado: o caractere cujo toUpperCase
// vira mais de um (ß vira SS) fica como está, como no Go.
export function maiusculasDoGo(c) {
  return [...String(c ?? '')]
    .map((ch) => {
      const u = ch.toUpperCase();
      return [...u].length === 1 ? u : ch;
    })
    .join('');
}

export function mesmoCodigo(a, b) {
  return String(a).toUpperCase() === String(b).toUpperCase();
}

export function ehAtivo(codigo, omitir) {
  return (omitir || []).some((o) => mesmoCodigo(o, codigo));
}

// Ordem por unidade de código, como o sort de strings do Go (maiúsculas antes
// de minúsculas), não localeCompare.
const alfabetica = (a, b) => (a < b ? -1 : a > b ? 1 : 0);

const etiqueta = (t) => ({
  codigo: t.codigo,
  padrao: !!t.padrao,
  vezes: t.vezes || 0,
  visto_em: t.visto_em || '',
});

// União sem repetição (por toUpperCase) das três fontes, na ordem da spec §4:
// lista padrão alfabética; vistos fora dela por vezes decrescente e depois
// alfabética; os de OmitirTipos que não estão nas duas, alfabéticos, com o
// código como está na config.
export function juntarTipos(visao, omitir) {
  const tipos = (visao?.tipos || []).map(etiqueta);
  const padrao = tipos.filter((t) => t.padrao).sort((a, b) => alfabetica(a.codigo, b.codigo));
  const vistos = tipos
    .filter((t) => !t.padrao)
    .sort((a, b) => b.vezes - a.vezes || alfabetica(a.codigo, b.codigo));
  const lista = [];
  for (const t of [...padrao, ...vistos]) {
    if (!lista.some((x) => mesmoCodigo(x.codigo, t.codigo))) lista.push(t);
  }
  const soOmitir = [];
  for (const c of omitir || []) {
    if (typeof c !== 'string' || c === '') continue;
    if (lista.some((x) => mesmoCodigo(x.codigo, c))) continue;
    if (soOmitir.some((x) => mesmoCodigo(x.codigo, c))) continue;
    soOmitir.push(etiqueta({ codigo: c }));
  }
  soOmitir.sort((a, b) => alfabetica(a.codigo, b.codigo));
  return [...lista, ...soOmitir];
}

export function tipoEtiqueta(et) {
  if (et.padrao) return 'padrao';
  if (et.vezes > 0) return 'visto';
  return 'so-omitir';
}

const EXCLUIR = { padrao: 'excluir-padrao', visto: 'esquecer', 'so-omitir': 'remover' };

export function iconesDaEtiqueta(et) {
  return { salvar: !et.padrao, excluir: EXCLUIR[tipoEtiqueta(et)] };
}

// D7: código da lista padrão nunca visto fica sem descrição.
export function descricaoEtiqueta(et) {
  if (et.vezes > 0) return textoVisto(et.vezes, et.visto_em);
  if (tipoEtiqueta(et) === 'so-omitir') return TIPOS.aindaNaoVisto;
  return '';
}

// Códigos à vista: as n primeiras e as ativas além delas, na ordem da lista
// (as ativas não sobem).
export function aVista(lista, omitir, n = ETIQUETAS_A_VISTA) {
  return lista
    .filter((et, i) => i < n || ehAtivo(et.codigo, omitir))
    .map((et) => et.codigo);
}

// Evento tipos:catalogo com a lista visível: nada muda de lugar; os que já
// estão ganham os dados novos e os novos entram no fim, alfabéticos entre eles.
export function acrescentarNovos(lista, visao, omitir) {
  const nova = juntarTipos(visao, omitir);
  const achar = (c) => nova.find((x) => mesmoCodigo(x.codigo, c));
  const atual = lista.map((et) => {
    const n = achar(et.codigo);
    return n ? { ...et, padrao: n.padrao, vezes: n.vezes, visto_em: n.visto_em } : { ...et };
  });
  const novos = nova
    .filter((n) => !atual.some((et) => mesmoCodigo(et.codigo, n.codigo)))
    .sort((a, b) => alfabetica(a.codigo, b.codigo));
  return { lista: [...atual, ...novos], novos: novos.map((n) => n.codigo) };
}

// Estado da etiqueta depois de uma ação que voltou sem erro (spec §4 e §5.2).
// foco: 'excluir' (salvar tirou o ícone de salvar), 'salvar' (o excluir mudou
// de efeito), 'clicado' (o remover de uma etiqueta que o tipos:catalogo fez
// vista ou padrão: ela fica, inativa) ou 'sumiu' (etiqueta null).
export function depoisDaAcao(et, acao, ativo) {
  const soOmitir = { ...et, padrao: false, vezes: 0, visto_em: '' };
  switch (acao) {
    case 'salvar':
      return { etiqueta: { ...et, padrao: true }, foco: 'excluir' };
    case 'excluir-padrao':
      if (et.vezes > 0) return { etiqueta: { ...et, padrao: false }, foco: 'salvar' };
      return ativo ? { etiqueta: soOmitir, foco: 'salvar' } : { etiqueta: null, foco: 'sumiu' };
    case 'esquecer':
      return ativo ? { etiqueta: soOmitir, foco: 'salvar' } : { etiqueta: null, foco: 'sumiu' };
    case 'remover':
      if (et.padrao || et.vezes > 0) return { etiqueta: et, foco: 'clicado' };
      return { etiqueta: null, foco: 'sumiu' };
    default:
      throw new Error(`ação desconhecida: ${acao}`);
  }
}

// Aplica o efeito de uma ação que deu certo à etiqueta atual da lista, achada
// por mesmoCodigo: um tipos:catalogo que chegou enquanto o binding corria
// pode tê-la mudado depois do clique. efeito: 'alternar' (a etiqueta não
// muda) ou o de depoisDaAcao; ativo: se o código está em OmitirTipos agora.
// Devolve { lista, etiqueta, foco }; etiqueta null quando ela sai da lista.
export function aplicarAcao(lista, codigo, efeito, ativo) {
  const atual = lista.find((x) => mesmoCodigo(x.codigo, codigo));
  if (!atual) return { lista, etiqueta: null, foco: 'sumiu' };
  if (efeito === 'alternar') return { lista, etiqueta: atual, foco: 'clicado' };
  const d = depoisDaAcao(atual, efeito, ativo);
  const nova = d.etiqueta
    ? lista.map((x) => (mesmoCodigo(x.codigo, codigo) ? d.etiqueta : x))
    : lista.filter((x) => !mesmoCodigo(x.codigo, codigo));
  return { lista: nova, etiqueta: d.etiqueta, foco: d.foco };
}

// Para onde vai o foco quando a etiqueta do índice some: o código da seguinte,
// senão o da anterior, senão o campo "Outro código" ('campo').
export function focoAoSumir(codigosAVista, indice) {
  if (indice + 1 < codigosAVista.length) return { codigo: codigosAVista[indice + 1] };
  if (indice - 1 >= 0) return { codigo: codigosAVista[indice - 1] };
  return 'campo';
}

// Etiqueta em curso: do clique ao retorno do binding, ignora outra ação nela.
export function criarTrava() {
  const emCurso = new Set();
  const chave = (c) => String(c).toUpperCase();
  return {
    tentar(codigo) {
      const k = chave(codigo);
      if (emCurso.has(k)) return false;
      emCurso.add(k);
      return true;
    },
    soltar(codigo) {
      emCurso.delete(chave(codigo));
    },
    travada(codigo) {
      return emCurso.has(chave(codigo));
    },
  };
}

// true só na passagem de oculta para visível; a primeira chamada visível conta
// (montagem com a lista à vista).
export function criarVisibilidade() {
  let anterior = false;
  return {
    mudou(visivel) {
      const v = !!visivel;
      const abriu = v && !anterior;
      anterior = v;
      return abriu;
    },
  };
}

const textoErro = (e) => (e && typeof e === 'object' && 'message' in e ? e.message : String(e));

// Executa a ação de uma etiqueta. acao: 'alternar' | 'salvar' | 'excluir'; o
// excluir vira excluir-padrao, esquecer ou remover pelo tipo da etiqueta. Com o
// catálogo protegido, salvar, excluir da lista padrão e esquecer não chamam
// nada. alternar e remover gravam OmitirTipos por gravarOmitir(lista, frase),
// que devolve boolean e mostra o erro por conta própria.
export async function executarAcao(et, acao, deps) {
  const { protegido, omitir = [], SalvarTipoPadrao, ExcluirTipoPadrao, EsquecerTipo, gravarOmitir } = deps;
  const ativo = ehAtivo(et.codigo, omitir);
  const falhou = (erro) => ({ ok: false, erro, etiqueta: et, foco: 'clicado', frase: '' });

  if (acao === 'alternar') {
    const nova = ativo ? omitir.filter((o) => !mesmoCodigo(o, et.codigo)) : [...omitir, et.codigo];
    const frase = ativo ? anuncioVoltaASerLido(et.codigo) : anuncioOmitido(et.codigo);
    const ok = await gravarOmitir(nova, frase);
    if (!ok) return falhou(null);
    return { ok: true, erro: null, etiqueta: et, foco: 'clicado', frase };
  }

  let efeito;
  if (acao === 'salvar') efeito = 'salvar';
  else if (acao === 'excluir') efeito = EXCLUIR[tipoEtiqueta(et)];
  else throw new Error(`ação desconhecida: ${acao}`);

  if (efeito === 'remover') {
    const nova = omitir.filter((o) => !mesmoCodigo(o, et.codigo));
    const frase = anuncioRemovido(et.codigo);
    const ok = await gravarOmitir(nova, frase);
    if (!ok) return falhou(null);
    return { ok: true, erro: null, ...depoisDaAcao(et, 'remover', ativo), frase };
  }

  if (protegido) return { ok: false, ignorada: true, erro: null, etiqueta: et, foco: 'clicado', frase: '' };

  const chamada = {
    salvar: [SalvarTipoPadrao, anuncioSalvoNaLista],
    'excluir-padrao': [ExcluirTipoPadrao, anuncioExcluidoDaLista],
    esquecer: [EsquecerTipo, anuncioEsquecido],
  }[efeito];
  try {
    await chamada[0](et.codigo);
  } catch (e) {
    return falhou(textoErro(e));
  }
  return { ok: true, erro: null, ...depoisDaAcao(et, efeito, ativo), frase: chamada[1](et.codigo) };
}

// O que fazer com o texto do campo "Outro código". acao: 'invalido' (com o
// motivo), 'novo' (grava o código, que entra ativo no fim) ou 'existente' (D9:
// o código já está na lista, por toUpperCase; não duplica, ativa a etiqueta se
// estiver inativa e põe o foco nela). corte: a frase do corte de dígitos, ou ''.
// travada(codigo): se a etiqueta tem ação em curso; com emCurso, o existente
// não é ativado de novo (o componente só limpa o campo e põe o foco nela).
export function entradaOutroCodigo(texto, lista, omitir, travada = () => false) {
  const motivo = motivoInvalido(texto);
  if (motivo) return { acao: 'invalido', motivo };
  const codigo = normalizarCodigo(texto);
  const corte = cortouDigitos(texto) ? textoCodigoCortado(String(texto).trim(), codigo) : '';
  const existente = (lista || []).find((et) => mesmoCodigo(et.codigo, codigo));
  if (!existente) return { acao: 'novo', codigo, corte };
  const emCurso = !!travada(existente.codigo);
  return { acao: 'existente', codigo: existente.codigo, ativar: !emCurso && !ehAtivo(existente.codigo, omitir), emCurso, corte };
}

// Anúncio com a frase do corte de dígitos junto (spec §5.3); sem anúncio (a
// etiqueta já estava ativa), só a frase do corte.
export function fraseComCorte(frase, corte) {
  if (!corte) return frase;
  return frase ? `${frase}. ${corte}` : corte;
}

// Aberturas da lista: cada uma pega um número; o retorno de uma que não é mais
// a última (outra começou enquanto ela esperava o binding) é descartado.
export function criarAberturas() {
  let ultima = 0;
  return {
    nova() {
      ultima += 1;
      return ultima;
    },
    vale(n) {
      return n === ultima;
    },
  };
}
