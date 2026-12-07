/**
 * Xiaomi MIMO TTS (OpenAI-compatible chat/completions).
 *
 * Three modes share one endpoint:
 * - `clone`  → `mimo-v2.5-tts-voiceclone`: `audio.voice` is a data URI of the
 *   reference sample; the user message carries the style instruction.
 * - `design` → `mimo-v2.5-tts-voicedesign`: the user message is the mandatory
 *   voice-design prompt (gender, age, timbre, delivery), no audio.voice.
 * - `preset` → `mimo-v2.5-tts`: `audio.voice` names a built-in voice.
 *
 * In every mode `messages[1]` (assistant) carries the text to read, and the
 * response audio is `choices[0].message.audio.data` (base64 wav, 24 kHz mono).
 *
 * @module dsh-qq/tts
 */

import { existsSync, readFileSync } from 'node:fs'
import { homedir } from 'node:os'

const DEFAULT_BASE_URL = 'https://api.xiaomimimo.com/v1'
const DEFAULT_MODELS = {
  clone: 'mimo-v2.5-tts-voiceclone',
  design: 'mimo-v2.5-tts-voicedesign',
  preset: 'mimo-v2.5-tts',
}
const DEFAULT_REF_AUDIO = '~/qq_bot/data/voice_ref/lilith_ref.wav'
const DEFAULT_MAX_CHARS = 800
const MAX_VOICE_BASE64_BYTES = 10 * 1024 * 1024
const MAX_DESIGN_CHARS = 300
// Only the preset model (`mimo-v2.5-tts`) supports singing; clone and design
// treat the tag as literal text, so it is stripped before the request.
const SING_TAG = /^\s*[（(\[]\s*(唱歌|sing|singing)\s*[)）\]]\s*/i

/** Built-in preset voices of the `mimo-v2.5-tts` model (the only singing model). */
export const PRESET_VOICES = {
  mimo_default: '默认音色，中国集群为冰糖、其它集群为 Mia',
  冰糖: '中文女声，清亮',
  茉莉: '中文女声',
  苏打: '中文男声',
  白桦: '中文男声',
  Mia: '英文女声',
  Chloe: '英文女声',
  Milo: '英文男声',
  Dean: '英文男声',
}

/** Ensure a singing request starts with the `(唱歌)` tag preset mode needs. */
export function withSingingTag(text) {
  const value = String(text ?? '').trim()
  return SING_TAG.test(value) ? value : `(唱歌)${value}`
}

/** Trim to a character budget, tolerating unset input. */
function clip(value, max) {
  return String(value ?? '').trim().slice(0, max)
}

/**
 * Build one TTS request body.
 * @param {object} options
 * @param {'clone'|'design'|'preset'} options.mode
 * @param {string} [options.model]
 * @param {string} options.text - text to read aloud.
 * @param {string} [options.style] - natural-language delivery instruction.
 * @param {string} [options.voice] - voice-design prompt (design mode only).
 * @param {string} [options.voiceName] - preset voice id (preset mode only).
 * @param {string} [options.refDataUri] - reference audio data URI (clone mode only).
 * @param {string} [options.designPrompt] - configured default voice description.
 * @param {number} [options.maxChars]
 * @returns {{ model: string, messages: object[], audio: object }}
 */
export function buildTtsRequest({
  mode = 'clone',
  model,
  text,
  style,
  voice,
  voiceName,
  refDataUri,
  designPrompt,
  maxChars = DEFAULT_MAX_CHARS,
}) {
  if (!Object.hasOwn(DEFAULT_MODELS, mode)) throw new Error(`unknown TTS mode: ${mode}`)
  const singing = SING_TAG.test(String(text ?? ''))
  const clipped = clip(singing && mode !== 'preset' ? String(text).replace(SING_TAG, '') : text, maxChars)
  if (!clipped) throw new Error('TTS text is empty')
  const styleText = clip(style, MAX_DESIGN_CHARS)
  const body = {
    model: model || DEFAULT_MODELS[mode],
    messages: [
      { role: 'user', content: '' },
      { role: 'assistant', content: clipped },
    ],
    audio: {},
  }

  if (mode === 'clone') {
    if (!refDataUri) throw new Error('clone mode needs a reference audio sample')
    body.messages[0].content = styleText
    body.audio = { voice: refDataUri }
    return body
  }

  if (mode === 'preset') {
    body.messages[0].content = styleText
    body.audio = { format: 'wav', voice: voiceName || 'mimo_default' }
    return body
  }

  // design: the user message is the mandatory voice description.
  const design = [clip(voice, MAX_DESIGN_CHARS), styleText].filter(Boolean).join('；')
    || clip(designPrompt, MAX_DESIGN_CHARS)
  if (!design) throw new Error('design mode needs a voice description')
  body.messages[0].content = design
  body.audio = { format: 'wav' }
  return body
}

