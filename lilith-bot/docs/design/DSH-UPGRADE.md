# DSH 0.2.2-rc.5 → 0.4.0-rc.2 升级迁移报告（dsh-qq / qq profile）

> 只读审计；未修改 `dsh-qq`、服务器或 profile，未 SSH。目标版本取自已安装 DSH 的 `package.json`：`0.4.0-rc.2`。
> 指南引用均相对于 DSH 包目录的 `docs/upgrade-guide/`；按指南规则，从 `v0.2.2-rc.5/` 顺序读到 `v0.4.0-alpha.3/`，目标自身的 `v0.4.0-rc.2/` 只作前瞻。
>
> **结论：不能直接升级。** 必做改动是升级 Node、修复 Agent 历史 seed 的创建方式、补 `engines`；其余多数接口已对齐。报告里的命令均为待执行方案，本次没有运行。

## 1. 按版本顺序的 breaking change 对照

判定图例：**必须改**＝不迁移会阻断；**可能受影响**＝需核对或存在行为/运维风险；**无关**＝dsh-qq 未使用该表面或 API 仍兼容（已逐项 grep/读目标实现）。

### 0.2.2-rc.5

| 指南 | 一句话规则 | 对 dsh-qq / qq 的影响与判定 |
| --- | --- | --- |
| `v0.2.2-rc.5/system-prompt-integrations/guide.zh.md` | `system/message` 改为累计章节增量，旧式无 `source.sections` 消息仍可读，但下一次模型尝试会用当前章节替换首个系统节点。 | dsh-qq 不消费系统章节、不注册 `systemPrompt.section`；只在 `src/agent/seed.js:121-139` 放一条无 sections 的旧式系统标记。它仍可读，但该提示文本不再保证保留，历史 user/assistant 消息不受影响。**可能受影响（行为，通常无需改代码）**。 |
| `v0.2.2-rc.5/session-query-inspect-session-removed/guide.zh.md` | `ctx.sessionQuery.inspectSession` 删除，改用 `observeSession`。 | 全仓无 `inspectSession(`/`sessionQuery` 调用。**无关**。 |
| `v0.2.2-rc.5/pi-image-resize-defaults/guide.zh.md` | 请求图片按编码后字节限流；DeepSeek 专用字段 `imageMaxBytes` 改名。 | 只调用 `attachments.saveImage`（`src/agent/channel.js:517`），未设置图片请求预算字段。**可能受影响（请求图片可能进一步压缩），无需改接口**。 |

### 0.2.3-alpha.1 ～ alpha.2

| 指南 | 一句话规则 | 对 dsh-qq / qq 的影响与判定 |
| --- | --- | --- |
| `v0.2.3-alpha.1/node-24-22-3/guide.zh.md` | 启动 DSH 的 Node 必须是 24.x 的 24.22.3+，或 26.13.1+。 | 服务器 Node 24.18.0 不满足；`dsh-qq/package.json:44` 目前仍声明 `>=22.5`。**必须改**（服务器运行时与 `engines.node`）。 |
| `v0.2.3-alpha.2/tool-registry-roots/guide.zh.md` | Tool executor 改成根 ToolRegistry；`tools.register(tool,{when})` 等被移除，`ctx.tools.register(tool)` 保留。 | `src/chat/tools.js:1484-1487` 只调用单参数 `tools.register(tool)`，未使用 `get()/getAll()`、`setExecutor`、`when`。**无关（接口兼容）**。 |
| `v0.2.3-alpha.2/bundle-row-package-selection/guide.zh.md` | bundle 插入的行优先加载该 bundle 自己声明的包；profile 副本不再覆盖。 | qq 自己就是 bundle，`cordis.patch.yml` 插入自己的 `@local/dsh-qq`；没有给内置行装同名替代包。**无关**。 |
| `v0.2.3-alpha.2/invalid-tool-arguments-code/guide.zh.md` | 无效工具参数错误码改为 `INVALID_TOOL_ARGUMENTS` 并默认重试。 | 工具只把业务异常抛给 DSH（`src/chat/tools.js:1474-1482`），不分类 LLM 错误码。**无关**。 |
| `v0.2.3-alpha.3/pi-ai-request-defaults/guide.zh.md` | 非 openai.com 的 openai-completions 默认发 `system`；显式 compat 覆盖仍优先。 | qq 路由已显式 `compat.supportsDeveloperRole: false` 等（`deploy/opencode-go.patch.yml:15-18`），仍有效，显式 false 已是新默认。**可能受影响（仅行为），无需改配置**。 |
| `v0.2.3-alpha.2/apply-patch-default-on/guide.zh.md` | `tool-fs.applyPatch` 默认跟随 `edit`，会多提供 `apply_patch`。 | QQ 会话的默认工具集可能新增 `apply_patch`；会话仍由 `src/agent/channel.js:768-769` 固定为只读/从不审批。**可能受影响（工具可见性），无需改代码**。 |

