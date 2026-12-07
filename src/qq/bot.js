/**
 * Minimal QQ Bot OpenAPI client: app access token, WebSocket gateway
 * (identify / heartbeat / resume / reconnect) and group + C2C message sending.
 *
 * The official QQ bot API is the same channel botpy uses today, so the DSH
 * plugin can drive the existing bot accounts without a new protocol endpoint.
 *
 * @module dsh-qq/qq-bot
 */

import { createHash } from 'node:crypto'
import { EventEmitter } from 'node:events'

const TOKEN_URL = 'https://bots.qq.com/app/getAppAccessToken'
const API_BASE = 'https://api.sgroup.qq.com'

/** GROUP_AT_MESSAGE_CREATE + C2C_MESSAGE_CREATE live under this intent. */
export const INTENT_GROUP_AND_C2C = 1 << 25

const OP = {
  DISPATCH: 0,
  HEARTBEAT: 1,
  IDENTIFY: 2,
  RESUME: 6,
  RECONNECT: 7,
  INVALID_SESSION: 9,
  HELLO: 10,
  HEARTBEAT_ACK: 11,
}

const RECONNECT_BASE_MS = 1000
const RECONNECT_MAX_MS = 30_000

/**
 * One QQ bot account: token management plus one stateful gateway connection.
 * Emits:
 * - `ready` (sessionId) once the gateway accepted the identify/resume
 * - `event` ({ type, data, id, seq }) for every dispatched event
 * - `error` (Error) for non-fatal connection/API problems
 */
export class QQBot extends EventEmitter {
  #id
  #name
  #appId
  #secret
  #intents
  #log

  #token = ''
  #tokenExpiresAt = 0
  #tokenPromise = null

  #ws = null
  #sessionId = ''
  #seq = null
  #heartbeatMs = 41_250
  #heartbeatTimer = null
  #heartbeatAcked = true
  #reconnectTimer = null
  #reconnectAttempt = 0
  #stopped = false
  #self = undefined

  constructor({ id, name, appId, secret, intents = INTENT_GROUP_AND_C2C, logger = console }) {
    super()
    if (!id) throw new Error('QQBot: id is required')
    if (!appId) throw new Error(`QQBot(${id}): appId is required`)
    if (!secret) throw new Error(`QQBot(${id}): secret is required (set the configured secretEnv variable)`)
    this.#id = id
    this.#name = name || id
    this.#appId = String(appId)
    this.#secret = secret
    this.#intents = intents
    this.#log = logger
  }

