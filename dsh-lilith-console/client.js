window.__ModuleLoader__.load({
  id: '@local/dsh-lilith-console',
  factory(require) {
    const React = require('react');
    const h = React.createElement;
    const { useState, useEffect, useRef, useMemo, useReducer, useCallback } = React;

    const ZH = {
      'panel.title': '莉莉丝控制台', 'panel.subtitle': '管理 lilith-bot 的日常配置，以及角色卡定时更新。',
      'panel.tabsLabel': '控制台页面', 'tab.config': '常规配置',
      'tab.schedule': '角色卡定时更新', 'action.refresh': '刷新',
      'action.refreshing': '正在刷新…', 'action.retry': '重试',
      'action.cancel': '取消', 'action.reset': '重置',
      'action.saveConfig': '保存并应用', 'action.confirmConfig': '确认保存并重启',
      'action.saveSchedule': '保存定时设置', 'action.runNow': '立即刷新已选群',
      'action.runStarting': '正在启动…', 'action.selectAll': '全选',
      'action.clear': '清空', 'action.discardRefresh': '放弃更改并刷新',
      'action.selectAllFor': '全选 {name} 的群聊', 'action.clearFor': '清空 {name} 的选择',
      'loading.state': '正在读取配置与状态…', 'load.failedTitle': '加载失败',
      'date.locale': 'zh-CN', 'date.unknown': '未知时间',
      'duration.ms': '{value} 毫秒', 'duration.sec': '{value} 秒', 'duration.unknown': '—',
      'duration.minSec': '{minutes} 分 {seconds} 秒', 'duration.hourMin': '{hours} 小时 {minutes} 分',
      'duration.dayHour': '{days} 天 {hours} 小时', 'weekday.1': '周一',
      'weekday.2': '周二', 'weekday.3': '周三',
      'weekday.4': '周四', 'weekday.5': '周五',
      'weekday.6': '周六', 'weekday.7': '周日',

      'error.network': '无法连接 DSH（网络请求失败）。', 'error.httpStatus': '请求失败（HTTP {status}）。',
      'error.invalidResponse': '服务器返回了无法识别的数据。', 'error.unknown': '发生未知错误。',
      'error.refreshFailed': '刷新失败：', 'error.pollFailed': '进度刷新失败：',
      'error.revisionHint': '配置已被其他会话修改，请先刷新后再试。', 'error.scheduleHint': '定时设置已被其他会话修改，请先刷新后再试。',
      'error.runBusyHint': '已有刷新任务在运行，请等待其完成。', 'error.numberRequired': '请填写数字。',
      'error.number': '请输入有效数字。', 'error.integer': '请输入整数。',
      'error.min': '不能小于 {min}。', 'error.max': '不能大于 {max}。',
      'error.step': '必须是 {step} 的整数倍。', 'error.string': '请输入文本。',
      'error.boolean': '开关值无效，请重新切换。', 'error.maxLength': '最多 {max} 个字符。',
      'error.required': '此项不能为空。', 'error.select': '请选择有效的选项。',
      'error.skillUnavailable': '当前没有安装所选人设技能，请重新选择。', 'error.botUnavailable': '所选机器人不在当前配置中，请重新选择。',
      'error.dragonBotRequired': '启用龙图时必须选择一个负责的机器人。', 'error.scheduleTime': '请输入有效的更新时间（时:分）。',
      'error.scheduleWeekdays': '至少选择一天。', 'error.scheduleTimezone': '请输入有效的 IANA 时区，例如 Asia/Shanghai。',
      'error.scheduleLookback': '请输入 4–500 之间的整数。', 'error.scheduleNoTargets': '启用定时更新前，请至少选择一个群聊。',
      'refresh.confirmText': '有未保存的更改。刷新会丢弃这些更改，确定要放弃吗？',

      'status.title': '运行状态', 'status.healthOk': '运行正常',
      'status.healthDown': '健康检查异常', 'status.version': '版本',
      'status.uptime': '已运行', 'status.revision': '配置版本',
      'status.error': '错误信息', 'status.noBots': '暂无机器人状态。',
      'status.ready': '就绪', 'status.notReady': '未就绪',
      'status.history': '历史', 'status.inbox': '待处理',
      'status.running': '刷新进行中',

      'config.sectionsLabel': '配置分组', 'config.clean': '没有未保存的更改',
      'config.dirty': '有未保存的更改', 'config.invalid': '有 {count} 项需要修正后才能保存。',
      'config.sectionErrors': '此分组有 {count} 项需要修正', 'config.noFields': '此分组没有可编辑的字段。',
      'config.noBots': '没有可配置的机器人。', 'config.noSections': '没有可显示的配置分组。',
      'config.saved': '配置已保存并应用。', 'config.savedVersion': '配置已保存并应用，lilith-bot 版本为 {version}。',
      'config.saveFailed': '保存失败：', 'config.saving': '正在校验并应用…',
      'config.restartConfirm': '保存并应用会校验配置、重启 lilith-bot 并等待其恢复就绪，机器人会短暂离线。确定继续吗？',
      'config.memoryOffWarning': '记忆功能当前已关闭，角色卡定时更新无法工作。可在“记忆”分组中开启并保存。',
      'bots.id': 'ID', 'bots.ttsSummary': '语音覆盖（可选）',
      'bots.ttsHelp': '仅在此机器人需要覆盖全局语音设置时填写。',

      'section.model': '模型', 'section.model.desc': '对话模型、推理强度与上下文限制。',
      'section.bots': '机器人', 'section.bots.desc': '每个机器人的人设、模型与语音覆盖。',
      'section.chat': '群聊', 'section.chat.desc': '群聊主动冒泡、历史消息、命令与 Markdown。',
      'section.memory': '记忆', 'section.memory.desc': '记忆自动更新的频率、模型与容量。',
      'section.style': '文风', 'section.style.desc': '文风检查、改写与默认人设。',
      'section.output': '语音 / 发送', 'section.output.desc': '文字转语音、发送分片、续发与回退。',
      'section.features': '扩展', 'section.features.desc': '表情包、颜文字、图片归档、番剧、龙图与日志级别。',

      'field.agent.model.label': '对话模型', 'field.agent.model.help': '日常对话使用的模型标识。',
      'field.agent.reasoningEffort.label': '推理强度', 'field.agent.reasoningEffort.help': '模型思考的深入程度：关闭最快，最高最深入。',
      'field.agent.maxTokens.label': '最大输出长度', 'field.agent.maxTokens.help': '单次回复最多生成的 token 数。',
      'field.agent.maxSteps.label': '最大工具步数', 'field.agent.maxSteps.help': '一次回复中工具调用循环的上限。',
      'field.agent.maxToolResultChars.label': '工具结果字符上限', 'field.agent.maxToolResultChars.help': '工具结果回传给模型时的截断长度。',
      'field.agent.qualityRetry.label': '质量重试次数', 'field.agent.qualityRetry.help': '最终回复出现明显乱码时自动重新生成的次数。',
      'field.agent.fallbackReply.label': '兜底回复', 'field.agent.fallbackReply.help': '本轮失败且尚未发出任何内容时使用的备用文本，可留空。',
      'field.agent.contextWindow.label': '上下文窗口', 'field.agent.contextWindow.help': '模型可用的上下文 token 上限，需与模型能力匹配。',
      'field.agent.injectVision.label': '注入图片给模型', 'field.agent.injectVision.help': '开启后，入站图片和 view_image 的结果会注入下一轮对话。',

      'field.ambient.enabled.label': '群聊主动冒泡', 'field.ambient.enabled.help': '开启后，群聊里没有 @ 机器人的消息也会交给模型判断是否接话。',
      'field.ambient.channels.label': '也用于频道', 'field.ambient.channels.help': '频道里的全部消息也按主动冒泡处理。',
      'field.ambient.batchMs.label': '合并等待 (毫秒)', 'field.ambient.batchMs.help': '短暂等待并合并连续消息后再交给模型，单位毫秒。',
      'field.ambient.minIntervalMs.label': '两轮主动发言最小间隔 (毫秒)', 'field.ambient.minIntervalMs.help': '两次主动发言之间至少间隔多久，单位毫秒。',
      'field.ambient.maxPerMinute.label': '每分钟发言上限', 'field.ambient.maxPerMinute.help': '每分钟最多主动发言几次。',
      'field.ambient.maxMessages.label': '每轮最多消息数', 'field.ambient.maxMessages.help': '一次主动冒泡最多带入模型的消息条数，其余仍会写入历史。',
      'field.ambient.dropOnLimit.label': '超限时丢弃', 'field.ambient.dropOnLimit.help': '开启后超限消息直接丢弃；关闭时延后到限速窗口结束再处理。',
      'field.history.maxMessages.label': '读取最近消息条数', 'field.history.maxMessages.help': '构造上下文前最多读取多少条最近消息。',
      'field.history.injectMaxChars.label': '历史注入字符上限', 'field.history.injectMaxChars.help': '注入模型上下文的历史文本字符上限，从新到旧选取，过长的单条会跳过。',
      'field.commands.enabled.label': '启用聊天命令', 'field.commands.enabled.help': '允许识别并执行聊天中的命令。',
      'field.markdown.enabled.label': '启用 Markdown 发送', 'field.markdown.enabled.help': '回复含明显 Markdown 语法时按 Markdown 消息发送，被平台拒绝时自动回退为纯文本。',
      'field.markdown.images.label': '显示 Markdown 图片', 'field.markdown.images.help': '允许在 Markdown 回复中显示图片。',
      'field.rest.enabled.label': '启用休息模式', 'field.rest.enabled.help': '允许用 #rest、#resume 等命令让机器人只记录消息、暂不回复。',

      'field.memory.enabled.label': '启用记忆功能', 'field.memory.enabled.help': '总开关。关闭后不会读取或更新记忆卡，角色卡定时更新也无法工作。',
      'field.memory.autoUpdate.label': '自动更新记忆', 'field.memory.autoUpdate.help': '达到设定轮数后，在后台自动整理并更新记忆。',
      'field.memory.updateEveryTurns.label': '自动更新间隔 (轮)', 'field.memory.updateEveryTurns.help': '每隔多少轮对话触发一次自动更新。',
      'field.memory.updateRecentMessages.label': '更新时读取最近消息数', 'field.memory.updateRecentMessages.help': '每次更新记忆时读取多少条最近消息作为依据。',
      'field.memory.updateReasoningEffort.label': '更新推理强度', 'field.memory.updateReasoningEffort.help': '整理记忆时模型的思考深度：关闭最快，最高最深入。',
      'field.memory.updateModel.label': '更新模型', 'field.memory.updateModel.help': '更新记忆时使用的模型标识；留空则使用各机器人自己的模型。',
      'field.memory.updateMaxTokens.label': '更新输出上限', 'field.memory.updateMaxTokens.help': '单次记忆更新最多生成的 token 数。',
      'field.memory.updateTimeoutMs.label': '更新超时 (毫秒)', 'field.memory.updateTimeoutMs.help': '单次记忆更新的最长等待时间，单位毫秒。',
      'field.memory.budgetChars.label': '记忆注入字符上限', 'field.memory.budgetChars.help': '注入对话上下文的记忆卡总字符上限。',
      'field.memory.chatCardChars.label': '群聊卡字符上限', 'field.memory.chatCardChars.help': '每张群聊记忆卡最多保留多少字符。',
      'field.memory.userCardChars.label': '用户卡字符上限', 'field.memory.userCardChars.help': '每张用户记忆卡最多保留多少字符。',
      'field.memory.maxCards.label': '记忆卡数量上限', 'field.memory.maxCards.help': '最多保留多少张记忆卡。',
      'field.memory.searchLimit.label': '检索返回条数', 'field.memory.searchLimit.help': '每次查询记忆时最多返回多少条。',

      'field.style.enabled.label': '启用文风功能', 'field.style.enabled.help': '文风检查与改写的总开关。',
      'field.style.lint.label': '文风检查', 'field.style.lint.help': '发送前检查回复是否命中文风规则，并对句首套话做保守清理。',
      'field.style.rewrite.label': '自动改写', 'field.style.rewrite.help': '命中较严重的文风问题时，额外调用一次模型改写回复。',
      'field.style.maxRewrite.label': '改写字符上限', 'field.style.maxRewrite.help': '需要改写时最多处理多少字符。',
      'field.style.skipTools.label': '跳过工具文本', 'field.style.skipTools.help': '工具调用及其结果不参与文风检查（保留兼容）。',
      'field.persona.default.label': '默认人设', 'field.persona.default.help': '没有单独设置人设的机器人使用这个角色技能。',
      'field.persona.maxChars.label': '人设字符上限', 'field.persona.maxChars.help': '加载角色设定时最多读取多少字符。',

      'field.tts.enabled.label': '启用语音回复', 'field.tts.enabled.help': '开启后，机器人可以按下方设置生成并发送语音。',
      'field.tts.mode.label': '语音模式', 'field.tts.mode.help': '声音克隆使用参考音频，声音设计按描述生成音色，预设音色直接使用已有音色。',
      'field.tts.model.label': '语音模型', 'field.tts.model.help': '生成语音使用的模型标识；留空则按语音模式使用默认值。',
      'field.tts.voiceDesign.label': '音色描述', 'field.tts.voiceDesign.help': '用文字描述想要的音色，在“声音设计”模式下使用。',
      'field.tts.voice.label': '预设音色', 'field.tts.voice.help': '在“预设音色”模式下指定要使用的声音。',
      'field.tts.stylePrompt.label': '语音风格提示', 'field.tts.stylePrompt.help': '约束语气、情绪和节奏的提示词，可留空。',
      'field.tts.maxChars.label': '单条语音字符上限', 'field.tts.maxChars.help': '一条语音最多转换的文本字符数。',
      'field.tts.timeoutMs.label': '语音生成超时 (毫秒)', 'field.tts.timeoutMs.help': '生成一条语音的最长等待时间，单位毫秒。',
      'field.outbound.textChunkChars.label': '文本分片大小', 'field.outbound.textChunkChars.help': '纯文本回复每条消息最多包含的字符数。',
      'field.outbound.markdownChunkChars.label': 'Markdown 分片大小', 'field.outbound.markdownChunkChars.help': 'Markdown 回复每条消息最多包含的字符数。',
      'field.outbound.maxChunks.label': '最多分片数', 'field.outbound.maxChunks.help': '一条回复最多拆成多少条消息发送。',
      'field.outbound.pendingContinue.label': '保留待续内容', 'field.outbound.pendingContinue.help': '超过分片上限的末尾内容会暂存，用户回复“继续”时再发送。',
      'field.outbound.activeFallback.label': '被动回复降级为主动消息', 'field.outbound.activeFallback.help': '被动回复过期或发送额度用尽时，自动改用主动消息发送。',
      'field.outbound.minSendIntervalMs.label': '发送最小间隔 (毫秒)', 'field.outbound.minSendIntervalMs.help': '两条外发消息之间至少间隔多久，单位毫秒。',

      'field.stickers.enabled.label': '启用群表情包', 'field.stickers.enabled.help': '允许把群友发过的图片收录为群表情包。',
      'field.stickers.minCount.label': '表情包收录门槛', 'field.stickers.minCount.help': '同一张图片至少出现多少次（或有多少人发过）才收录为表情包。',
      'field.kaomoji.enabled.label': '启用颜文字', 'field.kaomoji.enabled.help': '允许机器人在回复中使用内置颜文字。',
      'field.aigengtu.enabled.label': '启用表情包归档', 'field.aigengtu.enabled.help': '允许从本地 aigengtu 表情包归档中检索并发送图片；归档缺失时自动不可用。',
      'field.bangumi.enabled.label': '启用番剧查询', 'field.bangumi.enabled.help': '注册番剧相关工具和命令，用于查询角色、作品等。',
      'field.dragon.enabled.label': '启用龙图生成', 'field.dragon.enabled.help': '开启后允许指定机器人生成并发送龙图；需要已配置好外部运行环境。',
      'field.dragon.botId.label': '龙图功能机器人', 'field.dragon.botId.help': '指定负责生成龙图的机器人；启用龙图时必须选择。',
      'field.logging.level.label': '日志级别', 'field.logging.level.help': '写入日志的详细程度：调试最详细，错误只记录错误。',

      'field.bots.enabled.label': '启用此机器人', 'field.bots.enabled.help': '关闭后，这个机器人不会连接平台或回复消息。',
      'field.bots.persona.label': '人设', 'field.bots.persona.help': '这个机器人使用的角色技能；留空则使用默认人设。',
      'field.bots.model.label': '对话模型', 'field.bots.model.help': '仅对这个机器人生效的模型标识；留空则使用全局模型。',
      'field.bots.reasoning.label': '推理强度', 'field.bots.reasoning.help': '仅对这个机器人生效的推理强度；留空则继承全局设置。',
      'field.bots.maxTokens.label': '最大输出长度', 'field.bots.maxTokens.help': '仅对这个机器人生效的单次输出上限；留空则继承全局设置。',
      'field.bots.tts.enabled.label': '语音回复', 'field.bots.tts.enabled.help': '继承全局设置，或为这个机器人单独开启或关闭语音回复。',
      'field.bots.tts.mode.label': '语音模式', 'field.bots.tts.mode.help': '继承全局语音模式，或为这个机器人单独指定模式。',
      'field.bots.tts.model.label': '语音模型', 'field.bots.tts.model.help': '仅对这个机器人生效的语音模型；留空则继承全局设置。',
      'field.bots.tts.voiceDesign.label': '音色描述', 'field.bots.tts.voiceDesign.help': '仅对这个机器人生效的音色描述；留空则继承全局设置。',
      'field.bots.tts.voice.label': '预设音色', 'field.bots.tts.voice.help': '仅对这个机器人生效的预设音色；留空则继承全局设置。',
      'field.bots.tts.stylePrompt.label': '语音风格提示', 'field.bots.tts.stylePrompt.help': '仅对这个机器人生效的风格提示词；留空则继承全局设置。',
      'field.bots.tts.maxChars.label': '单条语音字符上限', 'field.bots.tts.maxChars.help': '仅对这个机器人生效的单条语音字符上限；留空则继承全局设置。',

      'option.reasoningEffort.inherit': '继承全局', 'option.reasoningEffort.off': '关闭',
      'option.reasoningEffort.low': '低', 'option.reasoningEffort.high': '高',
      'option.reasoningEffort.max': '最高', 'option.ttsMode.inherit': '继承全局',
      'option.ttsMode.clone': '声音克隆', 'option.ttsMode.design': '声音设计',
      'option.ttsMode.preset': '预设音色', 'option.ttsEnabled.inherit': '继承全局',
      'option.ttsEnabled.true': '开启', 'option.ttsEnabled.false': '关闭',
      'option.logLevel.debug': '调试', 'option.logLevel.info': '信息',
      'option.logLevel.warn': '警告', 'option.logLevel.error': '错误',
      'option.skills.inherit': '继承全局', 'option.botId.inherit': '继承默认',
      'option.skills.required': '请选择人设', 'option.skills.unavailable': '当前未安装',
      'option.botId.required': '请选择机器人', 'option.botId.unavailable': '当前未配置',
      'option.invalid': '无效值',

      'schedule.planTitle': '定时计划', 'schedule.enabled.label': '启用定时更新',
      'schedule.enabled.help': '开启后，按下方时间自动刷新所选群聊的角色卡。', 'schedule.time.label': '更新时间',
      'schedule.time.help': '按所选时区，在一天中的这个时间执行。', 'schedule.weekdays.label': '运行星期',
      'schedule.weekdays.help': '选择每周哪几天执行。', 'schedule.everyday': '每天',
      'schedule.workdays': '工作日', 'schedule.timezone.label': '时区',
      'schedule.timezone.help': '使用 IANA 时区名称，例如 Asia/Shanghai 或 Europe/Berlin。', 'schedule.timezone.placeholder': '例如 Asia/Shanghai',
      'schedule.lookback.label': '每次读取最近消息数', 'schedule.lookback.help': '每次刷新角色卡时读取的最近消息条数，范围 4–500，默认 80。',
      'schedule.nextRun': '下次执行', 'schedule.nextRunDisabled': '未开启',
      'schedule.nextRunAfterSave': '保存后计算', 'schedule.nextRunNotComputed': '尚未计算',
      'schedule.nextRunRecalc': '保存后会按最新设置重新计算。', 'schedule.missedHint': 'DSH 关闭期间错过的执行，会在下次启动后补执行一次。',
      'schedule.targetsTitle': '生效的群聊', 'schedule.targetsHelp': '只刷新勾选的群聊，未勾选的群聊不会收到角色卡更新。',
      'schedule.targetsError': '无法读取可选的群聊列表：', 'schedule.targetsEmpty': '当前没有可选的群聊。',
      'schedule.targetsBotEmpty': '这个机器人当前没有可选的群聊。', 'schedule.targetsStaleBadge': '已保存，当前列表未找到',
      'schedule.targetsStaleHelp': '这些群聊仍在已保存的目标中，取消勾选即可移除。', 'schedule.targetsUnnamed': '未命名群聊',
      'schedule.botDisabled': '已停用', 'schedule.botUnavailable': '暂不可用',
      'schedule.target.kind.group': '群聊', 'schedule.target.kind.private': '私聊',
      'schedule.target.kind.channel': '频道', 'schedule.target.kind.unknown': '会话',
      'schedule.messagesCount': '{count} 条消息', 'schedule.lastActive': '最近活跃：{time}',
      'schedule.noActivity': '暂无活跃记录', 'schedule.clean': '没有未保存的更改',
      'schedule.dirty': '有未保存的更改', 'schedule.invalid': '有 {count} 项需要修正后才能保存。',
      'schedule.saveFailed': '保存失败：', 'schedule.saved': '定时设置已保存。',
      'schedule.saving': '正在保存定时设置…', 'schedule.runDirtyHint': '请先保存定时设置，再立即刷新。',
      'schedule.runNoSavedTargets': '已保存的定时设置没有目标群聊，无法立即刷新。', 'schedule.runFailed': '刷新启动失败：',
      'schedule.runStarted': '已开始刷新已保存的目标群聊。', 'schedule.runTitle': '立即刷新',
      'schedule.runHelp': '使用已保存的定时目标和读取条数立即刷新一次，不会改变下次执行时间。', 'schedule.runningTitle': '正在刷新角色卡',
      'schedule.runningProgress': '已完成 {completed}/{total} 个群聊', 'schedule.runningCurrent': '正在处理：{title}',
      'schedule.runningStarted': '开始时间：{time}', 'schedule.runningNote': '刷新在后台进行，页面会自动更新进度。',
      'schedule.lastRunTitle': '最近一次运行', 'schedule.noLastRun': '还没有运行记录。',
      'schedule.runEmpty': '本次运行没有目标结果。', 'schedule.lastRunTrigger': '触发方式',
      'schedule.lastRunStarted': '开始时间', 'schedule.lastRunDuration': '耗时',
      'schedule.lastRunResult': '结果', 'schedule.healthWarning': 'lilith-bot 健康检查异常，定时刷新可能无法成功：',
      'schedule.memoryWarning': '定时刷新需要开启记忆功能，但当前配置已关闭。请在“常规配置 → 记忆”中开启并保存。',
      'run.trigger.scheduled': '定时触发', 'run.trigger.manual': '手动触发',
      'run.trigger.unknown': '未知触发', 'run.status.updated': '已更新',
      'run.status.skipped': '已跳过', 'run.status.error': '失败',
      'run.status.unknown': '未识别', 'run.overall.ok': '成功',
      'run.overall.fail': '失败',
    };

    const EN = {
      'panel.title': 'Lilith Console', 'panel.subtitle': 'Manage everyday lilith-bot settings and scheduled character-card refreshes.',
      'panel.tabsLabel': 'Console pages', 'tab.config': 'General',
      'tab.schedule': 'Scheduled card refresh', 'action.refresh': 'Refresh',
      'action.refreshing': 'Refreshing…', 'action.retry': 'Retry',
      'action.cancel': 'Cancel', 'action.reset': 'Reset',
      'action.saveConfig': 'Save and apply', 'action.confirmConfig': 'Save and restart',
      'action.saveSchedule': 'Save schedule', 'action.runNow': 'Refresh selected chats now',
      'action.runStarting': 'Starting…', 'action.selectAll': 'Select all',
      'action.clear': 'Clear', 'action.discardRefresh': 'Discard and refresh',
      'action.selectAllFor': 'Select all chats for {name}', 'action.clearFor': 'Clear all chats for {name}',
      'loading.state': 'Loading configuration and status…', 'load.failedTitle': 'Could not load',
      'date.locale': 'en-US', 'date.unknown': 'Unknown time',
      'duration.ms': '{value} ms', 'duration.sec': '{value} s', 'duration.unknown': '—',
      'duration.minSec': '{minutes} min {seconds} s', 'duration.hourMin': '{hours} h {minutes} min',
      'duration.dayHour': '{days} d {hours} h', 'weekday.1': 'Mon',
      'weekday.2': 'Tue', 'weekday.3': 'Wed',
      'weekday.4': 'Thu', 'weekday.5': 'Fri',
      'weekday.6': 'Sat', 'weekday.7': 'Sun',

      'error.network': 'Could not reach DSH (network request failed).', 'error.httpStatus': 'Request failed (HTTP {status}).',
      'error.invalidResponse': 'The server returned an unexpected response.', 'error.unknown': 'An unexpected error occurred.',
      'error.refreshFailed': 'Refresh failed: ', 'error.pollFailed': 'Progress refresh failed: ',
      'error.revisionHint': 'The configuration changed in another session. Refresh before retrying.', 'error.scheduleHint': 'The schedule changed in another session. Refresh before retrying.',
      'error.runBusyHint': 'A refresh is already running. Wait for it to finish.', 'error.numberRequired': 'Enter a number.',
      'error.number': 'Enter a valid number.', 'error.integer': 'Enter a whole number.',
      'error.min': 'Must be at least {min}.', 'error.max': 'Must be at most {max}.',
      'error.step': 'Must be a multiple of {step}.', 'error.string': 'Enter text.',
      'error.boolean': 'Invalid switch value. Toggle it again.', 'error.maxLength': 'Use at most {max} characters.',
      'error.required': 'This field is required.', 'error.select': 'Choose a valid option.',
      'error.skillUnavailable': 'That persona skill is not installed. Choose another.', 'error.botUnavailable': 'That bot is not in the current configuration. Choose another.',
      'error.dragonBotRequired': 'Choose a bot to handle dragon images when dragon image generation is enabled.', 'error.scheduleTime': 'Enter a valid run time (HH:MM).',
      'error.scheduleWeekdays': 'Select at least one day.', 'error.scheduleTimezone': 'Enter a valid IANA time zone, such as Asia/Shanghai.',
      'error.scheduleLookback': 'Enter a whole number from 4 to 500.', 'error.scheduleNoTargets': 'Select at least one chat before enabling the scheduled refresh.',
      'refresh.confirmText': 'You have unsaved changes. Refreshing discards them. Discard your changes?',

      'status.title': 'Service status', 'status.healthOk': 'Healthy',
      'status.healthDown': 'Health check failed', 'status.version': 'Version',
      'status.uptime': 'Uptime', 'status.revision': 'Config revision',
      'status.error': 'Error', 'status.noBots': 'No bot status available.',
      'status.ready': 'Ready', 'status.notReady': 'Not ready',
      'status.history': 'History', 'status.inbox': 'Inbox',
      'status.running': 'Refreshing',

      'config.sectionsLabel': 'Configuration sections', 'config.clean': 'No unsaved changes',
      'config.dirty': 'Unsaved changes', 'config.invalid': '{count} fields need attention before saving.',
      'config.sectionErrors': 'This section has {count} fields needing attention', 'config.noFields': 'This section has no editable fields.',
      'config.noBots': 'No bots to configure.', 'config.noSections': 'No configuration sections are available.',
      'config.saved': 'Configuration saved and applied.', 'config.savedVersion': 'Configuration saved and applied. lilith-bot version: {version}.',
      'config.saveFailed': 'Save failed: ', 'config.saving': 'Validating and applying…',
      'config.restartConfirm': 'Saving and applying validates the configuration, restarts lilith-bot, and waits for it to become ready. The bot will be offline briefly. Continue?',
      'config.memoryOffWarning': 'Memory is currently disabled, so scheduled card refreshes cannot run. Enable it in the Memory section and save.',
      'bots.id': 'ID', 'bots.ttsSummary': 'Voice overrides (optional)',
      'bots.ttsHelp': 'Fill these in only when this bot should override the global voice settings.',

      'section.model': 'Model', 'section.model.desc': 'Chat model, reasoning effort, and context limits.',
      'section.bots': 'Bots', 'section.bots.desc': 'Persona, model, and voice overrides for each bot.',
      'section.chat': 'Group chat', 'section.chat.desc': 'Proactive interjections, history, commands, and Markdown.',
      'section.memory': 'Memory', 'section.memory.desc': 'Cadence, model, and capacity for automatic memory updates.',
      'section.style': 'Writing style', 'section.style.desc': 'Style checks, rewriting, and the default persona.',
      'section.output': 'Voice / delivery', 'section.output.desc': 'Text-to-speech, chunking, continuations, and fallback delivery.',
      'section.features': 'Extensions', 'section.features.desc': 'Stickers, kaomoji, image archive, anime lookup, dragon images, and log level.',

      'field.agent.model.label': 'Chat model', 'field.agent.model.help': 'Model identifier used for regular replies.',
      'field.agent.reasoningEffort.label': 'Reasoning effort', 'field.agent.reasoningEffort.help': 'How deeply the model reasons: Off is fastest, Max is deepest.',
      'field.agent.maxTokens.label': 'Max output tokens', 'field.agent.maxTokens.help': 'Maximum tokens generated in one reply.',
      'field.agent.maxSteps.label': 'Max tool steps', 'field.agent.maxSteps.help': 'Maximum number of tool-call steps in one reply.',
      'field.agent.maxToolResultChars.label': 'Tool result character limit', 'field.agent.maxToolResultChars.help': 'Maximum characters of each tool result passed back to the model.',
      'field.agent.qualityRetry.label': 'Quality retries', 'field.agent.qualityRetry.help': 'How many times to regenerate a reply that comes back clearly garbled.',
      'field.agent.fallbackReply.label': 'Fallback reply', 'field.agent.fallbackReply.help': 'Reply used when a turn fails before anything has been sent. May be blank.',
      'field.agent.contextWindow.label': 'Context window', 'field.agent.contextWindow.help': 'Context size in tokens available to the model; match it to what the model supports.',
      'field.agent.injectVision.label': 'Inject images into model input', 'field.agent.injectVision.help': 'When on, incoming images and view_image results are injected into the next model turn.',

      'field.ambient.enabled.label': 'Proactive group interjections', 'field.ambient.enabled.help': 'When on, the model also decides whether to join group messages that do not mention the bot.',
      'field.ambient.channels.label': 'Apply to channels too', 'field.ambient.channels.help': 'Route all channel messages through the proactive interjection logic as well.',
      'field.ambient.batchMs.label': 'Batch window (ms)', 'field.ambient.batchMs.help': 'Wait briefly to batch consecutive messages before asking the model, in milliseconds.',
      'field.ambient.minIntervalMs.label': 'Minimum interval between proactive turns (ms)', 'field.ambient.minIntervalMs.help': 'Shortest gap between two proactive interjection turns, in milliseconds.',
      'field.ambient.maxPerMinute.label': 'Messages per minute', 'field.ambient.maxPerMinute.help': 'Maximum proactive messages the bot may send per minute.',
      'field.ambient.maxMessages.label': 'Messages per proactive turn', 'field.ambient.maxMessages.help': 'Maximum messages passed to the model in one proactive turn; the rest still go into history.',
      'field.ambient.dropOnLimit.label': 'Drop when rate-limited', 'field.ambient.dropOnLimit.help': 'Drop messages over the rate limit. When off, they wait until the rate-limit window resets.',
      'field.history.maxMessages.label': 'Recent messages read', 'field.history.maxMessages.help': 'Maximum recent messages read before building the context.',
      'field.history.injectMaxChars.label': 'History injection limit', 'field.history.injectMaxChars.help': 'Character budget for history injected into the model, newest first; oversized messages are skipped.',
      'field.commands.enabled.label': 'Enable chat commands', 'field.commands.enabled.help': 'Recognize and run commands in chat.',
      'field.markdown.enabled.label': 'Send Markdown messages', 'field.markdown.enabled.help': 'Send replies with clear Markdown syntax as Markdown messages. Fall back to plain text if the platform rejects them.',
      'field.markdown.images.label': 'Show Markdown images', 'field.markdown.images.help': 'Allow images in Markdown replies.',
      'field.rest.enabled.label': 'Enable rest mode', 'field.rest.enabled.help': 'Allow commands such as #rest and #resume, which make the bot record messages without replying.',

      'field.memory.enabled.label': 'Enable memory', 'field.memory.enabled.help': 'Master switch. When off, memory cards are not read or updated, and scheduled card refreshes cannot run.',
      'field.memory.autoUpdate.label': 'Automatic memory updates', 'field.memory.autoUpdate.help': 'Automatically revise memory in the background after the configured number of turns.',
      'field.memory.updateEveryTurns.label': 'Update interval (turns)', 'field.memory.updateEveryTurns.help': 'Trigger an automatic update every this many conversation turns.',
      'field.memory.updateRecentMessages.label': 'Messages read per update', 'field.memory.updateRecentMessages.help': 'How many recent messages are read for each memory update.',
      'field.memory.updateReasoningEffort.label': 'Update reasoning effort', 'field.memory.updateReasoningEffort.help': 'Reasoning depth for memory updates: Off is fastest, Max is deepest.',
      'field.memory.updateModel.label': 'Update model', 'field.memory.updateModel.help': 'Model identifier used for memory updates. Leave blank to use the model configured for each bot.',
      'field.memory.updateMaxTokens.label': 'Update output tokens', 'field.memory.updateMaxTokens.help': 'Maximum tokens generated for one memory update.',
      'field.memory.updateTimeoutMs.label': 'Update timeout (ms)', 'field.memory.updateTimeoutMs.help': 'Maximum wait for one memory update, in milliseconds.',
      'field.memory.budgetChars.label': 'Memory injection limit', 'field.memory.budgetChars.help': 'Maximum total characters of memory cards injected into the conversation context.',
      'field.memory.chatCardChars.label': 'Chat card limit', 'field.memory.chatCardChars.help': 'Maximum characters kept in each group-chat memory card.',
      'field.memory.userCardChars.label': 'User card limit', 'field.memory.userCardChars.help': 'Maximum characters kept in each user memory card.',
      'field.memory.maxCards.label': 'Maximum memory cards', 'field.memory.maxCards.help': 'Maximum number of memory cards kept.',
      'field.memory.searchLimit.label': 'Search results', 'field.memory.searchLimit.help': 'Maximum entries returned per memory query.',

      'field.style.enabled.label': 'Enable style checks', 'field.style.enabled.help': 'Master switch for style checking and rewriting.',
      'field.style.lint.label': 'Style check', 'field.style.lint.help': 'Check replies against the style rules before sending, with limited cleanup of formulaic openers.',
      'field.style.rewrite.label': 'Automatic rewriting', 'field.style.rewrite.help': 'Make one extra model call to rewrite a reply when the style check finds a serious issue.',
      'field.style.maxRewrite.label': 'Rewrite character limit', 'field.style.maxRewrite.help': 'Maximum characters processed during a rewrite.',
      'field.style.skipTools.label': 'Skip tool text', 'field.style.skipTools.help': 'Exclude tool calls and their results from style checks (kept for compatibility).',
      'field.persona.default.label': 'Default persona', 'field.persona.default.help': 'Persona skill used by bots that do not set their own.',
      'field.persona.maxChars.label': 'Persona character limit', 'field.persona.maxChars.help': 'Maximum characters loaded from a persona skill.',

      'field.tts.enabled.label': 'Enable voice replies', 'field.tts.enabled.help': 'When on, the bot can generate and send voice replies with the settings below.',
      'field.tts.mode.label': 'Voice mode', 'field.tts.mode.help': 'Voice clone uses reference audio, voice design creates a voice from a description, and preset voice uses an existing voice.',
      'field.tts.model.label': 'Voice model', 'field.tts.model.help': 'Model identifier for speech generation. Leave blank for the default for the selected mode.',
      'field.tts.voiceDesign.label': 'Voice description', 'field.tts.voiceDesign.help': 'Describe the desired voice in words. Used in voice design mode.',
      'field.tts.voice.label': 'Preset voice', 'field.tts.voice.help': 'Voice identifier used in preset voice mode.',
      'field.tts.stylePrompt.label': 'Voice style prompt', 'field.tts.stylePrompt.help': 'Optional prompt that guides tone, emotion, and pacing.',
      'field.tts.maxChars.label': 'Characters per voice message', 'field.tts.maxChars.help': 'Maximum text characters converted into one voice message.',
      'field.tts.timeoutMs.label': 'Voice timeout (ms)', 'field.tts.timeoutMs.help': 'Maximum wait for generating one voice message, in milliseconds.',
      'field.outbound.textChunkChars.label': 'Text chunk size', 'field.outbound.textChunkChars.help': 'Maximum characters in each plain-text message chunk.',
      'field.outbound.markdownChunkChars.label': 'Markdown chunk size', 'field.outbound.markdownChunkChars.help': 'Maximum characters in each Markdown message chunk.',
      'field.outbound.maxChunks.label': 'Maximum chunks', 'field.outbound.maxChunks.help': 'Maximum number of messages one reply may be split into.',
      'field.outbound.pendingContinue.label': 'Hold continuation', 'field.outbound.pendingContinue.help': 'Content beyond the chunk limit is held and sent when the user replies "continue".',
      'field.outbound.activeFallback.label': 'Fall back to proactive send', 'field.outbound.activeFallback.help': 'When a passive reply expires or its send quota runs out, send it as a proactive message instead.',
      'field.outbound.minSendIntervalMs.label': 'Minimum send interval (ms)', 'field.outbound.minSendIntervalMs.help': 'Minimum gap between two outgoing messages, in milliseconds.',

      'field.stickers.enabled.label': 'Enable group stickers', 'field.stickers.enabled.help': 'Allow images posted by group members to be collected as group stickers.',
      'field.stickers.minCount.label': 'Sticker threshold', 'field.stickers.minCount.help': 'How many times (or from how many people) an image must appear before it becomes a sticker.',
      'field.kaomoji.enabled.label': 'Enable kaomoji', 'field.kaomoji.enabled.help': 'Let the bot use its built-in kaomoji in replies.',
      'field.aigengtu.enabled.label': 'Enable sticker archive', 'field.aigengtu.enabled.help': 'Let the bot search and send images from the local aigengtu sticker archive. It stays unavailable if the archive is missing.',
      'field.bangumi.enabled.label': 'Enable anime lookup', 'field.bangumi.enabled.help': 'Register anime tools and commands for looking up characters, titles, and more.',
      'field.dragon.enabled.label': 'Enable dragon image generation', 'field.dragon.enabled.help': 'Let the designated bot generate and send dragon images. Requires the external runtime setup.',
      'field.dragon.botId.label': 'Dragon image bot', 'field.dragon.botId.help': 'Bot responsible for generating dragon images. Required when dragon image generation is on.',
      'field.logging.level.label': 'Log level', 'field.logging.level.help': 'How much the bot logs: Debug is most detailed; Error records errors only.',

      'field.bots.enabled.label': 'Enable this bot', 'field.bots.enabled.help': 'When off, this bot does not connect to the platform or answer messages.',
      'field.bots.persona.label': 'Persona', 'field.bots.persona.help': 'Character skill for this bot. Leave blank to use the default persona.',
      'field.bots.model.label': 'Chat model', 'field.bots.model.help': 'Model used only for this bot. Leave blank to use the global model.',
      'field.bots.reasoning.label': 'Reasoning effort', 'field.bots.reasoning.help': 'Reasoning effort for this bot only. Leave blank to inherit the global setting.',
      'field.bots.maxTokens.label': 'Max output tokens', 'field.bots.maxTokens.help': 'Output token limit for this bot only. Leave blank to inherit the global setting.',
      'field.bots.tts.enabled.label': 'Voice replies', 'field.bots.tts.enabled.help': 'Inherit the global setting, or turn voice replies on or off for this bot.',
      'field.bots.tts.mode.label': 'Voice mode', 'field.bots.tts.mode.help': 'Inherit the global voice mode, or choose one for this bot.',
      'field.bots.tts.model.label': 'Voice model', 'field.bots.tts.model.help': 'Voice model for this bot only. Leave blank to inherit the global setting.',
      'field.bots.tts.voiceDesign.label': 'Voice description', 'field.bots.tts.voiceDesign.help': 'Voice description for this bot only. Leave blank to inherit the global setting.',
      'field.bots.tts.voice.label': 'Preset voice', 'field.bots.tts.voice.help': 'Preset voice for this bot only. Leave blank to inherit the global setting.',
      'field.bots.tts.stylePrompt.label': 'Voice style prompt', 'field.bots.tts.stylePrompt.help': 'Voice style prompt for this bot only. Leave blank to inherit the global setting.',
      'field.bots.tts.maxChars.label': 'Characters per voice message', 'field.bots.tts.maxChars.help': 'Per-message character limit for this bot only. Leave blank to inherit the global setting.',

      'option.reasoningEffort.inherit': 'Inherit global', 'option.reasoningEffort.off': 'Off',
      'option.reasoningEffort.low': 'Low', 'option.reasoningEffort.high': 'High',
      'option.reasoningEffort.max': 'Max', 'option.ttsMode.inherit': 'Inherit global',
      'option.ttsMode.clone': 'Voice clone', 'option.ttsMode.design': 'Voice design',
      'option.ttsMode.preset': 'Preset voice', 'option.ttsEnabled.inherit': 'Inherit global',
      'option.ttsEnabled.true': 'On', 'option.ttsEnabled.false': 'Off',
      'option.logLevel.debug': 'Debug', 'option.logLevel.info': 'Info',
      'option.logLevel.warn': 'Warning', 'option.logLevel.error': 'Error',
      'option.skills.inherit': 'Inherit global', 'option.botId.inherit': 'Inherit default',
      'option.skills.required': 'Select a persona', 'option.skills.unavailable': 'Not installed',
      'option.botId.required': 'Select a bot', 'option.botId.unavailable': 'Not configured',
      'option.invalid': 'Invalid value',

      'schedule.planTitle': 'Schedule', 'schedule.enabled.label': 'Enable scheduled refresh',
      'schedule.enabled.help': 'When on, character cards for the selected chats are refreshed automatically at the schedule below.', 'schedule.time.label': 'Run time',
      'schedule.time.help': 'Time of day to run, in the selected time zone.', 'schedule.weekdays.label': 'Days',
      'schedule.weekdays.help': 'Choose which days of the week to run.', 'schedule.everyday': 'Every day',
      'schedule.workdays': 'Weekdays', 'schedule.timezone.label': 'Time zone',
      'schedule.timezone.help': 'Use an IANA time zone name, such as Asia/Shanghai or Europe/Berlin.', 'schedule.timezone.placeholder': 'e.g. Asia/Shanghai',
      'schedule.lookback.label': 'Recent messages per refresh', 'schedule.lookback.help': 'Number of recent messages read for each refresh. Range 4–500, default 80.',
      'schedule.nextRun': 'Next run', 'schedule.nextRunDisabled': 'Not enabled',
      'schedule.nextRunAfterSave': 'Calculated after saving', 'schedule.nextRunNotComputed': 'Not calculated yet',
      'schedule.nextRunRecalc': 'Saving recalculates the next run from your changes.', 'schedule.missedHint': 'A run missed while DSH is offline is caught up once at the next start.',
      'schedule.targetsTitle': 'Target chats', 'schedule.targetsHelp': 'Only checked chats are refreshed. Unchecked chats receive no card updates.',
      'schedule.targetsError': 'Could not load the available chats: ', 'schedule.targetsEmpty': 'There are no chats available to select.',
      'schedule.targetsBotEmpty': 'This bot has no available chats.', 'schedule.targetsStaleBadge': 'Saved, missing from current list',
      'schedule.targetsStaleHelp': 'These chats are still saved as targets. Uncheck one to remove it.', 'schedule.targetsUnnamed': 'Unnamed chat',
      'schedule.botDisabled': 'Disabled', 'schedule.botUnavailable': 'Unavailable',
      'schedule.target.kind.group': 'Group', 'schedule.target.kind.private': 'Direct',
      'schedule.target.kind.channel': 'Channel', 'schedule.target.kind.unknown': 'Chat',
      'schedule.messagesCount': '{count} messages', 'schedule.lastActive': 'Last active: {time}',
      'schedule.noActivity': 'No activity yet', 'schedule.clean': 'No unsaved changes',
      'schedule.dirty': 'Unsaved changes', 'schedule.invalid': '{count} fields need attention before saving.',
      'schedule.saveFailed': 'Save failed: ', 'schedule.saved': 'Schedule saved.',
      'schedule.saving': 'Saving schedule…', 'schedule.runDirtyHint': 'Save the schedule before refreshing now.',
      'schedule.runNoSavedTargets': 'The saved schedule has no target chats, so it cannot be refreshed now.', 'schedule.runFailed': 'Could not start refresh: ',
      'schedule.runStarted': 'Started refreshing the saved target chats.', 'schedule.runTitle': 'Refresh now',
      'schedule.runHelp': 'Refresh once using the saved targets and message count. The next scheduled run stays unchanged.', 'schedule.runningTitle': 'Refreshing character cards',
      'schedule.runningProgress': '{completed} of {total} chats completed', 'schedule.runningCurrent': 'Current chat: {title}',
      'schedule.runningStarted': 'Started: {time}', 'schedule.runningNote': 'The refresh runs in the background. Progress updates automatically.',
      'schedule.lastRunTitle': 'Last run', 'schedule.noLastRun': 'No runs yet.',
      'schedule.runEmpty': 'This run has no target results.', 'schedule.lastRunTrigger': 'Trigger',
      'schedule.lastRunStarted': 'Started', 'schedule.lastRunDuration': 'Duration',
      'schedule.lastRunResult': 'Result', 'schedule.healthWarning': 'lilith-bot health check is failing; scheduled refreshes may not succeed: ',
      'schedule.memoryWarning': 'Scheduled refreshes require memory, but it is disabled in the current configuration. Turn it on under General → Memory and save.',
      'run.trigger.scheduled': 'Scheduled', 'run.trigger.manual': 'Manual',
      'run.trigger.unknown': 'Unknown trigger', 'run.status.updated': 'Updated',
      'run.status.skipped': 'Skipped', 'run.status.error': 'Failed',
      'run.status.unknown': 'Unknown', 'run.overall.ok': 'Succeeded',
      'run.overall.fail': 'Failed',
    };

    const API_BASE = '/api/lilith-console';
    let instanceCounter = 0;

    const cloneJson = (value) => JSON.parse(JSON.stringify(value));
    const isBotsSection = (section) => !!section && (section.kind === 'bots' || section.id === 'bots');
    const ttsStorageKey = (fieldKey) => (fieldKey.indexOf('tts.') === 0 ? fieldKey.slice(4) : fieldKey);
    const readTtsField = (tts, fieldKey) => (tts && typeof tts === 'object' ? tts[ttsStorageKey(fieldKey)] : undefined);

    function normalizeTargets(targets) {
      return (Array.isArray(targets) ? targets : [])
        .filter((target) => target && typeof target === 'object')
        .map((target) => ({
          botId: target.botId,
          convKey: target.convKey,
          title: typeof target.title === 'string' ? target.title : '',
          kind: typeof target.kind === 'string' ? target.kind : '',
        }));
    }

    function compareTargets(a, b) {
      const ka = String(a.botId) + '\u0000' + String(a.convKey);
      const kb = String(b.botId) + '\u0000' + String(b.convKey);
      return ka < kb ? -1 : ka > kb ? 1 : 0;
    }

    function editableSchedule(source) {
      const s = source && typeof source === 'object' ? source : {};
      return {
        enabled: s.enabled === true,
        time: typeof s.time === 'string' ? s.time : '',
        weekdays: Array.isArray(s.weekdays)
          ? s.weekdays.filter((day) => Number.isInteger(day)).slice().sort((a, b) => a - b)
          : [],
        timezone: typeof s.timezone === 'string' ? s.timezone : '',
        lookbackMessages: s.lookbackMessages === undefined ? '' : s.lookbackMessages,
        targets: normalizeTargets(s.targets),
      };
    }

    function scheduleObject(schedule) {
      const d = editableSchedule(schedule);
      return {
        enabled: d.enabled,
        time: d.time,
        weekdays: d.weekdays.slice().sort((a, b) => a - b),
        timezone: d.timezone,
        lookbackMessages: d.lookbackMessages,
        targets: d.targets.slice().sort(compareTargets),
      };
    }

    const scheduleComparable = (schedule) => JSON.stringify(scheduleObject(schedule));
    const buildSchedulePayload = (draft) => scheduleObject(draft);

    function isConfigDirty(model) {
      return !!(model.configBase && model.configDraft)
        && JSON.stringify(model.configDraft) !== JSON.stringify(model.configBase);
    }

    function isScheduleDirty(model) {
      return !!(model.scheduleBase && model.scheduleDraft)
        && scheduleComparable(model.scheduleDraft) !== scheduleComparable(model.scheduleBase);
    }

    const initialModel = {
      loaded: false, data: null, configBase: null, configDraft: null, scheduleBase: null, scheduleDraft: null,
    };

    function adoptSnapshot(model, snapshot, configMode, scheduleMode) {
      const next = Object.assign({}, model, { loaded: true, data: snapshot });
      const configClean = !isConfigDirty(model);
      const configChanged = !model.configBase || snapshot.config.revision !== model.configBase.revision;
      if (configMode === 'adopt' || !model.configBase
        || (configMode === 'ifClean' && configClean)
        || (configMode === 'ifChanged' && configClean && configChanged)) {
        next.configBase = cloneJson(snapshot.config);
        next.configDraft = cloneJson(snapshot.config);
      }
      const scheduleClean = !isScheduleDirty(model);
      if (scheduleMode === 'adopt' || !model.scheduleBase || (scheduleMode === 'ifClean' && scheduleClean)) {
        next.scheduleBase = cloneJson(snapshot.schedule);
        next.scheduleDraft = editableSchedule(snapshot.schedule);
      }
      return next;
    }

    function modelReducer(model, action) {
      switch (action.type) {
        case 'adoptAll': return adoptSnapshot(model, action.state, 'adopt', 'adopt');
        case 'poll': return adoptSnapshot(model, action.state, 'ifChanged', 'ifClean');
        case 'configSaved': return adoptSnapshot(model, action.state, 'adopt', 'ifClean');
        case 'scheduleState': return adoptSnapshot(model, action.state, 'ifChanged', 'adopt');
        case 'configDraft': return Object.assign({}, model, { configDraft: action.draft });
        case 'configReset': return Object.assign({}, model, { configDraft: cloneJson(model.configBase) });
        case 'scheduleDraft': return Object.assign({}, model, { scheduleDraft: action.draft });
        case 'scheduleReset': return Object.assign({}, model, { scheduleDraft: editableSchedule(model.scheduleBase) });
        default: return model;
      }
    }

    function validateFieldValue(field, value, tr, context) {
      if (!field || typeof field !== 'object') return null;
      const type = field.type;
      if (type === 'boolean') {
        return typeof value === 'boolean' ? null : tr('error.boolean');
      }
      if (type === 'number') {
        const empty = value === null || value === undefined || value === '';
        if (empty) return field.optional ? null : tr('error.numberRequired');
        if (typeof value !== 'number' || !Number.isFinite(value)) return tr('error.number');
        if (!Number.isInteger(value)) return tr('error.integer');
        if (typeof field.min === 'number' && value < field.min) return tr('error.min').replace('{min}', String(field.min));
        if (typeof field.max === 'number' && value > field.max) return tr('error.max').replace('{max}', String(field.max));
        if (field.step !== undefined && field.step !== null && Number(field.step) > 0) {
          const base = typeof field.min === 'number' ? field.min : 0;
          const ratio = (value - base) / Number(field.step);
          if (Math.abs(ratio - Math.round(ratio)) > 1e-9) return tr('error.step').replace('{step}', String(field.step));
        }
        return null;
      }
      if (type === 'string' || type === 'textarea') {
        if (typeof value !== 'string') return tr('error.string');
        const limit = typeof field.maxLength === 'number' ? field.maxLength : (type === 'string' ? 512 : 4000);
        if (value.length > limit) return tr('error.maxLength').replace('{max}', String(limit));
        if (field.required && value.trim() === '') return tr('error.required');
        return null;
      }
      if (type === 'select') {
        const options = Array.isArray(field.options) ? field.options : [];
        return typeof value === 'string' && options.some((option) => option && option.value === value)
          ? null : tr('error.select');
      }
      if (type === 'skills') {
        if (typeof value !== 'string') return tr('error.select');
        if (value === '') return field.required ? tr('error.required') : null;
        const skills = context && Array.isArray(context.skills) ? context.skills : [];
        return skills.includes(value) ? null : tr('error.skillUnavailable');
      }
      if (type === 'botId') {
        if (typeof value !== 'string') return tr('error.select');
        if (value === '') return field.required ? tr('error.required') : null;
        const ids = context && Array.isArray(context.botIds) ? context.botIds : [];
        return ids.includes(value) ? null : tr('error.botUnavailable');
      }
      return null;
    }

    function validateConfigDraft(draft, schema, skills, tr) {
      const errors = {};
      if (!draft || typeof draft !== 'object') return errors;
      const values = draft.values && typeof draft.values === 'object' ? draft.values : {};
      const bots = Array.isArray(draft.bots) ? draft.bots : [];
      const sections = schema && Array.isArray(schema.sections) ? schema.sections : [];
      const context = {
        skills: Array.isArray(skills) ? skills : [],
        botIds: bots.map((bot) => bot && bot.id).filter((id) => typeof id === 'string' && id !== ''),
      };
      let dragonEnabled = false;
      let dragonBot = false;
      for (const section of sections) {
        if (isBotsSection(section)) {
          const fields = Array.isArray(section.fields) ? section.fields : [];
          const ttsFields = Array.isArray(section.ttsFields) ? section.ttsFields : [];
          bots.forEach((rawBot, index) => {
            const bot = rawBot && typeof rawBot === 'object' ? rawBot : {};
            const id = String(bot.id != null ? bot.id : index);
            fields.concat(ttsFields).forEach((field) => {
              if (!field || typeof field.key !== 'string') return;
              const value = field.key.indexOf('tts.') === 0 && ttsFields.indexOf(field) >= 0
                ? readTtsField(bot.tts, field.key) : bot[field.key];
              const error = validateFieldValue(field, value, tr, context);
              if (error) errors['bots.' + id + '.' + field.key] = error;
            });
          });
        } else {
          const fields = Array.isArray(section.fields) ? section.fields : [];
          fields.forEach((field) => {
            if (!field || typeof field.key !== 'string') return;
            if (field.key === 'dragon.enabled') dragonEnabled = true;
            if (field.key === 'dragon.botId') dragonBot = true;
            const error = validateFieldValue(field, values[field.key], tr, context);
            if (error) errors['values.' + field.key] = error;
          });
        }
      }
      if (dragonEnabled && dragonBot && values['dragon.enabled'] === true) {
        const botId = values['dragon.botId'];
        if ((botId === '' || botId === null || botId === undefined) && !errors['values.dragon.botId']) {
          errors['values.dragon.botId'] = tr('error.dragonBotRequired');
        }
      }
      return errors;
    }

    function isValidTimeZone(value) {
      if (typeof value !== 'string' || value === '' || value !== value.trim()) return false;
      try {
        new Intl.DateTimeFormat('en-US', { timeZone: value });
        return true;
      } catch (_error) {
        return false;
      }
    }

    function validateScheduleDraft(draft, tr) {
      const errors = {};
      if (!draft || typeof draft !== 'object') return errors;
      if (typeof draft.time !== 'string' || !/^([01]\d|2[0-3]):[0-5]\d$/.test(draft.time)) errors.time = tr('error.scheduleTime');
      const days = Array.isArray(draft.weekdays) ? draft.weekdays : [];
      if (days.length === 0 || days.some((day) => !Number.isInteger(day) || day < 1 || day > 7)) {
        errors.weekdays = tr('error.scheduleWeekdays');
      }
      if (!isValidTimeZone(draft.timezone)) errors.timezone = tr('error.scheduleTimezone');
      const lookback = draft.lookbackMessages;
      if (typeof lookback !== 'number' || !Number.isFinite(lookback) || !Number.isInteger(lookback)
        || lookback < 4 || lookback > 500) {
        errors.lookbackMessages = tr('error.scheduleLookback');
      }
      const targets = Array.isArray(draft.targets) ? draft.targets : [];
      if (draft.enabled === true && targets.length === 0) errors.targets = tr('error.scheduleNoTargets');
      return errors;
    }

    function localeTag(tr) {
      const tag = tr('date.locale');
      return typeof tag === 'string' && /^[a-z]{2}(-[A-Za-z0-9]+)*$/.test(tag) ? tag : 'en-US';
    }

    function formatDateTime(iso, timeZone, tr, withWeekday) {
      if (typeof iso !== 'string' || iso === '') return tr('date.unknown');
      const date = new Date(iso);
      if (!Number.isFinite(date.getTime())) return tr('date.unknown');
      const tag = localeTag(tr);
      const options = {
        year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
      };
      if (withWeekday) options.weekday = 'short';
      if (isValidTimeZone(timeZone)) options.timeZone = timeZone;
      try {
        return new Intl.DateTimeFormat(tag, options).format(date);
      } catch (_error) {
        try {
          delete options.timeZone;
          return new Intl.DateTimeFormat(tag, options).format(date);
        } catch (_fallbackError) {
          return tr('date.unknown');
        }
      }
    }

    function formatDuration(ms, tr) {
      if (typeof ms !== 'number' || !Number.isFinite(ms) || ms < 0) return tr('duration.unknown');
      if (ms < 1000) return tr('duration.ms').replace('{value}', String(Math.round(ms)));
      if (ms < 60000) {
        const seconds = Math.round(ms / 100) / 10;
        if (seconds >= 60) return tr('duration.minSec').replace('{minutes}', '1').replace('{seconds}', '0');
        return tr('duration.sec').replace('{value}', seconds % 1 === 0 ? String(seconds) : seconds.toFixed(1));
      }
      const totalSeconds = Math.round(ms / 1000);
      const minutesTotal = Math.floor(totalSeconds / 60);
      const seconds = totalSeconds % 60;
      if (minutesTotal < 60) {
        return tr('duration.minSec').replace('{minutes}', String(minutesTotal)).replace('{seconds}', String(seconds));
      }
      const hoursTotal = Math.floor(minutesTotal / 60);
      const minutes = minutesTotal % 60;
      if (hoursTotal < 24) {
        return tr('duration.hourMin').replace('{hours}', String(hoursTotal)).replace('{minutes}', String(minutes));
      }
      return tr('duration.dayHour').replace('{days}', String(Math.floor(hoursTotal / 24))).replace('{hours}', String(hoursTotal % 24));
    }

    const errorMessage = (error, tr) => (error && typeof error.message === 'string' && error.message !== ''
      ? error.message : tr('error.unknown'));

    function apiErrorHint(code, tr) {
      if (code === 'revision_conflict') return tr('error.revisionHint');
      if (code === 'schedule_conflict') return tr('error.scheduleHint');
      if (code === 'run_busy') return tr('error.runBusyHint');
      return '';
    }

    function apiError(code, message, status) {
      const error = new Error(message);
      error.code = code;
      if (status !== undefined) error.status = status;
      return error;
    }

    async function requestState(tr, path, options) {
      const opts = options || {};
      const init = { method: opts.method || 'GET', credentials: 'same-origin', signal: opts.signal };
      if (opts.body !== undefined) {
        init.headers = { 'Content-Type': 'application/json' };
        init.body = JSON.stringify(opts.body);
      }
      let response;
      try {
        response = await fetch(API_BASE + path, init);
      } catch (error) {
        if (error && error.name === 'AbortError') throw error;
        throw apiError('network_error', tr('error.network'));
      }
      let payload = null;
      try {
        payload = await response.json();
      } catch (error) {
        if (error && error.name === 'AbortError') throw error;
        payload = null;
      }
      if (!response.ok) {
        const info = payload && payload.error && typeof payload.error === 'object' ? payload.error : null;
        const message = info && typeof info.message === 'string' && info.message !== ''
          ? info.message : tr('error.httpStatus').replace('{status}', String(response.status));
        const code = info && typeof info.code === 'string' && info.code !== '' ? info.code : 'http_' + response.status;
        throw apiError(code, message, response.status);
      }
      const state = path === '/state' ? payload : (payload && payload.state);
      if (!state || typeof state !== 'object' || !state.config || !state.schedule || !state.schema) {
        throw apiError('invalid_response', tr('error.invalidResponse'));
      }
      return state;
    }

    const CSS = `
      .lc-root { height: 100%; overflow-y: auto; overflow-x: hidden; background: var(--dsw-alias-bg-base, transparent); color: var(--dsw-alias-label-primary, inherit); font-size: 13px; line-height: 1.5; }
      .lc-root *, .lc-root *::before, .lc-root *::after { box-sizing: border-box; }
      .lc-shell { display: flex; flex-direction: column; width: 100%; max-width: 984px; min-height: 100%; margin: 0 auto; padding: calc(var(--dsh-frame-top-clearance, 0px) + 24px) 24px 0; }
      .lc-header { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 12px 16px; }
      .lc-heading { flex: 1 1 320px; min-width: 0; }
      .lc-title { margin: 0; font-size: 22px; line-height: 1.25; font-weight: 650; letter-spacing: -0.01em; color: var(--dsw-alias-label-primary, inherit); }
      .lc-subtitle { margin: 6px 0 0; max-width: 72ch; font-size: 13px; color: var(--dsw-alias-label-secondary, inherit); }
      .lc-header-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
      .lc-tabs { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 18px; border-bottom: 1px solid var(--dsw-alias-border-l1, currentColor); }
      .lc-tab { appearance: none; margin-bottom: -1px; padding: 8px 11px 9px; border: 0; border-bottom: 2px solid transparent; border-radius: 8px 8px 0 0; background: transparent; color: var(--dsw-alias-label-secondary, inherit); font: inherit; font-weight: 600; cursor: pointer; }
      .lc-tab:hover:not(:disabled) { background: var(--dsw-alias-bg-layer-1, transparent); color: var(--dsw-alias-label-primary, inherit); }
      .lc-tab[aria-selected="true"] { border-bottom-color: var(--dsw-alias-brand-primary, currentColor); color: var(--dsw-alias-label-primary, inherit); }
      .lc-tab:disabled { opacity: 0.5; cursor: not-allowed; }
      .lc-body { flex: 1 0 auto; min-width: 0; padding: 14px 0 10px; }
      .lc-root button:focus-visible, .lc-root input:focus-visible, .lc-root select:focus-visible, .lc-root textarea:focus-visible, .lc-root summary:focus-visible { outline: 2px solid var(--dsw-alias-brand-primary, currentColor); outline-offset: 2px; }
      .lc-btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; min-height: 32px; padding: 6px 12px; border: 1px solid var(--dsw-alias-border-l2, currentColor); border-radius: 8px; background: var(--dsw-alias-bg-layer-2, transparent); color: var(--dsw-alias-label-primary, inherit); font: inherit; font-size: 13px; font-weight: 550; line-height: 1.3; text-decoration: none; cursor: pointer; transition: background-color 120ms ease, border-color 120ms ease, opacity 120ms ease; }
      .lc-btn:hover:not(:disabled) { border-color: var(--dsw-alias-label-secondary, currentColor); background: var(--dsw-alias-bg-overlay, var(--dsw-alias-bg-layer-2, transparent)); }
      .lc-btn:active:not(:disabled) { opacity: 0.8; }
      .lc-btn:disabled { opacity: 0.5; cursor: not-allowed; }
      .lc-btn-primary { border-color: var(--dsw-alias-label-primary, currentColor); background: var(--dsw-alias-label-primary, currentColor); color: var(--dsw-alias-bg-base, var(--dsw-alias-bg-layer-1, transparent)); }
      .lc-btn-primary:hover:not(:disabled) { border-color: var(--dsw-alias-label-primary, currentColor); background: var(--dsw-alias-label-primary, currentColor); opacity: 0.88; }
      .lc-btn-danger { border-color: var(--dsw-alias-state-error-primary, currentColor); background: transparent; color: var(--dsw-alias-state-error-primary, inherit); }
      .lc-btn-danger:hover:not(:disabled) { border-color: var(--dsw-alias-state-error-primary, currentColor); background: var(--dsw-alias-bg-overlay, var(--dsw-alias-bg-layer-2, transparent)); color: var(--dsw-alias-state-error-primary, inherit); }
      .lc-btn-sm { min-height: 26px; padding: 3px 8px; border-radius: 7px; font-size: 12px; }
      .lc-card { min-width: 0; padding: 16px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 12px; background: var(--dsw-alias-bg-layer-1, transparent); }
      .lc-card + .lc-card { margin-top: 12px; }
      .lc-card-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 4px 12px; margin-bottom: 12px; }
      .lc-card-title { margin: 0; font-size: 14px; font-weight: 650; color: var(--dsw-alias-label-primary, inherit); }
      .lc-card-desc { flex: 1 1 100%; margin: 0; font-size: 12px; color: var(--dsw-alias-label-secondary, inherit); }
      .lc-empty { margin: 0; padding: 6px 0; font-size: 12.5px; color: var(--dsw-alias-label-secondary, inherit); }
      .lc-code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 11.5px; color: var(--dsw-alias-label-primary, inherit); overflow-wrap: anywhere; }
      .lc-fields { display: flex; flex-direction: column; gap: 14px; min-width: 0; }
      .lc-field { display: flex; flex-direction: column; gap: 5px; min-width: 0; }
      .lc-field-bool { flex-direction: row; align-items: flex-start; justify-content: space-between; gap: 16px; }
      .lc-field-text { display: flex; flex: 1 1 auto; flex-direction: column; gap: 2px; min-width: 0; }
      .lc-label { font-size: 13px; font-weight: 550; color: var(--dsw-alias-label-primary, inherit); overflow-wrap: anywhere; }
      .lc-help { margin: 0; font-size: 12px; line-height: 1.5; color: var(--dsw-alias-label-secondary, inherit); overflow-wrap: anywhere; }
      .lc-error { margin: 2px 0 0; font-size: 12px; line-height: 1.45; color: var(--dsw-alias-state-error-primary, inherit); overflow-wrap: anywhere; }
      .lc-input, .lc-select, .lc-textarea { width: 100%; max-width: 100%; min-width: 0; min-height: 32px; padding: 6px 9px; border: 1px solid var(--dsw-alias-border-l2, currentColor); border-radius: 8px; background: var(--dsw-alias-bg-base, transparent); color: var(--dsw-alias-label-primary, inherit); font: inherit; font-size: 13px; line-height: 1.4; }
      .lc-select { max-width: 420px; cursor: pointer; }
      .lc-input-number { max-width: 180px; }
      .lc-input-time { max-width: 160px; }
      .lc-input-timezone { max-width: 300px; }
      .lc-textarea { min-height: 84px; resize: vertical; line-height: 1.5; }
      .lc-input::placeholder, .lc-textarea::placeholder { color: var(--dsw-alias-label-secondary, inherit); opacity: 0.75; }
      .lc-input:hover:not(:disabled), .lc-select:hover:not(:disabled), .lc-textarea:hover:not(:disabled) { border-color: var(--dsw-alias-label-secondary, currentColor); }
      .lc-input:disabled, .lc-select:disabled, .lc-textarea:disabled { opacity: 0.55; background: var(--dsw-alias-bg-layer-1, transparent); cursor: not-allowed; }
      .lc-input[aria-invalid="true"], .lc-select[aria-invalid="true"], .lc-textarea[aria-invalid="true"] { border-color: var(--dsw-alias-state-error-primary, currentColor); }
      .lc-checkbox { flex: 0 0 auto; width: 18px; height: 18px; margin: 1px 0 0; accent-color: var(--dsw-alias-brand-primary, currentColor); cursor: pointer; }
      .lc-switch { position: relative; flex: 0 0 auto; display: inline-flex; align-items: center; width: 40px; height: 24px; margin-top: 1px; padding: 0; border: 1px solid var(--dsw-alias-border-l2, currentColor); border-radius: 999px; background: var(--dsw-alias-bg-layer-2, transparent); cursor: pointer; transition: background-color 120ms ease, border-color 120ms ease; }
      .lc-switch:hover:not(:disabled) { border-color: var(--dsw-alias-label-secondary, currentColor); }
      .lc-switch[aria-checked="true"] { border-color: var(--dsw-alias-brand-primary, currentColor); background: var(--dsw-alias-brand-primary, currentColor); }
      .lc-switch:disabled { opacity: 0.5; cursor: not-allowed; }
      .lc-switch-thumb { position: absolute; top: 50%; left: 3px; width: 16px; height: 16px; border-radius: 50%; background: var(--dsw-alias-label-secondary, currentColor); transform: translateY(-50%); transition: left 120ms ease, background-color 120ms ease; }
      .lc-switch[aria-checked="true"] .lc-switch-thumb { left: 19px; background: var(--dsw-alias-bg-base, var(--dsw-alias-bg-layer-1, transparent)); }
      .lc-nav { display: flex; flex-wrap: wrap; gap: 6px; margin: 0 0 14px; }
      .lc-pill { appearance: none; display: inline-flex; align-items: center; gap: 6px; min-height: 28px; padding: 4px 11px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 999px; background: transparent; color: var(--dsw-alias-label-secondary, inherit); font: inherit; font-size: 12px; font-weight: 550; cursor: pointer; transition: background-color 120ms ease, border-color 120ms ease, color 120ms ease; }
      .lc-pill:hover:not(:disabled) { background: var(--dsw-alias-bg-layer-2, transparent); color: var(--dsw-alias-label-primary, inherit); }
      .lc-pill[aria-selected="true"], .lc-pill[aria-pressed="true"] { border-color: var(--dsw-alias-brand-primary, currentColor); background: var(--dsw-alias-bg-layer-2, transparent); color: var(--dsw-alias-label-primary, inherit); font-weight: 650; }
      .lc-pill:disabled { opacity: 0.5; cursor: not-allowed; }
      .lc-pill-count { display: inline-flex; align-items: center; justify-content: center; min-width: 16px; height: 16px; padding: 0 4px; border: 1px solid var(--dsw-alias-state-error-primary, currentColor); border-radius: 999px; color: var(--dsw-alias-state-error-primary, inherit); font-size: 10px; font-weight: 700; line-height: 1; }
      .lc-banner { display: flex; flex-wrap: wrap; gap: 4px 8px; min-width: 0; padding: 9px 12px; border: 1px solid var(--dsw-alias-border-l2, currentColor); border-radius: 10px; background: var(--dsw-alias-bg-layer-1, transparent); color: var(--dsw-alias-label-primary, inherit); font-size: 12.5px; line-height: 1.5; overflow-wrap: anywhere; }
      .lc-banner + .lc-banner { margin-top: 8px; }
      .lc-banner-body { flex: 1 1 100%; min-width: 0; }
      .lc-banner-hint { flex: 1 1 100%; min-width: 0; font-weight: 600; }
      .lc-banner-error { border-color: var(--dsw-alias-state-error-primary, currentColor); color: var(--dsw-alias-state-error-primary, inherit); }
      .lc-banner-warn { border-color: var(--dsw-alias-state-warn-primary, currentColor); color: var(--dsw-alias-state-warn-primary, inherit); }
      .lc-banner-success { border-color: var(--dsw-alias-state-success-primary, currentColor); color: var(--dsw-alias-state-success-primary, inherit); }
      .lc-banner-info { border-color: var(--dsw-alias-brand-primary, currentColor); }
      .lc-badge { display: inline-flex; align-items: center; gap: 5px; padding: 1px 7px; border: 1px solid var(--dsw-alias-border-l2, currentColor); border-radius: 999px; background: transparent; color: var(--dsw-alias-label-secondary, inherit); font-size: 11px; font-weight: 600; line-height: 1.5; white-space: nowrap; }
      .lc-badge-ok { border-color: var(--dsw-alias-state-success-primary, currentColor); color: var(--dsw-alias-state-success-primary, inherit); }
      .lc-badge-error { border-color: var(--dsw-alias-state-error-primary, currentColor); color: var(--dsw-alias-state-error-primary, inherit); }
      .lc-badge-warn { border-color: var(--dsw-alias-state-warn-primary, currentColor); color: var(--dsw-alias-state-warn-primary, inherit); }
      .lc-badge-info { border-color: var(--dsw-alias-brand-primary, currentColor); color: var(--dsw-alias-brand-primary, inherit); }
      .lc-badge-idle { border-color: var(--dsw-alias-state-idle-primary, currentColor); color: var(--dsw-alias-state-idle-primary, inherit); }
      .lc-spinner { flex: 0 0 auto; display: inline-block; width: 14px; height: 14px; border: 2px solid var(--dsw-alias-border-l2, currentColor); border-top-color: var(--dsw-alias-brand-primary, currentColor); border-radius: 50%; animation: lc-spin 800ms linear infinite; }
      @keyframes lc-spin { to { transform: rotate(360deg); } }
      .lc-summary { display: flex; flex-direction: column; gap: 8px; margin-bottom: 14px; padding: 12px 14px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 12px; background: var(--dsw-alias-bg-layer-1, transparent); }
      .lc-summary-row { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; min-width: 0; }
      .lc-summary-title { margin: 0; font-size: 12px; font-weight: 650; color: var(--dsw-alias-label-primary, inherit); }
      .lc-summary-item { min-width: 0; font-size: 12px; color: var(--dsw-alias-label-secondary, inherit); overflow-wrap: anywhere; }
      .lc-summary-item strong { color: var(--dsw-alias-label-primary, inherit); font-weight: 600; }
      .lc-summary-bots { display: flex; flex-wrap: wrap; gap: 6px 10px; min-width: 0; }
      .lc-summary-bot { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 4px 6px; min-width: 0; max-width: 100%; padding: 3px 8px; border-radius: 8px; background: var(--dsw-alias-bg-layer-2, transparent); font-size: 12px; }
      .lc-summary-error { margin: 0; font-size: 12px; line-height: 1.5; color: var(--dsw-alias-state-error-primary, inherit); overflow-wrap: anywhere; }
      .lc-sticky { position: sticky; bottom: 0; z-index: 10; display: flex; flex-direction: column; gap: 8px; margin-top: 14px; padding: 10px 12px 12px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-bottom: 0; border-radius: 12px 12px 0 0; background: var(--dsw-alias-bg-layer-1, transparent); }
      .lc-sticky.is-dirty { border-color: var(--dsw-alias-brand-primary, currentColor); }
      .lc-sticky-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 12px; }
      .lc-sticky-status { flex: 1 1 180px; min-width: 0; font-size: 12px; color: var(--dsw-alias-label-secondary, inherit); overflow-wrap: anywhere; }
      .lc-sticky-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
      .lc-confirm { display: flex; flex-direction: column; gap: 8px; padding: 9px 10px; border: 1px solid var(--dsw-alias-border-l2, currentColor); border-radius: 9px; background: var(--dsw-alias-bg-layer-2, transparent); font-size: 12.5px; }
      .lc-confirm-text { margin: 0; color: var(--dsw-alias-label-primary, inherit); overflow-wrap: anywhere; }
      .lc-confirm-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
      .lc-pending { display: inline-flex; align-items: center; gap: 8px; font-size: 12.5px; font-weight: 550; color: var(--dsw-alias-label-primary, inherit); }
      .lc-details { margin-top: 12px; padding-top: 10px; border-top: 1px solid var(--dsw-alias-border-l1, currentColor); }
      .lc-details-summary { display: flex; align-items: center; gap: 7px; padding: 2px 0; color: var(--dsw-alias-label-primary, inherit); font-size: 12.5px; font-weight: 600; cursor: pointer; list-style: none; }
      .lc-details-summary::-webkit-details-marker { display: none; }
      .lc-chevron { display: inline-block; font-size: 10px; color: var(--dsw-alias-label-secondary, inherit); transition: transform 120ms ease; }
      .lc-details[open] .lc-chevron { transform: rotate(90deg); }
      .lc-details-body { display: flex; flex-direction: column; gap: 10px; margin-top: 8px; }
      .lc-bot-list { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
      .lc-bot-card { min-width: 0; padding: 14px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 10px; background: var(--dsw-alias-bg-layer-2, transparent); }
      .lc-bot-head { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; margin-bottom: 12px; }
      .lc-bot-name { margin: 0; font-size: 14px; font-weight: 650; color: var(--dsw-alias-label-primary, inherit); overflow-wrap: anywhere; }
      .lc-bot-id { font-size: 11.5px; color: var(--dsw-alias-label-secondary, inherit); overflow-wrap: anywhere; }
      .lc-plan-grid { display: flex; flex-wrap: wrap; align-items: flex-start; gap: 14px 16px; margin-bottom: 14px; }
      .lc-plan-grid > .lc-field { flex: 1 1 210px; }
      .lc-field-group { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
      .lc-chip-row { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
      .lc-quick-btns { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-left: 2px; }
      .lc-nextrun { display: flex; flex-direction: column; gap: 4px; min-width: 0; padding: 10px 12px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 10px; background: var(--dsw-alias-bg-layer-2, transparent); }
      .lc-nextrun-label { font-size: 11.5px; font-weight: 600; color: var(--dsw-alias-label-secondary, inherit); }
      .lc-nextrun-value { font-size: 13px; font-weight: 600; color: var(--dsw-alias-label-primary, inherit); overflow-wrap: anywhere; }
      .lc-nextrun-note { color: var(--dsw-alias-label-secondary, inherit); }
      .lc-target-bots { display: flex; flex-direction: column; gap: 14px; min-width: 0; }
      .lc-target-bot { min-width: 0; }
      .lc-target-bot-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px 10px; margin-bottom: 8px; }
      .lc-target-bot-title { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; min-width: 0; }
      .lc-target-bot-name { font-size: 13px; font-weight: 650; color: var(--dsw-alias-label-primary, inherit); overflow-wrap: anywhere; }
      .lc-target-bot-id { font-size: 11.5px; color: var(--dsw-alias-label-secondary, inherit); overflow-wrap: anywhere; }
      .lc-target-list { display: flex; flex-direction: column; gap: 6px; margin: 0; padding: 0; list-style: none; }
      .lc-target-row { display: flex; align-items: flex-start; gap: 9px; min-width: 0; padding: 8px 10px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 9px; background: var(--dsw-alias-bg-layer-1, transparent); cursor: pointer; }
      .lc-target-row.is-selected { border-color: var(--dsw-alias-brand-primary, currentColor); background: var(--dsw-alias-bg-layer-2, transparent); }
      .lc-target-row.is-stale { border-style: dashed; }
      .lc-target-row.is-disabled { opacity: 0.55; cursor: not-allowed; }
      .lc-target-main { display: flex; flex: 1 1 auto; flex-direction: column; gap: 3px; min-width: 0; }
      .lc-target-title { font-size: 13px; font-weight: 550; color: var(--dsw-alias-label-primary, inherit); overflow-wrap: anywhere; }
      .lc-target-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; font-size: 11.5px; color: var(--dsw-alias-label-secondary, inherit); }
      .lc-target-stale-group { margin-top: 8px; }
      .lc-progress-card { display: flex; flex-direction: column; gap: 8px; margin-top: 12px; padding: 12px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 10px; background: var(--dsw-alias-bg-layer-2, transparent); font-size: 12.5px; }
      .lc-progress-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px 10px; }
      .lc-progress-title { display: flex; align-items: center; gap: 8px; font-weight: 650; color: var(--dsw-alias-label-primary, inherit); }
      .lc-progress { width: 100%; height: 8px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 999px; background: var(--dsw-alias-bg-layer-1, transparent); overflow: hidden; }
      .lc-progress-fill { height: 100%; border-radius: 999px; background: var(--dsw-alias-brand-primary, currentColor); transition: width 250ms ease; }
      .lc-run-meta { display: flex; flex-wrap: wrap; gap: 6px 16px; margin-bottom: 10px; font-size: 12px; color: var(--dsw-alias-label-secondary, inherit); }
      .lc-run-meta-item { min-width: 0; overflow-wrap: anywhere; }
      .lc-run-meta-item strong { color: var(--dsw-alias-label-primary, inherit); font-weight: 600; }
      .lc-run-list { display: flex; flex-direction: column; gap: 6px; margin: 0; padding: 0; list-style: none; }
      .lc-run-row { display: flex; flex-wrap: wrap; align-items: flex-start; gap: 6px 10px; min-width: 0; padding: 9px 10px; border: 1px solid var(--dsw-alias-border-l1, currentColor); border-radius: 9px; background: var(--dsw-alias-bg-layer-2, transparent); }
      .lc-run-main { display: flex; flex: 1 1 220px; flex-direction: column; gap: 3px; min-width: 0; }
      .lc-run-title { font-size: 12.5px; font-weight: 600; color: var(--dsw-alias-label-primary, inherit); overflow-wrap: anywhere; }
      .lc-run-detail { margin: 0; font-size: 12px; line-height: 1.5; color: var(--dsw-alias-label-secondary, inherit); white-space: pre-wrap; overflow-wrap: anywhere; }
      .lc-run-aside { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
      .lc-run-target-id { font-size: 11.5px; color: var(--dsw-alias-label-secondary, inherit); overflow-wrap: anywhere; }
      .lc-schedule-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 12px; }
      .lc-loading-card { display: flex; align-items: center; gap: 10px; min-height: 96px; color: var(--dsw-alias-label-secondary, inherit); }
      .lc-loading-card .lc-title { font-size: 16px; }
      .lc-shell > .lc-banner, .lc-shell > .lc-confirm { margin-top: 12px; }
      .lc-tabpanel > .lc-banner + .lc-card { margin-top: 12px; }
      @media (max-width: 700px) {
        .lc-shell { padding: calc(var(--dsh-frame-top-clearance, 0px) + 16px) 14px 0; }
        .lc-title { font-size: 20px; }
        .lc-card { padding: 13px; }
        .lc-bot-card { padding: 12px; }
        .lc-plan-grid > .lc-field { flex-basis: 100%; }
        .lc-sticky { padding: 10px 10px 12px; }
      }
      @media (max-width: 430px) {
        .lc-shell { padding-left: 12px; padding-right: 12px; }
        .lc-tabs { gap: 0; }
        .lc-tab { flex: 1 1 auto; padding: 8px 8px 9px; }
        .lc-header-actions { width: 100%; }
        .lc-sticky-actions { width: 100%; }
        .lc-sticky-actions .lc-btn { flex: 1 1 auto; }
        .lc-confirm-actions { width: 100%; }
        .lc-confirm-actions .lc-btn { flex: 1 1 auto; }
      }
      @media (prefers-reduced-motion: reduce) {
        .lc-spinner { animation: none; }
        .lc-btn, .lc-pill, .lc-tab, .lc-switch, .lc-switch-thumb, .lc-chevron, .lc-progress-fill { transition: none; }
      }
    `;

    const domKey = (text) => String(text).replace(/[^A-Za-z0-9_-]/g, '-');

    function ConsoleIcon(props) {
      const size = typeof props.size === 'number' && props.size > 0 ? props.size : 20;
      return h('svg', {
        width: size, height: size, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
        strokeWidth: props.active ? 2 : 1.8, strokeLinecap: 'round', strokeLinejoin: 'round',
        'aria-hidden': 'true', focusable: 'false', style: { display: 'block' },
      },
      h('rect', { x: 3.5, y: 4.5, width: 17, height: 15, rx: 3.2 }),
      h('path', { d: 'M7.5 9.5h9M7.5 14.5h5.5' }),
      h('circle', { cx: 16.8, cy: 14.5, r: 1.5 }));
    }

    const Spinner = () => h('span', { className: 'lc-spinner', 'aria-hidden': 'true' });

    function Banner(props) {
      const notice = props.notice;
      if (!notice) return null;
      const kind = notice.kind || 'info';
      return h('div', { className: 'lc-banner lc-banner-' + kind, role: kind === 'error' ? 'alert' : 'status' },
        h('span', { className: 'lc-banner-body' }, notice.message),
        notice.hint ? h('span', { className: 'lc-banner-hint' }, notice.hint) : null);
    }

    const Badge = (props) => h('span', { className: 'lc-badge lc-badge-' + (props.tone || 'idle') }, props.children);

    function SwitchControl(props) {
      return h('button', {
        type: 'button', id: props.id, role: 'switch', className: 'lc-switch',
        'aria-checked': props.checked === true, 'aria-labelledby': props.labelId,
        'aria-describedby': props.describedBy, disabled: !!props.disabled,
        onClick: () => props.onChange(props.checked !== true),
      }, h('span', { className: 'lc-switch-thumb', 'aria-hidden': 'true' }));
    }

    function buildFieldOptions(field, value, tr, skills, bots) {
      const type = field.type;
      const current = value === null || value === undefined ? '' : String(value);
      const options = [];
      if (type === 'select') {
        const list = Array.isArray(field.options) ? field.options : [];
        list.forEach((option) => {
          if (!option || typeof option.value !== 'string') return;
          options.push({ value: option.value, label: tr(option.labelKey || '') });
        });
        if (!options.some((option) => option.value === current)) {
          options.push({ value: current, label: (current === '' ? '' : current + ' ') + tr('option.invalid') });
        }
      } else if (type === 'skills') {
        const list = Array.isArray(skills) ? skills.filter((name) => typeof name === 'string') : [];
        if (field.optional) options.push({ value: '', label: tr('option.skills.inherit') });
        else if (field.required && current === '') options.push({ value: '', label: tr('option.skills.required') });
        list.forEach((name) => options.push({ value: name, label: name }));
        if (current !== '' && !list.includes(current)) {
          options.push({ value: current, label: current + ' · ' + tr('option.skills.unavailable') });
        }
      } else if (type === 'botId') {
        const list = Array.isArray(bots) ? bots.filter((bot) => bot && typeof bot.id === 'string' && bot.id !== '') : [];
        if (field.optional) options.push({ value: '', label: tr('option.botId.inherit') });
        else if (field.required && current === '') options.push({ value: '', label: tr('option.botId.required') });
        list.forEach((bot) => {
          const name = typeof bot.name === 'string' && bot.name.trim() !== '' ? bot.name : bot.id;
          options.push({ value: bot.id, label: name + ' (' + bot.id + ')' });
        });
        if (current !== '' && !list.some((bot) => bot.id === current)) {
          options.push({ value: current, label: current + ' · ' + tr('option.botId.unavailable') });
        }
      }
      return options;
    }

    function Field(props) {
      const { field, value, onChange, error, disabled, tr, id, labelKey, helpKey, skills, bots, inputClass, placeholder } = props;
      const type = field ? field.type : 'string';
      const labelId = id + '-label';
      const helpId = id + '-help';
      const errorId = id + '-error';
      const describedBy = helpId + (error ? ' ' + errorId : '');
      const label = tr(labelKey);
      const help = tr(helpKey);
      const boolean = type === 'boolean';
      let control = null;
      if (boolean) {
        control = h(SwitchControl, {
          id, checked: value === true, onChange, disabled, labelId, describedBy,
        });
      } else if (type === 'number') {
        const shown = value === null || value === undefined ? '' : String(value);
        control = h('input', {
          id, type: 'number', className: 'lc-input lc-input-number', value: shown,
          disabled: !!disabled, inputMode: 'numeric',
          min: typeof field.min === 'number' ? field.min : undefined,
          max: typeof field.max === 'number' ? field.max : undefined,
          step: field.step !== undefined && field.step !== null ? field.step : 1,
          'aria-describedby': describedBy, 'aria-invalid': error ? 'true' : undefined,
          'aria-required': field.optional ? undefined : true,
          onChange: (event) => {
            const raw = event.target.value;
            if (raw === '') { onChange(field.optional ? null : ''); return; }
            const parsed = Number(raw);
            onChange(Number.isFinite(parsed) ? parsed : raw);
          },
        });
      } else if (type === 'textarea') {
        control = h('textarea', {
          id, className: 'lc-input lc-textarea', rows: 3,
          value: value === null || value === undefined ? '' : String(value), disabled: !!disabled,
          maxLength: typeof field.maxLength === 'number' ? field.maxLength : undefined,
          'aria-describedby': describedBy, 'aria-invalid': error ? 'true' : undefined,
          'aria-required': field.required ? true : undefined,
          onChange: (event) => onChange(event.target.value),
        });
      } else if (type === 'select' || type === 'skills' || type === 'botId') {
        const options = buildFieldOptions(field, value, tr, skills, bots);
        const current = value === null || value === undefined ? '' : String(value);
        control = h('select', {
          id, className: 'lc-input lc-select', value: current, disabled: !!disabled,
          'aria-describedby': describedBy, 'aria-invalid': error ? 'true' : undefined,
          'aria-required': field.required ? true : undefined,
          onChange: (event) => onChange(event.target.value),
        }, options.map((option, index) => h('option', { key: option.value + ':' + index, value: option.value }, option.label)));
      } else if (type === 'time') {
        control = h('input', {
          id, type: 'time', step: 60, className: 'lc-input lc-input-time',
          value: value === null || value === undefined ? '' : String(value), disabled: !!disabled,
          'aria-describedby': describedBy, 'aria-invalid': error ? 'true' : undefined,
          'aria-required': field.required ? true : undefined,
          onChange: (event) => onChange(event.target.value),
        });
      } else {
        control = h('input', {
          id, type: 'text', className: 'lc-input' + (inputClass ? ' ' + inputClass : ''),
          value: value === null || value === undefined ? '' : String(value), disabled: !!disabled,
          maxLength: typeof field.maxLength === 'number' ? field.maxLength : undefined,
          placeholder: placeholder || undefined,
          'aria-describedby': describedBy, 'aria-invalid': error ? 'true' : undefined,
          'aria-required': field.required ? true : undefined,
          onChange: (event) => onChange(event.target.value),
        });
      }
      if (boolean) {
        return h('div', { className: 'lc-field lc-field-bool' },
          h('div', { className: 'lc-field-text' },
            h('label', { id: labelId, htmlFor: id, className: 'lc-label' }, label),
            h('p', { id: helpId, className: 'lc-help' }, help),
            error ? h('p', { id: errorId, className: 'lc-error' }, error) : null),
          control);
      }
      return h('div', { className: 'lc-field' },
        h('label', { id: labelId, htmlFor: id, className: 'lc-label' }, label),
        control,
        h('p', { id: helpId, className: 'lc-help' }, help),
        error ? h('p', { id: errorId, className: 'lc-error' }, error) : null);
    }

    function SectionNav(props) {
      const { sections, activeId, onSelect, errorCounts, tr, uid, disabled } = props;
      if (!Array.isArray(sections) || sections.length === 0) return null;
      const onKeyDown = (event, index) => {
        let next = null;
        if (event.key === 'ArrowRight' || event.key === 'ArrowDown') next = (index + 1) % sections.length;
        else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') next = (index - 1 + sections.length) % sections.length;
        else if (event.key === 'Home') next = 0;
        else if (event.key === 'End') next = sections.length - 1;
        if (next === null) return;
        event.preventDefault();
        const target = sections[next];
        onSelect(target.id);
        const element = document.getElementById(uid + '-section-' + domKey(target.id));
        if (element) element.focus();
      };
      return h('div', { className: 'lc-nav', role: 'tablist', 'aria-label': tr('config.sectionsLabel') },
        sections.map((section, index) => {
          const selected = section.id === activeId;
          const label = tr('section.' + section.id);
          const count = errorCounts && errorCounts[section.id] ? errorCounts[section.id] : 0;
          return h('button', {
            key: section.id, type: 'button', role: 'tab', id: uid + '-section-' + domKey(section.id),
            className: 'lc-pill', 'aria-selected': selected ? 'true' : 'false',
            'aria-controls': uid + '-section-panel', tabIndex: selected ? 0 : -1, disabled: !!disabled,
            'aria-label': count > 0 ? label + ' — ' + tr('config.sectionErrors').replace('{count}', String(count)) : undefined,
            onClick: () => onSelect(section.id), onKeyDown: (event) => onKeyDown(event, index),
          }, label, count > 0 ? h('span', { className: 'lc-pill-count', 'aria-hidden': 'true' }, String(count)) : null);
        }));
    }

    function BotsSection(props) {
      const { section, draft, errors, disabled, tr, uid, skills, onChangeField, onChangeTts } = props;
      const bots = draft && Array.isArray(draft.bots) ? draft.bots : [];
      if (bots.length === 0) return h('p', { className: 'lc-empty' }, tr('config.noBots'));
      const fields = Array.isArray(section.fields) ? section.fields : [];
      const ttsFields = Array.isArray(section.ttsFields) ? section.ttsFields : [];
      const renderField = (field, bot, botIndex, botId, isTts) => {
        const fieldDom = domKey(field.key);
        const id = uid + '-b' + botIndex + '-' + fieldDom;
        const error = errors['bots.' + botId + '.' + field.key];
        return h(Field, {
          key: field.key, id, field, tr,
          labelKey: 'field.bots.' + field.key + '.label', helpKey: 'field.bots.' + field.key + '.help',
          value: isTts ? readTtsField(bot.tts, field.key) : bot[field.key],
          onChange: (value) => (isTts ? onChangeTts(botIndex, field.key, value) : onChangeField(botIndex, field.key, value)),
          error, disabled, skills, bots,
        });
      };
      return h('div', { className: 'lc-bot-list' },
        bots.map((rawBot, botIndex) => {
          const bot = rawBot && typeof rawBot === 'object' ? rawBot : {};
          const botId = String(bot.id != null ? bot.id : botIndex);
          const name = typeof bot.name === 'string' && bot.name.trim() !== '' ? bot.name : botId;
          return h('article', { key: botId + ':' + botIndex, className: 'lc-bot-card' },
            h('header', { className: 'lc-bot-head' },
              h('h3', { className: 'lc-bot-name' }, name),
              h('span', { className: 'lc-bot-id' }, tr('bots.id') + ' ', h('code', { className: 'lc-code' }, botId))),
            h('div', { className: 'lc-fields' }, fields.map((field) => renderField(field, bot, botIndex, botId, false))),
            ttsFields.length > 0 ? h('details', { className: 'lc-details' },
              h('summary', { className: 'lc-details-summary' },
                h('span', { className: 'lc-chevron', 'aria-hidden': 'true' }, '▸'), tr('bots.ttsSummary')),
              h('div', { className: 'lc-details-body' },
                h('p', { className: 'lc-help' }, tr('bots.ttsHelp')),
                h('div', { className: 'lc-fields' }, ttsFields.map((field) => renderField(field, bot, botIndex, botId, true))))) : null);
        }));
    }

    function StatusSummary(props) {
      const { data, configBase, tr } = props;
      const health = data && data.health && typeof data.health === 'object' ? data.health : {};
      const ok = health.ok === true;
      const healthBots = health.bots && typeof health.bots === 'object' ? health.bots : null;
      const configured = configBase && Array.isArray(configBase.bots) ? configBase.bots : [];
      const ids = [];
      configured.forEach((bot) => {
        if (bot && typeof bot.id === 'string' && healthBots && Object.prototype.hasOwnProperty.call(healthBots, bot.id)
          && !ids.includes(bot.id)) ids.push(bot.id);
      });
      if (healthBots) Object.keys(healthBots).forEach((id) => { if (!ids.includes(id)) ids.push(id); });
      const entries = ids.map((id) => {
        const info = healthBots && healthBots[id] && typeof healthBots[id] === 'object' ? healthBots[id] : {};
        const meta = configured.find((bot) => bot && bot.id === id) || {};
        return { id, name: typeof meta.name === 'string' && meta.name.trim() !== '' ? meta.name : id, info };
      });
      const version = typeof health.version === 'string' && health.version !== '' ? health.version : '';
      const uptime = typeof health.uptimeSeconds === 'number' && Number.isFinite(health.uptimeSeconds)
        ? formatDuration(health.uptimeSeconds * 1000, tr) : '';
      const revision = configBase && configBase.revision !== undefined && configBase.revision !== null
        ? String(configBase.revision) : '';
      const running = data && data.schedule && data.schedule.running;
      return h('section', { className: 'lc-summary', 'aria-label': tr('status.title') },
        h('div', { className: 'lc-summary-row' },
          h('h2', { className: 'lc-summary-title' }, tr('status.title')),
          h(Badge, { tone: ok ? 'ok' : 'error' }, ok ? tr('status.healthOk') : tr('status.healthDown')),
          running ? h(Badge, { tone: 'info' }, tr('status.running')) : null,
          version ? h('span', { className: 'lc-summary-item' }, tr('status.version') + ' ', h('code', { className: 'lc-code' }, version)) : null,
          uptime ? h('span', { className: 'lc-summary-item' }, tr('status.uptime') + ' ', h('strong', null, uptime)) : null,
          revision ? h('span', { className: 'lc-summary-item' }, tr('status.revision') + ' ', h('code', { className: 'lc-code' }, revision)) : null),
        !ok && health.error !== undefined && health.error !== null && health.error !== ''
          ? h('p', { className: 'lc-summary-error' }, tr('status.error') + ': ' + String(health.error)) : null,
        entries.length > 0
          ? h('div', { className: 'lc-summary-bots' }, entries.map((entry) => h('span', { key: entry.id, className: 'lc-summary-bot' },
            h('strong', null, entry.name),
            h('code', { className: 'lc-code' }, entry.id),
            h(Badge, { tone: entry.info.ready === true ? 'ok' : 'idle' }, entry.info.ready === true ? tr('status.ready') : tr('status.notReady')),
            typeof entry.info.history === 'number' ? h('span', { className: 'lc-summary-item' }, tr('status.history') + ' ' + entry.info.history) : null,
            typeof entry.info.inbox === 'number' ? h('span', { className: 'lc-summary-item' }, tr('status.inbox') + ' ' + entry.info.inbox) : null)))
          : h('p', { className: 'lc-empty' }, tr('status.noBots')));
    }

    function ConfigFooter(props) {
      const { tr, dirty, invalidCount, confirm, saving, locked, notice } = props;
      const showConfirm = confirm && dirty && invalidCount === 0 && !saving;
      return h('footer', { className: 'lc-sticky' + (dirty ? ' is-dirty' : '') },
        h(Banner, { notice }),
        saving ? h('div', { className: 'lc-pending', role: 'status' }, h(Spinner), tr('config.saving'))
          : showConfirm ? h('div', { className: 'lc-confirm' },
            h('p', { className: 'lc-confirm-text' }, tr('config.restartConfirm')),
            h('div', { className: 'lc-confirm-actions' },
              h('button', {
                type: 'button', className: 'lc-btn lc-btn-primary', autoFocus: true,
                disabled: saving || locked || invalidCount > 0 || !dirty, onClick: props.onConfirmSave,
              }, tr('action.confirmConfig')),
              h('button', { type: 'button', className: 'lc-btn', disabled: saving || locked, onClick: props.onCancelConfirm }, tr('action.cancel'))))
            : h('div', { className: 'lc-sticky-row' },
              h('span', { className: 'lc-sticky-status' }, invalidCount > 0
                ? tr('config.invalid').replace('{count}', String(invalidCount))
                : (dirty ? tr('config.dirty') : tr('config.clean'))),
              h('div', { className: 'lc-sticky-actions' },
                h('button', { type: 'button', className: 'lc-btn', disabled: !dirty || saving || locked, onClick: props.onReset }, tr('action.reset')),
                h('button', { type: 'button', className: 'lc-btn lc-btn-primary', disabled: !dirty || invalidCount > 0 || saving || locked, onClick: props.onSaveClick }, tr('action.saveConfig')))));
    }

    function ConfigTab(props) {
      const {
        model, data, tr, uid, dirty, errors, notice, saving, confirm, locked, activeSectionId,
        onSelectSection, onReset, onSaveClick, onConfirmSave, onCancelConfirm, onChangeValue, onChangeBot, onChangeBotTts,
      } = props;
      const draft = model.configDraft || { values: {}, bots: [] };
      const values = draft.values && typeof draft.values === 'object' ? draft.values : {};
      const sections = data.schema && Array.isArray(data.schema.sections) ? data.schema.sections : [];
      const active = sections.find((section) => section.id === activeSectionId) || sections[0] || null;
      const errorCounts = {};
      const errorKeys = Object.keys(errors || {});
      const botCount = errorKeys.filter((key) => key.indexOf('bots.') === 0).length;
      sections.forEach((section) => {
        errorCounts[section.id] = isBotsSection(section)
          ? botCount
          : (Array.isArray(section.fields) ? section.fields : []).reduce((count, field) => count + (errors['values.' + field.key] ? 1 : 0), 0);
      });
      const invalidCount = errorKeys.length;
      let card = null;
      if (!active) {
        card = h('section', { className: 'lc-card' }, h('p', { className: 'lc-empty' }, tr('config.noSections')));
      } else {
        const fields = Array.isArray(active.fields) ? active.fields : [];
        const baseMemory = model.configBase && model.configBase.values ? model.configBase.values['memory.enabled'] : undefined;
        const memoryWarning = active.id === 'memory' && baseMemory === false;
        card = h('section', { className: 'lc-card', role: 'tabpanel', id: uid + '-section-panel', 'aria-labelledby': uid + '-section-' + domKey(active.id) },
          h('div', { className: 'lc-card-head' },
            h('h2', { className: 'lc-card-title' }, tr('section.' + active.id)),
            h('p', { className: 'lc-card-desc' }, tr('section.' + active.id + '.desc'))),
          memoryWarning ? h(Banner, { notice: { kind: 'warn', message: tr('config.memoryOffWarning') } }) : null,
          isBotsSection(active)
            ? h(BotsSection, {
              section: active, draft, errors, disabled: locked || saving, tr, uid, skills: data.skills,
              onChangeField: onChangeBot, onChangeTts: onChangeBotTts,
            })
            : (fields.length > 0
              ? h('div', { className: 'lc-fields' }, fields.map((field) => h(Field, {
                key: field.key, id: uid + '-v-' + domKey(field.key), field, tr,
                labelKey: 'field.' + field.key + '.label', helpKey: 'field.' + field.key + '.help',
                value: values[field.key], error: errors['values.' + field.key], disabled: locked || saving,
                skills: data.skills, bots: draft.bots, onChange: (value) => onChangeValue(field.key, value),
              })))
              : h('p', { className: 'lc-empty' }, tr('config.noFields'))));
      }
      return h('div', { className: 'lc-tabpanel', role: 'tabpanel', id: uid + '-panel-config', 'aria-labelledby': uid + '-tab-config' },
        h(StatusSummary, { data, configBase: model.configBase, tr }),
        h(SectionNav, {
          sections, activeId: active ? active.id : '', onSelect: onSelectSection, errorCounts, tr, uid, disabled: locked || saving,
        }),
        card,
        h(ConfigFooter, {
          tr, dirty, invalidCount, confirm, saving, locked, notice,
          onReset, onSaveClick, onConfirmSave, onCancelConfirm,
        }));
    }

    function kindLabel(tr, kind) {
      if (kind === 'group') return tr('schedule.target.kind.group');
      if (kind === 'private' || kind === 'direct') return tr('schedule.target.kind.private');
      if (kind === 'channel' || kind === 'guild_channel') return tr('schedule.target.kind.channel');
      return typeof kind === 'string' && kind !== '' ? kind : tr('schedule.target.kind.unknown');
    }

    function triggerLabel(tr, trigger) {
      if (trigger === 'scheduled') return tr('run.trigger.scheduled');
      if (trigger === 'manual') return tr('run.trigger.manual');
      return tr('run.trigger.unknown');
    }

    function TargetPicker(props) {
      const { tr, uid, data, draft, disabled, timeZone, onToggle, onSelectAllFor, onClearFor } = props;
      const targets = data.targets && typeof data.targets === 'object' ? data.targets : {};
      const listingBots = Array.isArray(targets.bots) ? targets.bots.filter((bot) => bot && typeof bot === 'object') : [];
      const targetError = typeof targets.error === 'string' ? targets.error
        : (targets.error !== undefined && targets.error !== null && targets.error !== '' ? String(targets.error) : '');
      const draftTargets = Array.isArray(draft.targets) ? draft.targets.filter((target) => target && typeof target === 'object') : [];
      const keyOf = (botId, convKey) => String(botId) + '|' + String(convKey);
      const selectedKeys = new Set(draftTargets.map((target) => keyOf(target.botId, target.convKey)));
      const blocks = [];
      const listedKeys = new Set();
      listingBots.forEach((bot) => {
        const id = bot.id === undefined || bot.id === null ? '' : String(bot.id);
        const groups = (Array.isArray(bot.groups) ? bot.groups : [])
          .filter((group) => group && typeof group === 'object' && group.key !== undefined && group.key !== null && String(group.key) !== '');
        const name = typeof bot.name === 'string' && bot.name.trim() !== '' ? bot.name : (id || tr('schedule.targetsUnnamed'));
        const block = { listing: true, id, name, bot, groups, stale: [] };
        groups.forEach((group) => listedKeys.add(keyOf(id, String(group.key))));
        blocks.push(block);
      });
      draftTargets.forEach((target) => {
        const botId = target.botId === undefined || target.botId === null ? '' : String(target.botId);
        const convKey = target.convKey === undefined || target.convKey === null ? '' : String(target.convKey);
        if (convKey === '' || listedKeys.has(keyOf(botId, convKey))) return;
        let block = blocks.find((item) => item.listing && item.id === botId) || blocks.find((item) => item.id === botId);
        if (!block) {
          const configured = data.config && Array.isArray(data.config.bots)
            ? data.config.bots.find((bot) => bot && String(bot.id) === botId) : null;
          const name = configured && typeof configured.name === 'string' && configured.name.trim() !== ''
            ? configured.name : (botId || tr('schedule.targetsUnnamed'));
          block = { listing: false, id: botId, name, bot: null, groups: [], stale: [] };
          blocks.push(block);
        }
        block.stale.push(target);
      });
      const renderRow = (rowId, checked, title, kind, selected, stale, onChange) => h('li', { key: rowId },
        h('label', {
          htmlFor: rowId,
          className: 'lc-target-row' + (selected ? ' is-selected' : '') + (stale ? ' is-stale' : '')
            + (disabled ? ' is-disabled' : ''),
        },
        h('input', {
          id: rowId, type: 'checkbox', className: 'lc-checkbox', checked, disabled: !!disabled, onChange,
        }),
        h('span', { className: 'lc-target-main' },
          h('span', { className: 'lc-target-title' }, title),
          h('span', { className: 'lc-target-meta' },
            h('span', null, kindLabel(tr, kind)),
            stale ? h(Badge, { tone: 'warn' }, tr('schedule.targetsStaleBadge')) : null))));
      return h('div', { className: 'lc-target-picker' },
        targetError ? h(Banner, { notice: { kind: 'warn', message: tr('schedule.targetsError') + targetError } }) : null,
        blocks.length === 0
          ? h('p', { className: 'lc-empty' }, tr('schedule.targetsEmpty'))
          : h('div', { className: 'lc-target-bots' }, blocks.map((block, blockIndex) => {
            const selectedCount = draftTargets.filter((target) => String(target.botId) === block.id).length;
            const rows = [];
            if (block.listing) {
              block.groups.forEach((group, groupIndex) => {
                const convKey = String(group.key);
                const rowId = uid + '-g-' + blockIndex + '-' + groupIndex;
                const title = typeof group.title === 'string' && group.title.trim() !== '' ? group.title : tr('schedule.targetsUnnamed');
                const kind = typeof group.kind === 'string' ? group.kind : '';
                const checked = selectedKeys.has(keyOf(block.id, convKey));
                const meta = h('span', { className: 'lc-target-meta' },
                  h('span', null, kindLabel(tr, kind)),
                  typeof group.messages === 'number' ? h('span', null, tr('schedule.messagesCount').replace('{count}', String(group.messages))) : null,
                  h('span', null, typeof group.lastAt === 'string' && group.lastAt !== ''
                    ? tr('schedule.lastActive').replace('{time}', formatDateTime(group.lastAt, timeZone, tr, false))
                    : tr('schedule.noActivity')));
                rows.push(h('li', { key: 'g-' + convKey + ':' + groupIndex },
                  h('label', {
                    htmlFor: rowId,
                    className: 'lc-target-row' + (checked ? ' is-selected' : '') + (disabled ? ' is-disabled' : ''),
                  },
                  h('input', {
                    id: rowId, type: 'checkbox', className: 'lc-checkbox', checked, disabled: !!disabled,
                    onChange: (event) => onToggle(block.id, {
                      convKey,
                      title: typeof group.title === 'string' && group.title.trim() !== '' ? group.title : '',
                      kind: typeof group.kind === 'string' ? group.kind : '',
                    }, event.target.checked),
                  }),
                  h('span', { className: 'lc-target-main' },
                    h('span', { className: 'lc-target-title' }, title), meta))));
              });
            }
            block.stale.forEach((target, staleIndex) => {
              const convKey = String(target.convKey);
              const rowId = uid + '-s-' + blockIndex + '-' + staleIndex;
              const title = typeof target.title === 'string' && target.title.trim() !== '' ? target.title : tr('schedule.targetsUnnamed');
              rows.push(renderRow(rowId, true, title, typeof target.kind === 'string' ? target.kind : '', true, true,
                (event) => onToggle(block.id, {
                  convKey,
                  title: typeof target.title === 'string' && target.title.trim() !== '' ? target.title : '',
                  kind: typeof target.kind === 'string' ? target.kind : '',
                }, event.target.checked)));
            });
            return h('div', { key: 'block-' + blockIndex, className: 'lc-target-bot' },
              h('div', { className: 'lc-target-bot-head' },
                h('div', { className: 'lc-target-bot-title' },
                  h('span', { className: 'lc-target-bot-name' }, block.name),
                  block.id ? h('code', { className: 'lc-target-bot-id' }, block.id) : null,
                  block.bot && block.bot.enabled === false ? h(Badge, { tone: 'idle' }, tr('schedule.botDisabled')) : null,
                  block.bot && block.bot.available === false ? h(Badge, { tone: 'warn' }, tr('schedule.botUnavailable')) : null),
                block.groups.length > 0 ? h('div', { className: 'lc-sticky-actions' },
                  h('button', {
                    type: 'button', className: 'lc-btn lc-btn-sm', disabled: !!disabled || block.groups.length === 0,
                    'aria-label': tr('action.selectAllFor').replace('{name}', block.name),
                    onClick: () => onSelectAllFor(block.id, block.groups),
                  }, tr('action.selectAll')),
                  h('button', {
                    type: 'button', className: 'lc-btn lc-btn-sm', disabled: !!disabled || selectedCount === 0,
                    'aria-label': tr('action.clearFor').replace('{name}', block.name),
                    onClick: () => onClearFor(block.id),
                  }, tr('action.clear'))) : null),
              rows.length > 0
                ? h('ul', { className: 'lc-target-list', 'aria-label': block.name }, rows)
                : (block.listing ? h('p', { className: 'lc-empty' }, tr('schedule.targetsBotEmpty')) : null),
              block.stale.length > 0 ? h('p', { className: 'lc-help lc-target-stale-group' }, tr('schedule.targetsStaleHelp')) : null);
          })));
    }

    function RunProgress(props) {
      const { running, tr, timeZone } = props;
      const completed = typeof running.completed === 'number' && Number.isFinite(running.completed) ? running.completed : 0;
      const total = typeof running.total === 'number' && Number.isFinite(running.total) ? running.total : 0;
      const percent = total > 0 ? Math.max(0, Math.min(100, (completed / total) * 100)) : 0;
      const current = running.current && typeof running.current === 'object' ? running.current : null;
      const currentTitle = current && typeof current.title === 'string' && current.title.trim() !== '' ? current.title : tr('schedule.targetsUnnamed');
      return h('div', { className: 'lc-progress-card' },
        h('div', { className: 'lc-progress-head' },
          h('div', { className: 'lc-progress-title' }, h(Spinner), tr('schedule.runningTitle'),
            h(Badge, { tone: 'info' }, triggerLabel(tr, running.trigger))),
          typeof running.startedAt === 'string' && running.startedAt !== ''
            ? h('span', { className: 'lc-help' }, tr('schedule.runningStarted').replace('{time}', formatDateTime(running.startedAt, timeZone, tr, false))) : null),
        h('div', {
          className: 'lc-progress', role: 'progressbar', 'aria-label': tr('schedule.runningTitle'),
          'aria-valuemin': 0, 'aria-valuemax': total > 0 ? total : 1,
          'aria-valuenow': Math.max(0, Math.min(total, completed)),
          'aria-valuetext': tr('schedule.runningProgress').replace('{completed}', String(completed)).replace('{total}', String(total)),
        }, h('div', { className: 'lc-progress-fill', style: { width: percent + '%' } })),
        h('span', { className: 'lc-summary-item' }, tr('schedule.runningProgress').replace('{completed}', String(completed)).replace('{total}', String(total))),
        current ? h('span', { className: 'lc-summary-item' }, tr('schedule.runningCurrent').replace('{title}', currentTitle)) : null,
        h('p', { className: 'lc-help' }, tr('schedule.runningNote')));
    }

    function LastRunCard(props) {
      const { lastRun, tr, timeZone, uid } = props;
      const titleId = uid + '-lastrun-title';
      if (!lastRun || typeof lastRun !== 'object') {
        return h('section', { className: 'lc-card', 'aria-labelledby': titleId },
          h('div', { className: 'lc-card-head' }, h('h2', { id: titleId, className: 'lc-card-title' }, tr('schedule.lastRunTitle'))),
          h('p', { className: 'lc-empty' }, tr('schedule.noLastRun')));
      }
      const results = Array.isArray(lastRun.results) ? lastRun.results.filter((result) => result && typeof result === 'object') : [];
      const startedMs = typeof lastRun.startedAt === 'string' ? new Date(lastRun.startedAt).getTime() : NaN;
      const finishedMs = typeof lastRun.finishedAt === 'string' ? new Date(lastRun.finishedAt).getTime() : NaN;
      const duration = Number.isFinite(startedMs) && Number.isFinite(finishedMs)
        ? formatDuration(Math.max(0, finishedMs - startedMs), tr) : tr('duration.unknown');
      return h('section', { className: 'lc-card', 'aria-labelledby': titleId },
        h('div', { className: 'lc-card-head' },
          h('h2', { id: titleId, className: 'lc-card-title' }, tr('schedule.lastRunTitle')),
          h(Badge, { tone: lastRun.ok === true ? 'ok' : 'error' }, lastRun.ok === true ? tr('run.overall.ok') : tr('run.overall.fail'))),
        h('div', { className: 'lc-run-meta' },
          h('span', { className: 'lc-run-meta-item' }, tr('schedule.lastRunTrigger') + ': ', h('strong', null, triggerLabel(tr, lastRun.trigger))),
          h('span', { className: 'lc-run-meta-item' }, tr('schedule.lastRunStarted') + ': ',
            h('strong', null, formatDateTime(lastRun.startedAt, timeZone, tr, true))),
          h('span', { className: 'lc-run-meta-item' }, tr('schedule.lastRunDuration') + ': ', h('strong', null, duration))),
        results.length === 0
          ? h('p', { className: 'lc-empty' }, tr('schedule.runEmpty'))
          : h('ul', { className: 'lc-run-list' }, results.map((result, index) => {
            const status = typeof result.status === 'string' ? result.status : '';
            const statusKey = status === 'updated' || status === 'skipped' || status === 'error' ? status : 'unknown';
            const tone = statusKey === 'updated' ? 'ok' : statusKey === 'error' ? 'error' : 'idle';
            const title = typeof result.title === 'string' && result.title.trim() !== '' ? result.title : tr('schedule.targetsUnnamed');
            const detail = typeof result.detail === 'string' ? result.detail : '';
            const botId = typeof result.botId === 'string' ? result.botId : '';
            return h('li', { key: String(result.convKey || index) + ':' + index, className: 'lc-run-row' },
              h('div', { className: 'lc-run-main' },
                h('span', { className: 'lc-run-title' }, title),
                botId !== '' ? h('span', { className: 'lc-run-target-id' }, botId) : null,
                detail !== '' ? h('p', { className: 'lc-run-detail' }, detail) : null),
              h('div', { className: 'lc-run-aside' },
                h(Badge, { tone }, tr('run.status.' + statusKey)),
                typeof result.durationMs === 'number' ? h('span', { className: 'lc-help' }, formatDuration(result.durationMs, tr)) : null));
          })));
    }

    function ScheduleFooter(props) {
      const { tr, dirty, invalidCount, saving, locked, notice } = props;
      return h('footer', { className: 'lc-sticky' + (dirty ? ' is-dirty' : '') },
        h(Banner, { notice }),
        saving ? h('div', { className: 'lc-pending', role: 'status' }, h(Spinner), tr('schedule.saving'))
          : h('div', { className: 'lc-sticky-row' },
            h('span', { className: 'lc-sticky-status' }, invalidCount > 0
              ? tr('schedule.invalid').replace('{count}', String(invalidCount))
              : (dirty ? tr('schedule.dirty') : tr('schedule.clean'))),
            h('div', { className: 'lc-sticky-actions' },
              h('button', { type: 'button', className: 'lc-btn', disabled: !dirty || saving || locked, onClick: props.onReset }, tr('action.reset')),
              h('button', { type: 'button', className: 'lc-btn lc-btn-primary', disabled: !dirty || invalidCount > 0 || saving || locked, onClick: props.onSave }, tr('action.saveSchedule')))));
    }

    function ScheduleTab(props) {
      const {
        model, data, tr, uid, dirty, errors, notice, saving, locked, runBusy, timeZone,
        onPatch, onToggleTarget, onSelectAllFor, onClearFor, onReset, onSave, onRunNow,
      } = props;
      const draft = model.scheduleDraft || editableSchedule(model.scheduleBase);
      const base = model.scheduleBase || {};
      const schedule = data.schedule && typeof data.schedule === 'object' ? data.schedule : {};
      const running = schedule.running || null;
      const health = data.health && typeof data.health === 'object' ? data.health : {};
      const healthBad = health.ok !== true;
      const healthError = health.error !== undefined && health.error !== null && health.error !== ''
        ? String(health.error) : tr('status.healthDown');
      const baseMemory = model.configBase && model.configBase.values ? model.configBase.values['memory.enabled'] : undefined;
      const memoryWarning = baseMemory === false;
      const savedTargets = Array.isArray(base.targets) ? base.targets : [];
      const invalidCount = Object.keys(errors || {}).length;
      const disabled = locked;
      const days = Array.isArray(draft.weekdays) ? draft.weekdays : [];
      const toggleDay = (day) => {
        const next = days.slice();
        const index = next.indexOf(day);
        if (index >= 0) next.splice(index, 1); else next.push(day);
        next.sort((a, b) => a - b);
        onPatch({ weekdays: next });
      };
      const savedEnabled = schedule.enabled === true;
      const hasNext = savedEnabled && typeof schedule.nextRunAt === 'string' && schedule.nextRunAt !== '';
      let nextText;
      let nextNote = '';
      if (hasNext) {
        nextText = formatDateTime(schedule.nextRunAt, timeZone, tr, true) + (timeZone ? ' · ' + timeZone : '');
        if (dirty) nextNote = tr('schedule.nextRunRecalc');
      } else if (savedEnabled) {
        nextText = tr('schedule.nextRunNotComputed');
        if (dirty) nextNote = tr('schedule.nextRunRecalc');
      } else {
        nextText = draft.enabled === true ? tr('schedule.nextRunAfterSave') : tr('schedule.nextRunDisabled');
      }
      const weekdayLabelId = uid + '-weekdays-label';
      const weekdayHelpId = uid + '-weekdays-help';
      const weekdayErrorId = uid + '-weekdays-error';
      const weekdayDescribedBy = weekdayHelpId + (errors.weekdays ? ' ' + weekdayErrorId : '');
      const runDisabled = disabled || !!running || savedTargets.length === 0;
      const runHint = dirty ? tr('schedule.runDirtyHint') : (savedTargets.length === 0 ? tr('schedule.runNoSavedTargets') : '');
      return h('div', { className: 'lc-tabpanel', role: 'tabpanel', id: uid + '-panel-schedule', 'aria-labelledby': uid + '-tab-schedule' },
        healthBad ? h(Banner, { notice: { kind: 'warn', message: tr('schedule.healthWarning') + healthError } }) : null,
        memoryWarning ? h(Banner, { notice: { kind: 'warn', message: tr('schedule.memoryWarning') } }) : null,
        h('section', { className: 'lc-card', 'aria-labelledby': uid + '-plan-title' },
          h('div', { className: 'lc-card-head' }, h('h2', { id: uid + '-plan-title', className: 'lc-card-title' }, tr('schedule.planTitle'))),
          h(Field, {
            id: uid + '-sched-enabled', field: { key: 'enabled', type: 'boolean' }, tr,
            labelKey: 'schedule.enabled.label', helpKey: 'schedule.enabled.help',
            value: draft.enabled === true, onChange: (value) => onPatch({ enabled: value }), disabled,
          }),
          h('div', { className: 'lc-plan-grid' },
            h(Field, {
              id: uid + '-sched-time', field: { key: 'time', type: 'time', required: true }, tr,
              labelKey: 'schedule.time.label', helpKey: 'schedule.time.help',
              value: draft.time, onChange: (value) => onPatch({ time: value }), error: errors.time, disabled,
            }),
            h(Field, {
              id: uid + '-sched-timezone', field: { key: 'timezone', type: 'string', required: true }, tr,
              labelKey: 'schedule.timezone.label', helpKey: 'schedule.timezone.help',
              value: draft.timezone, onChange: (value) => onPatch({ timezone: value }),
              error: errors.timezone, disabled, inputClass: 'lc-input-timezone',
              placeholder: tr('schedule.timezone.placeholder'),
            }),
            h(Field, {
              id: uid + '-sched-lookback', field: { key: 'lookbackMessages', type: 'number', min: 4, max: 500 }, tr,
              labelKey: 'schedule.lookback.label', helpKey: 'schedule.lookback.help',
              value: draft.lookbackMessages, onChange: (value) => onPatch({ lookbackMessages: value }),
              error: errors.lookbackMessages, disabled,
            })),
          h('div', { className: 'lc-field' },
            h('span', { id: weekdayLabelId, className: 'lc-label' }, tr('schedule.weekdays.label')),
            h('div', {
              className: 'lc-chip-row', role: 'group', 'aria-labelledby': weekdayLabelId, 'aria-describedby': weekdayDescribedBy,
            },
            [1, 2, 3, 4, 5, 6, 7].map((day) => h('button', {
              key: day, type: 'button', className: 'lc-pill', 'aria-pressed': days.includes(day) ? 'true' : 'false',
              disabled, onClick: () => toggleDay(day),
            }, tr('weekday.' + day))),
            h('span', { className: 'lc-quick-btns' },
              h('button', {
                type: 'button', className: 'lc-btn lc-btn-sm', disabled, onClick: () => onPatch({ weekdays: [1, 2, 3, 4, 5, 6, 7] }),
              }, tr('schedule.everyday')),
              h('button', {
                type: 'button', className: 'lc-btn lc-btn-sm', disabled, onClick: () => onPatch({ weekdays: [1, 2, 3, 4, 5] }),
              }, tr('schedule.workdays')))),
            h('p', { id: weekdayHelpId, className: 'lc-help' }, tr('schedule.weekdays.help')),
            errors.weekdays ? h('p', { id: weekdayErrorId, className: 'lc-error' }, errors.weekdays) : null),
          h('div', { className: 'lc-nextrun' },
            h('span', { className: 'lc-nextrun-label' }, tr('schedule.nextRun')),
            h('span', { className: 'lc-nextrun-value' }, nextText),
            nextNote ? h('span', { className: 'lc-nextrun-note lc-help' }, nextNote) : null,
            h('p', { className: 'lc-help' }, tr('schedule.missedHint')))),
        h('section', { className: 'lc-card', 'aria-labelledby': uid + '-targets-title' },
          h('div', { className: 'lc-card-head' },
            h('h2', { id: uid + '-targets-title', className: 'lc-card-title' }, tr('schedule.targetsTitle')),
            h('p', { className: 'lc-card-desc' }, tr('schedule.targetsHelp'))),
          h(TargetPicker, {
            tr, uid, data, draft, disabled, timeZone, onToggle: onToggleTarget, onSelectAllFor, onClearFor,
          }),
          errors.targets ? h('p', { className: 'lc-error', role: 'alert' }, errors.targets) : null),
        h('section', { className: 'lc-card', 'aria-labelledby': uid + '-run-title' },
          h('div', { className: 'lc-card-head' },
            h('h2', { id: uid + '-run-title', className: 'lc-card-title' }, tr('schedule.runTitle')),
            h('p', { className: 'lc-card-desc' }, tr('schedule.runHelp'))),
          h('div', { className: 'lc-schedule-actions' },
            h('button', {
              type: 'button', className: 'lc-btn lc-btn-primary', disabled: runDisabled, onClick: onRunNow,
            }, runBusy ? tr('action.runStarting') : tr('action.runNow'))),
          runHint !== '' ? h('p', { className: 'lc-help' }, runHint) : null,
          running ? h(RunProgress, { running, tr, timeZone }) : null),
        h(LastRunCard, { lastRun: schedule.lastRun || null, tr, timeZone, uid }),
        h(ScheduleFooter, {
          tr, dirty, invalidCount, saving, locked, notice, onReset, onSave,
        }));
    }

    function ConsolePage(props) {
      const tr = props.t || props.tr || ((key) => key);
      const trRef = useRef(tr);
      trRef.current = tr;
      const instanceRef = useRef(0);
      if (instanceRef.current === 0) {
        instanceCounter += 1;
        instanceRef.current = instanceCounter;
      }
      const uid = 'lc' + instanceRef.current;
      const [model, dispatch] = useReducer(modelReducer, initialModel);
      const [loading, setLoading] = useState(true);
      const [loadError, setLoadError] = useState(null);
      const [refreshing, setRefreshing] = useState(false);
      const [refreshError, setRefreshError] = useState(null);
      const [refreshConfirm, setRefreshConfirm] = useState(false);
      const [pollError, setPollError] = useState(null);
      const [tab, setTab] = useState('config');
      const [sectionId, setSectionId] = useState('');
      const [savingConfig, setSavingConfig] = useState(false);
      const [configConfirm, setConfigConfirm] = useState(false);
      const [configNotice, setConfigNotice] = useState(null);
      const [savingSchedule, setSavingSchedule] = useState(false);
      const [runBusy, setRunBusy] = useState(false);
      const [scheduleNotice, setScheduleNotice] = useState(null);
      const mountedRef = useRef(true);
      const controllersRef = useRef(new Set());
      const mutationSeqRef = useRef(0);
      const busyWritesRef = useRef(0);
      const pollInFlightRef = useRef(false);

      const beginAuthoritative = () => {
        mutationSeqRef.current += 1;
        busyWritesRef.current += 1;
        return mutationSeqRef.current;
      };
      const endAuthoritative = () => {
        busyWritesRef.current = Math.max(0, busyWritesRef.current - 1);
      };
      const newController = () => {
        const controller = new AbortController();
        controllersRef.current.add(controller);
        return controller;
      };
      const releaseController = (controller) => {
        controllersRef.current.delete(controller);
      };
      const isCurrent = (controller, seq) => mountedRef.current && !controller.signal.aborted && seq === mutationSeqRef.current;

      const loadInitial = useCallback(async () => {
        setLoading(true);
        setLoadError(null);
        const controller = newController();
        const seq = beginAuthoritative();
        try {
          const state = await requestState(trRef.current, '/state', { signal: controller.signal });
          if (!isCurrent(controller, seq)) return;
          dispatch({ type: 'adoptAll', state });
          setLoading(false);
          setLoadError(null);
          setRefreshError(null);
          setRefreshConfirm(false);
          setPollError(null);
          setConfigNotice(null);
          setScheduleNotice(null);
          setConfigConfirm(false);
        } catch (error) {
          if (!isCurrent(controller, seq) || (error && error.name === 'AbortError')) return;
          setLoadError(errorMessage(error, trRef.current));
          setLoading(false);
        } finally {
          releaseController(controller);
          endAuthoritative();
        }
      }, []);

      useEffect(() => {
        mountedRef.current = true;
        loadInitial();
        return () => {
          mountedRef.current = false;
          controllersRef.current.forEach((controller) => {
            try { controller.abort(); } catch (_error) { /* already aborted */ }
          });
          controllersRef.current.clear();
        };
      }, [loadInitial]);

      const data = model.data;
      const configDirty = isConfigDirty(model);
      const scheduleDirty = isScheduleDirty(model);
      const configErrors = useMemo(
        () => validateConfigDraft(model.configDraft, data && data.schema, data && data.skills, tr),
        [model.configDraft, data && data.schema, data && data.skills, tr],
      );
      const scheduleErrors = useMemo(
        () => validateScheduleDraft(model.scheduleDraft, tr),
        [model.scheduleDraft, tr],
      );
      const configInvalidCount = Object.keys(configErrors).length;
      const scheduleInvalidCount = Object.keys(scheduleErrors).length;
      const busy = savingConfig || savingSchedule || runBusy;
      const locked = busy || refreshing;
      const runningActive = !!(data && data.schedule && data.schedule.running);

      useEffect(() => {
        if (!runningActive) return undefined;
        const timer = setInterval(async () => {
          const trNow = trRef.current;
          if (!mountedRef.current || busyWritesRef.current > 0 || pollInFlightRef.current) return;
          const seq = mutationSeqRef.current;
          pollInFlightRef.current = true;
          const controller = newController();
          try {
            const state = await requestState(trNow, '/state', { signal: controller.signal });
            if (!mountedRef.current || controller.signal.aborted || seq !== mutationSeqRef.current) return;
            dispatch({ type: 'poll', state });
            setPollError(null);
            setRefreshError(null);
          } catch (error) {
            if (!mountedRef.current || controller.signal.aborted || (error && error.name === 'AbortError')
              || seq !== mutationSeqRef.current) return;
            setPollError(trNow('error.pollFailed') + errorMessage(error, trNow));
          } finally {
            controllersRef.current.delete(controller);
            pollInFlightRef.current = false;
          }
        }, 3000);
        return () => clearInterval(timer);
      }, [runningActive]);

      useEffect(() => {
        if (refreshConfirm && !configDirty && !scheduleDirty) setRefreshConfirm(false);
      }, [refreshConfirm, configDirty, scheduleDirty]);

      useEffect(() => {
        if (configConfirm && (!configDirty || configInvalidCount > 0)) setConfigConfirm(false);
      }, [configConfirm, configDirty, configInvalidCount]);

      const draftTz = model.scheduleDraft ? model.scheduleDraft.timezone : '';
      const baseTz = model.scheduleBase ? model.scheduleBase.timezone : '';
      const displayTimeZone = isValidTimeZone(draftTz) ? draftTz : (isValidTimeZone(baseTz) ? baseTz : undefined);

      const refreshNow = async () => {
        if (busy || refreshing) return;
        setRefreshing(true);
        setRefreshConfirm(false);
        setRefreshError(null);
        setConfigConfirm(false);
        const controller = newController();
        const seq = beginAuthoritative();
        try {
          const state = await requestState(tr, '/state', { signal: controller.signal });
          if (!mountedRef.current || controller.signal.aborted || seq !== mutationSeqRef.current) return;
          dispatch({ type: 'adoptAll', state });
          setLoading(false);
          setLoadError(null);
          setPollError(null);
          setConfigNotice(null);
          setScheduleNotice(null);
        } catch (error) {
          if (!mountedRef.current || controller.signal.aborted || (error && error.name === 'AbortError')
            || seq !== mutationSeqRef.current) return;
          setRefreshError(trRef.current('error.refreshFailed') + errorMessage(error, trRef.current));
        } finally {
          releaseController(controller);
          endAuthoritative();
          if (mountedRef.current && seq === mutationSeqRef.current) setRefreshing(false);
        }
      };

      const handleRefreshClick = () => {
        if (busy || refreshing) return;
        if (configDirty || scheduleDirty) {
          setRefreshConfirm(true);
          return;
        }
        refreshNow();
      };

      const saveConfig = async () => {
        if (busy || refreshing || !configDirty || configInvalidCount > 0) return;
        setSavingConfig(true);
        setConfigNotice(null);
        const controller = newController();
        const seq = beginAuthoritative();
        try {
          const payload = {
            expectedRevision: model.configBase.revision,
            settings: { values: cloneJson(model.configDraft.values), bots: cloneJson(model.configDraft.bots) },
          };
          const state = await requestState(tr, '/config', { method: 'POST', body: payload, signal: controller.signal });
          if (!mountedRef.current || controller.signal.aborted || seq !== mutationSeqRef.current) return;
          dispatch({ type: 'configSaved', state });
          setConfigConfirm(false);
          setPollError(null);
          setRefreshError(null);
          const version = state.health && typeof state.health.version === 'string' ? state.health.version : '';
          setConfigNotice({
            kind: 'success',
            message: version !== '' ? tr('config.savedVersion').replace('{version}', version) : tr('config.saved'),
          });
        } catch (error) {
          if (!mountedRef.current || controller.signal.aborted || (error && error.name === 'AbortError')
            || seq !== mutationSeqRef.current) return;
          setConfigConfirm(false);
          setConfigNotice({
            kind: 'error',
            message: tr('config.saveFailed') + errorMessage(error, trRef.current),
            hint: apiErrorHint(error && error.code, trRef.current),
          });
        } finally {
          releaseController(controller);
          endAuthoritative();
          if (mountedRef.current && seq === mutationSeqRef.current) setSavingConfig(false);
        }
      };

      const saveSchedule = async () => {
        if (busy || refreshing || !scheduleDirty || scheduleInvalidCount > 0) return;
        setSavingSchedule(true);
        setScheduleNotice(null);
        const controller = newController();
        const seq = beginAuthoritative();
        try {
          const payload = {
            expectedRevision: model.scheduleBase.revision,
            schedule: buildSchedulePayload(model.scheduleDraft),
          };
          const state = await requestState(tr, '/schedule', { method: 'POST', body: payload, signal: controller.signal });
          if (!mountedRef.current || controller.signal.aborted || seq !== mutationSeqRef.current) return;
          dispatch({ type: 'scheduleState', state });
          setPollError(null);
          setRefreshError(null);
          setScheduleNotice({ kind: 'success', message: tr('schedule.saved') });
        } catch (error) {
          if (!mountedRef.current || controller.signal.aborted || (error && error.name === 'AbortError')
            || seq !== mutationSeqRef.current) return;
          setScheduleNotice({
            kind: 'error',
            message: tr('schedule.saveFailed') + errorMessage(error, trRef.current),
            hint: apiErrorHint(error && error.code, trRef.current),
          });
        } finally {
          releaseController(controller);
          endAuthoritative();
          if (mountedRef.current && seq === mutationSeqRef.current) setSavingSchedule(false);
        }
      };

      const runNow = async () => {
        if (busy || refreshing || scheduleDirty) return;
        const savedTargets = model.scheduleBase && Array.isArray(model.scheduleBase.targets) ? model.scheduleBase.targets : [];
        if (savedTargets.length === 0 || runningActive) return;
        setRunBusy(true);
        setScheduleNotice(null);
        const controller = newController();
        const seq = beginAuthoritative();
        try {
          const state = await requestState(tr, '/run', { method: 'POST', body: {}, signal: controller.signal });
          if (!mountedRef.current || controller.signal.aborted || seq !== mutationSeqRef.current) return;
          dispatch({ type: 'scheduleState', state });
          setPollError(null);
          setRefreshError(null);
          setScheduleNotice({ kind: 'success', message: tr('schedule.runStarted') });
        } catch (error) {
          if (!mountedRef.current || controller.signal.aborted || (error && error.name === 'AbortError')
            || seq !== mutationSeqRef.current) return;
          setScheduleNotice({
            kind: 'error',
            message: tr('schedule.runFailed') + errorMessage(error, trRef.current),
            hint: apiErrorHint(error && error.code, trRef.current),
          });
        } finally {
          releaseController(controller);
          endAuthoritative();
          if (mountedRef.current && seq === mutationSeqRef.current) setRunBusy(false);
        }
      };

      const changeConfigValue = (key, value) => {
        if (locked) return;
        const draft = model.configDraft;
        const values = draft.values && typeof draft.values === 'object' ? draft.values : {};
        dispatch({ type: 'configDraft', draft: Object.assign({}, draft, { values: Object.assign({}, values, { [key]: value }) }) });
        setConfigNotice(null);
      };
      const changeBotField = (botIndex, key, value) => {
        if (locked) return;
        const draft = model.configDraft;
        const bots = (Array.isArray(draft.bots) ? draft.bots : []).map((bot, index) => (
          index === botIndex ? Object.assign({}, bot, { [key]: value }) : bot));
        dispatch({ type: 'configDraft', draft: Object.assign({}, draft, { bots }) });
        setConfigNotice(null);
      };
      const changeBotTts = (botIndex, fieldKey, value) => {
        if (locked) return;
        const draft = model.configDraft;
        const subKey = ttsStorageKey(fieldKey);
        const bots = (Array.isArray(draft.bots) ? draft.bots : []).map((bot, index) => {
          if (index !== botIndex) return bot;
          const tts = bot && bot.tts && typeof bot.tts === 'object' && !Array.isArray(bot.tts) ? bot.tts : {};
          return Object.assign({}, bot, { tts: Object.assign({}, tts, { [subKey]: value }) });
        });
        dispatch({ type: 'configDraft', draft: Object.assign({}, draft, { bots }) });
        setConfigNotice(null);
      };
      const patchSchedule = (patch) => {
        if (locked) return;
        dispatch({ type: 'scheduleDraft', draft: Object.assign({}, model.scheduleDraft, patch) });
        setScheduleNotice(null);
      };
      const toggleTarget = (botId, info, selected) => {
        if (locked) return;
        const draft = model.scheduleDraft;
        const targets = Array.isArray(draft.targets) ? draft.targets.slice() : [];
        const exists = targets.some((target) => target && String(target.botId) === String(botId)
          && String(target.convKey) === String(info.convKey));
        if (selected === exists) return;
        const next = selected
          ? targets.concat([{ botId, convKey: info.convKey, title: info.title, kind: info.kind }])
          : targets.filter((target) => !(target && String(target.botId) === String(botId)
            && String(target.convKey) === String(info.convKey)));
        dispatch({ type: 'scheduleDraft', draft: Object.assign({}, draft, { targets: next }) });
        setScheduleNotice(null);
      };
      const selectAllFor = (botId, groups) => {
        if (locked) return;
        const draft = model.scheduleDraft;
        const targets = Array.isArray(draft.targets) ? draft.targets.slice() : [];
        const keys = new Set(targets.filter((target) => target && String(target.botId) === String(botId))
          .map((target) => String(target.convKey)));
        let changed = false;
        (Array.isArray(groups) ? groups : []).forEach((group) => {
          const convKey = String(group.key);
          if (keys.has(convKey)) return;
          keys.add(convKey);
          changed = true;
          targets.push({
            botId, convKey,
            title: typeof group.title === 'string' && group.title.trim() !== '' ? group.title : '',
            kind: typeof group.kind === 'string' ? group.kind : '',
          });
        });
        if (!changed) return;
        dispatch({ type: 'scheduleDraft', draft: Object.assign({}, draft, { targets }) });
        setScheduleNotice(null);
      };
      const clearFor = (botId) => {
        if (locked) return;
        const draft = model.scheduleDraft;
        const targets = Array.isArray(draft.targets) ? draft.targets : [];
        const next = targets.filter((target) => !(target && String(target.botId) === String(botId)));
        if (next.length === targets.length) return;
        dispatch({ type: 'scheduleDraft', draft: Object.assign({}, draft, { targets: next }) });
        setScheduleNotice(null);
      };

      if (!model.loaded) {
        return h('div', { className: 'lc-root' },
          h('style', null, CSS),
          h('div', { className: 'lc-shell' },
            h('header', { className: 'lc-header' },
              h('div', { className: 'lc-heading' },
                h('h1', { className: 'lc-title' }, tr('panel.title')),
                h('p', { className: 'lc-subtitle' }, tr('panel.subtitle')))),
            h('div', { className: 'lc-body' },
              loadError
                ? h('div', { className: 'lc-card' },
                  h('h2', { className: 'lc-card-title' }, tr('load.failedTitle')),
                  h('p', { className: 'lc-error', role: 'alert' }, loadError),
                  h('div', { className: 'lc-schedule-actions' },
                    h('button', { type: 'button', className: 'lc-btn lc-btn-primary', onClick: () => { loadInitial(); } }, tr('action.retry'))))
                : h('div', { className: 'lc-card lc-loading-card', role: 'status' }, h(Spinner), h('span', null, tr('loading.state'))))));
      }

      const selectTab = (next) => {
        if (busy || refreshing) return;
        setTab(next);
      };
      const onTabKeyDown = (event) => {
        if (busy || refreshing) return;
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight' && event.key !== 'Home' && event.key !== 'End') return;
        event.preventDefault();
        const order = ['config', 'schedule'];
        let index = order.indexOf(tab);
        if (event.key === 'ArrowRight') index = (index + 1) % order.length;
        else if (event.key === 'ArrowLeft') index = (index - 1 + order.length) % order.length;
        else if (event.key === 'Home') index = 0;
        else index = order.length - 1;
        const next = order[index];
        setTab(next);
        const element = document.getElementById(uid + '-tab-' + next);
        if (element) element.focus();
      };
      const renderTab = (key, label) => {
        const selected = tab === key;
        return h('button', {
          key, id: uid + '-tab-' + key, type: 'button', role: 'tab', className: 'lc-tab',
          'aria-selected': selected ? 'true' : 'false', 'aria-controls': uid + '-panel-' + key,
          tabIndex: selected ? 0 : -1, disabled: busy || refreshing,
          onClick: () => selectTab(key),
        }, label);
      };
      const refreshButton = h('button', {
        type: 'button', className: 'lc-btn', disabled: busy || refreshing || loading, onClick: handleRefreshClick,
      }, refreshing ? h('span', { className: 'lc-pending' }, h(Spinner), tr('action.refreshing')) : tr('action.refresh'));
      const confirmBar = refreshConfirm && (configDirty || scheduleDirty)
        ? h('div', { className: 'lc-confirm lc-refresh-confirm' },
          h('p', { className: 'lc-confirm-text' }, tr('refresh.confirmText')),
          h('div', { className: 'lc-confirm-actions' },
            h('button', {
              type: 'button', className: 'lc-btn lc-btn-danger', autoFocus: true, disabled: busy || refreshing,
              onClick: () => { refreshNow(); },
            }, tr('action.discardRefresh')),
            h('button', {
              type: 'button', className: 'lc-btn', disabled: busy || refreshing,
              onClick: () => setRefreshConfirm(false),
            }, tr('action.cancel'))))
        : null;
      const refreshErrorBanner = refreshError
        ? h(Banner, { notice: { kind: 'error', message: refreshError } }) : null;
      const pollErrorBanner = pollError
        ? h(Banner, { notice: { kind: 'warn', message: pollError } }) : null;
      let panel = null;
      if (tab === 'config') {
        panel = h(ConfigTab, {
          model, data, tr, uid, dirty: configDirty, errors: configErrors, notice: configNotice,
          saving: savingConfig, confirm: configConfirm, locked, activeSectionId: sectionId,
          onSelectSection: (id) => { if (!locked) setSectionId(id); },
          onReset: () => {
            if (locked) return;
            dispatch({ type: 'configReset' });
            setConfigConfirm(false);
            setConfigNotice(null);
          },
          onSaveClick: () => {
            if (locked || !configDirty || configInvalidCount > 0) return;
            setConfigNotice(null);
            setConfigConfirm(true);
          },
          onConfirmSave: () => { saveConfig(); },
          onCancelConfirm: () => setConfigConfirm(false),
          onChangeValue: changeConfigValue, onChangeBot: changeBotField, onChangeBotTts: changeBotTts,
        });
      } else {
        panel = h(ScheduleTab, {
          model, data, tr, uid, dirty: scheduleDirty, errors: scheduleErrors, notice: scheduleNotice,
          saving: savingSchedule, locked, runBusy, timeZone: displayTimeZone,
          onPatch: patchSchedule, onToggleTarget: toggleTarget, onSelectAllFor: selectAllFor,
          onClearFor: clearFor,
          onReset: () => {
            if (locked) return;
            dispatch({ type: 'scheduleReset' });
            setScheduleNotice(null);
          },
          onSave: () => { saveSchedule(); },
          onRunNow: () => { runNow(); },
        });
      }
      return h('div', { className: 'lc-root' },
        h('style', null, CSS),
        h('div', { className: 'lc-shell' },
          h('header', { className: 'lc-header' },
            h('div', { className: 'lc-heading' },
              h('h1', { className: 'lc-title' }, tr('panel.title')),
              h('p', { className: 'lc-subtitle' }, tr('panel.subtitle'))),
            h('div', { className: 'lc-header-actions' }, refreshButton)),
          confirmBar,
          refreshErrorBanner,
          pollErrorBanner,
          h('div', { className: 'lc-tabs', role: 'tablist', 'aria-label': tr('panel.tabsLabel'), onKeyDown: onTabKeyDown },
            renderTab('config', tr('tab.config')),
            renderTab('schedule', tr('tab.schedule'))),
          h('div', { className: 'lc-body' }, panel)));
    }

    return {
      inject: ['slots'],
      apply(ctx) {
        ctx.effect(() => ctx.locale.register('lilithConsole', { zh: ZH, en: EN }), 'lilith-console: dictionaries');
        const t = ctx.locale.bind('lilithConsole');
        ctx.slots.inject('sidebar.panellist', () => ctx.slots.register({
          name: 'sidebar.panellist', id: 'lilith-console', order: 20, label: () => t('panel.title'),
        }, ConsoleIcon));
        ctx.slots.inject('main', () => ctx.slots.register({
          name: 'main', key: 'lilith-console', locale: 'lilithConsole', inject: () => ({ tr: t }),
        }, ConsolePage));
      },
    };
  },
});