### 0.2.3-alpha.3 ～ alpha.4

| 指南 | 一句话规则 | 对 dsh-qq / qq 的影响与判定 |
| --- | --- | --- |
| `v0.2.3-alpha.3/session-data-package/guide.zh.md` | 会话数据迁到 `ctx.sessionData`；普通应用仍经 `ctx.agents.create/resume`。 | 当前 dsh-qq 没有 `sessionData` 调用，仅走 agents；但下面的历史 seed 修复必须新增 `ctx.sessionData.create`。**可能受影响（迁移依赖，非当前直接破坏）**。 |
| `v0.2.3-alpha.3/session-construction-data/guide.zh.md` | `Session.create`/`SessionStore.create/fork` 删除；低层构造从 SessionData 开始，普通应用仍用 agents。 | 无直接 Session 构造调用；dsh-qq 不直接 fork。**无关**。 |
| `v0.2.3-alpha.3/session-empty-seed/guide.zh.md` | `seed:[]` 不再追加 `session/end-seed`；省略 seed 等价；新会话会记录默认 permission preset。 | 当前只在 `src/agent/channel.js:751` 对**非空** seed 赋值，空历史省略 seed，已经符合；手工 pin read-only/never 在 `create` 后、首轮前执行，仍有效。**无关**。 |
| `v0.2.3-alpha.3/session-store-package/guide.zh.md` | `@deepseek-ai/dsh-session` 不再提供 `ctx.sessions`，组合改挂 session-store。 | qq 的 profile 只列 base、web-app、dsh-qq；没有自定义 `@deepseek-ai/dsh-session` 行，也没有该包导入。**无关**。 |
| `v0.2.3-alpha.3/tool-call-parent/guide.zh.md` | `ToolExecutionInput.parent` 从 token 变为 `{token,host}`。 | 工具用 `exec.agent/.signal`，从不读 `exec.parent`（`src/chat/tools.js:602,751,820`）。**无关**。 |
| `v0.2.3-alpha.4/agent-creation-registry/guide.zh.md` | 工厂创建改私有，第三方应使用 `ctx.agents.create/resume/createFromData`。 | dsh-qq 已使用 `ctx.agents.get/resume/create`（`src/agent/channel.js:651,667,764`），未用 `ctx.agentLoop`。**无关（已对齐，但见下方 seed）**。 |
| `v0.2.3-alpha.4/declarative-agent-config/guide.zh.md` | 移除 `agent-loop.config.agents` 和 `agent-loop/config-start-failed`。 | 无 `agents:` 配置、无该事件监听；模型 agent 全部程序化创建。**无关**。 |
| `v0.2.3-alpha.4/session-state-map/guide.zh.md` | 状态注册/读取迁入 `ctx.sessionData`，删除 `evaluateState` 等。 | 无状态注册、投影或 `evaluateState` 调用。**无关**。 |
| `v0.2.3-alpha.4/unrecorded-session-preset/guide.zh.md` | 无预设记录的会话在 Web 首轮补记 `agent-preset/selected`。 | qq 创建时已写 `meta.agentPreset`（`src/agent/channel.js:756-760`），并通过 `setup` 挂载 preset（`726-729`）；目标仍接受该字段。**无关**。 |
| `v0.2.3-alpha.3/cordis-emit-error-isolation/guide.zh.md`、`cordis-listener-removal-snapshot/guide.zh.md` | emit 隔离监听器异常；已注销监听器在一次分发中不再运行。 | qq 使用 `ctx.on` 注册，但从不在分发中注销自己或依赖异常逃逸；`dispose` 仅在插件卸载（`src/agent/channel.js:245-265`）。**无关**。 |