  get id() { return this.#id }
  get name() { return this.#name }
  get connected() { return this.#ws?.readyState === 1 }

  /** Connect: fetch a token, resolve the gateway URL, open the socket. */
  async start() {
    this.#stopped = false
    await this.#connectFresh()
  }

  /** Close the socket and cancel every timer. Idempotent. */
  async stop() {
    this.#stopped = true
    this.#clearTimers()
    const ws = this.#ws
    this.#ws = null
    if (ws) {
      try { ws.close(1000, 'dsh-qq stop') } catch { /* already closed */ }
    }
  }

  // ---------------------------------------------------------------- gateway

  async #connectFresh() {
    if (this.#stopped) return
    this.#clearTimers()
    try {
      await this.#ensureToken()
      const gateway = await this.#request('GET', '/gateway')
      const url = gateway?.url
      if (!url) throw new Error('gateway response has no url')
      this.#open(url)
    } catch (error) {
      this.emit('error', error)
      this.#scheduleReconnect()
    }
  }

  #open(url) {
    if (this.#stopped) return
    const ws = new WebSocket(url)
    this.#ws = ws
    this.#log.info?.(`[dsh-qq:${this.#id}] gateway connecting`)
    ws.addEventListener('open', () => {
      this.#log.info?.(`[dsh-qq:${this.#id}] gateway open`)
    })
    ws.addEventListener('message', event => {
      const raw = typeof event.data === 'string' ? event.data : Buffer.from(event.data).toString('utf8')
      this.#onPacket(raw)
    })
    ws.addEventListener('error', () => {
      this.emit('error', new Error('gateway socket error'))
    })
    ws.addEventListener('close', event => {
      this.#ws = null
      this.#clearTimers()
      if (this.#stopped) return
      this.#log.warn?.(`[dsh-qq:${this.#id}] gateway closed code=${event.code} reason=${event.reason || ''}`)
      this.#scheduleReconnect()
    })
  }

  #onPacket(raw) {
    let packet
    try {
      packet = JSON.parse(raw)
    } catch {
      this.emit('error', new Error('gateway sent non-JSON payload'))
      return
    }
    const { op, t, s, d, id } = packet
    if (typeof s === 'number') this.#seq = s

    switch (op) {
      case OP.HELLO:
        this.#heartbeatMs = Number(d?.heartbeat_interval) || 41_250
        this.#startHeartbeat()
        this.#identifyOrResume()
        return
      case OP.HEARTBEAT_ACK:
        this.#heartbeatAcked = true
        return
      case OP.HEARTBEAT:
        this.#send({ op: OP.HEARTBEAT, d: this.#seq })
        return
      case OP.RECONNECT:
        this.#reconnect()
        return
      case OP.INVALID_SESSION:
        this.#sessionId = ''
        this.#seq = null
        this.#reconnect()
        return
      case OP.DISPATCH:
        if (t === 'READY') {
          this.#sessionId = d?.session_id || ''
          this.#reconnectAttempt = 0
          this.emit('ready', this.#sessionId)
        } else if (t === 'RESUMED') {
          this.#reconnectAttempt = 0
          this.#log.info?.(`[dsh-qq:${this.#id}] gateway resumed`)
        } else if (t) {
          this.emit('event', { type: t, data: d, id: id || d?.id, seq: s })
        }
        return
      default:
        return
    }
  }

  #identifyOrResume() {
    const token = this.#token
    if (this.#sessionId && this.#seq !== null) {
      this.#send({
        op: OP.RESUME,
        d: { token: `QQBot ${token}`, session_id: this.#sessionId, seq: this.#seq },
      })
      this.#log.info?.(`[dsh-qq:${this.#id}] gateway resuming session`)
      return
    }
    this.#send({
      op: OP.IDENTIFY,
      d: {
        token: `QQBot ${token}`,
        intents: this.#intents,
        shard: [0, 1],
        properties: { $os: process.platform, $browser: 'dsh-qq', $device: 'dsh-qq' },
      },
    })
    this.#log.info?.(`[dsh-qq:${this.#id}] gateway identifying (intents=${this.#intents})`)
  }

