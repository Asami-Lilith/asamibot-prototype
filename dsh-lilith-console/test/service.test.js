import assert from 'node:assert/strict'
import { promises as fs } from 'node:fs'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'
import { ConsoleService } from '../lib/service.js'

const TARGETS = {
  bots: [
    {
      id: 'lili',
      name: '莉莉丝',
      enabled: true,
      available: true,
      groups: [
        { key: 'lili|group|G1', kind: 'group', title: '一群', messages: 12, lastAt: '2026-01-01T00:00:00.000Z' },
        { key: 'lili|group|G2', kind: 'group', title: '二群', messages: 3, lastAt: '2026-01-02T00:00:00.000Z' },
      ],
    },
    {
      id: 'gm',
      name: 'GM',
      enabled: true,
      available: true,
      groups: [
        { key: 'gm|guild_channel|C1', kind: 'guild_channel', title: '频道', messages: 2, lastAt: '2026-01-03T00:00:00.000Z' },
      ],
    },
  ],
}

function response(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/json' },
  })
}

async function fixture() {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'lc-service-'))
  const botDir = path.join(root, 'bot')
  const skillsDir = path.join(botDir, 'skills')
  await fs.mkdir(path.join(skillsDir, 'lilith-persona'), { recursive: true })
  await fs.mkdir(path.join(skillsDir, 'zhao-yuxuan'), { recursive: true })
  await fs.writeFile(path.join(skillsDir, 'lilith-persona', 'SKILL.md'), '# private persona placeholder\n')
  await fs.writeFile(path.join(skillsDir, 'zhao-yuxuan', 'SKILL.md'), '# private persona placeholder\n')
  const configPath = path.join(root, 'config.json')
  const config = {
    mode: 'agent',
    dataDir: path.join(root, 'data'),
    envFile: path.join(root, 'fake.env'),
    skillsDir,
    bots: [
      { id: 'lili', name: '莉莉丝', appId: 'fake-app', secretEnv: 'FAKE_LILI', enabled: true },
      {
        id: 'gm',
        name: 'GM',
        appId: 'fake-gm-app',
        secretEnv: 'FAKE_GM',
        enabled: true,
        persona: 'zhao-yuxuan',
        tts: { enabled: true, mode: 'design', voiceDesign: 'voice', maxChars: 200, singing: { enabled: true } },
      },
    ],
    agent: {
      model: 'deepseek-v4.1-flash',
      baseURL: 'https://opencode.ai/zen/go/v1',
      apiKeyEnv: 'FAKE_API_KEY',
      reasoningEffort: 'high',
    },
    memory: { enabled: true },
    admin: { enabled: true, listen: '127.0.0.1:15420' },
    hiddenSecretField: 'do-not-expose',
  }
  await fs.writeFile(configPath, `${JSON.stringify(config, null, 2)}\n`)
  return {
    root,
    botDir,
    configPath,
    binary: path.join(root, 'fake-lilith-bot'),
    pm2Bin: path.join(root, 'fake-pm2'),
    stateFile: path.join(root, 'dsh', 'lilith-console', 'state.json'),
  }
}