### 0.3.0-rc.2 ～ rc.4

| 指南 | 一句话规则 | 对 dsh-qq / qq 的影响与判定 |
| --- | --- | --- |
| `v0.3.0-rc.2/session-fork-origin-removed/guide.zh.md`、`session-fork-stored-cut/guide.zh.md`、`session-persistence-fork-continuation/guide.zh.md` | fork 去掉 `origin`、只按已存储事件切、持久化改接收 continuation。 | dsh-qq 不调用 `session.fork`、`SessionPersistence.create`、`sidechat`，也不实现持久化后端。**无关**。 |
| `v0.3.0-rc.4/agent-factory-start/guide.zh.md` | `createFromData` 接导入/fork 历史，`resume` 接已存会话；`ctx.agents.create()` 拒绝非空 seed、正 `inheritedEventCount`、`parentSource` 或 `isSeeded:true`。 | **必须改**。`src/agent/channel.js:745-764` 对历史非空时把 `seed.events` 塞给 `ctx.agents.create({... seed})`，目标会在工厂前抛 `AGENT_INVALID_OPTIONS`；有历史的新 QQ 聊天无法首次建会话。现有已存会话的 `resume`（`660-684`）不受影响。 |
| `v0.3.0-rc.4/agent-request-finish-event/guide.zh.md` | `agent/request-error` 删除，监听改 `agent/request-finish` 并按 `reason` 过滤。 | qq 监听的是 `agent/request`（`src/agent/channel.js:246,274-276`），不是 `agent/request-error`。**无关（但 `agent/request` 另有弃用风险，见 §6）**。 |
| `v0.3.0-rc.4/credentials-required-at-startup/guide.zh.md` | `credentials` 行不能激活时 DSH 直接启动失败，不再降级继续。 | `qq` 的 base/web-app 组合需要该行；现有 facts 没有禁用它。若 `$DSH_HOME/.credentials.yaml` 权限/格式有问题，升级后进程会 exit 1。**可能受影响（运维必查）**。 |
| `v0.3.0-rc.4/tool-registry-selector/guide.zh.md` | 移除 `@deepseek-ai/dsh-agent-tool-presentation`，自定义预设要直接挂 native/PTC 根注册表。 | 无该包/选择器行；`cordis.patch.yml` 没有改工具注册表，插件只用 `ctx.get('tools').register`。**无关**。 |
| `v0.3.0-rc.2/pi-image-dimensions/guide.zh.md` | pi 提供商未设 `requestImageMaxDimension` 时，缺失的宽/高上限默认 2000px。 | opencode-go 未设该字段（`deploy/opencode-go.patch.yml:5-13`），QQ 发来的大图可能先缩到 2000px。**可能受影响（画质/行为）**；如需原分辨率才加该配置。 |
| `v0.3.0-rc.4/session-directory-readers/guide.zh.md` | 客户端不再从 `/client/directories` 读工作目录。 | dsh-qq 是 Host 插件，无客户端包、无 `/client/directories` 导入。**无关**。 |

### 0.4.0-alpha.1 ～ alpha.3（以及目标之后）

