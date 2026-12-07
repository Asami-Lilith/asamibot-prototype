---
name: qq-api-v2
description: QQ 机器人 OpenAPI v2 官方文档的离线快照（193 页，含消息类型、发送接口、富媒体、事件、错误码）。当需要确认 QQ 接口字段、消息格式、被动回复限制、权限或错误码时，先加载这个 skill，再按索引读对应页面，不要凭记忆编接口。
---

# QQ 机器人 OpenAPI v2 文档（离线快照）

本目录是 `https://bot.q.qq.com/wiki/develop/api-v2/` 的抓取副本，2026-11-30 生成，共 193 页。

- `INDEX.md`：按章节分组的全部页面，每条带标题、路径和一句摘要。
- `pages/<slug>.md`：逐页正文（含表格和代码块），frontmatter 里有原始 URL。
- `../scripts/crawl-qq-docs.py`（插件仓库里）：重新抓取用，可直接覆盖本目录。

## 怎么查

1. 先在本文件下方的「速查」里找，命中了就不用翻文档。
2. 需要细节时，用关键词在 `INDEX.md` 里找页面，例如「发送群聊消息」「富媒体」「Markdown」「卡片」「错误码」。
3. 也可以直接搜正文：`grep -rn "msg_type" pages/`，但别整本读——只读命中的那几页。
4. 引用结论时说明是官方文档原文，并给出页面路径；不确定的字段不要编。

## 速查：能发什么

发送侧 `msg_type`（群聊与单聊）：

| msg_type | 内容 | 字段 | 备注 |
|---|---|---|---|
| 0 | 纯文本 | `content` | 不能和 markdown 同时出现 |
| 2 | Markdown | `markdown.content` | 单聊/群聊都已对所有 bot 开放，无需申请模板 |
| 7 | 富媒体 | `media.file_info` | 图片/视频/语音/文件，先调 `/files` 上传 |
| 8 | 图文卡片 | `card` | 仅 `type: "tuwen"`，见下 |
| 6 | 输入中状态 | `input_notify` | **仅单聊**，群聊不支持 |

**结构化卡片（ark，msg_type=3）目前发不了**：官方「消息类型」页明确写单聊/群聊「发 ❌ / 收 ✅」，
且需要平台运营单独开权限（错误码 304004）。收到别人发的卡片是 `message_type=3` + `ark_data`，
可以解析；想自己发结构化内容，用 `msg_type=8` 的图文卡片。

### 图文卡片（msg_type=8）

```json
{
  "msg_type": 8,
  "card": {
    "type": "tuwen",
    "content": {
      "title": "1-50 字符",
      "description": "1-200 字符",
      "url": "https://... 长度 ≤1024",
      "pic_url": "https://... 长度 ≤1024"
    }
  }
}
```

`url` 和 `pic_url` 必须是 https。若平台要求报备，未报备会返回 `304003 URL_NOT_ALLOWED`。

### Markdown

支持：标题、加粗/斜体/删除线、链接、列表、引用、代码块、`![alt #宽px #高px](图片 url)`（png/jpg）。
图片必须是公网可访问的 https 资源，平台会下载转存；不带尺寸可能撑爆气泡。
注意：单聊能发但收不到 Markdown；群聊收发都行。

## 速查：限制

- **被动回复**：`msg_id` 来自事件 `d.id`，**60 分钟**内有效；同一条消息最多回 **5 次**
  （`msg_seq` 1–5，开发者是该群群主/管理员时 50 次）。同 `msg_id + msg_seq` 重复发送会失败。
- **主动消息**：无 `msg_id` 时受频控，未认证 30 qpm、认证 60 qpm；单关系 20 qpm，每群每天最多收 1000 条。
- 接口频率：发消息 100 QPS；上传等接口见各自页面。
- 富媒体：图片 png/jpg 软限 20MB；群聊/单聊的上传各自独立，群文件只能发群、单聊文件只能发单聊。
- 撤回：发送超过 2 分钟不可撤回。

## 速查：常见错误码

| 码 | 含义 | 处理 |
|---|---|---|
| 304003 | URL_NOT_ALLOWED | 链接没报备，换已报备域名或先配置 |
| 304004 | ARK_NOT_ALLOWED | 没有 ark 权限（当前群聊也发不了） |
| 40034008 | markdown 参数有空值 | 检查 markdown 变量 |
| 40034011 | 无效的 markdown 内容 | 检查语法 |
| 22006 | 消息类型与内容不匹配 | `msg_type` 和内容字段要对上 |
| 340069 | 消息类型无效 | 只支持 0/2/6/7/8 |

完整错误码见 `pages/develop__api-v2__dev-prepare__api-call-guide.html.md` 与
`pages/develop__api-v2__openapi__error__error.html.md`。

## 常用页面

- 发送群聊消息：`pages/develop__api-v2__autogen__api__v2_groups_group_openid_messages.post.html.md`
- 发送单聊消息：`pages/develop__api-v2__autogen__api__v2_users_user_openid_messages.post.html.md`
- 消息类型总览：`pages/develop__api-v2__server-inter__message__type__overview.html.md`
- Markdown：`pages/develop__api-v2__server-inter__message__type__markdown.html.md`
- 结构化卡片（ark，仅接收）：`pages/develop__api-v2__server-inter__message__type__ark.html.md`
- 富媒体：`pages/develop__api-v2__server-inter__message__rich-media.html.md`
- 群事件（GROUP_AT_MESSAGE_CREATE 等）：`pages/develop__api-v2__autogen__event__group_at_message_create.html.md`
