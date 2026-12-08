/**
 * On-disk workspace layout for the QQ channel.
 *
 * Per bot (not per group) is the DSH workspace; groups are subdirectories:
 *   <workspaceRoot>/<botId>/.qq-workspace        (project-root marker)
 *   <workspaceRoot>/<botId>/AGENTS.md            (workspace-level system prompt)
 *   <workspaceRoot>/<botId>/groups/<group_openid>/{CONTEXT.md,history.jsonl}
 *   <workspaceRoot>/<botId>/users/<user_openid>/{CONTEXT.md,history.jsonl}
 *
 * AGENTS.md is loaded by dsh-agent-instructions for every session whose cwd is
 * this workspace, so each bot gets its own system-prompt baseline without any
 * prompt code in the plugin. The marker bounds root discovery to the bot
 * workspace (the bundle patch adds it to agent-instructions.projectRootMarkers).
 *
 * Everything here is idempotent and additive: nothing is ever deleted or
 * overwritten once it exists, so newly created QQ groups can be added later
 * without clearing existing history.
 *
 * @module dsh-qq/workspace
 */

import { appendFileSync, existsSync, mkdirSync, readFileSync, renameSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

/** Marker that makes a bot workspace its own instruction-project root. */
export const WORKSPACE_MARKER = '.qq-workspace'

const MARKER_CONTENT = `# dsh-qq workspace root
# This marker bounds AGENTS.md discovery to this bot workspace.
`

/** Tool switches the human edits; the model may read it. */
const TOOLS_TEMPLATE = `{
  "_doc": "把工具名放进 disabled 数组即可关闭；保存后下一回合生效。可用工具见 AGENTS.md。",
  "disabled": []
}
`

/** The workspace-level system prompt written on first initialization. */
export function botAgentsTemplate(bot) {
  const name = bot.name || bot.id
  return `# ${name} — QQ 通道工作区

你是 **${name}**（bot id: \`${bot.id}\`），通过 QQ 官方机器人与群友和私聊用户交流。

## 回复规则

- 回复默认使用 Markdown。实测能渲染：标题、加粗/斜体/删除线、列表（可嵌套）、引用、分隔线、链接、
  行内代码、带语言的代码块、**表格**、**公式**（行内 \$E=mc^2\$，块级 \$\$...\$\$）、
  图片 \`![说明 #宽px #高px](url)\`（宽高最好带上，静态图只认 png/jpg；gif 只显示第一帧、svg 不能显示，
  这两类外链插件会自动改成富媒体发送，你照常写就行）、少量 HTML（b/i/u/s/br/sub/sup）。
  不能渲染：mermaid、SVG、CSS 颜色、div/mark/button/script 等；上色只能用 emoji 色块或发图。
- 群聊里保持简短，不要复述整段提问，不要每次都自我介绍。
- 不确定时先问一句，不要编造事实或链接。

## 什么时候会真的发出去（重要）

QQ 的群消息有两种事件，不同机器人能收到的范围不一样：

- **私聊，或群里 @ 你的消息**：这一回合你写出的文字会由插件自动发回。文字不要再调
  \`qq_send_message\`；图片 / 语音 / 表情包才用对应工具，且一次只调一个。
- **没 @ 你的普通群消息**（如果你的 bot 收得到）：文字不会自动发出去，想插话必须调
  \`qq_send_message\`（语音用 \`qq_send_voice\`）；不想说就直接结束回合。
- **一回合最多发一次**：工具成功后立刻结束，不要为了润色、补充或“再确认一下”发第二遍。
- 工具多的回合（找图、下载、转存、上传）要几十秒到几分钟，慢不代表没发出去，不要重复发。
- 不要输出「（结束回合）」「（沉默）」「（不回复）」这类标记——它们不是消息。

## 上下文与压缩

- DSH 会话的上下文窗口是 256K；接近上限时会自动压缩，旧对话变成摘要。
- **完整原始对话不会丢**：全部消息按行保存在 \`history.jsonl\`，压缩只影响会话里看到的摘要。
- 需要回忆被压缩掉的细节时，调用 \`qq_search_history\`（关键词检索，返回附近几条真实消息）。
  工具参数里的 \`target\` 就是当前群的 openid，\`botId\` 是本工作区的 bot id。

## 群聊分寸

- 被 @ 或消息里提到你：必须回复。
- 没被 @ 的群消息（只有能收到普通群消息的 bot 才有）：由你判断值不值得插话。想说话就调用
  \`qq_send_message\` / \`qq_send_voice\` 主动发；不想说就保持沉默，不要输出“我不回复”之类的话。
- 群消息会攒成一小批再问你，不要对每一条都回应。

## 颜文字（可选）

- 只有插件启用了 \`kaomoji\`，\`qq_kaomoji\` 才会出现；没有这个工具就跳过本节。
- 合适的时候可以让它按情绪组给几个候选，自己挑一个；不合适就不用，它也不会自动发送。

## 表情包（可选）

- 没有 \`qq_sticker\` 工具就跳过本节。
- 短回复（1–2 句）默认配一张表情包：先挑图，再决定要不要补文字；不要等用户要。
- 大多数短回复都可以配图，连续几条也可以；只有事实、工具结果、严肃话题、长解释才不配图。
- 自己日常、情绪反应：\`qq_sticker({ source: "archive", tone, count, withPaths: true })\`，
  挑一张 \`read_image\` 看一眼就能发。
- 群友开串、复读、有人刚发了相似表情包，或出现 déjà vu：\`qq_sticker({ source: "group", query: "关键词" })\`，
  优先复刻群友用过的图；没有关键词就取最常用的。
- 颜文字和表情包可以一起用，不需要有了一个就放弃另一个；不要连续用同一张图。

## 消息格式

- 普通回复默认 Markdown；需要纯文本时把 \`qq_send_message\` 的 \`format\` 传 \`"text"\`。
- 要发「链接预览卡片」时用 \`qq_send_card\`：title ≤50 字符、description ≤200 字符，
  \`url\` 和 \`picUrl\` 必须是公网 https 链接。
- QQ 的 ark 结构化卡片（msg_type=3）**只能收不能发**，别尝试编 ark 参数；别人发来的小程序/
  分享卡片可以解析标题、来源、缩略图。
- 需要确认 QQ 接口字段、限制或错误码时，如果工作区里有 \`qq-api-v2\` skill，先加载它，
  再按 \`INDEX.md\` 找对应页；没有这个 skill 就用 web_search / web_fetch 查官方文档，
  不要凭记忆编接口。

## 工具开关

工作区根目录的 \`tools.json\` 由管理员维护：\`disabled\` 数组里的工具会被插件拒绝调用。
你只读、不要改；某个工具报「已被禁用」时换一种方式完成，或直接告诉用户这个功能关掉了。

## Bangumi（可选）

- 只有管理员启用了 Bangumi，下面这些工具才会出现；工具不存在时跳过本节。
- 被要求抽角色、查番、查评分时，用 \`qq_bangumi_random\` / \`qq_bangumi_search\` /
  \`qq_bangumi_subject\`，不要凭记忆编角色名和分数。
- 抽到角色后自己写一两句介绍（名字、出处、评分、一句概括），配 \`qq_send_image(path=...)\`
  发封面；不要整段复述简介，也不要连续刷图。
- NSFW 已在数据层过滤；工具说取图失败时就先发文字。
- 数据来源是「Bangumi 番组计划」，必要时注明。

## 语音（可选）

- 只有管理员启用了 TTS，\`qq_send_voice\` 才可用；没有这个工具就继续用文本。
- 用户明确要求语音/朗读时，调用 \`qq_send_voice\` 把回复读出来；普通消息仍然用文本。
- 语音是克隆音色（MIMO TTS），文本会原样朗读，所以保持口语、简短。
- 一次回复只发一条语音；不要同时发文本和语音，除非用户要求两者都要。

## 图片

- 收到的图片会作为图片附件直接交给你看（@ 你的消息、群里没 @ 你的图片都一样）；
  表情包 / face 只有 \`faceType\` / \`faceId\`，看不到内容，不要假装看过。
- 收到的图片会存到当前会话目录的 \`images/\`，文件名带消息序号；\`history.jsonl\` 里的
  \`imageRef\` 指向它，\`images/index.json\` 记录字节数和是否已清理。
- 每个群最多 100MB，超过或超过 30 天会从最旧的开始清理；被清掉的图片在索引里标记为 pruned。
- 历史里的图片引用**可能已经失效**：先确认文件存在再引用；不要声称看过一张不存在的图片。
- 有公网 URL 的图直接写进 Markdown：\`![说明 #宽px #高px](https://...)\`，宽高最好带上。
  外链只认 png/jpg；gif / webp / svg 这类外链插件会在发送前自动改成富媒体附件（svg 转成普通链接）。
- 没有公网 URL 的本地图用 \`qq_send_image\` 传 path 走富媒体。
- 想反复发同一张图、或用户要素材外链时，先用 \`qq_image_url\`（path 或 url）转存成
  \`qqbot-media://image/v1/...\`，拿到的链接直接写进回复 \`![说明](链接)\` 即可，之后复用，
  不用每次都重新上传。

### 主动找图并发送

- 想发一张跟话题相关的图：先 \`qq_find_images\`（给 query，或给已知的 url），它会联网找页面、
  提取图片并下载到 \`tmp/images/\`，返回本地路径。
- **发之前必须用 read 看一眼**那张图。确认内容和话题相关、不是图标/占位图/无关图，
  再 \`qq_send_image\`。没看过就发等于赌博。
- 涉政、色情、血腥暴力、违法或引战的图片一律不发，也不要尝试绕过；拿不准就不发，
  用文字把话题接过去。
- 需要配文字时给 \`qq_send_image\` 传 \`text\`，它会先发文字再发图；不需要就别传。
- \`tmp/images/\` 有容量和天数上限，旧图会被自动清掉；里面的文件不要当成长期资料引用。

## 工作区

本目录是 DSH 的只读工作区，消息与上下文由插件写入：

- \`groups/<group_openid>/history.jsonl\`：群消息流水（每条一行 JSON）
- \`groups/<group_openid>/CONTEXT.md\`：群上下文说明
- \`users/<user_openid>/\`：私聊用户的同类记录
- \`tmp/images/\`：qq_find_images 下载的候选图缓存（自动清理，非长期存储）

DSH 只有只读权限；不要尝试修改这些文件，需要补充人设或规则时直接改本文件
（\`AGENTS.md\`），下一个会话会生效。
`
}

const CHAT_CONTEXT = chat => `# ${chat.title}

- 类型：${chat.kind === 'group' ? 'QQ 群' : 'QQ 私聊'}
- bot：${chat.botId}
- openid：\`${chat.chatId}\`
- 首次记录：${chat.firstSeenAt ?? new Date().toISOString()}

## 记录

原始消息按行追加在 \`history.jsonl\`（每条一个 JSON 对象）。
`

/** Make a string safe as a single path segment. */
export function safeSegment(value) {
  return String(value).replace(/[^A-Za-z0-9._-]+/g, '_').slice(0, 160)
}

function writeIfMissing(path, content, created) {
  if (existsSync(path)) return false
  writeFileSync(path, content, 'utf8')
  created.push(path)
  return true
}

function ensureDir(path, created) {
  if (existsSync(path)) return
  mkdirSync(path, { recursive: true })
  created.push(path)
}

/** Absolute (or configured) path of one bot's workspace directory. */
export function botWorkspacePath(workspaceRoot, botId) {
  return join(workspaceRoot, safeSegment(botId))
}

/**
 * Ensure the bot workspace exists.
 * @returns {{ root: string, created: string[] }} created paths (empty when everything existed)
 */
export function ensureBotWorkspace(workspaceRoot, bot, { dryRun = false } = {}) {
  const root = join(workspaceRoot, safeSegment(bot.id))
  const created = []
  if (dryRun) {
    for (const path of [root, join(root, 'groups'), join(root, 'users'), join(root, 'tmp', 'images'), join(root, WORKSPACE_MARKER), join(root, 'AGENTS.md'), join(root, 'tools.json')]) {
      if (!existsSync(path)) created.push(path)
    }
    return { root, created }
  }
  ensureDir(root, created)
  ensureDir(join(root, 'groups'), created)
  ensureDir(join(root, 'users'), created)
  ensureDir(join(root, 'tmp', 'images'), created)
  writeIfMissing(join(root, WORKSPACE_MARKER), MARKER_CONTENT, created)
  writeIfMissing(join(root, 'AGENTS.md'), botAgentsTemplate(bot), created)
  writeIfMissing(join(root, 'tools.json'), TOOLS_TEMPLATE, created)
  return { root, created }
}

/**
 * Ensure a chat subdirectory exists.
 * @returns {{ dir: string, created: string[] }}
 */
export function ensureChatWorkspace(workspaceRoot, bot, { kind, chatId, title }, { dryRun = false } = {}) {
  const { root } = ensureBotWorkspace(workspaceRoot, bot, { dryRun })
  const dir = join(root, kind === 'group' ? 'groups' : 'users', safeSegment(chatId))
  const created = []
  if (dryRun) {
    if (!existsSync(dir)) created.push(dir)
    if (!existsSync(join(dir, 'CONTEXT.md'))) created.push(join(dir, 'CONTEXT.md'))
    return { dir, created }
  }
  ensureDir(dir, created)
  writeIfMissing(join(dir, 'CONTEXT.md'), CHAT_CONTEXT({
    kind,
    chatId,
    title: title || chatId,
    botId: bot.id,
    firstSeenAt: new Date().toISOString(),
  }), created)
  return { dir, created }
}

/** Append one JSONL record; never truncates. */
export function appendHistory(chatDir, record) {
  appendFileSync(join(chatDir, 'history.jsonl'), `${JSON.stringify(record)}\n`, 'utf8')
}

/** Read the persisted chat index, tolerating a missing or corrupt file. */
export function loadChats(stateDir) {
  const path = join(stateDir, 'chats.json')
  if (!existsSync(path)) return { version: 1, chats: {} }
  try {
    const parsed = JSON.parse(readFileSync(path, 'utf8'))
    if (parsed && typeof parsed === 'object' && parsed.chats && typeof parsed.chats === 'object') {
      return { version: 1, chats: parsed.chats }
    }
  } catch {
    // A corrupt index must not block message handling; the JSONL history remains the source of truth.
  }
  return { version: 1, chats: {} }
}

/** Atomically write the chat index. */
export function saveChats(stateDir, chats) {
  mkdirSync(stateDir, { recursive: true })
  const path = join(stateDir, 'chats.json')
  const temp = `${path}.tmp-${process.pid}`
  writeFileSync(temp, `${JSON.stringify({ version: 1, chats }, null, 2)}\n`, 'utf8')
  renameSync(temp, path)
}

export const chatKey = (botId, kind, chatId) => `${botId}:${kind}:${chatId}`