export class MimoTts {
  #log
  #baseUrl
  #mode
  #model
  #apiKeyEnv
  #refPath
  #style
  #designPrompt
  #voiceName
  #timeoutMs
  #maxChars
  #refCache

  constructor({ config = {}, logger = console }) {
    this.#log = logger
    this.#mode = String(config.mode || 'clone')
    this.#baseUrl = String(config.baseUrl || process.env.MIMO_TTS_BASE_URL || DEFAULT_BASE_URL).replace(/\/+$/, '')
    this.#model = String(config.model || DEFAULT_MODELS[this.#mode] || DEFAULT_MODELS.clone)
    this.#apiKeyEnv = String(config.apiKeyEnv || 'MIMO_API_KEY')
    this.#refPath = String(config.refAudioPath || process.env.MIMO_TTS_REF_AUDIO || DEFAULT_REF_AUDIO)
      .replace(/^~(?=$|\/)/, homedir())
    this.#style = String(config.stylePrompt || '')
    this.#designPrompt = String(config.voiceDesign || '')
    this.#voiceName = String(config.voice || 'mimo_default')
    this.#timeoutMs = Number(config.timeoutMs) || 120_000
    this.#maxChars = Number(config.maxChars) || DEFAULT_MAX_CHARS
  }

  get mode() {
    return this.#mode
  }

  get available() {
    if (!process.env[this.#apiKeyEnv]) return false
    if (this.#mode === 'clone') return existsSync(this.#refPath)
    return true
  }

  /** Build the reference-audio data URI once per process. */
  #voiceDataUri() {
    if (this.#refCache) return this.#refCache
    if (!existsSync(this.#refPath)) {
      throw new Error(`MIMO TTS reference audio not found: ${this.#refPath}`)
    }
    const bytes = readFileSync(this.#refPath)
    if (Math.ceil(bytes.length / 3) * 4 > MAX_VOICE_BASE64_BYTES) {
      throw new Error(`MIMO TTS reference audio is too large (${bytes.length} bytes): ${this.#refPath}`)
    }
    const mime = this.#refPath.toLowerCase().endsWith('.mp3') ? 'audio/mpeg' : 'audio/wav'
    this.#refCache = `data:${mime};base64,${bytes.toString('base64')}`
    return this.#refCache
  }

  /**
   * Synthesize one reply.
   * @param {string} text - text to read aloud.
   * @param {{ voice?: string, style?: string }} [options] - design prompt / delivery.
   * @returns {Promise<{ buffer: Buffer, filename: string, mime: string }>}
   */
  async synthesize(text, { voice, style } = {}) {
    const apiKey = process.env[this.#apiKeyEnv]
    if (!apiKey) throw new Error(`MIMO TTS credential ${this.#apiKeyEnv} is not set`)
    const body = buildTtsRequest({
      mode: this.#mode,
      model: this.#model,
      text,
      style: style ?? this.#style,
      voice,
      voiceName: this.#voiceName,
      designPrompt: this.#designPrompt,
      refDataUri: this.#mode === 'clone' ? this.#voiceDataUri() : undefined,
      maxChars: this.#maxChars,
    })

    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), this.#timeoutMs)
    timer.unref?.()
    let payload
    try {
      const response = await fetch(`${this.#baseUrl}/chat/completions`, {
        method: 'POST',
        headers: {
          Authorization: `Bearer ${apiKey}`,
          'Content-Type': 'application/json',
        },
        body: JSON.stringify(body),
        signal: controller.signal,
      })
      const textBody = await response.text()
      if (!response.ok) {
        throw new Error(`MIMO TTS HTTP ${response.status}: ${textBody.slice(0, 300)}`)
      }
      try { payload = JSON.parse(textBody) } catch { throw new Error('MIMO TTS returned non-JSON') }
    } finally {
      clearTimeout(timer)
    }

    const data = payload?.choices?.[0]?.message?.audio?.data
    if (typeof data !== 'string' || data.length === 0) {
      throw new Error(`MIMO TTS returned no audio: ${JSON.stringify(payload).slice(0, 200)}`)
    }
    const buffer = Buffer.from(data, 'base64')
    return { buffer, filename: `voice-${Date.now()}.wav`, mime: 'audio/wav' }
  }
}
