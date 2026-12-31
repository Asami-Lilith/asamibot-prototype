import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { EventEmitter } from 'node:events'
import { test } from 'node:test'

import { AgentChannel, mergeBatchedPayloads, splitReply } from '../../src/agent/channel.js'

function makeRuntime(root) {
  const runtime = new EventEmitter()
  runtime.workspaceRoot = join(root, 'workspaces')
  runtime.stateDir = join(root, 'state')
  runtime.sent = []
  runtime.outboundCount = () => 0
  runtime.send = async message => {
    runtime.sent.push(message)
    return { id: `m${runtime.sent.length}` }
  }
  return runtime
}

function seedHistory(runtime, botId, kind, chatId, rows) {
  const dir = join(runtime.workspaceRoot, botId, kind === 'group' ? 'groups' : 'users', chatId)
  mkdirSync(dir, { recursive: true })
  writeFileSync(join(dir, 'history.jsonl'), rows.map(row => JSON.stringify(row)).join('\n') + '\n')
}

function makeCtx(events, created) {
  const build = (sessionId, meta, seed, via) => {
    const session = {
      id: sessionId,
      appended: [],
      append(type, data) { this.appended.push([type, data]) },
    }
    const agent = {
      id: sessionId,
      session,
      followup() {
        setTimeout(() => {
          events.emit('session/event', session, {
            type: 'assistant/message',
            data: { message: { content: [{ type: 'text', text: '收到，我来处理。' }] } },
          })
        }, 0)
      },
      async whenIdle() {
        await new Promise(resolve => setTimeout(resolve, 10))
      },
    }
    created.push({ options: { sessionId, meta, seed }, session, via })
    return { agent, dispose: async () => {} }
  }
  return {
    get(name) {
      if (name === 'sessionData') {
        return {
          create: async (sessionId, meta, options = {}) => {
            return { id: sessionId, meta, seed: options.seed }
          },
        }
      }
      return undefined
    },
    on(name, handler) {
      events.on(name, handler)
      return () => events.off(name, handler)
    },
    agents: {
      get: () => undefined,
      resume: async () => { throw new Error('no such session') },
      create: async options => build(options.sessionId, options.meta, undefined, 'create'),
      createFromData: async (data, options = {}) => build(data.id, data.meta, data.seed, 'createFromData'),
    },
  }
}

test('splitReply packs the whole reply into the passive-reply budget', () => {
  assert.deepEqual(splitReply('short'), { chunks: ['short'], rest: '' })

  // 6000 chars fit exactly in 3 markdown messages (3000 each).
  const fitting = splitReply('x'.repeat(6000), { maxChars: 3000 })
  assert.equal(fitting.chunks.length, 2)
  assert.equal(fitting.chunks.join('').length, 6000)
  assert.equal(fitting.rest, '')

  // Beyond 5 * 3000 the tail is parked instead of truncating the middle.
  const over = splitReply('y'.repeat(20000), { maxChars: 3000 })
  assert.equal(over.chunks.length, 5)
  assert.equal(over.chunks.join('').length, 15000)
  assert.equal(over.rest.length, 5000)
})

test('mergeBatchedPayloads keeps order, newest msgId and unique images', () => {
  const merged = mergeBatchedPayloads([
    {
      key: 'lili:group:g1', botId: 'lili', kind: 'group', chatId: 'g1', title: '群 g1',
      content: '第二条', sender: 'u2', via: 'at', msgId: 'msg-2', at: '2026-12-08T10:00:02Z',
      images: [{ ref: 'images/2.webp' }],
    },
    {
      key: 'lili:group:g1', botId: 'lili', kind: 'group', chatId: 'g1', title: '群 g1',
      content: '第三条', sender: 'u3', via: 'mention', msgId: 'msg-3', at: '2026-12-08T10:00:03Z',
      images: [{ ref: 'images/3.webp' }],
    },
  ])
  assert.equal(merged.via, 'batched')
  assert.equal(merged.batchCount, 2)
  assert.equal(merged.msgId, 'msg-3')
  assert.match(merged.content, /第二条/)
  assert.match(merged.content, /第三条/)
  assert.deepEqual(merged.images.map(image => image.ref), ['images/2.webp', 'images/3.webp'])
})

