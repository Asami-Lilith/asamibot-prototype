/**
 * Read the operator-managed lilith-bot config.json into a compact editable
 * view, and apply edits back without touching credentials or infrastructure
 * fields. The Go binary remains the final validator.
 */

import { createHash } from 'node:crypto'
import { promises as fs } from 'node:fs'
import path from 'node:path'
import {
  BOTS_SECTION,
  GLOBAL_FIELDS,
  SettingsError,
  getPath,
  setPath,
  validateFieldValue,
} from './schema.js'

function isPlainObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

export function revisionOf(rawText) {
  return createHash('sha256').update(rawText, 'utf8').digest('hex').slice(0, 16)
}

export function parseConfigText(rawText, configPath = 'config.json') {
  let config
  try {
    config = JSON.parse(rawText)
  } catch (error) {
    throw new SettingsError('config_invalid', `${configPath}: invalid JSON (${error.message})`)
  }
  if (!isPlainObject(config)) {
    throw new SettingsError('config_invalid', `${configPath}: top-level JSON must be an object`)
  }
  return config
}

export async function readConfigDocument(configPath) {
  let rawText
  try {
    rawText = await fs.readFile(configPath, 'utf8')
  } catch (error) {
    throw new SettingsError('config_unreadable', `Cannot read ${configPath}: ${error.message}`)
  }
  return { rawText, config: parseConfigText(rawText, configPath), revision: revisionOf(rawText) }
}

function normalizeValue(field, rawValue) {
  if (rawValue === undefined || rawValue === null) return field.default
  switch (field.type) {
    case 'boolean':
      return typeof rawValue === 'boolean' ? rawValue : field.default
    case 'number': {
      if (typeof rawValue !== 'number' || !Number.isFinite(rawValue)) return field.default
      if (field.optional && rawValue === 0) return null
      return rawValue
    }
    case 'select':
      if (typeof rawValue === 'string' && field.options.some(option => option.value === rawValue)) {
        return rawValue
      }
      return field.default
    case 'string':
    case 'textarea':
    case 'skills':
    case 'botId':
      return typeof rawValue === 'string' ? rawValue : field.default
    default:
      return field.default
  }
}

function normalizeBot(rawBot) {
  if (!isPlainObject(rawBot)) {
    throw new SettingsError('config_invalid', 'bots[] entries must be objects')
  }
  const bot = {
    id: typeof rawBot.id === 'string' ? rawBot.id : '',
    name: typeof rawBot.name === 'string' && rawBot.name.trim() !== '' ? rawBot.name : String(rawBot.id ?? ''),
  }
  for (const field of BOTS_SECTION.fields) {
    bot[field.key] = normalizeValue(field, rawBot[field.key])
  }
  bot.tts = {}
  if (rawBot.tts !== undefined && rawBot.tts !== null && !isPlainObject(rawBot.tts)) {
    throw new SettingsError('config_invalid', `bots[${bot.id}].tts must be an object when present`)
  }
  const rawTts = isPlainObject(rawBot.tts) ? rawBot.tts : {}
  for (const field of BOTS_SECTION.ttsFields) {
    const key = field.key.slice('tts.'.length)
    if (key === 'enabled') {
      bot.tts[key] = rawTts.enabled === undefined || rawTts.enabled === null
        ? 'inherit'
        : rawTts.enabled === true ? 'true' : rawTts.enabled === false ? 'false' : 'inherit'
    } else if (key === 'mode') {
      bot.tts[key] = typeof rawTts[key] === 'string' && INHERIT_TTS_MODES.includes(rawTts[key])
        ? rawTts[key]
        : 'inherit'
    } else if (field.type === 'number') {
      bot.tts[key] = typeof rawTts[key] === 'number' && Number.isFinite(rawTts[key]) && rawTts[key] > 0
        ? rawTts[key]
        : null
    } else {
      bot.tts[key] = typeof rawTts[key] === 'string' ? rawTts[key] : ''
    }
  }
  return bot
}

const INHERIT_TTS_MODES = BOTS_SECTION.ttsFields
  .find(field => field.key === 'tts.mode')
  .options.map(option => option.value)

/** Build the safe, editable view returned by the state endpoint. */
export function readConfigView(config) {
  if (!isPlainObject(config)) {
    throw new SettingsError('config_invalid', 'config must be an object')
  }
  if (config.bots !== undefined && !Array.isArray(config.bots)) {
    throw new SettingsError('config_invalid', 'bots must be an array')
  }
  const values = {}
  for (const field of GLOBAL_FIELDS) {
    values[field.key] = normalizeValue(field, getPath(config, field.key))
  }
  return {
    values,
    bots: (config.bots ?? []).map(normalizeBot),
  }
}

function expandHome(value, home) {
  if (typeof value !== 'string') return value
  if (value === '~') return home
  if (value.startsWith('~/')) return path.join(home, value.slice(2))
  return value
}

/** Installed persona skill names plus currently configured names. */
export async function listSkills(config, { botDir, home = process.env.HOME ?? '' }) {
  let skillsDir = config.skillsDir || 'skills'
  skillsDir = expandHome(skillsDir, home)
  const absolute = path.isAbsolute(skillsDir) ? skillsDir : path.resolve(botDir, skillsDir)
  const names = new Set()
  try {
    const entries = await fs.readdir(absolute, { withFileTypes: true })
    for (const entry of entries) {
      if (!entry.isDirectory() || entry.name.startsWith('.')) continue
      try {
        await fs.access(path.join(absolute, entry.name, 'SKILL.md'))
        names.add(entry.name)
      } catch {
        // A directory without SKILL.md is not a persona.
      }
    }
  } catch (error) {
    if (error.code !== 'ENOENT') {
      throw new SettingsError('config_invalid', `Cannot list skill directories: ${error.message}`)
    }
  }
  for (const name of [config.persona?.default, ...(config.bots ?? []).map(bot => bot.persona)]) {
    if (typeof name === 'string' && name.trim() !== '') names.add(name)
  }
  return [...names].sort()
}