function makeService(f, overrides = {}) {
  const calls = []
  let ready = true
  let restarts = 0
  const opts = {
    readyPolicy: 'always',
    validateError: null,
    refreshError: null,
    ...overrides,
  }
  const run = async (file, args) => {
    calls.push({ file, args })
    if (file === f.binary) {
      if (args[0] === 'memory-targets') {
        return { stdout: JSON.stringify(TARGETS), stderr: '' }
      }
      if (args[0] === 'config' && args[1] === 'validate') {
        if (opts.validateError) throw new Error(opts.validateError)
        return { stdout: 'config ok\n', stderr: '' }
      }
      if (args[0] === 'memory-refresh') {
        if (opts.refreshError) throw new Error(opts.refreshError)
        const bot = args[args.indexOf('-bot') + 1]
        const conv = args[args.indexOf('-conv') + 1]
        return {
          stdout: JSON.stringify({ status: 'updated', bot, conv, messages: 24, users: 2, cards: 2 }),
          stderr: '',
        }
      }
      throw new Error(`unexpected Go command: ${args.join(' ')}`)
    }
    if (file === f.pm2Bin && args[0] === 'restart') {
      restarts += 1
      if (opts.readyPolicy === 'old-only') {
        // Simulate a candidate that failed activation: only the previous value is ready.
        const current = JSON.parse(await fs.readFile(f.configPath, 'utf8'))
        ready = current.agent.reasoningEffort === 'high'
      } else {
        ready = true
      }
      return { stdout: 'restarted', stderr: '' }
    }
    throw new Error(`unexpected command: ${file} ${args.join(' ')}`)
  }
  const fetchImpl = async url => {
    if (String(url).endsWith('/healthz')) {
      return response({
        status: 'ok',
        version: '0.5.0',
        uptime_seconds: 5,
        bots: { lili: { ready: true, history: 3, inbox: 0 } },
      })
    }
    if (String(url).endsWith('/readyz')) {
      return ready
        ? response({ status: 'ok', version: '0.5.0', uptime_seconds: 1 })
        : response({ status: 'not_ready', version: '0.5.0' }, 503)
    }
    throw new Error(`unexpected fetch: ${url}`)
  }
  const service = new ConsoleService({
    botDir: f.botDir,
    configPath: f.configPath,
    binary: f.binary,
    stateFile: f.stateFile,
    pm2Bin: f.pm2Bin,
    pm2App: 'lilith-bot',
    home: f.root,
    env: {},
    run,
    fetchImpl,
    now: overrides.now ?? (() => Date.now()),
    readyTimeoutMs: 240,
    readyIntervalMs: 40,
    commandTimeoutMs: 1000,
    restartTimeoutMs: 1000,
    refreshTimeoutMs: 1000,
    skipRestart: false,
    tickMs: 100000,
    startDelayMs: 100000,
    log: () => {},
  })
  return {
    service,
    calls,
    restarts: () => restarts,
  }
}

async function waitFor(predicate, { timeoutMs = 3000, intervalMs = 10 } = {}) {
  const started = Date.now()
  while (Date.now() - started <= timeoutMs) {
    if (await predicate()) return
    await new Promise(resolve => setTimeout(resolve, intervalMs))
  }
  throw new Error('timed out waiting for condition')
}

async function cleanup(f, service) {
  service?.dispose()
  await fs.rm(f.root, { recursive: true, force: true })
}

test('state exposes curated config, health and group targets without secrets or paths', async () => {
  const f = await fixture()
  const { service, restarts } = makeService(f)
  try {
    const state = await service.getState()
    assert.equal(state.schema.version, 1)
    assert.equal(state.config.values['agent.model'], 'deepseek-v4.1-flash')
    assert.equal(state.config.values['agent.reasoningEffort'], 'high')
    assert.deepEqual(state.skills, ['lilith-persona', 'zhao-yuxuan'])
    assert.equal(state.health.ok, true)
    assert.equal(state.health.version, '0.5.0')
    assert.equal(state.targets.bots.length, 2)
    assert.equal(state.targets.bots[0].groups.length, 2)
    assert.equal(state.schedule.enabled, false)
    assert.equal(state.schedule.revision, 1)
    assert.equal(state.schedule.running, null)
    assert.equal(restarts(), 0)
    const text = JSON.stringify(state)
    assert.equal(text.includes('fake-app'), false)
    assert.equal(text.includes('FAKE_LILI'), false)
    assert.equal(text.includes('hiddenSecretField'), false)
    assert.equal(text.includes('do-not-expose'), false)
    assert.equal(text.includes(f.configPath), false)
  } finally {
    await cleanup(f, service)
  }
})

test('saveConfig validates, writes, restarts, verifies readiness and increments the revision', async () => {
  const f = await fixture()
  const { service, calls, restarts } = makeService(f)
  try {
    const before = await service.getState()
    const settings = {
      values: { ...before.config.values, 'agent.reasoningEffort': 'low', 'memory.updateReasoningEffort': 'off' },
      bots: before.config.bots.map(bot => ({ ...bot, tts: { ...bot.tts } })),
    }
    settings.bots[0].tts.mode = 'preset'
    settings.bots[1].tts.enabled = 'inherit'

    const after = await service.saveConfig({ expectedRevision: before.config.revision, settings })
    assert.equal(restarts(), 1)
    assert.equal(after.config.values['agent.reasoningEffort'], 'low')
    assert.equal(after.config.values['memory.updateReasoningEffort'], 'off')
    assert.equal(after.config.bots[0].tts.mode, 'preset')
    assert.equal(after.config.bots[1].tts.enabled, 'inherit')
    assert.notEqual(after.config.revision, before.config.revision)
    assert.equal(after.health.ok, true)

    const raw = JSON.parse(await fs.readFile(f.configPath, 'utf8'))
    assert.equal(raw.agent.reasoningEffort, 'low')
    assert.equal(raw.bots[0].appId, 'fake-app')
    assert.equal(raw.bots[0].tts.mode, 'preset')
    assert.equal(raw.bots[1].tts.enabled, undefined)
    assert.deepEqual(raw.bots[1].tts.singing, { enabled: true })
    assert.equal(raw.hiddenSecretField, 'do-not-expose')
    assert.equal((await fs.stat(`${f.configPath}.console-backup`)).mode & 0o777, 0o600)
    assert.deepEqual(calls[1].args.slice(0, 2), ['config', 'validate'])
    assert.equal(calls[1].args[2], '-config')
    assert.equal(path.dirname(calls[1].args[3]), f.root)
    assert.deepEqual(calls[2].args, ['restart', 'lilith-bot', '--update-env'])

    await assert.rejects(
      () => service.saveConfig({ expectedRevision: before.config.revision, settings }),
      error => error.code === 'revision_conflict',
    )
    assert.equal(restarts(), 1)
  } finally {
    await cleanup(f, service)
  }
})

