/**
 * User-facing configuration contract for the DSH sidebar console.
 *
 * Only day-to-day runtime settings are exposed here. Infrastructure and
 * credential fields (data directories, env file names, app ids, secrets,
 * admin listeners, logging sinks, MCP paths …) deliberately stay in the
 * lilith-bot config.json managed by the operator. Values are addressed by the
 * same dotted keys the Go config uses; the labels live in the client locale.
 */

const YES = ['off', 'low', 'high', 'max']
const TTS_MODES = ['clone', 'design', 'preset']
const INHERIT_TTS_MODES = ['inherit', ...TTS_MODES]
const LOG_LEVELS = ['debug', 'info', 'warn', 'error']
const LEVELS = ['inherit', 'off', 'low', 'high', 'max']
const TRI = ['inherit', 'true', 'false']

const options = (prefix, values) => values.map(value => ({
  value,
  labelKey: `option.${prefix}.${value === '' || value === 'inherit' ? 'inherit' : value}`,
}))

const reasoningOptions = (inherit) => ({
  type: 'select',
  options: inherit
    ? [
        { value: '', labelKey: 'option.reasoningEffort.inherit' },
        ...YES.map(value => ({ value, labelKey: `option.reasoningEffort.${value}` })),
      ]
    : YES.map(value => ({ value, labelKey: `option.reasoningEffort.${value}` })),
})

