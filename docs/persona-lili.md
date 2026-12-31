# 莉莉丝人设（skill 形态）

人设不再写进 `AGENTS.md`，而是放在 bot 工作区的 skill 目录：

```
<workspace>/<bot>/.dsh/skills/lilith-persona/SKILL.md
```

DSH 的 `skill-filesystem` 会扫描 `<projectRoot>/.dsh/skills` 和 `<projectRoot>/.agents/skills`，
projectRoot 由 `.git` 决定；工作区没有 `.git` 时回退为会话 cwd，因此每个 bot 工作区各自独立。

`AGENTS.md` 只留一段引用约束：要求每个会话在第一次回复前调用 `skill` 工具加载
`lilith-persona`，拿不准语气时回看，不要重复加载。

人设文件是私有内容，不随本仓库发布：请在工作区或部署目录放置自己的
`skills/lilith-persona/SKILL.md`，再同步到对应 bot 的工作区。

人设里的颜文字候选由 `qq_kaomoji` 提供（9 个情绪组，只返回候选、不发送消息）；
数据在 `src/kaomoji/data.json`，来源与许可见 `THIRD_PARTY_NOTICES.md`。

表情包由 `qq_sticker` 统一处理：archive 源读取本地 aigengtu 归档，group 源复刻群友用过的图；
归档（约 3GB）不进入仓库，路径由 `aigengtu.archiveRoot` 配置。