test('agent mode seeds, pins read-only, replies and persists the mapping', async () => {
  const root = mkdtempSync(join(tmpdir(), 'dsh-qq-test-'))
  const runtime = makeRuntime(root)
  seedHistory(runtime, 'lili', 'group', 'g1', [
    { at: '2026-11-24T10:00:00Z', sender: 'u1', content: '第一条' },
    { at: '2026-11-24T10:01:00Z', sender: 'bot', content: '第一条回复' },
    { at: '2026-11-24T10:02:00Z', sender: 'u2', content: '当前这条' },
  ])

  const events = new EventEmitter()
  const created = []
  const ctx = makeCtx(events, created)
  const channel = new AgentChannel({
    ctx,
    runtime,
    config: { mode: 'agent', history: { injectMaxChars: 1000 } },
    logger: { info() {}, warn() {}, error() {} },
  })

  runtime.emit('message', {
    key: 'lili:group:g1',
    botId: 'lili',
    kind: 'group',
    chatId: 'g1',
    title: '群 g1',
    content: '当前这条',
    sender: 'u2',
    msgId: 'msg-1',
  })

  const deadline = Date.now() + 2000
  while (runtime.sent.length === 0 && Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, 10))
  }
  channel.dispose()

  assert.equal(created.length, 1)
  const options = created[0].options
  const sessionState = created[0].session
  // DSH >= 0.4: seeded history must go through sessionData.create() and
  // agents.createFromData(); agents.create() only accepts an empty session.
  assert.equal(created[0].via, 'createFromData')
  assert.equal(options.meta.cwd, join(runtime.workspaceRoot, 'lili'))
  assert.ok(Array.isArray(options.seed))
  assert.equal(options.seed[0].type, 'turn/start')
  assert.equal(options.seed[1].type, 'step/start')
  assert.equal(options.seed[2].type, 'system/message')
  assert.equal(options.seed.filter(event => event.type === 'user/message').length, 1)
  assert.equal(options.seed.filter(event => event.type === 'assistant/message').length, 1)
  // The current message must not be duplicated into the seed.
  assert.ok(!options.seed.some(event => event.data?.content?.[0]?.text?.includes('当前这条')))

  const session = options.sessionId
  assert.ok(session)
  assert.equal(created[0].options.seed.at(-1).type, 'turn/end')
  const appendedTypes = sessionState.appended.map(entry => entry[0])
  assert.deepEqual(appendedTypes, ['sandbox/mode', 'approval/policy'])
  assert.equal(sessionState.appended[0][1].mode, 'read-only')
  assert.equal(sessionState.appended[1][1].policy, 'never')

  assert.deepEqual(runtime.sent, [{
    botId: 'lili',
    kind: 'group',
    target: 'g1',
    text: '收到，我来处理。',
    msgId: 'msg-1',
  }])

  const mappingPath = join(runtime.stateDir, 'sessions.json')
  assert.ok(existsSync(mappingPath))
  const mapping = JSON.parse(readFileSync(mappingPath, 'utf8'))
  assert.equal(mapping.sessions['lili:group:g1'].sessionId, options.sessionId)
})

test('parks the remaining chunks when the passive reply budget runs out', async () => {
  const root = mkdtempSync(join(tmpdir(), 'dsh-qq-test-'))
  const runtime = makeRuntime(root)
  seedHistory(runtime, 'lili', 'group', 'g1', [
    { at: '2026-11-24T10:00:00Z', sender: 'u2', content: '来点长的' },
  ])
  let calls = 0
  runtime.send = async message => {
    calls += 1
    if (calls >= 2) throw new Error('dsh-qq: 这条消息的被动回复额度已用满（最多 5 条），等对方再发一条再回')
    runtime.sent.push(message)
    return { id: 'm1' }
  }

  const events = new EventEmitter()
  const ctx = makeCtx(events, [])
  const longText = '甲'.repeat(5000)
  const createAgent = async options => {
    const session = { id: options.sessionId, appended: [], append() {} }
    const agent = {
      id: options.sessionId,
      session,
      followup() {
        setTimeout(() => {
          events.emit('session/event', session, {
            type: 'assistant/message',
            data: { message: { content: [{ type: 'text', text: longText }] } },
          })
        }, 0)
      },
      async whenIdle() {
        await new Promise(resolve => setTimeout(resolve, 10))
      },
    }
    return { agent, dispose: async () => {} }
  }
  ctx.agents.create = createAgent
  ctx.agents.createFromData = async (data, options = {}) => createAgent({
    ...options,
    sessionId: data.id,
    meta: data.meta,
    seed: data.seed,
  })
  const channel = new AgentChannel({
    ctx,
    runtime,
    config: { mode: 'agent', history: { injectMaxChars: 1000 } },
    logger: { info() {}, warn() {}, error() {} },
  })

  runtime.emit('message', {
    key: 'lili:group:g1',
    botId: 'lili',
    kind: 'group',
    chatId: 'g1',
    title: '群 g1',
    content: '来点长的',
    sender: 'u2',
    msgId: 'msg-1',
  })

  const deadline = Date.now() + 2000
  while (calls < 2 && Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, 10))
  }
  await new Promise(resolve => setTimeout(resolve, 50))
  channel.dispose()

  assert.equal(runtime.sent.length, 1)
  const pending = JSON.parse(readFileSync(join(runtime.stateDir, 'pending-replies.json'), 'utf8'))
  const parked = pending.pending['lili:group:g1'].text
  assert.ok(parked.length > 0)
  // Chunks are joined with a blank line, so compare after dropping whitespace.
  assert.equal(parked.replace(/\s/g, ''), longText.slice(runtime.sent[0].text.length))
})

