import assert from 'node:assert/strict'
import { test } from 'node:test'

import { KAOMOJI_GROUPS } from '../../src/kaomoji/index.js'
import { registerTools } from '../../src/chat/tools.js'

function harness(config) {
  const registered = []
  const ctx = {
    get(name) {
      if (name !== 'tools') return undefined
      return {
        register(tool) {
          registered.push(tool)
          return () => {}
        },
      }
    },
    effect(callback) {
      callback()
      return () => {}
    },
  }
  const logger = { warn() {}, info() {}, error() {} }
  const runtime = { workspaceRoot: '/tmp/dsh-qq-no-such-workspace', listChats: () => [] }
  registerTools(ctx, runtime, logger, config)
  return registered
}

test('registers qq_kaomoji and returns candidates from the requested group', async () => {
  const registered = harness({ kaomoji: { enabled: true } })
  const tool = registered.find(item => item.name === 'qq_kaomoji')
  assert.ok(tool)
  assert.deepEqual(tool.parameters.required, ['group'])
  assert.ok(tool.parameters.properties.group.enum.includes('shy'))

  const result = await tool.execute({ group: 'tsun', count: 2 })
  assert.equal(result.group, 'tsun')
  assert.equal(result.label, KAOMOJI_GROUPS.tsun.label)
  assert.equal(result.candidates.length, 2)
  for (const face of result.candidates) assert.ok(KAOMOJI_GROUPS.tsun.faces.includes(face))

  const rendered = tool.output.render({}, result)[0].text
  assert.match(rendered, /tsun/)
  assert.match(rendered, /挑一个合适/)
})

test('kaomoji.enabled=false skips the tool', () => {
  const registered = harness({ kaomoji: { enabled: false } })
  assert.equal(registered.some(item => item.name === 'qq_kaomoji'), false)
})
