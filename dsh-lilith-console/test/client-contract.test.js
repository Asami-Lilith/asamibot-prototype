import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const source = readFileSync(path.join(root, 'client.js'), 'utf8');
const schemaModule = await import(pathToFileURL(path.join(root, 'lib', 'schema.js')).href);
const { CONFIG_SCHEMA } = schemaModule;

function extractDictionary(name) {
  const marker = `const ${name} = {`;
  const start = source.indexOf(marker);
  assert.ok(start >= 0, `${name} dictionary is declared`);
  const open = source.indexOf('{', start);
  const end = source.indexOf('\n    };', open);
  assert.ok(end > open, `${name} dictionary is closed`);
  const literal = source.slice(open, end + 6);
  return new Function(`"use strict"; return (${literal});`)();
}

const zh = extractDictionary('ZH');
const en = extractDictionary('EN');

const required = new Set();
const add = (key) => required.add(key);

function addSelectOptions(field) {
  if (!Array.isArray(field.options)) return;
  for (const option of field.options) {
    assert.ok(option && typeof option.labelKey === 'string' && option.labelKey !== '', `option labelKey in ${field.key}`);
    add(option.labelKey);
  }
}

for (const section of CONFIG_SCHEMA.sections) {
  add(`section.${section.id}`);
  const bots = section.kind === 'bots' || section.id === 'bots';
  for (const field of section.fields) {
    const prefix = bots ? 'field.bots.' : 'field.';
    add(`${prefix}${field.key}.label`);
    add(`${prefix}${field.key}.help`);
    addSelectOptions(field);
  }
  for (const field of section.ttsFields || []) {
    add(`field.bots.${field.key}.label`);
    add(`field.bots.${field.key}.help`);
    addSelectOptions(field);
  }
}

for (const key of [
  'option.reasoningEffort.inherit', 'option.reasoningEffort.off', 'option.reasoningEffort.low',
  'option.reasoningEffort.high', 'option.reasoningEffort.max',
  'option.ttsMode.inherit', 'option.ttsMode.clone', 'option.ttsMode.design', 'option.ttsMode.preset',
  'option.ttsEnabled.inherit', 'option.ttsEnabled.true', 'option.ttsEnabled.false',
  'option.logLevel.debug', 'option.logLevel.info', 'option.logLevel.warn', 'option.logLevel.error',
  'option.skills.inherit', 'option.botId.inherit', 'option.skills.required', 'option.botId.required',
]) add(key);

for (const key of ['run.status.updated', 'run.status.skipped', 'run.status.error', 'run.status.unknown']) add(key);

