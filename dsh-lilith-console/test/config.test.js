import assert from 'node:assert/strict'
import { promises as fs } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'
import {
  applySettings,
  listSkills,
  parseConfigText,
  readConfigView,
  serializeConfig,
} from '../lib/config.js'
import { CONFIG_SCHEMA, SettingsError } from '../lib/schema.js'

function fixture() {
  return {
    mode: 'agent',
    dataDir: '/data',
    envFile: '/secret.env',
    agent: { model: 'm', reasoningEffort: 'high', baseURL: 'http://llm', apiKeyEnv: 'FAKE_KEY' },
    memory: { enabled: true },
    admin: { enabled: true, listen: '127.0.0.1:15420' },
    person: 'hidden-person',
    bots: [
      {
        id: 'lili',
        name: '莉莉丝',
        appId: 'fake-app',
        secretEnv: 'QQ_LILI_SECRET',
        enabled: true,
        tts: { mode: 'clone', maxChars: 800, apiKeyEnv: 'TTS_KEY', keepMe: true },
      },
      {
        id: 'gm',
        name: 'GM',
        appId: 'fake-gm-app',
        secretEnv: 'QQ_GM_SECRET',
        enabled: true,
        persona: 'zhao-yuxuan',
        tts: { enabled: true, mode: 'design', voiceDesign: 'v', maxChars: 200, singing: { enabled: true } },
      },
    ],
  }
}

const context = { skills: ['lilith-persona', 'zhao-yuxuan'], botIds: ['lili', 'gm'] }

test('config view exposes only the curated editable fields', () => {
  const view = readConfigView(fixture())
  assert.equal(view.values['agent.model'], 'm')
  assert.equal(view.values['agent.reasoningEffort'], 'high')
  assert.equal(view.values['tts.mode'], 'clone')
  assert.equal(view.values['ambient.enabled'], false)
  assert.equal(view.bots.length, 2)
  assert.deepEqual(view.bots[0].tts, {
    enabled: 'inherit',
    mode: 'clone',
    model: '',
    voiceDesign: '',
    voice: '',
    stylePrompt: '',
    maxChars: 800,
  })
  assert.equal(view.bots[1].tts.enabled, 'true')
  assert.equal(view.bots[1].tts.mode, 'design')
  const text = JSON.stringify(view)
  assert.equal(text.includes('fake-app'), false)
  assert.equal(text.includes('fake-gm-app'), false)
  assert.equal(text.includes('QQ_LILI_SECRET'), false)
  assert.equal(text.includes('QQ_GM_SECRET'), false)
  assert.equal(text.includes('apiKeyEnv'), false)
  assert.equal(text.includes('keepMe'), false)
  assert.equal(text.includes('singing'), false)
  assert.equal(view.bots[0].maxTokens, null)
})

test('applySettings updates curated global/bot/tts values and preserves unknown fields', () => {
  const raw = fixture()
  const view = readConfigView(raw)
  const settings = structuredClone(view)
  settings.values['agent.reasoningEffort'] = 'low'
  settings.values['memory.updateRecentMessages'] = 60
  settings.values['dragon.botId'] = 'gm'
  settings.bots[0].reasoning = 'high'
  settings.bots[0].maxTokens = 2048
  settings.bots[0].tts.mode = 'inherit'
  settings.bots[0].tts.maxChars = null
  settings.bots[1].model = 'special-model'
  settings.bots[1].tts.enabled = 'inherit'
  settings.bots[1].tts.mode = 'preset'
  settings.bots[1].tts.voice = 'voice-x'
  settings.bots[1].tts.maxChars = 333

  const next = applySettings(raw, settings, context)
  assert.equal(next.agent.reasoningEffort, 'low')
  assert.equal(next.memory.updateRecentMessages, 60)
  assert.equal(next.dragon.botId, 'gm')
  assert.equal(next.bots[0].reasoning, 'high')
  assert.equal(next.bots[0].maxTokens, 2048)
  assert.equal(next.bots[0].appId, 'fake-app')
  assert.equal(next.bots[0].tts.mode, undefined)
  assert.equal(next.bots[0].tts.maxChars, undefined)
  assert.equal(next.bots[0].tts.apiKeyEnv, 'TTS_KEY')
  assert.equal(next.bots[0].tts.keepMe, true)
  assert.equal(next.bots[1].model, 'special-model')
  assert.equal(next.bots[1].persona, 'zhao-yuxuan')
  assert.equal(next.bots[1].tts.enabled, undefined)
  assert.equal(next.bots[1].tts.mode, 'preset')
  assert.equal(next.bots[1].tts.voice, 'voice-x')
  assert.equal(next.bots[1].tts.voiceDesign, 'v')
  assert.equal(next.bots[1].tts.maxChars, 333)
  assert.deepEqual(next.bots[1].tts.singing, { enabled: true })
  assert.equal(next.envFile, '/secret.env')
  assert.equal(next.person, 'hidden-person')
  // Original input must not be mutated.
  assert.equal(raw.agent.reasoningEffort, 'high')
})