| 指南 | 一句话规则 | 对 dsh-qq / qq 的影响与判定 |
| --- | --- | --- |
| `v0.4.0-alpha.1/cordis-event-options/guide.zh.md` | `ctx.on/once` 第三参必须是 `EventOptions` 对象，不再接受布尔 prepend。 | 两处监听（`src/agent/channel.js:245-246`）都只传两个参数、无第三参。**无关**。 |
| `v0.4.0-alpha.1/cordis-associate-colon/guide.zh.md` | 关联服务键改 `:`；属性访问 `ctx.remote.x` 不变，旧 `.` 仍兼容。 | 使用的键为 `tools/agents/web/attachments/agentPresets`，没有点名 `remote.*`、`connection.*`、`uiSession.*`。**无关**。 |
| `v0.4.0-alpha.1/workspace-environment/guide.zh.md`、`workspace-identity-by-id/guide.zh.md` | workspace 改拥有环境、存储域升 v3；目录不再自动归属 workspace，定时任务/webhook 用 `workspaceId`；旧版拒绝新格式。 | 插件读写的 QQ workspace 是普通磁盘目录，不是 `ctx.workspaceRegistry` 记录；session header 的 `cwd` 仍保留（目标 `CreateAgentOptions.meta` 仍收 `cwd`）。无 `Workspace.path/status`、schedule、webhook 调用。**可能受影响（升级前备份/回滚及 Web 分组），代码无关**。 |
| `v0.4.0-alpha.1/pi-ai-1-11-model-catalog/guide.zh.md` | pi-ai 1.11 删除/降级部分目录模型与推理档位。 | 删除的是 opencode-go 的 `muse-*`，不是 qq 的 `deepseek-v4.1-flash`；且路由显式声明该模型、容量与 `off/low/high/max`（`deploy/opencode-go.patch.yml:19-29`）。**可能受影响（仅需核目录诊断），无需改字段**。 |
| `v0.4.0-alpha.2/agent-loop-create/guide.zh.md` | `ctx.agentLoop.create()` 删除，插件应改 `ctx.agents.create({sessionId,agentOptions,meta})` 并保留 loop 挂载。 | qq 已是 `ctx.agents.create()`、`inject` 已含 `agents`（`index.js:23,764`）。**无关（已对齐）；历史 seed 仍必须按上表迁移**。 |
| `v0.4.0-alpha.2/cordis-std-timer/guide.zh.md` | timer 键改 `std:timer`，`ctx.timer` 移除。 | 无 `timer` 注入、`ctx.timer` 或 timeout/interval helper。**无关**。 |
| `v0.4.0-alpha.3/llm-type-map-declarations/guide.zh.md` | 仅 TS 声明改到 `@deepseek-ai/dsh-llm/types`；运行时不变。 | qq 是纯 JS ESM，无 `declare module`、无 LLM 类型扩展。**无关**。 |
| `v0.4.0-rc.2/new-text-file-permissions/guide.zh.md`（超前） | POSIX 的 `write/apply_patch` 新文件默认请求 0644。 | 只影响 DSH 文件工具，不改变 QQ 自用的 `node:fs` 写入或 DSH 插件 API。**无关（前瞻）**；若 QQ 工作区含敏感文件，部署层用 `umask 077` 或 700 目录。 |

**其余指南**（未列入上表的 UI/React、CUA、Forge、Office、PTC、subagent、workflow/Ralph、schedule、会话面板/搜索、聊天预设工具、历史读取、桌面渠道、语音、凭证迁移等）均不触达 dsh-qq：它是 Host-side Node 插件，只用 `tools/agents/web/attachments/agentPresets` 及 session/agent 事件，不导入 `@deepseek-ai/*`，不提供客户端 UI、preset、持久化后端或工具执行器。不能据此声称这些条目的产品行为对 qq 用户完全无感；这里判的是**插件兼容性**。

## 2. `engines` 建议与旧版兼容

目标 DSH 的 `package.json` 要求 `"node": "^24.22.3 || >=26.13.1"`；按 `docs/upgrade-guide/v0.3.0-rc.4/agent-factory-start/guide.zh.md`，修复后的代码需 `agent-factory-start` + SessionData 接口，不能把它倒灌给旧 DSH。按 DSH 的版本指南规则（`dsh-upgrade-plugin` → `dsh-version`），以正在运行的准确版本为下界。建议：

```json
"engines": {
  "node": "^24.22.3 || >=26.13.1",
  "dsh": "^0.4.0-rc.2"
}
```

