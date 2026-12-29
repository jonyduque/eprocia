// F-AC-13 (etapa do placeholder): o campo de tipos omitidos não pode mostrar um
// exemplo que pareça valor já configurado nem repetir a ajuda.
// Rodar com: node --test frontend/omitir-tipos.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { PLACEHOLDER_OMITIR_TIPOS } from './src/lib/textos.js';

const raiz = dirname(fileURLToPath(import.meta.url));
const settings = readFileSync(join(raiz, 'src', 'components', 'Settings.svelte'), 'utf8').replace(/\r\n/g, '\n');

function campoOmitir() {
  const i = settings.indexOf('id="omitir-tipos"');
  assert.ok(i > 0, 'campo omitir-tipos não encontrado');
  return settings.slice(settings.lastIndexOf('<input', i), settings.indexOf('/>', i));
}

function ajudaOmitir() {
  const m = settings.match(/<p[^>]*id="ajuda-omitir"[^>]*>([\s\S]*?)<\/p>/);
  assert.ok(m, 'ajuda-omitir não encontrada');
  return m[1];
}

test('placeholder do campo de tipos vem de textos.js', () => {
  assert.match(campoOmitir(), /placeholder=\{PLACEHOLDER_OMITIR_TIPOS\}/);
});

test('placeholder não imita um valor nem repete a ajuda', () => {
  const p = PLACEHOLDER_OMITIR_TIPOS;
  assert.ok(p.length > 0 && p.length <= 32, 'placeholder curto');
  // Um código em maiúsculas (EXTR, COMP) no campo vazio parece já configurado.
  assert.doesNotMatch(p, /\b[A-Z]{3,}\b/);
  assert.ok(!ajudaOmitir().includes(p), 'placeholder repete a ajuda');
});