test('saveConfig rejects an invalid candidate before touching config.json or restarting', async () => {
  const f = await fixture()
  const { service, restarts } = makeService(f, { validateError: 'dragon.botId does not match' })
  try {
    const before = await service.getState()
    await fs.writeFile(`${f.configPath}.sentinel`, 'unchanged')
    const beforeBytes = await fs.readFile(f.configPath, 'utf8')
    const settings = {
      values: { ...before.config.values, 'agent.maxSteps': 9 },
      bots: before.config.bots,
    }
    await assert.rejects(
      () => service.saveConfig({ expectedRevision: before.config.revision, settings }),
      error => error.code === 'config_validate_failed'
        && error.message.includes('dragon.botId'),
    )
    assert.equal(restarts(), 0)
    assert.equal(await fs.readFile(f.configPath, 'utf8'), beforeBytes)
    const files = await fs.readdir(f.root)
    assert.equal(files.some(name => name.includes('.console-') && name.endsWith('.tmp')), false)
    // A sentinel next to config.json is untouched as well.
    assert.equal(await fs.readFile(`${f.configPath}.sentinel`, 'utf8'), 'unchanged')
  } finally {
    await cleanup(f, service)
  }
})

test('saveConfig rolls back and restarts the previous config when readiness fails', async () => {
  const f = await fixture()
  const { service, restarts } = makeService(f, { readyPolicy: 'old-only' })
  try {
    const before = await service.getState()
    const settings = {
      values: { ...before.config.values, 'agent.reasoningEffort': 'low' },
      bots: before.config.bots,
    }
    const oldBytes = await fs.readFile(f.configPath, 'utf8')
    await assert.rejects(
      () => service.saveConfig({ expectedRevision: before.config.revision, settings }),
      error => error.code === 'apply_failed'
        && error.message.includes('previous config was restored')
        && error.message.includes('restarted'),
    )
    assert.equal(restarts(), 2)
    assert.equal(await fs.readFile(f.configPath, 'utf8'), oldBytes)
    const raw = JSON.parse(await fs.readFile(f.configPath, 'utf8'))
    assert.equal(raw.agent.reasoningEffort, 'high')
    assert.equal(raw.hiddenSecretField, 'do-not-expose')
    assert.equal((await fs.stat(`${f.configPath}.console-backup`)).mode & 0o777, 0o600)
  } finally {
    await cleanup(f, service)
  }
})