  #startHeartbeat() {
    clearInterval(this.#heartbeatTimer)
    this.#heartbeatAcked = true
    this.#heartbeatTimer = setInterval(() => {
      if (!this.#heartbeatAcked) {
        this.#log.warn?.(`[dsh-qq:${this.#id}] heartbeat not acknowledged, reconnecting`)
        this.#reconnect()
        return
      }
      this.#heartbeatAcked = false
      this.#send({ op: OP.HEARTBEAT, d: this.#seq })
    }, this.#heartbeatMs)
  }

  #reconnect() {
    const ws = this.#ws
    this.#ws = null
    this.#clearTimers()
    try { ws?.close(4000, 'reconnect') } catch { /* already closed */ }
    this.#scheduleReconnect()
  }

  #scheduleReconnect() {
    if (this.#stopped || this.#reconnectTimer) return
    const attempt = this.#reconnectAttempt++
    const wait = Math.min(RECONNECT_BASE_MS * 2 ** attempt, RECONNECT_MAX_MS)
    const jitter = Math.floor(Math.random() * 500)
    this.#log.warn?.(`[dsh-qq:${this.#id}] reconnecting in ${wait + jitter}ms (attempt ${attempt + 1})`)
    this.#reconnectTimer = setTimeout(() => {
      this.#reconnectTimer = null
      void this.#connectFresh()
    }, wait + jitter)
    this.#reconnectTimer.unref?.()
  }

  #clearTimers() {
    clearInterval(this.#heartbeatTimer)
    this.#heartbeatTimer = null
    clearTimeout(this.#reconnectTimer)
    this.#reconnectTimer = null
  }

  #send(payload) {
    const ws = this.#ws
    if (!ws || ws.readyState !== 1) return false
    try {
      ws.send(JSON.stringify(payload))
      return true
    } catch (error) {
      this.emit('error', error)
      return false
    }
  }

  // ------------------------------------------------------------------ token

  async #ensureToken() {
    if (this.#token && Date.now() < this.#tokenExpiresAt - 30_000) return this.#token
    if (this.#tokenPromise) return await this.#tokenPromise
    this.#tokenPromise = (async () => {
      const response = await fetch(TOKEN_URL, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ appId: this.#appId, clientSecret: this.#secret }),
      })
      const text = await response.text()
      let body
      try { body = JSON.parse(text) } catch { body = { raw: text } }
      if (!response.ok || !body.access_token) {
        throw new Error(`QQ token request failed (${response.status}): ${text.slice(0, 300)}`)
      }
      this.#token = body.access_token
      const expiresIn = Number(body.expires_in) || 7200
      this.#tokenExpiresAt = Date.now() + expiresIn * 1000
      this.#log.info?.(`[dsh-qq:${this.#id}] access token acquired (expires in ${expiresIn}s)`)
      return this.#token
    })()
    try {
      return await this.#tokenPromise
    } finally {
      this.#tokenPromise = null
    }
  }

  // ---------------------------------------------------------------- sending

  /** Read the global C2C custom menu. */
  async getMenu() {
    return await this.#request('GET', '/v2/menu')
  }

  /** Replace the global C2C custom menu. */
  async updateMenu(menu) {
    return await this.#request('PUT', '/v2/menu', { menu })
  }

  /** List panels for one scope (paged; this returns the first page). */
  async listPanels(scope) {
    return await this.#request('GET', `/v2/panels?scope=${encodeURIComponent(scope)}&limit=50`)
  }

  /** Create one command panel. */
  async createPanel(body) {
    return await this.#request('POST', '/v2/panels', body)
  }

  /** Replace one panel's items/remark. */
  async updatePanel(panelId, panel) {
    return await this.#request('PUT', `/v2/panels/${encodeURIComponent(panelId)}`, { panel })
  }

  /** Add or remove panel target openids. */
  async updatePanelTarget(panelId, { op, groupOpenids, userOpenids }) {
    const body = { op }
    if (groupOpenids?.length) body.group_openids = groupOpenids
    if (userOpenids?.length) body.user_openids = userOpenids
    return await this.#request('PUT', `/v2/panels/${encodeURIComponent(panelId)}/target`, body)
  }

  /** Read the bot's own identity (`/users/@me`); cached for the process lifetime. */
  async getSelf() {
    this.#self ??= await this.#request('GET', '/users/@me')
    return this.#self
  }

  /** Post one text message to a group. `msgId` makes it a passive reply. */
  async sendGroup(groupOpenid, content, { msgId, msgSeq, markdown = false } = {}) {
    return await this.#sendMessage(`/v2/groups/${encodeURIComponent(groupOpenid)}/messages`, content, { msgId, msgSeq, markdown })
  }

  /**
   * Upload one image as Markdown material and return its `qqbot-media://` URL.
   * Three steps: prepare (md5/sha1) → PUT presigned URL → complete.
   * @returns {Promise<{ url: string, imageId: string }>}
   */
  async uploadMarkdownImage({ data, fileName, contentType }) {
    const buffer = Buffer.from(data)
    const md5 = createHash('md5').update(buffer).digest('hex')
    const sha1 = createHash('sha1').update(buffer).digest('hex')
    const prepared = await this.#request('POST', '/v2/media-images/prepare', {
      file_name: fileName,
      file_size: buffer.length,
      content_type: contentType,
      md5,
      sha1,
    })
    if (!prepared?.presigned_url || !prepared?.upload_id) {
      throw new Error('markdown media prepare returned no presigned url')
    }
    const put = await fetch(prepared.presigned_url, {
      method: 'PUT',
      headers: { 'content-type': contentType },
      body: buffer,
    })
    if (!put.ok) throw new Error(`markdown media upload failed (${put.status})`)
    const etag = (put.headers.get('etag') || '').replace(/"/g, '') || md5
    const done = await this.#request('POST', '/v2/media-images/complete', {
      upload_id: prepared.upload_id,
      md5: etag,
    })
    if (!done?.url) throw new Error('markdown media complete returned no url')
    return { url: done.url, imageId: String(done.image_id || '') }
  }

  /** Post one text message to a C2C (friend) chat. */
  async sendC2C(openid, content, { msgId, msgSeq, markdown = false } = {}) {
    return await this.#sendMessage(`/v2/users/${encodeURIComponent(openid)}/messages`, content, { msgId, msgSeq, markdown })
  }

  /** Send a structured card (msg_type=8, card.type="tuwen"). */
  async sendCard(kind, target, card, { msgId, msgSeq } = {}) {
    const path = kind === 'group'
      ? `/v2/groups/${encodeURIComponent(target)}/messages`
      : `/v2/users/${encodeURIComponent(target)}/messages`
    const body = { msg_type: 8, card }
    if (msgId) {
      body.msg_id = String(msgId)
      body.msg_seq = msgSeq ?? 1
    }
    return await this.#request('POST', path, body)
  }

  /**
   * Upload rich media bytes (image/voice/file) without sending.
   * fileType: 1=image, 3=voice, 4=file.
   * @returns the raw upload response containing `file_info`.
   */
  async uploadFile(kind, target, { fileType, data, fileName }) {
    const isGroup = kind === 'group'
    const path = isGroup
      ? `/v2/groups/${encodeURIComponent(target)}/files`
      : `/v2/users/${encodeURIComponent(target)}/files`
    const body = {
      [isGroup ? 'group_openid' : 'openid']: target,
      file_type: fileType,
      file_data: Buffer.from(data).toString('base64'),
      srv_send_msg: false,
    }
    // A file_name on voice/image makes QQ render a file attachment instead.
    if (fileType === 4 && fileName) body.file_name = fileName
    return await this.#request('POST', path, body)
  }

  /** Send an uploaded media object (`msg_type: 7`), optionally as a passive reply. */
  async sendMedia(kind, target, media, { msgId, msgSeq } = {}) {
    const path = kind === 'group'
      ? `/v2/groups/${encodeURIComponent(target)}/messages`
      : `/v2/users/${encodeURIComponent(target)}/messages`
    const body = { msg_type: 7, media }
    if (msgId) {
      body.msg_id = String(msgId)
      body.msg_seq = msgSeq ?? 1
    }
    return await this.#request('POST', path, body)
  }

  async #sendMessage(path, content, { msgId, msgSeq, markdown = false } = {}) {
    if (typeof content !== 'string' || content.length === 0) {
      throw new Error('message content must be a non-empty string')
    }
    // msg_type 2 carries `markdown.content`; QQ renders only a small subset
    // (headings, lists, emphasis, links, images, quotes), not tables or code.
    const body = markdown ? { markdown: { content }, msg_type: 2 } : { content, msg_type: 0 }
    if (msgId) {
      body.msg_id = String(msgId)
      body.msg_seq = msgSeq ?? 1
    }
    return await this.#request('POST', path, body)
  }

  // ------------------------------------------------------------------- http

  async #request(method, path, body) {
    const token = await this.#ensureToken()
    const response = await fetch(`${API_BASE}${path}`, {
      method,
      headers: {
        Authorization: `QQBot ${token}`,
        'Content-Type': 'application/json',
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    const text = await response.text()
    let payload
    try { payload = JSON.parse(text) } catch { payload = { raw: text } }
    if (!response.ok || (payload && payload.code)) {
      const detail = payload?.message || payload?.msg || text.slice(0, 300)
      const error = new Error(`QQ API ${method} ${path} failed (${response.status}): ${detail}`)
      error.status = response.status
      error.payload = payload
      throw error
    }
    return payload
  }
}