export const CONFIG_SCHEMA = Object.freeze({
  version: 1,
  sections: [
    {
      id: 'model',
      fields: [
        { key: 'agent.model', type: 'string', default: 'deepseek-v4.1-flash', required: true, maxLength: 128 },
        { key: 'agent.reasoningEffort', ...reasoningOptions(false), default: 'high' },
        { key: 'agent.maxTokens', type: 'number', default: 5000, min: 256, max: 131072 },
        { key: 'agent.maxSteps', type: 'number', default: 8, min: 1, max: 64 },
        { key: 'agent.maxToolResultChars', type: 'number', default: 6000, min: 500, max: 100000 },
        { key: 'agent.qualityRetry', type: 'number', default: 1, min: 0, max: 5 },
        {
          key: 'agent.fallbackReply',
          type: 'textarea',
          default: '',
          optional: true,
          maxLength: 2000,
        },
        { key: 'agent.contextWindow', type: 'number', default: 262144, min: 4096, max: 1048576 },
        { key: 'agent.injectVision', type: 'boolean', default: true },
      ],
    },
    {
      id: 'bots',
      kind: 'bots',
      fields: [
        { key: 'enabled', type: 'boolean', default: true },
        { key: 'persona', type: 'skills', default: '', optional: true },
        { key: 'model', type: 'string', default: '', optional: true, maxLength: 128 },
        { key: 'reasoning', ...reasoningOptions(true), default: '' },
        { key: 'maxTokens', type: 'number', default: null, optional: true, min: 256, max: 131072 },
      ],
      ttsFields: [
        {
          key: 'tts.enabled',
          type: 'select',
          options: options('ttsEnabled', TRI),
          default: 'inherit',
        },
        {
          key: 'tts.mode',
          type: 'select',
          options: options('ttsMode', INHERIT_TTS_MODES),
          default: 'inherit',
        },
        { key: 'tts.model', type: 'string', default: '', optional: true, maxLength: 128 },
        {
          key: 'tts.voiceDesign',
          type: 'textarea',
          default: '',
          optional: true,
          maxLength: 1000,
        },
        { key: 'tts.voice', type: 'string', default: '', optional: true, maxLength: 128 },
        {
          key: 'tts.stylePrompt',
          type: 'textarea',
          default: '',
          optional: true,
          maxLength: 1000,
        },
        { key: 'tts.maxChars', type: 'number', default: null, optional: true, min: 50, max: 5000 },
      ],
    },
    {
      id: 'chat',
      fields: [
        { key: 'ambient.enabled', type: 'boolean', default: false },
        { key: 'ambient.channels', type: 'boolean', default: true },
        { key: 'ambient.batchMs', type: 'number', default: 2500, min: 0, max: 60000 },
        { key: 'ambient.minIntervalMs', type: 'number', default: 15000, min: 0, max: 600000 },
        { key: 'ambient.maxPerMinute', type: 'number', default: 4, min: 0, max: 100 },
        { key: 'ambient.maxMessages', type: 'number', default: 20, min: 1, max: 200 },
        { key: 'ambient.dropOnLimit', type: 'boolean', default: false },
        { key: 'history.maxMessages', type: 'number', default: 400, min: 10, max: 5000 },
        { key: 'history.injectMaxChars', type: 'number', default: 180000, min: 2000, max: 2000000 },
        { key: 'commands.enabled', type: 'boolean', default: true },
        { key: 'markdown.enabled', type: 'boolean', default: true },
        { key: 'markdown.images', type: 'boolean', default: true },
        { key: 'rest.enabled', type: 'boolean', default: true },
      ],
    },
    {
      id: 'memory',
      fields: [
        { key: 'memory.enabled', type: 'boolean', default: true },
        { key: 'memory.autoUpdate', type: 'boolean', default: true },
        { key: 'memory.updateEveryTurns', type: 'number', default: 2, min: 1, max: 100 },
        { key: 'memory.updateRecentMessages', type: 'number', default: 24, min: 4, max: 500 },
        {
          key: 'memory.updateReasoningEffort',
          ...reasoningOptions(false),
          default: 'low',
        },
        { key: 'memory.updateModel', type: 'string', default: '', optional: true, maxLength: 128 },
        { key: 'memory.updateMaxTokens', type: 'number', default: 4000, min: 256, max: 32000 },
        { key: 'memory.updateTimeoutMs', type: 'number', default: 60000, min: 5000, max: 600000 },
        { key: 'memory.budgetChars', type: 'number', default: 2500, min: 0, max: 50000 },
        { key: 'memory.chatCardChars', type: 'number', default: 1200, min: 0, max: 20000 },
        { key: 'memory.userCardChars', type: 'number', default: 600, min: 0, max: 20000 },
        { key: 'memory.maxCards', type: 'number', default: 500, min: 10, max: 10000 },
        { key: 'memory.searchLimit', type: 'number', default: 8, min: 1, max: 50 },
      ],
    },
    {
      id: 'style',
      fields: [
        { key: 'style.enabled', type: 'boolean', default: true },
        { key: 'style.lint', type: 'boolean', default: true },
        { key: 'style.rewrite', type: 'boolean', default: false },
        { key: 'style.maxRewrite', type: 'number', default: 180, min: 20, max: 2000 },
        { key: 'style.skipTools', type: 'boolean', default: true },
        { key: 'persona.default', type: 'skills', default: 'lilith-persona', required: true },
        { key: 'persona.maxChars', type: 'number', default: 60000, min: 1000, max: 500000 },
      ],
    },
    {
      id: 'output',
      fields: [
        { key: 'tts.enabled', type: 'boolean', default: false },
        {
          key: 'tts.mode',
          type: 'select',
          options: options('ttsMode', TTS_MODES),
          default: 'clone',
        },
        { key: 'tts.model', type: 'string', default: '', optional: true, maxLength: 128 },
        { key: 'tts.voiceDesign', type: 'textarea', default: '', optional: true, maxLength: 1000 },
        { key: 'tts.voice', type: 'string', default: '', optional: true, maxLength: 128 },
        { key: 'tts.stylePrompt', type: 'textarea', default: '', optional: true, maxLength: 1000 },
        { key: 'tts.maxChars', type: 'number', default: 800, min: 50, max: 5000 },
        { key: 'tts.timeoutMs', type: 'number', default: 120000, min: 5000, max: 600000 },
        { key: 'outbound.textChunkChars', type: 'number', default: 2000, min: 100, max: 20000 },
        { key: 'outbound.markdownChunkChars', type: 'number', default: 3000, min: 100, max: 20000 },
        { key: 'outbound.maxChunks', type: 'number', default: 5, min: 1, max: 100 },
        { key: 'outbound.pendingContinue', type: 'boolean', default: true },
        { key: 'outbound.activeFallback', type: 'boolean', default: true },
        { key: 'outbound.minSendIntervalMs', type: 'number', default: 0, min: 0, max: 600000 },
      ],
    },
    {
      id: 'features',
      fields: [
        { key: 'stickers.enabled', type: 'boolean', default: true },
        { key: 'stickers.minCount', type: 'number', default: 2, min: 1, max: 50 },
        { key: 'kaomoji.enabled', type: 'boolean', default: true },
        { key: 'aigengtu.enabled', type: 'boolean', default: true },
        { key: 'bangumi.enabled', type: 'boolean', default: false },
        { key: 'dragon.enabled', type: 'boolean', default: false },
        { key: 'dragon.botId', type: 'botId', default: '', optional: true },
        { key: 'logging.level', type: 'select', options: options('logLevel', LOG_LEVELS), default: 'info' },
      ],
    },
  ],
})