test('schedule save validates configured groups, stores state and recomputes the next run', async () => {
  const f = await fixture()
  const nowMs = Date.parse('2026-01-06T12:00:00.000Z') // Tue 20:00 in Shanghai
  let now = nowMs
  const { service } = makeService(f, { now: () => now })
  try {
    const before = await service.getState()
    const schedule = {
      enabled: true,
      time: '04:30',
      weekdays: [1, 2, 3, 4, 5, 6, 7],
      timezone: 'Asia/Shanghai',
      lookbackMessages: 90,
      targets: [
        { botId: 'lili', convKey: 'lili|group|G1', title: 'spoofed', kind: 'group' },
        { botId: 'lili', convKey: 'lili|group|G1', title: 'duplicate', kind: 'group' },
        { botId: 'gm', convKey: 'gm|guild_channel|C1', title: '频道', kind: 'guild_channel' },
      ],
    }
    const after = await service.saveSchedule({ expectedRevision: 1, schedule })
    assert.equal(after.schedule.revision, 2)
    assert.equal(after.schedule.enabled, true)
    assert.equal(after.schedule.targets.length, 2)
    assert.equal(after.schedule.targets[0].title, '一群') // canonical title from memory-targets
    assert.equal(after.schedule.targets[0].kind, 'group')
    assert.equal(after.schedule.targets[1].title, '频道')
    assert.equal(after.schedule.lookbackMessages, 90)
    assert.equal(after.schedule.nextRunAt, '2026-01-06T20:30:00.000Z')
    const stored = JSON.parse(await fs.readFile(f.stateFile, 'utf8'))
    assert.equal(stored.schedule.nextRunAt, after.schedule.nextRunAt)
    assert.equal(stored.schedule.revision, 2)
    assert.equal(stored.schedule.targets[0].convKey, 'lili|group|G1')
    assert.equal((await fs.stat(f.stateFile)).mode & 0o777, 0o600)

    await assert.rejects(
      () => service.saveSchedule({ expectedRevision: 1, schedule }),
      error => error.code === 'schedule_conflict',
    )
    await assert.rejects(
      () => service.saveSchedule({
        expectedRevision: 2,
        schedule: { ...schedule, targets: [{ botId: 'lili', convKey: 'lili|group|UNKNOWN', kind: 'group' }] },
      }),
      error => error.code === 'schedule_invalid',
    )
    await assert.rejects(
      () => service.saveSchedule({ expectedRevision: 2, schedule: { ...schedule, enabled: true, targets: [] } }),
      error => error.code === 'schedule_no_targets',
    )
    assert.equal(service.state.schedule.targets.length, 2)
  } finally {
    await cleanup(f, service)
  }
})

test('tick catches up a due schedule once, runs every target and persists lastRun', async () => {
  const f = await fixture()
  let now = Date.parse('2026-01-06T12:00:00.000Z')
  const { service, calls } = makeService(f, { now: () => now })
  try {
    const before = await service.getState()
    const saved = await service.saveSchedule({
      expectedRevision: before.schedule.revision,
      schedule: {
        enabled: true,
        time: '04:30',
        weekdays: [1, 2, 3, 4, 5, 6, 7],
        timezone: 'Asia/Shanghai',
        lookbackMessages: 70,
        targets: [
          { botId: 'lili', convKey: 'lili|group|G1', title: '一群', kind: 'group' },
          { botId: 'gm', convKey: 'gm|guild_channel|C1', title: '频道', kind: 'guild_channel' },
        ],
      },
    })
    const firstNext = saved.schedule.nextRunAt
    assert.equal(firstNext, '2026-01-06T20:30:00.000Z')
    // Before the due instant nothing runs.
    await service.tick()
    assert.equal(service.running, null)
    assert.equal(service.state.lastRun, null)

    // After a DSH outage, the persisted missed occurrence runs once.
    now = Date.parse(firstNext) + 5 * 60 * 1000
    await service.tick()
    await waitFor(() => service.state.lastRun?.trigger === 'scheduled' && service.running === null)
    const lastRun = service.state.lastRun
    assert.equal(lastRun.ok, true)
    assert.equal(lastRun.results.length, 2)
    assert.equal(lastRun.results[0].status, 'updated')
    assert.equal(lastRun.results[0].botId, 'lili')
    assert.equal(lastRun.results[0].convKey, 'lili|group|G1')
    assert.equal(lastRun.results[1].convKey, 'gm|guild_channel|C1')
    assert.match(lastRun.results[0].detail, /cards=2/)
    assert.notEqual(service.state.schedule.nextRunAt, firstNext)
    assert.ok(Date.parse(service.state.schedule.nextRunAt) > now)
    const refreshCalls = calls.filter(call => call.args[0] === 'memory-refresh')
    assert.equal(refreshCalls.length, 2)
    assert.deepEqual(refreshCalls[0].args, [
      'memory-refresh', '-config', f.configPath, '-bot', 'lili', '-conv', 'lili|group|G1', '-limit', '70',
    ])
    const stored = JSON.parse(await fs.readFile(f.stateFile, 'utf8'))
    assert.equal(stored.lastRun.trigger, 'scheduled')
    assert.equal(stored.lastRun.results.length, 2)
    assert.equal(stored.schedule.nextRunAt, service.state.schedule.nextRunAt)

    // A manual run uses the same saved targets and does not move nextRunAt.
    const nextBeforeManual = service.state.schedule.nextRunAt
    const manual = await service.runNow()
    assert.ok(manual.schedule.running !== null || manual.schedule.lastRun?.trigger === 'scheduled')
    await waitFor(() => service.state.lastRun?.trigger === 'manual' && service.running === null)
    assert.equal(service.state.lastRun.results.length, 2)
    assert.equal(service.state.schedule.nextRunAt, nextBeforeManual)
  } finally {
    await cleanup(f, service)
  }
})

