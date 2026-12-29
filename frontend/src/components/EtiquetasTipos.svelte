<script>
  // Etiquetas de tipos para omitir no bloco Processamento (spec
  // 2026-12-28-catalogo-tipos, seções 4 e 5.2). A lógica fica em lib/tipos.js;
  // aqui só a ligação com os bindings, o foco e o conjunto à vista.
  import Icone from './Icone.svelte';
  import Salvo from './Salvo.svelte';
  import BookmarkPlus from 'lucide-svelte/icons/bookmark-plus';
  import EyeOff from 'lucide-svelte/icons/eye-off';
  import Plus from 'lucide-svelte/icons/plus';
  import X from 'lucide-svelte/icons/x';
  import { onDestroy, onMount, tick } from 'svelte';
  import { fade } from 'svelte/transition';
  import { DUR_FAST, duracaoMovimento } from '../lib/aviso.js';
  import {
    aVista,
    acrescentarNovos,
    aplicarAcao,
    criarAberturas,
    criarTrava,
    criarVisibilidade,
    descricaoEtiqueta,
    ehAtivo,
    executarAcao,
    focoAoSumir,
    iconesDaEtiqueta,
    juntarTipos,
    entradaOutroCodigo,
    fraseComCorte,
    mesmoCodigo
  } from '../lib/tipos.js';
  import {
    DICA_CATALOGO_PROTEGIDO,
    TIPOS,
    anuncioOmitido,
    rotuloEsquecer,
    rotuloExcluirPadrao,
    rotuloOmitir,
    rotuloRemover,
    rotuloSalvarPadrao,
    textoVerTodos
  } from '../lib/textos.js';
  import { EsquecerTipo, ExcluirTipoPadrao, GetTiposConhecidos, SalvarTipoPadrao } from '../wailsjs/go/main/App.js';
  import { EventsOn } from '../wailsjs/runtime/runtime.js';

  // Config compartilhada por bind com o Settings (omitir_tipos é a escolha).
  export let config;
  // A lista está na tela: painel aberto e bloco Processamento expandido.
  export let visivel = false;
  export let confirmado = null;
  // gravarOmitir(lista, frase) grava OmitirTipos por SaveConfig e devolve se deu certo.
  export let gravarOmitir = async () => false;
  // Salvo do campo "padrao" e anúncio, depois de um binding do catálogo sem erro.
  export let confirmarPadrao = () => {};
  export let avisar = () => {};
  // Região role="status" do Settings (anúncio sem gravação, como a frase do corte).
  export let anunciar = () => {};
  // Relê a config gravada (o Go põe o código em maiúsculas).
  export let recarregarConfig = async () => {};

  let visao = { tipos: [], protegido: false };
  // Ordem e conjunto à vista: calculados só ao abrir (R4.9).
  let lista = [];
  let aVistaAgora = [];
  let verTodos = false;

  let trava = criarTrava();
  const visibilidade = criarVisibilidade();
  $: if (visibilidade.mudou(visivel)) abrir();

  $: estaAVista = (et) => aVistaAgora.some((c) => mesmoCodigo(c, et.codigo));
  $: mostradas = verTodos ? lista : lista.filter(estaAVista);
  $: ocultas = lista.length - lista.filter(estaAVista).length;

  async function lerVisao(pedir) {
    try {
      const v = await pedir();
      return { tipos: v?.tipos ?? [], protegido: !!v?.protegido };
    } catch (err) {
      console.error('Erro ao ler o catálogo de tipos:', err);
      return { tipos: [], protegido: false };
    }
  }

  const aberturas = criarAberturas();

  async function abrir() {
    const abertura = aberturas.nova();
    const v = await lerVisao(() => GetTiposConhecidos());
    // Outra abertura começou enquanto esta esperava: o retorno desta é velho.
    if (!aberturas.vale(abertura)) return;
    visao = v;
    lista = juntarTipos(visao, config.omitir_tipos);
    aVistaAgora = aVista(lista, config.omitir_tipos);
    verTodos = false;
  }

  // Tipo novo visto num processo: com a lista visível entra no fim, à vista;
  // oculta, a próxima abertura recalcula.
  async function aoCatalogo() {
    if (!visivel) return;
    visao = await lerVisao(() => GetTiposConhecidos());
    if (!visivel) return;
    const r = acrescentarNovos(lista, visao, config.omitir_tipos);
    lista = r.lista;
    aVistaAgora = [...aVistaAgora, ...r.novos];
  }

  let cancelarCatalogo = null;
  onMount(() => {
    cancelarCatalogo = EventsOn('tipos:catalogo', aoCatalogo);
  });
  onDestroy(() => {
    cancelarCatalogo?.();
  });

  let grupoEl;
  let campoEl;

  function botaoDe(codigo, papel) {
    for (const b of grupoEl?.querySelectorAll(`[data-papel="${papel}"]`) ?? []) {
      if (mesmoCodigo(b.dataset.codigo, codigo)) return b;
    }
    return null;
  }

  // Ações que mexem no tipos.json mostram o Salvo da "Lista padrão".
  const DO_CATALOGO = new Set(['salvar', 'excluir-padrao', 'esquecer']);

  // Devolve se a ação deu certo. corte: frase do corte de dígitos do campo
  // "Outro código" (D9), anunciada junto do "omitido".
  async function acionar(et, acao, botao, corte = '') {
    if (!trava.tentar(et.codigo)) return false;
    trava = trava;
    try {
      const efeito = acao === 'excluir' ? iconesDaEtiqueta(et).excluir : acao;
      const antes = mostradas.map((x) => x.codigo);
      const indice = antes.findIndex((c) => mesmoCodigo(c, et.codigo));
      const r = await executarAcao(et, acao, {
        protegido: visao.protegido,
        omitir: config.omitir_tipos ?? [],
        SalvarTipoPadrao,
        ExcluirTipoPadrao,
        EsquecerTipo,
        gravarOmitir: (lista, frase) => gravarOmitir(lista, fraseComCorte(frase, corte))
      });
      if (!r.ok) {
        if (r.erro) avisar(r.erro, 'error');
        await tick();
        (botao?.isConnected ? botao : botaoDe(et.codigo, 'codigo'))?.focus();
        return false;
      }
      // Sobre a etiqueta atual da lista, não a do clique: um tipos:catalogo
      // pode tê-la mudado enquanto o binding corria (spec §4).
      const ap = aplicarAcao(lista, et.codigo, efeito, ehAtivo(et.codigo, config.omitir_tipos));
      let alvo = null;
      if (!ap.etiqueta) {
        alvo = focoAoSumir(antes, indice);
        aVistaAgora = aVistaAgora.filter((c) => !mesmoCodigo(c, et.codigo));
      }
      lista = ap.lista;
      if (DO_CATALOGO.has(efeito)) confirmarPadrao(r.frase);
      await tick();
      if (ap.foco === 'sumiu') {
        if (alvo === 'campo') campoEl?.focus();
        else (botaoDe(alvo.codigo, 'codigo') ?? campoEl)?.focus();
      } else if (ap.foco === 'clicado') {
        (botao?.isConnected ? botao : botaoDe(et.codigo, 'codigo'))?.focus();
      } else {
        (botaoDe(et.codigo, ap.foco) ?? botaoDe(et.codigo, 'codigo'))?.focus();
      }
      return true;
    } finally {
      trava.soltar(et.codigo);
      trava = trava;
    }
  }

  // Campo "Outro código".
  let texto = '';
  let erroCampo = '';
  let fraseCorte = '';
  let adicionando = false;

  function limparAjudaCampo() {
    erroCampo = '';
    fraseCorte = '';
  }

  function porAVista(codigo) {
    if (!aVistaAgora.some((c) => mesmoCodigo(c, codigo))) aVistaAgora = [...aVistaAgora, codigo];
  }

  async function adicionar() {
    if (adicionando) return;
    const entrada = entradaOutroCodigo(texto, lista, config.omitir_tipos, (c) => trava.travada(c));
    if (entrada.acao === 'invalido') {
      erroCampo = entrada.motivo;
      fraseCorte = '';
      return;
    }
    const { codigo, corte } = entrada;
    adicionando = true;
    try {
      // D9: já na lista, ativa a existente (se preciso) em vez de repetir.
      if (entrada.acao === 'existente') {
        const existente = lista.find((et) => mesmoCodigo(et.codigo, codigo));
        porAVista(existente.codigo);
        await tick();
        // Ação em curso nela: não chama o binding de novo; só limpa o campo e põe o foco.
        if (entrada.emCurso) {
          texto = '';
          fraseCorte = corte;
          botaoDe(existente.codigo, 'codigo')?.focus();
          return;
        }
        let ok = true;
        if (entrada.ativar) ok = await acionar(existente, 'alternar', botaoDe(existente.codigo, 'codigo'), corte);
        else {
          botaoDe(existente.codigo, 'codigo')?.focus();
          // Já ativa: não há "omitido"; anuncia só a frase do corte.
          if (corte) anunciar(fraseComCorte('', corte));
        }
        // Na falha, o texto digitado fica no campo.
        if (ok) {
          texto = '';
          fraseCorte = corte;
        }
        return;
      }
      // Sem frase no gravarOmitir: o "omitido" sai com o código que o Go
      // devolveu (em maiúsculas), depois do recarregarConfig.
      const ok = await gravarOmitir([...(config.omitir_tipos ?? []), codigo], '');
      if (!ok) return;
      await recarregarConfig();
      await tick();
      const gravado = (config.omitir_tipos ?? []).find((c) => mesmoCodigo(c, codigo)) ?? codigo;
      if (!lista.some((et) => mesmoCodigo(et.codigo, gravado))) {
        lista = [...lista, { codigo: gravado, padrao: false, vezes: 0, visto_em: '' }];
      }
      porAVista(gravado);
      anunciar(fraseComCorte(anuncioOmitido(gravado), corte));
      texto = '';
      fraseCorte = corte;
    } finally {
      adicionando = false;
    }
  }