- `^0.4.0-rc.2` 精确匹配 0.4.0-rc.2 起的 0.4.x，拒绝 0.3.x/0.5.x；不要再保留宽泛的 `>=22.5` Node 声明。
- **不要继续兼容 0.2.2-rc.5**：新修复会用 `ctx.agents.createFromData`，旧版没有；若强迫同一源码同时支持 0.3/0.4，至少要用 `>=0.3.0-rc.4 <0.5.0` 并分别实测，但当前不建议扩大承诺。需要回退时用旧代码分支/旧备份，不给新包放宽 `engines`。
- `engines.dsh` 存在时就单独决定兼容性（peerDependencies 被忽略）；不声明时只是“能加载”，不代表接口可用。插件当前没有 `@deepseek-ai/*` 依赖需要随升版。

## 3. 最小改动清单（按文件）

| 文件 | 动作 |
| --- | --- |
| `dsh-qq/package.json` | `:43-45` 的 `engines.node` 改为 `^24.22.3 || >=26.13.1`，新增 `engines.dsh: "^0.4.0-rc.2"`。当前没有 DSH 依赖要加；保留 `dsh.bundle.patch`。 |
| `dsh-qq/index.js` | `:23` 的 `inject` 增加 `'sessionData'`（供历史 seed 使用），保留 `tools/agents`。`ctx.effect`、`ctx.inject(['web'])`、`web.searchReady` 调用均无需改。 |
| `dsh-qq/src/agent/channel.js` | **必改** `#createAgent`（`:732-776`）：从 `ctx.sessionData.create` 建数据，再把 data 交 `ctx.agents.createFromData`；仅**空历史**继续走 `ctx.agents.create`。保留 `resume`、`get`、`followup/whenIdle`、`model.current/select`、两个 `session.append`。 |
| `dsh-qq/src/agent/seed.js` | **核对无变化**。事件信封、user/assistant/system 源、连续 seq 的目标校验仍接受；无 sections 的系统节点是合法旧式消息。不要为了新章节格式改全部 seed；只需 smoke 验证历史上下文（旧标记会被替换，见 §1）。 |
| `dsh-qq/src/chat/tools.js` | **核对无变化**。`:493-499` 的 `ctx.get('tools')`、`:1484-1487` 的单参 `tools.register(tool)` 与返回 disposer 仍有效；`:533` 等定义用 `parameters`（从不用已不存在的 `inputSchema`），保留 `output/render/execute(args, exec)`；`:821-824` 的 `web.search({query,maxResults}, signal)` 仍有效。 |
| `dsh-qq/src/chat/runtime.js` | **核对无变化**。它是本地 EventEmitter/QQ 运行时，不调用 DSH 服务；本次变更未改其入口和消息 payload。 |
| `dsh-qq/src/config/index.js` | **核对无变化**。只解析 QQ JSON/env 的 provider/model 等；`agent` 配置结构未被本次升级字段重命名。无需给 `web.searchProvider` 加新字段。 |
| `dsh-qq/src/search-provider.js` | 公开 `registerSearchProvider`、`available/ready/search` 签名仍兼容；但 `:75,80,89` 调用 `deepseekAccount.resolveToken` 是**起点之前就私有化**的存量接口（见 §6），建议改 `resolveRequestCredential`，不属于本次新破坏。 |
| `dsh-qq/src/agent/tuning.js`、`session-repair.js`、`src/qq/bot.js` | **核对无变化**。tuning 调 `agent/request`（目标仍派发，但标弃用）；repair 直接写 `session.v4.jsonl.zstd`（格式仍 v4，非公开接口）；bot 只用 QQ SDK/fetch/ws，无 DSH API。 |
| `dsh-qq/deploy/opencode-go.patch.yml` | **核对无变化**。目标 `llm-pi-ai` 仍接受 `providers` 下的 `api: openai-completions`、`baseURL`、`apiKeyEnv`、`compat.supportsDeveloperRole/maxTokensField/thinkingFormat`、`models[].reasoningEfforts`；`agent-default-model.config.provider/model` 仍是必填字段。**没有 `llm-pi-ai/request-headers` 监听**：`:3-4` 只是“无网关特殊 header”的注释，全插件 grep 无 `ctx.on('llm-pi-ai/request-headers')`。目标该事件仍存在，但本插件无需改。 |
| `dsh-qq/cordis.patch.yml` | **核对无变化**。insert 的 `id: dsh-qq`、`name: '@local/dsh-qq'`、`config.configPath` 及 `agent-instructions` 覆盖仍是合法写法；目标配置仍有 `maxBytes`（必填）和 `projectRootMarkers`（默认列表），`maxBytes:65536` 与目标 base 相同。 |
| 服务器 profile `package.json` / `cordis.patch.yml` | **无需结构性修改**：三个 bundles（base、web-app、dsh-qq）顺序仍有效；`link:/home/<user>/dsh-qq` 保留；opencode-go、默认模型、`web.searchProvider=deepseek-account-search`、`web.fetchProvider=http`、`web-deepseek-api.searchBilling=account`、两个 `llm-deepseek*` disabled 行及 dsh-qq 的 patch 均无需改名。只需刷新依赖并验证，不要改成从 registry 安装 `@local/dsh-qq`（它不在公共 registry）。 |

