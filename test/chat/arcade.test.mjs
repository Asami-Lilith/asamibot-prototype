import assert from 'node:assert/strict'
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  ARCADE_MAX_CONCURRENCY,
  ARCADE_MAX_STDOUT_BYTES,
  ARCADE_TIMEOUT_MS,
  ARCADE_TOOL_NAME,
  registerArcade,
  resolveLilithBotBin,
} from '../../src/chat/arcade.js'
import { apply, syncHarborSkills } from '../../index.js'

const PNG_BASE64 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII='
const PNG_BYTES = Buffer.from(PNG_BASE64, 'base64')

function tempDir(t, prefix = 'qq-arcade-test-') {
  const dir = mkdtempSync(join(tmpdir(), prefix))
  t.after(() => rmSync(dir, { recursive: true, force: true }))
  return dir
}

function fakeBinary(t, source, name = 'lilith-bot') {
  const dir = tempDir(t, 'qq-arcade-bin-')
  const bin = join(dir, name)
  writeFileSync(bin, `#!${process.execPath}\n${source}\n`, { mode: 0o755 })
  chmodSync(bin, 0o755)
  return { bin, dir }
}

function harness(attachments) {
  const registered = []
  const ctx = {
    get(name) {
      if (name === 'tools') {
        return {
          register(tool) {
            registered.push(tool)
            return () => {}
          },
        }
      }
      if (name === 'attachments') return attachments
      return undefined
    },
    effect(callback) {
      callback()
      return () => {}
    },
  }
  return { ctx, registered }
}

function registerFor(t, bin, { attachments, runtime, options = {} } = {}) {
  const workspaceRoot = runtime?.workspaceRoot ?? tempDir(t, 'qq-arcade-work-')
  const { ctx, registered } = harness(attachments)
  const logger = { info() {}, warn() {}, error() {} }
  const ok = registerArcade(ctx, runtime ?? { workspaceRoot }, logger, {
    env: { LILITH_BOT_BIN: bin },
    home: workspaceRoot,
    ...options,
  })
  return { ok, registered, tool: registered.find(tool => tool.name === ARCADE_TOOL_NAME), workspaceRoot }
}

function execFor(workspaceRoot, botId = 'lili', signal = new AbortController().signal) {
  return {
    signal,
    agent: { session: { header: { cwd: join(workspaceRoot, botId) } } },
  }
}

function delay(ms) {
  return new Promise(resolve => setTimeout(resolve, ms))
}

async function withEnv(values, run) {
  const saved = new Map()
  for (const key of Object.keys(values)) {
    saved.set(key, Object.hasOwn(process.env, key) ? process.env[key] : undefined)
  }
  for (const [key, value] of Object.entries(values)) {
    if (value === undefined) delete process.env[key]
    else process.env[key] = value
  }
  try {
    return await run()
  } finally {
    for (const [key, value] of saved) {
      if (value === undefined) delete process.env[key]
      else process.env[key] = value
    }
  }
}

async function waitFor(check, timeoutMs = 1500) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (check()) return
    await delay(10)
  }
  throw new Error('timed out waiting for test condition')
}