test('applySettings removes optional bot overrides when set back to inherit/empty', () => {
  const raw = fixture()
  const view = readConfigView(raw)
  const settings = structuredClone(view)
  settings.bots[1].persona = ''
  settings.bots[1].model = ''
  settings.bots[1].tts = { ...settings.bots[1].tts, enabled: 'inherit', mode: 'inherit', voiceDesign: '', maxChars: null }
  const next = applySettings(raw, settings, context)
  assert.equal(next.bots[1].persona, undefined)
  assert.equal(next.bots[1].model, undefined)
  assert.equal(next.bots[1].tts.mode, undefined)
  assert.equal(next.bots[1].tts.voiceDesign, undefined)
  assert.equal(next.bots[1].tts.maxChars, undefined)
  assert.deepEqual(next.bots[1].tts.singing, { enabled: true })

  // A bot with no raw tts gets no tts object when every override is inherited.
  const rawNoTts = fixture()
  delete rawNoTts.bots[0].tts
  const viewNoTts = readConfigView(rawNoTts)
  const nextNoTts = applySettings(rawNoTts, structuredClone(viewNoTts), context)
  assert.equal(nextNoTts.bots[0].tts, undefined)
})

test('applySettings rejects unknown bots, invalid fields and missing values', () => {
  const raw = fixture()
  const view = readConfigView(raw)
  const unknown = structuredClone(view)
  unknown.bots.push({ ...unknown.bots[0], id: 'new-bot' })
  assert.throws(() => applySettings(raw, unknown, context), error => error.code === 'config_invalid')

  const badSelect = structuredClone(view)
  badSelect.values['agent.reasoningEffort'] = 'extreme'
  assert.throws(() => applySettings(raw, badSelect, context), error => error.code === 'config_invalid')

  const badNumber = structuredClone(view)
  badNumber.values['agent.maxTokens'] = 1
  assert.throws(() => applySettings(raw, badNumber, context), error => error.code === 'config_invalid')

  const missing = structuredClone(view)
  delete missing.values['agent.model']
  assert.throws(() => applySettings(raw, missing, context), error => error.code === 'config_invalid')

  const unknownSkill = structuredClone(view)
  unknownSkill.bots[0].persona = 'nope'
  assert.throws(() => applySettings(raw, unknownSkill, context), error => error.code === 'config_invalid')
})

test('serializeConfig is deterministic pretty JSON and parseConfigText rejects junk', () => {
  const config = fixture()
  const text = serializeConfig(config)
  assert.equal(text.endsWith('\n'), true)
  assert.deepEqual(parseConfigText(text), config)
  assert.throws(() => parseConfigText('{oops', 'x.json'), error => error.code === 'config_invalid')
  assert.throws(() => parseConfigText('[]', 'x.json'), error => error.code === 'config_invalid')
  assert.equal(CONFIG_SCHEMA.sections.length, 7)
  assert.ok(new SettingsError('x', 'y').toJSON().message === 'y')
})

test('listSkills reads installed persona directories and keeps configured names visible', async () => {
  const tmp = await fs.mkdtemp(path.join(os.tmpdir(), 'lc-skills-'))
  try {
    await fs.mkdir(path.join(tmp, 'skills', 'installed'), { recursive: true })
    await fs.writeFile(path.join(tmp, 'skills', 'installed', 'SKILL.md'), '# test\n')
    await fs.mkdir(path.join(tmp, 'skills', 'empty'), { recursive: true })
    await fs.mkdir(path.join(tmp, 'skills', '.hidden'), { recursive: true })
    const config = { skillsDir: 'skills', persona: { default: 'lilith-persona' }, bots: [{ id: 'a', persona: 'zhao-yuxuan' }] }
    const names = await listSkills(config, { botDir: tmp, home: tmp })
    assert.deepEqual(names, ['installed', 'lilith-persona', 'zhao-yuxuan'])
  } finally {
    await fs.rm(tmp, { recursive: true, force: true })
  }
})