test('manual refresh records per-group failures and can run when the schedule is disabled', async () => {
  const f = await fixture()
  const now = Date.parse('2026-01-06T12:00:00.000Z')
  const { service, calls } = makeService(f, { now: () => now, refreshError: 'memory updater output invalid: truncated JSON' })
  try {
    const before = await service.getState()
    await assert.rejects(() => service.runNow(), error => error.code === 'run_no_targets')
    await service.saveSchedule({
      expectedRevision: before.schedule.revision,
      schedule: {
        enabled: false,
        time: '04:30',
        weekdays: [1, 2, 3, 4, 5, 6, 7],
        timezone: 'Asia/Shanghai',
        lookbackMessages: 80,
        targets: [{ botId: 'lili', convKey: 'lili|group|G2', title: '二群', kind: 'group' }],
      },
    })
    assert.equal(service.state.schedule.nextRunAt, null)
    await service.runNow()
    await waitFor(() => service.state.lastRun?.trigger === 'manual' && service.running === null)
    const lastRun = service.state.lastRun
    assert.equal(lastRun.ok, false)
    assert.equal(lastRun.results[0].ok, false)
    assert.equal(lastRun.results[0].status, 'error')
    assert.match(lastRun.results[0].detail, /truncated JSON/)
    assert.equal(calls.filter(call => call.args[0] === 'memory-refresh').length, 1)
    assert.equal(service.state.schedule.nextRunAt, null)
  } finally {
    await cleanup(f, service)
  }
})

test('start() arms timers and dispose() clears them and aborts an active run', async () => {
  const f = await fixture()
  const { service } = makeService(f)
  try {
    const dispose = service.start()
    assert.ok(service.timer)
    assert.ok(service.startTimer)
    const abort = service.abort
    dispose()
    assert.equal(service.disposed, true)
    assert.equal(service.timer, null)
    assert.equal(service.startTimer, null)
    assert.equal(abort.signal.aborted, true)
    // Disposal stops scheduling and cancels child commands; reading state is
    // still safe while the rest of the Host shuts down.
    const state = await service.getState()
    assert.equal(state.schedule.enabled, false)
  } finally {
    await cleanup(f, service)
  }
})

test('HTTP handler exposes JSON routes with auth delegated to DSH and content-type enforcement', async () => {
  const f = await fixture()
  const { service } = makeService(f)
  const server = http.createServer((req, res) => {
    void service.handle(req, res)
  })
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  const address = server.address()
  const base = `http://127.0.0.1:${address.port}/api/lilith-console`
  try {
    const stateResponse = await fetch(`${base}/state`)
    assert.equal(stateResponse.status, 200)
    assert.equal(stateResponse.headers.get('cache-control'), 'no-store')
    const state = await stateResponse.json()
    assert.equal(state.config.values['agent.model'], 'deepseek-v4.1-flash')

    const scheduleResponse = await fetch(`${base}/schedule`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({
        expectedRevision: 1,
        schedule: {
          enabled: false,
          time: '04:30',
          weekdays: [1, 2, 3, 4, 5, 6, 7],
          timezone: 'Asia/Shanghai',
          lookbackMessages: 80,
          targets: [{ botId: 'lili', convKey: 'lili|group|G1', title: '一群', kind: 'group' }],
        },
      }),
    })
    assert.equal(scheduleResponse.status, 200)
    const scheduled = await scheduleResponse.json()
    assert.equal(scheduled.state.schedule.revision, 2)
    assert.equal(scheduled.state.schedule.targets[0].title, '一群')

    const wrongType = await fetch(`${base}/config`, {
      method: 'POST',
      headers: { 'content-type': 'text/plain' },
      body: '{}',
    })
    assert.equal(wrongType.status, 415)
    assert.equal((await wrongType.json()).error.code, 'unsupported_media_type')

    const badConfig = await fetch(`${base}/config`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: '{}',
    })
    assert.equal(badConfig.status, 400)
    assert.equal((await badConfig.json()).error.code, 'config_invalid')

    const method = await fetch(`${base}/run`)
    assert.equal(method.status, 405)
    assert.equal(method.headers.get('allow'), 'POST')

    const missing = await fetch(`${base}/unknown`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: '{}' })
    assert.equal(missing.status, 404)
    const noPrefix = await fetch(`http://127.0.0.1:${address.port}/elsewhere`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: '{}' })
    assert.equal(noPrefix.status, 404)
  } finally {
    await new Promise(resolve => server.close(resolve))
    await cleanup(f, service)
  }
})