/** All editable global paths and their definitions, in schema order. */
export const GLOBAL_FIELDS = Object.freeze(CONFIG_SCHEMA.sections
  .filter(section => section.kind !== 'bots')
  .flatMap(section => section.fields))

export const BOTS_SECTION = Object.freeze(CONFIG_SCHEMA.sections.find(section => section.id === 'bots'))

export function fieldByKey(fields, key) {
  return fields.find(field => field.key === key)
}

/** Plain-language validation code used by the HTTP API and tests. */
export class SettingsError extends Error {
  constructor(code, message) {
    super(message)
    this.name = 'SettingsError'
    this.code = code
  }

  toJSON() {
    return { code: this.code, message: this.message }
  }
}

/**
 * Validate one typed value against a field definition.
 * @param {object} field
 * @param {unknown} value
 * @param {{skills?: string[], botIds?: string[]}} context
 */
export function validateFieldValue(field, value, context = {}) {
  const fail = message => {
    throw new SettingsError('config_invalid', `${field.key}: ${message}`)
  }
  switch (field.type) {
    case 'boolean':
      if (typeof value !== 'boolean') fail('must be true or false')
      return value
    case 'number': {
      const empty = value === null || value === undefined || value === ''
      if (empty) {
        if (field.optional) return null
        fail('must be a number')
      }
      if (typeof value !== 'number' || !Number.isFinite(value) || !Number.isInteger(value)) {
        fail('must be an integer')
      }
      if (field.min !== undefined && value < field.min) fail(`must be at least ${field.min}`)
      if (field.max !== undefined && value > field.max) fail(`must be at most ${field.max}`)
      return value
    }
    case 'string':
    case 'textarea': {
      if (typeof value !== 'string') fail('must be a string')
      if (value.length > (field.maxLength ?? (field.type === 'string' ? 512 : 4000))) {
        fail('is too long')
      }
      const trimmed = value.trim()
      if (trimmed === '' && field.required) fail('is required')
      if (trimmed === '' && field.optional) return ''
      return value
    }
    case 'select': {
      if (typeof value !== 'string') fail('must be an option string')
      if (!field.options.some(option => option.value === value)) {
        fail(`must be one of ${field.options.map(option => JSON.stringify(option.value)).join(', ')}`)
      }
      return value
    }
    case 'skills': {
      if (typeof value !== 'string') fail('must be a skill name')
      if (value === '') {
        if (field.required) fail('is required')
        return ''
      }
      if (!Array.isArray(context.skills) || !context.skills.includes(value)) {
        fail('must name an installed skill directory')
      }
      return value
    }
    case 'botId': {
      if (typeof value !== 'string') fail('must be a bot id')
      if (value === '') {
        if (field.required) fail('is required')
        return ''
      }
      if (!Array.isArray(context.botIds) || !context.botIds.includes(value)) {
        fail('must name a configured bot')
      }
      return value
    }
    default:
      fail(`has unsupported field type ${String(field.type)}`)
  }
}

/** Set a dotted path on a plain object, creating intermediate objects. */
export function setPath(target, dotted, value) {
  const parts = dotted.split('.')
  let cursor = target
  for (let index = 0; index < parts.length - 1; index += 1) {
    const part = parts[index]
    if (cursor[part] === undefined || cursor[part] === null) cursor[part] = {}
    if (typeof cursor[part] !== 'object' || Array.isArray(cursor[part])) {
      throw new SettingsError('config_invalid', `${dotted}: parent ${part} is not an object`)
    }
    cursor = cursor[part]
  }
  cursor[parts[parts.length - 1]] = value
}

/** Read a dotted path from a plain object. */
export function getPath(source, dotted) {
  let cursor = source
  for (const part of dotted.split('.')) {
    if (cursor === null || typeof cursor !== 'object') return undefined
    cursor = cursor[part]
  }
  return cursor
}