### 必改代码草图（`channel.js` 的创建分支）

```js
// index.js: export const inject = ['tools', 'agents', 'sessionData']
const preset = presets ? await presets.resolve(this.#config?.agent?.preset) : undefined
const meta = { cwd: workspace, ...(preset ? { agentPreset: preset.id } : {}) }
const setup = preset ? async agentCtx => { await presets.mount(agentCtx, preset.id) } : undefined
const common = { agentOptions: this.#agentOptions(), ...(setup ? { setup } : {}) }

let handle
if (seed.events.length > 0) {
  const sessionData = this.#ctx.get('sessionData')
  if (!sessionData) throw new Error('dsh-qq: sessionData service unavailable')
  const data = await sessionData.create(sessionId, meta, { seed: seed.events })
  // 所有权交给 agents；接受后不要自行 close，失败时由 registry/factory 清理。
  handle = await this.#ctx.agents.createFromData(data, common)
} else {
  handle = await this.#ctx.agents.create({ sessionId, meta, ...common })
}
// 之后仍在首轮 followup 前执行 sandbox/mode=read-only、approval/policy=never。
```

签名依据目标实现（`@deepseek-ai/dsh-session-data` / `dsh-agent`）：`sessionData.create(id, meta?, {seed?, inheritedEventCount?, parentSource?, signal?})`；`agents.create({sessionId?, meta?, agentOptions?, setup?, signal?})` 只收空会话；`createFromData(data, {agentOptions?, setup?, signal?})` 不再接受 `mode`，已存会话恢复只走 `agents.resume({resumeSessionId,...})`。`createFromData` 的 `data` 在调用时转移所有权；不要在成功后重复 `data.close()`。空历史不要用 `seed: []` 伪装成有历史的新鲜会话；上面分支已正确处理。

## 4. 服务器升级步骤（低峰/停服窗口，不实际执行）