test('registers strict read-only schema and runs only fixed arcade-preview', async t => {
  assert.equal(ARCADE_TIMEOUT_MS, 5000)
  assert.equal(ARCADE_MAX_CONCURRENCY, 2)
  assert.equal(ARCADE_MAX_STDOUT_BYTES, 1572864)

  const { bin, dir } = fakeBinary(t, `
const fs = require('node:fs')
let raw = ''
process.stdin.setEncoding('utf8')
process.stdin.on('data', chunk => { raw += chunk })
process.stdin.on('end', () => {
  const valid = process.cwd() === __dirname
    && process.argv.length === 3
    && process.argv[2] === 'arcade-preview'
    && !('ARCADE_TEST_SECRET' in process.env)
    && !('HOME' in process.env)
    && raw === JSON.stringify({ query: '#街景' })
  if (!valid) process.exit(21)
  process.stdout.write(JSON.stringify({ text: '【演练·未连接群存档】\\n街景示例' }) + '\\n')
})
`)

  const { ok, tool, workspaceRoot } = registerFor(t, bin)
  assert.equal(ok, true)
  assert.ok(tool)
  assert.equal(tool.name, ARCADE_TOOL_NAME)
  assert.deepEqual(Object.keys(tool.parameters.properties), ['query'])
  assert.deepEqual(tool.parameters.required, ['query'])
  assert.equal(tool.parameters.additionalProperties, false)
  assert.equal(tool.timeoutMs, ARCADE_TIMEOUT_MS)
  assert.equal(tool.isConcurrencySafe(), true)
  assert.match(tool.description, /不访问 QQ 群聊或真实存档/)
  assert.match(tool.description, /不发送 QQ 消息/)
  assert.match(tool.description, /不写文件/)
  assert.match(tool.description, /实际游戏行动请让玩家在正式聊天里发送对应 # 指令确认/)
  assert.match(tool.description, /雾港/)
  assert.match(tool.description, /身份只来自当前原始触发消息/)
  assert.match(tool.description, /不代玩家操作/)
  assert.match(tool.parameters.properties.query.description, /#雾港地图/)

  const prior = process.env.ARCADE_TEST_SECRET
  process.env.ARCADE_TEST_SECRET = 'host-secret-for-test'
  let result
  try {
    result = await tool.execute({ query: '#街景' }, execFor(workspaceRoot))
  } finally {
    if (prior === undefined) delete process.env.ARCADE_TEST_SECRET
    else process.env.ARCADE_TEST_SECRET = prior
  }
  assert.deepEqual(result, { text: '【演练·未连接群存档】\n街景示例' })
  assert.equal('png' in result, false)
  assert.equal('image' in result, false)
  assert.ok(existsSync(join(dir, 'lilith-bot')))
  assert.deepEqual(tool.output.render({}, result), [{ type: 'text', text: result.text }])
})

test('rejects every extra field and malformed query before spawning', async t => {
  const marker = join(tempDir(t, 'qq-arcade-marker-'), 'spawned')
  const { bin } = fakeBinary(t, `
const fs = require('node:fs')
fs.writeFileSync(${JSON.stringify(marker)}, 'ran')
process.stdin.resume()
process.stdin.on('end', () => process.stdout.write(JSON.stringify({ text: 'ok' }) + '\\n'))
`)
  const { tool, workspaceRoot } = registerFor(t, bin)
  const exec = execFor(workspaceRoot)
  const invalid = [
    { query: '#游乐场', target: 'group:secret' },
    { query: '#游乐场', path: '/etc/passwd' },
    { query: '#游乐场', code: 'process.exit()' },
    { query: '#游乐场', extra: true },
    { query: '#游乐场', queryTwo: '#游乐场' },
    {},
    { query: 123 },
    { query: '游乐场' },
    { query: '#游乐场\nsecret' },
    { query: `#${'a'.repeat(2048)}` },
    null,
    [],
  ]
  for (const args of invalid) {
    await assert.rejects(
      () => tool.execute(args, exec),
      error => {
        assert.match(error.message, /只接受一个 query|以 # 开头/)
        assert.doesNotMatch(error.message, /group:secret|\/etc\/passwd|process\.exit|secret/)
        return true
      },
    )
  }
  assert.equal(existsSync(marker), false)
})

test('times out, kills the child, and hides failure details', async t => {
  const pidFile = join(tempDir(t, 'qq-arcade-pid-'), 'pid')
  const slow = fakeBinary(t, `
const fs = require('node:fs')
fs.writeFileSync(${JSON.stringify(pidFile)}, String(process.pid))
process.stdin.on('data', () => {})
process.stdin.on('end', () => setInterval(() => {}, 1000))
`)
  const slowRun = registerFor(t, slow.bin, { options: { timeoutMs: 1000 } })
  const started = Date.now()
  await assert.rejects(
    () => slowRun.tool.execute({ query: '#游乐场' }, execFor(slowRun.workspaceRoot)),
    /超时/,
  )
  assert.ok(Date.now() - started < 2500)
  await waitFor(() => {
    const pid = Number(readFileSync(pidFile, 'utf8'))
    try {
      process.kill(pid, 0)
      return false
    } catch {
      return true
    }
  })

  const failing = fakeBinary(t, `
process.stdin.on('data', () => {})
process.stdin.on('end', () => {
  process.stderr.write('child-secret-detail')
  process.exit(7)
})
`)
  const failRun = registerFor(t, failing.bin)
  await assert.rejects(
    () => failRun.tool.execute({ query: '#游乐场 秘密参数' }, execFor(failRun.workspaceRoot)),
    error => {
      assert.equal(error.message, '游乐场演练暂时不可用，请稍后重试。')
      assert.doesNotMatch(error.message, /child-secret|秘密参数|exit 7/)
      return true
    },
  )

  const leaking = fakeBinary(t, `
process.stdin.resume()
process.stdin.on('end', () => {
  process.stdout.write(JSON.stringify({ text: 'ok', state: { answer: 'secret-state' } }) + '\\n')
})
`)
  const leakRun = registerFor(t, leaking.bin)
  await assert.rejects(
    () => leakRun.tool.execute({ query: '#游乐场' }, execFor(leakRun.workspaceRoot)),
    error => {
      assert.equal(error.message, '游乐场演练返回结果无效。')
      assert.doesNotMatch(error.message, /secret-state/)
      return true
    },
  )

  const large = fakeBinary(t, `
process.stdin.resume()
process.stdin.on('end', () => {
  process.stdout.write(JSON.stringify({ text: 'x'.repeat(200) }) + '\\n')
})
`)
  const largeRun = registerFor(t, large.bin, { options: { maxStdoutBytes: 64 } })
  await assert.rejects(
    () => largeRun.tool.execute({ query: '#游乐场' }, execFor(largeRun.workspaceRoot)),
    /返回结果无效/,
  )
})

test('admits PNG through DSH attachments and renders a native image block', async t => {
  const { bin } = fakeBinary(t, `
process.stdin.resume()
process.stdin.on('end', () => {
  process.stdout.write(JSON.stringify({
    text: '【演练】街景已生成 @A1B2',
    png: ${JSON.stringify(PNG_BASE64)},
  }) + '\\n')
})
`)
  const saved = []
  const attachments = {
    async saveImage(input) {
      saved.push(input)
      return {
        attachmentId: 'sha256:managed-image',
        mediaType: 'image/png',
        bytes: input.data.length,
        width: 1,
        height: 1,
        name: input.name,
      }
    },
  }
  const { tool, workspaceRoot } = registerFor(t, bin, { attachments })
  const result = await tool.execute({ query: '#街景' }, execFor(workspaceRoot))
  assert.equal(result.text, '【演练】街景已生成 @A1B2')
  assert.equal(saved.length, 1)
  assert.equal(saved[0].mediaType, 'image/png')
  assert.equal(saved[0].name, 'qq-arcade.png')
  assert.ok(saved[0].data.equals(PNG_BYTES))
  assert.deepEqual(result.image, {
    attachmentId: 'sha256:managed-image',
    mediaType: 'image/png',
    bytes: PNG_BYTES.length,
    width: 1,
    height: 1,
    name: 'qq-arcade.png',
  })
  assert.doesNotMatch(JSON.stringify(result), /iVBORw0KGgo/)
  const blocks = tool.output.render({ query: '#街景' }, result)
  assert.equal(blocks.length, 2)
  assert.deepEqual(blocks[0], { type: 'text', text: result.text })
  assert.deepEqual(blocks[1], { type: 'image', attachment: result.image })
  assert.doesNotMatch(JSON.stringify(blocks), /iVBORw0KGgo/)
})

test('degrades to a text description when attachments are unavailable', async t => {
  const { bin } = fakeBinary(t, `
process.stdin.resume()
process.stdin.on('end', () => {
  process.stdout.write(JSON.stringify({
    text: '【演练】星图已生成 @STAR',
    png: ${JSON.stringify(PNG_BASE64)},
  }) + '\\n')
})
`)
  const { tool, workspaceRoot } = registerFor(t, bin)
  const result = await tool.execute({ query: '#星图' }, execFor(workspaceRoot))
  assert.equal('image' in result, false)
  assert.match(result.text, /【演练】星图已生成 @STAR/)
  assert.match(result.text, /已生成 PNG 图片（1×1，68 字节）/)
  assert.match(result.text, /无法通过 DSH 附件服务原生展示/)
  assert.match(result.text, /正式机器人查看/)
  assert.doesNotMatch(result.text, /iVBORw0KGgo/)
  const blocks = tool.output.render({ query: '#星图' }, result)
  assert.deepEqual(blocks, [{ type: 'text', text: result.text }])
})

test('honors workspace tools.json without spawning when disabled', async t => {
  const workspaceRoot = tempDir(t, 'qq-arcade-workspace-')
  const botDir = join(workspaceRoot, 'lili')
  mkdirSync(botDir)
  writeFileSync(join(botDir, 'tools.json'), JSON.stringify({ disabled: [ARCADE_TOOL_NAME] }))
  const marker = join(workspaceRoot, 'spawned')
  const { bin } = fakeBinary(t, `
const fs = require('node:fs')
fs.writeFileSync(${JSON.stringify(marker)}, 'ran')
process.stdin.resume()
process.stdin.on('end', () => process.stdout.write(JSON.stringify({ text: 'ok' }) + '\\n'))
`)
  const { tool } = registerFor(t, bin, {
    runtime: { workspaceRoot, canonicalBotId: id => id },
  })
  await assert.rejects(
    () => tool.execute({ query: '#游乐场' }, execFor(workspaceRoot)),
    /tools\.json/,
  )
  assert.equal(existsSync(marker), false)
})

test('limits concurrent preview processes to two', async t => {
  const dir = tempDir(t, 'qq-arcade-limit-')
  const log = join(dir, 'events.log')
  const release = join(dir, 'release')
  const { bin } = fakeBinary(t, `
const fs = require('node:fs')
process.stdin.on('data', () => {})
process.stdin.on('end', () => {
  fs.appendFileSync(${JSON.stringify(log)}, 'start ' + process.pid + '\\n')
  const timer = setInterval(() => {
    if (!fs.existsSync(${JSON.stringify(release)})) return
    clearInterval(timer)
    fs.appendFileSync(${JSON.stringify(log)}, 'end ' + process.pid + '\\n')
    process.stdout.write(JSON.stringify({ text: '【演练】ok' }) + '\\n')
    process.exit(0)
  }, 10)
})
`)
  const { tool, workspaceRoot } = registerFor(t, bin)
  const runs = [0, 1, 2].map(() =>
    tool.execute({ query: '#游乐场' }, execFor(workspaceRoot)))
  await waitFor(() => existsSync(log)
    && readFileSync(log, 'utf8').split('\n').filter(line => line.startsWith('start ')).length >= 2)
  await delay(80)
  const startsBeforeRelease = readFileSync(log, 'utf8')
    .split('\n').filter(line => line.startsWith('start ')).length
  assert.equal(startsBeforeRelease, 2)
  writeFileSync(release, 'go')
  await Promise.all(runs)
  assert.equal(readFileSync(log, 'utf8')
    .split('\n').filter(line => line.startsWith('start ')).length, 3)
})

test('resolves only absolute trusted binaries and skips missing ones', t => {
  const home = tempDir(t, 'qq-arcade-home-')
  const defaultDir = join(home, 'lilith-bot')
  mkdirSync(defaultDir)
  const defaultBin = join(defaultDir, 'lilith-bot')
  writeFileSync(defaultBin, '#!/bin/sh\nexit 0\n', { mode: 0o755 })
  chmodSync(defaultBin, 0o755)

  assert.equal(resolveLilithBotBin({ env: {}, home }), defaultBin)
  assert.equal(
    resolveLilithBotBin({ env: { LILITH_BOT_BIN: 'relative/bin' }, home }),
    defaultBin,
  )
  assert.equal(
    resolveLilithBotBin({ env: { LILITH_BOT_BIN: join(home, 'missing') }, home }),
    undefined,
  )

  const { ctx, registered } = harness()
  assert.equal(registerArcade(ctx, { workspaceRoot: home }, {}, {
    env: { LILITH_BOT_BIN: join(home, 'missing') },
    home,
  }), false)
  assert.equal(registered.length, 0)
})

test('apply registers qq_arcade when every QQ bot is disabled without starting QQ', async t => {
  const root = tempDir(t, 'qq-arcade-apply-')
  const workspaceRoot = join(root, 'configured-workspaces')
  const configPath = join(root, 'config.json')
  writeFileSync(configPath, JSON.stringify({
    workspaceRoot,
    bots: [
      { id: 'one', enabled: false },
      { id: 'two', enabled: false },
    ],
  }))
  const marker = join(root, 'spawned')
  const { bin } = fakeBinary(t, `
const fs = require('node:fs')
let raw = ''
process.stdin.setEncoding('utf8')
process.stdin.on('data', chunk => { raw += chunk })
process.stdin.on('end', () => {
  if (raw !== JSON.stringify({ query: '#游乐场' })) process.exit(22)
  fs.writeFileSync(${JSON.stringify(marker)}, 'ran')
  process.stdout.write(JSON.stringify({ text: '【演练】游乐场只读列表' }) + '\\n')
})
`)
  const registered = []
  const effectLabels = []
  let injectCalls = 0
  const ctx = {
    get(name) {
      if (name === 'tools') {
        return {
          register(tool) {
            registered.push(tool)
            return () => {}
          },
        }
      }
      return undefined
    },
    effect(callback, label) {
      effectLabels.push(label)
      callback()
      return () => {}
    },
    inject() {
      injectCalls += 1
    },
  }

  await withEnv({
    QQ_BOT_APP_ID: undefined,
    DSH_QQ_APP_ID: undefined,
    QQ_APP_ID: undefined,
    QQ_BOT_SECRET: undefined,
    DSH_QQ_APP_SECRET: undefined,
    QQ_APP_SECRET: undefined,
    DSH_QQ_CONFIG: undefined,
    DSH_QQ_ENV_FILE: join(root, 'missing.env'),
    DSH_QQ_WORKSPACE_ROOT: undefined,
    DSH_HOME: join(root, 'dsh-home'),
    DSH_QQ_LOG_LEVEL: 'error',
    LILITH_BOT_BIN: bin,
  }, async () => {
    const errors = []
    const priorError = console.error
    console.error = (...args) => errors.push(args.join(' '))
    let result
    try {
      result = apply(ctx, { configPath })
    } finally {
      console.error = priorError
    }
    assert.equal(result, undefined)
    assert.deepEqual(errors, [])
    assert.deepEqual(registered.map(tool => tool.name), [ARCADE_TOOL_NAME])
    assert.deepEqual(effectLabels, ['dsh-qq.tool(qq_arcade)'])
    assert.equal(injectCalls, 0)

    const output = await registered[0].execute(
      { query: '#游乐场' },
      {
        signal: new AbortController().signal,
        agent: { session: { header: { cwd: join(workspaceRoot, 'one') } } },
      },
    )
    assert.match(output.text, /【演练】游乐场只读列表/)
  })
  assert.equal(existsSync(marker), true)
  const repoRoot = fileURLToPath(new URL('../..', import.meta.url))
  const source = readFileSync(join(repoRoot, 'skills', 'qq-harbor', 'SKILL.md'), 'utf8')
  for (const botId of ['one', 'two']) {
    assert.equal(
      readFileSync(join(workspaceRoot, botId, '.dsh', 'skills', 'qq-harbor', 'SKILL.md'), 'utf8'),
      source,
    )
  }
})

test('apply keeps other config failure paths unchanged', async t => {
  const root = tempDir(t, 'qq-arcade-apply-fail-')
  const configPath = join(root, 'config.json')
  writeFileSync(configPath, JSON.stringify({ bots: [] }))
  const registered = []
  const effectLabels = []
  const ctx = {
    get(name) {
      if (name === 'tools') {
        return {
          register(tool) {
            registered.push(tool)
            return () => {}
          },
        }
      }
      return undefined
    },
    effect(callback, label) {
      effectLabels.push(label)
      callback()
      return () => {}
    },
    inject() {
      effectLabels.push('inject')
    },
  }
  await withEnv({
    QQ_BOT_APP_ID: undefined,
    DSH_QQ_APP_ID: undefined,
    QQ_APP_ID: undefined,
    QQ_BOT_SECRET: undefined,
    DSH_QQ_APP_SECRET: undefined,
    QQ_APP_SECRET: undefined,
    DSH_QQ_CONFIG: undefined,
    DSH_QQ_ENV_FILE: join(root, 'missing.env'),
    DSH_QQ_WORKSPACE_ROOT: undefined,
    DSH_HOME: join(root, 'dsh-home'),
    DSH_QQ_LOG_LEVEL: 'error',
    LILITH_BOT_BIN: '/tmp/unused-lilith-bot',
  }, async () => {
    const errors = []
    const priorError = console.error
    console.error = (...args) => errors.push(args.join(' '))
    let result
    try {
      result = apply(ctx, { configPath })
    } finally {
      console.error = priorError
    }
    assert.equal(result, undefined)
    assert.equal(errors.length, 1)
    assert.match(errors[0], /no QQ bot configured/)
    assert.equal(registered.length, 0)
    assert.deepEqual(effectLabels, [])
  })
})

test('harbor queries are read-only, render native images, and reject writes before spawning', async t => {
  const log = join(tempDir(t, 'qq-harbor-log-'), 'queries.log')
  const { bin } = fakeBinary(t, `
const fs = require('node:fs')
let raw = ''
process.stdin.setEncoding('utf8')
process.stdin.on('data', chunk => { raw += chunk })
process.stdin.on('end', () => {
  const { query } = JSON.parse(raw)
  fs.appendFileSync(${JSON.stringify(log)}, query + '\\n')
  const image = query.includes('地图') || query.includes('身份卡')
  process.stdout.write(JSON.stringify({
    text: '【演练】' + query,
    ...(image ? { png: ${JSON.stringify(PNG_BASE64)} } : {}),
  }) + '\\n')
})
`)
  const attachments = {
    async saveImage(input) {
      return {
        attachmentId: 'sha256:harbor-image',
        mediaType: 'image/png',
        bytes: input.data.length,
        width: 1,
        height: 1,
        name: input.name,
      }
    },
  }
  const { tool, workspaceRoot } = registerFor(t, bin, { attachments })
  const exec = execFor(workspaceRoot)
  const reads = [
    '#雾港', '#继续', '#雾港 档案', '#雾港 教学', '#雾港 地图',
    '#雾港 身份卡', '#雾港 回顾', '#雾港 帮助', '#身份卡', '#雾港地图',
  ]
  for (const query of reads) {
    const result = await tool.execute({ query }, exec)
    assert.equal(result.text, `【演练】${query}`)
    const wantsImage = query.includes('地图') || query.includes('身份卡')
    assert.equal('image' in result, wantsImage, query)
    if (wantsImage) {
      assert.deepEqual(tool.output.render({ query }, result)[1], {
        type: 'image',
        attachment: result.image,
      })
    } else {
      assert.deepEqual(tool.output.render({ query }, result), [
        { type: 'text', text: result.text },
      ])
    }
  }
  const spawnedBefore = readFileSync(log, 'utf8').trim().split('\n')
  assert.deepEqual(spawnedBefore, reads)

  const writes = [
    '#雾港 入港 灯师', '#雾港 启程', '#雾港 1', '#雾港 2', '#雾港 扎营',
    '#雾港 返航', '#雾港 接力', '#雾港 修灯', '#雾港 设置 夜蓝',
    '#继续 多余', '#身份卡 多余', '#雾港地图 多余',
  ]
  for (const query of writes) {
    await assert.rejects(
      () => tool.execute({ query }, exec),
      /雾港只读查询仅支持/,
    )
  }
  for (const extra of [
    { query: '#身份卡', user: 'other-user' },
    { query: '#身份卡', player: '潜客' },
    { query: '#雾港地图', job: '信使' },
  ]) {
    await assert.rejects(() => tool.execute(extra, exec), /只接受一个 query/)
  }
  assert.deepEqual(readFileSync(log, 'utf8').trim().split('\n'), reads)
})

test('syncHarborSkills installs the bundled qq-harbor skill into the bot DSH skill directory', async t => {
  const root = tempDir(t, 'qq-harbor-skill-')
  const workspaceRoot = join(root, 'workspaces')
  const repoRoot = fileURLToPath(new URL('../..', import.meta.url))
  const source = join(repoRoot, 'skills', 'qq-harbor', 'SKILL.md')
  const installed = join(workspaceRoot, 'harbor-bot', '.dsh', 'skills', 'qq-harbor', 'SKILL.md')
  const logger = { info() {}, warn() {}, error() {} }
  const bots = [
    { id: 'harbor-bot' },
    { id: '../escape' },
    { id: '..' },
    { id: 'a/b' },
    { id: 'a\\b' },
    { id: 'bad id' },
    { id: 'x'.repeat(161) },
    { id: '' },
  ]
  assert.equal(syncHarborSkills(workspaceRoot, bots, logger), 1)
  assert.equal(readFileSync(installed, 'utf8'), readFileSync(source, 'utf8'))
  assert.equal(existsSync(join(root, 'escape')), false)
  assert.equal(existsSync(join(workspaceRoot, 'a_b')), false)
  writeFileSync(installed, 'custom local skill\n')
  assert.equal(syncHarborSkills(workspaceRoot, [{ id: 'harbor-bot' }], logger), 0)
  assert.equal(readFileSync(installed, 'utf8'), 'custom local skill\n')
})

test('night harbor queries are read-only and reject writes before spawning', async t => {
  const log = join(tempDir(t, 'qq-night-log-'), 'queries.log')
  const { bin } = fakeBinary(t, `
const fs = require('node:fs')
let raw = ''
process.stdin.setEncoding('utf8')
process.stdin.on('data', chunk => { raw += chunk })
process.stdin.on('end', () => {
  const { query } = JSON.parse(raw)
  fs.appendFileSync(${JSON.stringify(log)}, query + '\\n')
  process.stdout.write(JSON.stringify({ text: '【演练】' + query }) + '\\n')
})
`)
  const { tool, workspaceRoot } = registerFor(t, bin)
  const exec = execFor(workspaceRoot)
  assert.match(tool.description, /雾港夜班/)
  assert.match(tool.description, /night/)
  assert.match(tool.description, /不代玩家操作/)
  assert.match(tool.parameters.properties.query.description, /#团况/)
  assert.match(tool.parameters.properties.query.description, /#跑团 教学/)

  const reads = ['#团况', '#跑团', '#跑团 状态', '#跑团 教学', '#跑团 帮助', '#跑团 战报']
  for (const query of reads) {
    const result = await tool.execute({ query }, exec)
    assert.equal(result.text, `【演练】${query}`)
    assert.equal('image' in result, false)
  }
  assert.deepEqual(readFileSync(log, 'utf8').trim().split('\n'), reads)

  const writes = [
    '#跑团 开团', '#跑团 开团 灯师', '#跑团 开团 潜客', '#跑团 开团 信使',
    '#跑团 加入 灯师', '#跑团 加入 潜客', '#跑团 加入 信使',
    '#跑团 出发', '#跑团 1', '#跑团 2', '#跑团 助阵', '#跑团 催场',
    '#跑团 离队', '#跑团 收团', '#团况 多余', '#团况 状态',
    '#跑团 状态 多余', '#跑团 教学 多余', '#跑团 战报 多余',
  ]
  for (const query of writes) {
    await assert.rejects(
      () => tool.execute({ query }, exec),
      /雾港夜班只读查询仅支持/,
    )
  }
  assert.deepEqual(readFileSync(log, 'utf8').trim().split('\n'), reads)

  const repoRoot = fileURLToPath(new URL('../..', import.meta.url))
  const skill = readFileSync(join(repoRoot, 'skills', 'qq-harbor', 'SKILL.md'), 'utf8')
  for (const want of ['#团况', '#跑团 开团 灯师', '#跑团 加入 灯师', '#跑团 助阵', '#跑团 催场', '禁止模拟执行']) {
    assert.match(skill, new RegExp(want.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
  }
})

test('real Go binary smoke', {
  skip: process.env.LILITH_BOT_ARCADE_SMOKE !== '1',
}, async t => {
  const repoRoot = fileURLToPath(new URL('../..', import.meta.url))
  const configured = process.env.LILITH_BOT_BIN
  const bin = configured && configured.startsWith('/')
    ? configured
    : join(repoRoot, 'lilith-bot', 'dist', 'lilith-preview-darwin')
  assert.ok(existsSync(bin), `smoke binary missing: ${bin}`)
  const saved = []
  const attachments = {
    async saveImage(input) {
      saved.push(input)
      return {
        attachmentId: 'sha256:smoke',
        mediaType: 'image/png',
        bytes: input.data.length,
        width: 1,
        height: 1,
        name: input.name,
      }
    },
  }
  const { ok, tool, workspaceRoot } = registerFor(t, bin, { attachments })
  assert.equal(ok, true)
  const menu = await tool.execute({ query: '#游乐场' }, execFor(workspaceRoot))
  assert.match(menu.text, /#街景/)
  const scene = await tool.execute({ query: '#街景' }, execFor(workspaceRoot))
  assert.equal(saved.length, 1)
  assert.doesNotMatch(JSON.stringify(scene), /iVBORw0KGgo/)
  const blocks = tool.output.render({ query: '#街景' }, scene)
  assert.equal(blocks.some(block => block.type === 'image'), true)
})