test('coalesces messages that arrive during an active turn into one follow-up', async () => {
  const root = mkdtempSync(join(tmpdir(), 'dsh-qq-batch-'))
  const runtime = makeRuntime(root)
  seedHistory(runtime, 'lili', 'group', 'g1', [
    { at: '2026-12-08T10:00:00Z', sender: 'u1', content: '第一条' },
  ])

  const events = new EventEmitter()
  const followups = []
  let releaseFirst
  const firstGate = new Promise(resolve => { releaseFirst = resolve })
  const createAgent = async options => {
    const session = {
      id: options.sessionId,
      appended: [],
      append(type, data) { this.appended.push([type, data]) },
    }
    let calls = 0
    const agent = {
      id: options.sessionId,
      session,
      followup(message) {
        calls += 1
        const text = message.content?.[0]?.text ?? ''
        followups.push(text)
        if (calls === 1) {
          void firstGate.then(() => {
            events.emit('session/event', session, {
              type: 'assistant/message',
              data: { message: { content: [{ type: 'text', text: '回复一' }] } },
            })
          })
        } else {
          setTimeout(() => {
            events.emit('session/event', session, {
              type: 'assistant/message',
              data: { message: { content: [{ type: 'text', text: '回复二' }] } },
            })
          }, 0)
        }
      },
      async whenIdle() {
        if (calls === 1) await firstGate
        await new Promise(resolve => setTimeout(resolve, 10))
      },
    }
    return { agent, dispose: async () => {} }
  }
  const ctx = {
    get(name) {
      if (name === 'sessionData') {
        return { create: async (sessionId, meta, options = {}) => ({ id: sessionId, meta, seed: options.seed }) }
      }
      return undefined
    },
    on(name, handler) {
      events.on(name, handler)
      return () => events.off(name, handler)
    },
    agents: {
      get: () => undefined,
      resume: async () => { throw new Error('no such session') },
      create: createAgent,
      createFromData: async (data, options = {}) => createAgent({
        ...options,
        sessionId: data.id,
        meta: data.meta,
        seed: data.seed,
      }),
    },
  }

  const channel = new AgentChannel({
    ctx,
    runtime,
    config: { mode: 'agent', history: { injectMaxChars: 1000 } },
    logger: { info() {}, warn() {}, error() {} },
  })

  const payload = (content, msgId, at) => ({
    key: 'lili:group:g1',
    botId: 'lili',
    kind: 'group',
    chatId: 'g1',
    title: '群 g1',
    content,
    sender: msgId === 'msg-2' ? 'u2' : 'u3',
    via: 'at',
    msgId,
    at,
  })

  runtime.emit('message', payload('第一条', 'msg-1', '2026-12-08T10:00:01Z'))

  const startDeadline = Date.now() + 1000
  while (followups.length === 0 && Date.now() < startDeadline) {
    await new Promise(resolve => setTimeout(resolve, 5))
  }
  assert.equal(followups.length, 1)

  runtime.emit('message', payload('第二条', 'msg-2', '2026-12-08T10:00:02Z'))
  runtime.emit('message', payload('第三条', 'msg-3', '2026-12-08T10:00:03Z'))
  releaseFirst()

  const deadline = Date.now() + 2000
  while (runtime.sent.length < 2 && Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, 10))
  }
  channel.dispose()

  assert.equal(followups.length, 2)
  assert.doesNotMatch(followups[1], /第一条/)
  assert.match(followups[1], /第二条/)
  assert.match(followups[1], /第三条/)
  assert.match(followups[1], /积压合并/)
  assert.match(followups[1], /减少 qq_send_message/)
  assert.deepEqual(runtime.sent.map(message => message.text), ['回复一', '回复二'])
  assert.equal(runtime.sent[1].msgId, 'msg-3')
})

test('fresh session without history uses agents.create, not sessionData', async () => {
  const root = mkdtempSync(join(tmpdir(), 'dsh-qq-fresh-'))
  const runtime = makeRuntime(root)
  const events = new EventEmitter()
  const created = []
  const ctx = makeCtx(events, created)
  const channel = new AgentChannel({
    ctx,
    runtime,
    config: { mode: 'agent', history: { injectMaxChars: 1000 } },
    logger: { info() {}, warn() {}, error() {} },
  })
  runtime.emit('message', {
    key: 'lili:group:g1', botId: 'lili', kind: 'group', chatId: 'g1', title: '群 g1',
    content: '第一条', sender: 'u1', msgId: 'msg-1',
  })
  const deadline = Date.now() + 2000
  while (created.length === 0 && Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, 10))
  }
  channel.dispose()
  assert.equal(created.length, 1)
  assert.equal(created[0].via, 'create')
  assert.equal(created[0].options.seed, undefined)
})