1. **先停写并完整备份。** `pm2 save` 后停掉 `qq` 的旧进程；用 `umask 077` 将 `$DSH_HOME`（默认 `/home/<user>/.dsh`：profile、sessions、storages、`.credentials.yaml`、`.env`）、`/home/<user>/dsh-qq` 和 PM2 配置打包到独立备份目录。备份必须包含 `storages/workspace.json`、`storages/schedule.json`（以及 SQLite 存储时的数据库）——目标首次启动会把它们迁到 v3，旧版将拒绝打开，且 workspace 会话会产生 `environment/change`。升级失败回滚前，先停新进程并恢复这些文件。
2. **升级 Node（nvm）。** 服务器是 24.18.0，低于新要求。在 nvm 环境中安装并选中 24.22.3（或更高的 24.x / 26.13.1+），确认 `node -v`；之后全局 `npm install -g @deepseek-ai/dsh@0.4.0-rc.2`，确认 `dsh --version` 为 `0.4.0-rc.2`。不要只切当前 shell；PM2 需重新启动 daemon/重新创建进程以继承新解释器与 PATH。
3. **刷新 profile 依赖。** 先核对 `dsh-qq` 已完成上面的 `engines` 与代码修复。再在新 Node 的 shell 执行 `pnpm --dir /home/<user>/.dsh/profiles/qq install`（或 `dsh plugin --profile qq install`，该命令只转发 pnpm）。保持 `@local/dsh-qq` 的 `link:` 和三个 `bundles` 顺序；不要升级/替换本地插件为 registry 包。若 lockfile 冲突，先人工检查再决定是否去掉 `--frozen-lockfile`，不要让自动更新改写 `cordis.patch.yml`。
4. **启动前检查配置与凭据。** 运行 `dsh --profile qq --dump-config`（只看组合不启动），确认无 `disabling profile plugin`/缺失包，opencode-go 字段、搜索/抓取提供方、disabled 行与 `agent-instructions` 覆盖均在；检查 `/home/<user>/.dsh/.credentials.yaml` 是有效 YAML、权限 600、`credentials` 行可激活（否则新版本按 `v0.3.0-rc.4/credentials-required-at-startup/guide.zh.md` 直接 exit 1）。凭据文件不要放进日志或报告。
5. **按原参数重启并验证。** 在新 Node 环境重新创建 PM2 进程（不要假定旧 `pm2 restart` 换了 Node），使用原参数 `dsh --profile qq --port 15419 --host 127.0.0.1 --no-open`；确认 `pm2 show` 的解释器指向 nvm 的 Node，`lsof -nP -iTCP:15419 -sTCP:LISTEN` 有监听，`dsh --version` 仍为 0.4.0-rc.2。查看 PM2 日志无 `startup failed`、`invalid plugin`、`AGENT_INVALID_OPTIONS`、`incompatible-version`。随后用**带历史但尚未绑定 session 的新 QQ 聊天**验证 seed/createFromData，用旧映射验证 resume，再测图片、QQ 工具、web search 和默认模型；`qq` profile 中的 `web.searchProvider=deepseek-account-search` 是自定义实现，必须实际走一次 `ready/search`。
6. **回滚条件。** 只有同时恢复旧 `~/.dsh`（含 workspace/schedule/sessions）、旧 `dsh-qq` 和 Node/全局 DSH 才能回到旧版；目标 version 3 存储和带 `environment/change` 的会话不能直接交给旧版。

## 5. 在本机 `/tmp` 测试 0.4.0-rc.2 的可行性

- 可行性：**已发布**，`npm view @deepseek-ai/dsh@0.4.0-rc.2` 返回 0.4.0-rc.2 且 `engines.node=^24.22.3 || >=26.13.1`。本机 PATH 的 `node -v` 是 `v24.18.1`，低于下界；先用 nvm 选 24.22.3（或把可用 Node 24.22.3 加入 PATH）再运行 npm CLI。ASAR 内 Electron 自带的 Node 是 24.22.3，可作只读脚本执行器，但不是 npm 安装版的替代验证。本机默认 npm 缓存有 root 权限 EPERM；加 `--cache /tmp/dsh-npm-cache` 后 `npm view` 已成功，安装也建议使用独立缓存。`@local/dsh-qq` 在公共 registry 返回 404，所以只能 link 本地副本。
- 建议的隔离概念验证（全部在 `/tmp`，不碰真实 profile）：

```sh
mkdir -p /tmp/dsh-qq-upgrade && cd /tmp/dsh-qq-upgrade
nvm use 24.22.3
npm install --cache /tmp/dsh-npm-cache @deepseek-ai/dsh@0.4.0-rc.2
cp -R /Users/asamililith/entertainment_projects/dsh-qq ./dsh-qq   # 只在副本上改 engines/channel
export DSH_HOME=/tmp/dsh-qq-upgrade/home
./node_modules/.bin/dsh --profile qq-smoke --from-default-profile web --dump-config > qq0.txt
./node_modules/.bin/dsh plugin --profile qq-smoke add link:/tmp/dsh-qq-upgrade/dsh-qq
./node_modules/.bin/dsh --profile qq-smoke --dump-config > qq1.txt
./node_modules/.bin/dsh --profile qq-smoke --port 0 --host 127.0.0.1 --no-open
```