for (const match of source.matchAll(/\b(?:tr|trNow|t|trRef\.current)\('([^']+)'\)/g)) add(match[1]);

test('zh and en dictionaries are present and have matching, non-empty strings', () => {
  const zhKeys = Object.keys(zh).sort();
  const enKeys = Object.keys(en).sort();
  assert.ok(zhKeys.length > 200, 'dictionary has a reasonable number of keys');
  assert.deepEqual(zhKeys, enKeys, 'zh and en expose the same keys');
  for (const key of zhKeys) {
    assert.equal(typeof zh[key], 'string', `zh[${key}] is a string`);
    assert.equal(typeof en[key], 'string', `en[${key}] is a string`);
    assert.ok(zh[key].trim().length > 0, `zh[${key}] is not empty`);
    assert.ok(en[key].trim().length > 0, `en[${key}] is not empty`);
  }
});

test('every schema section, field, help text and option label has zh/en copy', () => {
  assert.ok(required.size > 150, 'schema and source produced the expected key set');
  for (const key of [...required].sort()) {
    assert.ok(Object.prototype.hasOwnProperty.call(zh, key), `missing zh key: ${key}`);
    assert.ok(Object.prototype.hasOwnProperty.call(en, key), `missing en key: ${key}`);
  }
});

test('client bundle follows the module loader and dependency rules', () => {
  assert.match(source, /window\.__ModuleLoader__\.load\(\{/);
  assert.match(source, /id: '@local\/dsh-lilith-console'/);
  assert.match(source, /factory\(require\)\s*\{/);
  const requireCalls = [...source.matchAll(/\brequire\((['"])([^'"]+)\1\)/g)].map((match) => match[2]);
  assert.deepEqual([...new Set(requireCalls)], ['react']);
  assert.doesNotMatch(source, /@deepseek-ai\/dsh-client-ui-primitives/);
  assert.doesNotMatch(source, /(?:^|\n)\s*import\s/);
  assert.doesNotMatch(source, /export\s+(?:default|const|function|class|\{)/);
  assert.doesNotMatch(source, /dangerouslySetInnerHTML|window\.confirm|window\.alert|document\.body|\balert\(/);
});

test('apply registers the locale, sidebar entry and main panel through ctx.slots.inject', () => {
  assert.match(source, /ctx\.effect\(\(\) => ctx\.locale\.register\('lilithConsole', \{ zh: ZH, en: EN \}\), 'lilith-console: dictionaries'\)/);
  assert.match(source, /ctx\.locale\.bind\('lilithConsole'\)/);
  assert.match(source, /ctx\.slots\.inject\('sidebar\.panellist', \(\) => ctx\.slots\.register\(\{/);
  assert.match(source, /name: 'sidebar\.panellist', id: 'lilith-console', order: 20, label: \(\) => t\('panel\.title'\)/);
  assert.match(source, /ctx\.slots\.inject\('main', \(\) => ctx\.slots\.register\(\{/);
  assert.match(source, /name: 'main', key: 'lilith-console', locale: 'lilithConsole', inject: \(\) => \(\{ tr: t \}\)/);
  assert.match(source, /const tr = props\.t \|\| props\.tr \|\| \(\(key\) => key\)/);
});

test('theme tokens stay inside the contract and no literal colors are used', () => {
  const allowed = new Set([
    '--dsw-alias-bg-base', '--dsw-alias-bg-layer-1', '--dsw-alias-bg-layer-2', '--dsw-alias-bg-overlay',
    '--dsw-alias-border-l1', '--dsw-alias-border-l2', '--dsw-alias-brand-primary',
    '--dsw-alias-label-primary', '--dsw-alias-label-secondary',
    '--dsw-alias-state-error-primary', '--dsw-alias-state-idle-primary',
    '--dsw-alias-state-success-primary', '--dsw-alias-state-warn-primary',
    '--dsw-specific-sidebar-fill',
  ]);
  const used = new Set([...source.matchAll(/--dsw-[a-z0-9-]+/g)].map((match) => match[0]));
  assert.ok(used.size >= 10, 'theme tokens are used for styling');
  for (const token of used) assert.ok(allowed.has(token), `unexpected theme token: ${token}`);
  const usedClearance = new Set([...source.matchAll(/--dsh-[a-z0-9-]+/g)].map((match) => match[0]));
  assert.deepEqual([...usedClearance], ['--dsh-frame-top-clearance']);
  assert.doesNotMatch(source, /#[0-9a-fA-F]{3,8}\b|\brgba?\(|\bhsla?\(/);
  assert.doesNotMatch(source, /--dsw-alias-[a-z0-9-]+:\s/);
});

test('fetch wrapper uses same-origin credentials, JSON POSTs and error.message', () => {
  assert.match(source, /fetch\(API_BASE \+ path, init\)/);
  assert.match(source, /credentials: 'same-origin'/);
  assert.match(source, /init\.headers = \{ 'Content-Type': 'application\/json' \}/);
  assert.match(source, /init\.body = JSON\.stringify\(opts\.body\)/);
  assert.match(source, /payload\.error/);
  assert.match(source, /info\.message/);
  assert.match(source, /'\/config'/);
  assert.match(source, /'\/schedule'/);
  assert.match(source, /'\/run'/);
});

test('target kind guild_channel is shown with the channel label', () => {
  assert.match(source, /kind === 'channel' \|\| kind === 'guild_channel'\) return tr\('schedule\.target\.kind\.channel'\)/);
  assert.ok(Object.prototype.hasOwnProperty.call(zh, 'schedule.target.kind.channel'));
  assert.ok(Object.prototype.hasOwnProperty.call(en, 'schedule.target.kind.channel'));
});