</script>

<span id="rotulo-omitir" class="rotulo-campo">
  <span class="icone-rotulo"><Icone icone={EyeOff} tamanho={14} /></span>
  {TIPOS.rotulo}
  <Salvo campo="omitir" {confirmado} />
  <Salvo campo="padrao" {confirmado} />
</span>
<div
  id="etiquetas-tipos"
  role="group"
  aria-labelledby="rotulo-omitir"
  aria-describedby="ajuda-omitir"
  class="etiquetas"
  bind:this={grupoEl}
>
  {#each mostradas as et, i (et.codigo.toUpperCase())}
    <span class="etiqueta" class:ativa={ehAtivo(et.codigo, config.omitir_tipos)} class:nao-visto={descricaoEtiqueta(et) === TIPOS.aindaNaoVisto} in:fade={{ duration: duracaoMovimento(DUR_FAST) }}>
      <button
        type="button"
        class="etiqueta-codigo"
        data-papel="codigo"
        data-codigo={et.codigo}
        aria-pressed={ehAtivo(et.codigo, config.omitir_tipos)}
        aria-label={rotuloOmitir(et.codigo)}
        title={descricaoEtiqueta(et) ? `${rotuloOmitir(et.codigo)}. ${descricaoEtiqueta(et)}` : rotuloOmitir(et.codigo)}
        aria-describedby={descricaoEtiqueta(et) ? `desc-tipo-${i}` : undefined}
        aria-disabled={trava.travada(et.codigo) || undefined}
        on:click={(e) => acionar(et, 'alternar', e.currentTarget)}
      >
        {#if ehAtivo(et.codigo, config.omitir_tipos)}<Icone icone={EyeOff} tamanho={12} />{/if}
        <span class="codigo-texto">{et.codigo}</span>
      </button>
      {#if descricaoEtiqueta(et)}<span class="sr-only" id="desc-tipo-{i}">{descricaoEtiqueta(et)}</span>{/if}
      {#if iconesDaEtiqueta(et).salvar}
        <button
          type="button"
          class="etiqueta-icone"
          class:protegido={visao.protegido}
          data-papel="salvar"
          data-codigo={et.codigo}
          aria-label={rotuloSalvarPadrao(et.codigo)}
          title={visao.protegido ? DICA_CATALOGO_PROTEGIDO : rotuloSalvarPadrao(et.codigo)}
          aria-describedby={visao.protegido ? 'dica-catalogo-protegido' : undefined}
          aria-disabled={trava.travada(et.codigo) || visao.protegido || undefined}
          on:click={(e) => acionar(et, 'salvar', e.currentTarget)}
        >
          <Icone icone={BookmarkPlus} tamanho={12} />
        </button>
      {/if}
      {#if iconesDaEtiqueta(et).excluir === 'remover'}
        <button
          type="button"
          class="etiqueta-icone"
          data-papel="excluir"
          data-codigo={et.codigo}
          aria-label={rotuloRemover(et.codigo)}
          title={rotuloRemover(et.codigo)}
          aria-disabled={trava.travada(et.codigo) || undefined}
          on:click={(e) => acionar(et, 'excluir', e.currentTarget)}
        >
          <Icone icone={X} tamanho={12} />
        </button>
      {:else}
        <button
          type="button"
          class="etiqueta-icone"
          class:protegido={visao.protegido}
          data-papel="excluir"
          data-codigo={et.codigo}
          aria-label={et.padrao ? rotuloExcluirPadrao(et.codigo) : rotuloEsquecer(et.codigo)}
          title={visao.protegido ? DICA_CATALOGO_PROTEGIDO : et.padrao ? rotuloExcluirPadrao(et.codigo) : rotuloEsquecer(et.codigo)}
          aria-describedby={visao.protegido ? 'dica-catalogo-protegido' : undefined}
          aria-disabled={trava.travada(et.codigo) || visao.protegido || undefined}
          on:click={(e) => acionar(et, 'excluir', e.currentTarget)}
        >
          <Icone icone={X} tamanho={12} />
        </button>
      {/if}
    </span>
  {/each}
</div>
{#if visao.protegido}<span class="sr-only" id="dica-catalogo-protegido">{DICA_CATALOGO_PROTEGIDO}</span>{/if}
<p class="help-text" id="ajuda-omitir">{TIPOS.ajuda}</p>
{#if ocultas > 0 || verTodos}
  <button
    type="button"
    class="ver-todos"
    aria-expanded={verTodos}
    aria-controls="etiquetas-tipos"
    on:click={() => (verTodos = !verTodos)}
  >
    {verTodos ? TIPOS.verMenos : textoVerTodos(ocultas)}
  </button>
{/if}
<div class="outro-codigo">
  <input
    type="text"
    aria-label={TIPOS.outroCodigoRotulo}
    placeholder={TIPOS.outroCodigo}
    aria-invalid={erroCampo ? 'true' : undefined}
    aria-describedby="ajuda-outro-codigo"
    autocomplete="off"
    spellcheck="false"
    bind:value={texto}
    bind:this={campoEl}
    on:input={limparAjudaCampo}
    on:keydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); adicionar(); } }}
  />
  <button type="button" class="btn-adicionar" on:click={adicionar}>
    <Icone icone={Plus} tamanho={12} />
    {TIPOS.adicionar}
  </button>
</div>
<p class="help-text" id="ajuda-outro-codigo">{erroCampo || fraseCorte}</p>

<style>
  .rotulo-campo {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--fs-base);
    font-weight: 500;
    color: var(--text-primary);
  }

  .icone-rotulo {
    display: inline-flex;
    flex-shrink: 0;
    color: var(--text-secondary);
  }

  .etiquetas {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }

  /* Moldura sem fundo próprio: inativa fica sobre o --surface do painel. Com
     box-sizing border-box, os 24 px incluem a borda; os ícones (24x24) passam
     por cima dela com margem -1px, e o alvo continua com 24 px. */
  .etiqueta {
    display: inline-flex;
    align-items: center;
    height: 24px;
    max-width: 256px;
    border: 1px solid var(--border-strong);
    border-radius: 4px;
    font-size: var(--fs-meta);
    color: var(--text-primary);
  }

  .etiqueta.ativa {
    background-color: var(--accent-soft);
    border-color: var(--accent-line);
    color: var(--accent-text);
    font-weight: 600;
  }

  .etiqueta.nao-visto {
    border-style: dashed;
  }

  .etiqueta button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 4px;
    padding: 0;
    border: none;
    background: none;
    font: inherit;
    color: inherit;
    cursor: pointer;
  }

  .etiqueta button[aria-disabled="true"] {
    cursor: default;
  }

  /* Dentro da moldura, o anel (o global de --focus-ring) fica para dentro. */
  .etiqueta button:focus-visible {
    outline-offset: -2px;
  }

  /* Toda etiqueta tem ao menos o excluir: a borda à direita do código é a
     divisória entre ele e o primeiro ícone. */
  .etiqueta .etiqueta-codigo {
    flex: 0 1 auto;
    min-width: 0;
    /* 24 px de alvo, como os ícones: a margem compensa a borda da etiqueta. */
    height: 24px;
    margin: -1px 0;
    padding: 0 6px;
    border-right: 1px solid var(--border);
    /* Canto de dentro da moldura (raio 4 menos a borda): o anel de foco e o
       realce de :active seguem o raio e não passam por cima da borda curva. */
    border-radius: 3px 0 0 3px;
  }

  /* Toda etiqueta termina no excluir: o último botão é sempre um ícone. */
  .etiqueta button:last-of-type {
    border-radius: 0 3px 3px 0;
  }

  .etiqueta-codigo :global(svg) {
    flex: none;
  }

  .codigo-texto {
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .etiqueta .etiqueta-icone {
    width: 24px;
    height: 24px;
    flex: none;
    margin: -1px 0;
    color: var(--text-secondary);
  }

  .etiqueta .etiqueta-icone:not([aria-disabled="true"]):hover {
    color: var(--text-primary);
  }

  /* Catálogo protegido: os ícones que mexem no tipos.json parecem desativados,
     como os outros aria-disabled do app (ProcessList, ReprocessarItem); o
     hover já não vale com aria-disabled. Remover e o código seguem normais. */
  .etiqueta .etiqueta-icone.protegido {
    opacity: 0.6;
  }

  .help-text {
    font-size: var(--fs-meta);
    color: var(--text-secondary);
    margin: 0;
  }

  .help-text:empty {
    display: none;
  }

  .outro-codigo {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  input[type="text"] {
    flex: 1;
    min-width: 0;
    padding: 6px 8px;
    border: 1px solid var(--border-strong);
    border-radius: 4px;
    background-color: var(--bg-main);
    color: var(--text-primary);
    font-size: var(--fs-base);
    font-family: inherit;
  }

  .btn-adicionar,
  .ver-todos {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-family: inherit;
    font-size: var(--fs-base);
    font-weight: 500;
    padding: 6px 10px;
    border-radius: 4px;
    border: none;
    cursor: pointer;
    flex-shrink: 0;
  }

  .btn-adicionar {
    background-color: var(--accent-strong);
    color: var(--on-accent);
  }

  .btn-adicionar:hover {
    background-color: var(--accent-strong-hover);
  }

  .btn-adicionar:focus-visible {
    outline-offset: 2px;
  }

  .ver-todos {
    align-self: flex-start;
    background: none;
    color: var(--accent-text);
    padding: 2px 0;
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    padding: 0;
    margin: -1px;
    overflow: hidden;
    clip: rect(0, 0, 0, 0);
    white-space: nowrap;
    border: 0;
  }
</style>
