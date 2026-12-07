import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { MimoTts } from '../../src/media/tts.js'

function tempRef() {
  const dir = mkdtempSync(join(tmpdir(), 'dsh-qq-tts-'))
  const path = join(dir, 'ref.wav')
  writeFileSync(path, Buffer.from('RIFF0000WAVEfmt ', 'ascii'))
  return path
}

test('builds the MIMO voice-clone payload and decodes wav', async () => {
  const ref = tempRef()
  process.env.DSH_QQ_FAKE_MIMO_KEY = 'test-key'
  const calls = []
  const originalFetch = globalThis.fetch
  globalThis.fetch = async (url, options) => {
    calls.push({ url, body: JSON.parse(options.body), headers: options.headers })
    return {
      ok: true,
      status: 200,
      text: async () => JSON.stringify({
        choices: [{ message: { audio: { data: Buffer.from('wav-bytes').toString('base64') } } }],
      }),
    }
  }
  try {
    const tts = new MimoTts({
      config: { apiKeyEnv: 'DSH_QQ_FAKE_MIMO_KEY', refAudioPath: ref, maxChars: 5, stylePrompt: '温柔一点' },
      logger: {},
    })
    assert.equal(tts.available, true)
    const result = await tts.synthesize('一二三四五六七')
    assert.equal(result.buffer.toString(), 'wav-bytes')
    assert.equal(calls.length, 1)
    assert.equal(calls[0].url, 'https://api.xiaomimimo.com/v1/chat/completions')
    assert.equal(calls[0].body.model, 'mimo-v2.5-tts-voiceclone')
    assert.equal(calls[0].body.messages[0].content, '温柔一点')
    assert.equal(calls[0].body.messages[1].content, '一二三四五')
    assert.match(calls[0].body.audio.voice, /^data:audio\/wav;base64,/)
    assert.equal(calls[0].headers.Authorization, 'Bearer test-key')
  } finally {
    globalThis.fetch = originalFetch
    delete process.env.DSH_QQ_FAKE_MIMO_KEY
  }
})

test('reports unavailable without a credential or reference audio', () => {
  const tts = new MimoTts({ config: { apiKeyEnv: 'DSH_QQ_MISSING_KEY' }, logger: {} })
  assert.equal(tts.available, false)
})