function validateSetting(field, value, context, prefix = '') {
  try {
    return validateFieldValue(field, value, context)
  } catch (error) {
    if (error instanceof SettingsError) {
      throw new SettingsError(error.code, `${prefix}${error.message}`)
    }
    throw error
  }
}

function setOrDelete(target, key, value, { deleteEmpty = false, deleteNull = false } = {}) {
  if ((deleteEmpty && value === '') || (deleteNull && value === null)) {
    delete target[key]
  } else {
    target[key] = value
  }
}

/** Apply validated settings, returning a new plain config object. */
export function applySettings(rawConfig, settings, context = {}) {
  if (!isPlainObject(rawConfig)) {
    throw new SettingsError('config_invalid', 'config must be an object')
  }
  if (!isPlainObject(settings) || !isPlainObject(settings.values) || !Array.isArray(settings.bots)) {
    throw new SettingsError('config_invalid', 'settings must contain values and bots')
  }
  const next = structuredClone(rawConfig)

  for (const field of GLOBAL_FIELDS) {
    if (!Object.prototype.hasOwnProperty.call(settings.values, field.key)) {
      throw new SettingsError('config_invalid', `${field.key}: field is missing`)
    }
    const value = validateSetting(field, settings.values[field.key], context)
    setPath(next, field.key, value)
  }

  if (!Array.isArray(next.bots)) next.bots = []
  const incoming = new Map()
  for (const bot of settings.bots) {
    if (!isPlainObject(bot) || typeof bot.id !== 'string' || bot.id === '') {
      throw new SettingsError('config_invalid', 'bots[] entries need an id')
    }
    if (incoming.has(bot.id)) {
      throw new SettingsError('config_invalid', `bots contains ${bot.id} twice`)
    }
    incoming.set(bot.id, bot)
  }
  const existingIds = new Set(next.bots.map(bot => bot.id))
  for (const id of incoming.keys()) {
    if (!existingIds.has(id)) {
      throw new SettingsError('config_invalid', `unknown bot ${id}; adding bots is not supported here`)
    }
  }

  for (const rawBot of next.bots) {
    const bot = incoming.get(rawBot.id)
    if (!bot) throw new SettingsError('config_invalid', `settings for bot ${rawBot.id} are missing`)
    if (!isPlainObject(bot.tts)) {
      throw new SettingsError('config_invalid', `bots[${rawBot.id}].tts must be an object`)
    }
    for (const field of BOTS_SECTION.fields) {
      if (!Object.prototype.hasOwnProperty.call(bot, field.key)) {
        throw new SettingsError('config_invalid', `bots[${rawBot.id}].${field.key}: field is missing`)
      }
      const value = validateSetting(field, bot[field.key], context, `bots[${rawBot.id}].`)
      switch (field.key) {
        case 'enabled':
          rawBot.enabled = value
          break
        case 'persona':
        case 'model':
        case 'reasoning':
          setOrDelete(rawBot, field.key, value, { deleteEmpty: true })
          break
        case 'maxTokens':
          setOrDelete(rawBot, field.key, value, { deleteNull: true })
          break
        default:
          rawBot[field.key] = value
      }
    }

    if (rawBot.tts !== undefined && rawBot.tts !== null && !isPlainObject(rawBot.tts)) {
      throw new SettingsError('config_invalid', `bots[${rawBot.id}].tts must be an object when present`)
    }
    const tts = isPlainObject(rawBot.tts) ? { ...rawBot.tts } : {}
    let ttsTouched = false
    for (const field of BOTS_SECTION.ttsFields) {
      const key = field.key.slice('tts.'.length)
      const inputKey = field.key
      if (!Object.prototype.hasOwnProperty.call(bot.tts, key)) {
        throw new SettingsError('config_invalid', `bots[${rawBot.id}].tts.${key}: field is missing`)
      }
      const value = validateSetting(field, bot.tts[key], context, `bots[${rawBot.id}].`)
      switch (key) {
        case 'enabled':
          if (value === 'inherit') {
            if ('enabled' in tts) {
              delete tts.enabled
              ttsTouched = true
            }
          } else {
            tts.enabled = value === 'true'
            ttsTouched = true
          }
          break
        case 'mode':
          if (value === 'inherit') {
            if ('mode' in tts) {
              delete tts.mode
              ttsTouched = true
            }
          } else {
            tts.mode = value
            ttsTouched = true
          }
          break
        case 'maxChars':
          if (value === null) {
            if ('maxChars' in tts) {
              delete tts.maxChars
              ttsTouched = true
            }
          } else {
            tts.maxChars = value
            ttsTouched = true
          }
          break
        default: {
          const input = inputKey
          if (value === '') {
            if (key in tts) {
              delete tts[key]
              ttsTouched = true
            }
          } else {
            tts[key] = value
            ttsTouched = true
          }
        }
      }
    }
    if (Object.keys(tts).length === 0) {
      delete rawBot.tts
    } else if (ttsTouched || rawBot.tts !== undefined) {
      rawBot.tts = tts
    }
  }

  return next
}

export function serializeConfig(config) {
  return `${JSON.stringify(config, null, 2)}\n`
}

export { isPlainObject }
