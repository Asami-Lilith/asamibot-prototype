# skills（人设文件，仅部署到服务器）

本目录里的人设内容是**私有数据，不进入 Git 仓库，也不上传 GitHub**。
仓库在这里只保留这份说明；运行时从服务器上的 `skillsDir` 读取：

```
<skillsDir>/<persona>/SKILL.md      # 正文会被注入 system prompt（frontmatter 被剥离）
```

- 莉莉丝：`skills/lilith-persona/SKILL.md`
- GM（赵宇轩风格）：`skills/zhao-yuxuan/SKILL.md`

仓库测试里的 persona 都是临时目录里的小夹具，不依赖真实人设；`internal/style/testdata/rewrite-prompt.md`
是通用改写模板（不含人设），随仓库提交。

部署人设（部署脚本/手工同步；不会进 GitHub）：

```bash
# 在本地工作区有 skills/ 的情况下，由 deploy/deploy.sh 或手工上传到服务器：
scp -r skills/. <user>@<server>:/home/<user>/lilith-bot/skills/
```

对应的 bot 配置里写 `bots[].persona`（例如 `"lilith-persona"` 或 `"zhao-yuxuan"`），默认是 `persona.default`。