- 第一条 `--from-default-profile web --dump-config` 会在临时 `$DSH_HOME` 生成自定义 `qq-smoke`（不必先启动）；link 前给副本加 `engines` 和 §3 修复。试运行用**独立测试 QQ bot**的 env/凭据，绝不复制服务器密钥。`dsh --help` 已核对：启动器支持 `--profile <name>`、`--from-default-profile <template>`、`--dump-config`、`--dump-config-schema`、`--patch`；Web app 自己的帮助（`dsh --profile qq-smoke --help`）支持 `--port`、具体地址的 `--host`、`--no-open`、`--public-url`、`--trusted-host`。启动器 flag 必须在前，`--port/--host/--no-open` 在 `--profile` 之后传给 Web app；`--dump-config` 不接受 app args。
- **别名不是必要条件**：复制后保留包名 `@local/dsh-qq`，用独立 `DSH_HOME` 和 `qq-smoke` profile 就不会与真实 `qq` 冲突；`cordis.patch.yml` insert 的 `name` 必须与包名一致。只有想在同一 profile 并存两份同名插件才需要改名/别名，而 bundle 行不会让 profile 的副本替换 bundle 自己的包，故不要走那条路。

## 6. 未决问题与风险（无法从指南确认的全部待验证）

1. **seed 的真实启动验证待做**：目标类型/指南支持上述签名，但 dsh-qq 自造的 `surfaceOp:append`、无 sections 的 system 节点、`assistant/message.stream: []` 在 0.4.0-rc.2 的完整 seed 校验及首轮重放中是否全部通过，需用临时 profile 实测；若失败，按目标 `seed` 校验报错修 seed 形状，不要绕过校验。旧标记可能被当前系统提示替换，也应在 smoke 中确认 QQ 上下文/人格仍在。
2. **`deepseekAccount.resolveToken` 是存量私有接口**：该私有化发生在起点之前的 `v0.2.2-rc.3/deepseek-request-auth/guide.zh.md`（不在本次 0.2.2-rc.5→0.4.0-rc.2 的破坏增量内）。目标编译产物仍有同名方法，所以升级未必立即报错，但 TS 私有不是公开契约；建议把 `ready/search` 改为 `await account.resolveRequestCredential(ENDPOINT)`，使用其 `headers`/`credentialHeaders`、监听 `revoked` 并调用 `reject()`，且用 `AbortSignal.any([signal, credential.revoked])`；这需要真实登录态测试后上线。
3. **`agent/request` 已标记 deprecated**：目标仍通过它合并 `LlmCallConfig`，当前由配置设置 `temperature` 的方案在 0.4.0-rc.2 仍可用；指南没有给出替代的 per-request 控制 API，`agent.model.select()` 只能选 provider/model/reasoningEffort。未来版本可能移除它，迁移后要保留兼容性测试并关注后续指南；不要把 `ctx.on(..., true)` 旧写法带回来。
4. **profile 是服务器事实而非本机实测**：本机不存在 `~/.dsh/profiles/qq`，未访问服务器；`credentials` 文件是否有效、`agentPresets` 默认 preset 是否存在、`llm-pi-ai` 配置在真实环境是否通过 schema、`deepseek-account-search` 是否能拿到账号 token、`@local/dsh-qq` 的 link 是否仍指向修复后的代码，全部需按 §4 的 `--dump-config` 和 smoke 验证。
5. **模型/搜索/图片的行为风险**：`deepseek-v4.1-flash` 不在已删除 catalog 列表，但 `reasoningEffort` 的 off/low/high/max 与 `compat` 字段最终由目标 1.11 目录/网关接受度决定；自定义 provider 默认 2000px 可能降低 QQ 图片清晰度。以上都不应通过改接口来猜，需观察 `--dump-config` 诊断和实际请求。
6. **运维风险**：Node 不满足会直接无法启动；PM2 可能仍用旧解释器；存储 v3 不向后兼容；`write/apply_patch` 新默认 `0644` 是目标之后的安全变化（QQ 自身 `node:fs` 不受该文档化变化影响）。所有风险在低峰窗口按“备份→Node/DSH→依赖→dump-config→启动→功能 smoke”顺序关闭，任何一步失败都不要删除备份。
