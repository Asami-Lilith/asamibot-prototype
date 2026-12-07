# QQ 机器人 OpenAPI v2 文档索引

官方文档快照：2026-11-30，共 193 页。
路径相对本目录；按章节分组，`pages/` 下是逐页正文。

## api-v2

- [变更记录](pages/develop__api-v2__changelog.html.md) — - **群消息撤回**：支持通过错误码区分消息已撤回与被其他成员撤回的场景。 - **群消息私聊回复**：群消息的 `msg_id` 可用于发送单聊消息接口（`POST /v2/users/{user_openid}/m
- [接口文档索引](pages/develop__api-v2__autogen.md) — - [POST /v2/users/{user_openid}/stream_messages](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users

## api-v2/autogen/api

- [互动事件响应](pages/develop__api-v2__autogen__api__interactions_interaction_id.put.html.md) — 收到 INTERACTION_CREATE 事件后需调用此接口回应，告知 QQ 后台事件已收到。 否则客户端会一直处于 loading 状态直到超时。 仅 type=11（消息按钮）和 type=12（快捷菜单）的互动事
- [修改入群自动审批策略](pages/develop__api-v2__autogen__api__v2_groups_join_approval_strategy_strategy_id.patch.html.md) — 修改策略的生效状态、失效时间或增删关联群。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/join_approval_strategy/{strategy_id} | 
- [修改入群自动审批策略的白名单号码](pages/develop__api-v2__autogen__api__v2_groups_join_approval_strategy_strategy_id_whitelist_users.post.html.md) — 对指定策略批量新增或删除白名单 QQ 号码，单次最多 10000 个，号码上限 10W。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/join_approval_st
- [修改全局自定义菜单](pages/develop__api-v2__autogen__api__v2_menu.put.html.md) — 修改自定义菜单。自定义菜单仅支持 C2C（单聊）场景，设置后对所有用户生效，不支持按用户维度区分 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/menu | | HTTP Metho
- [修改子频道](pages/develop__api-v2__autogen__api__channels_channel_id.patch.html.md) — 修改子频道信息。需要管理员权限。 需要管理员权限。私域接口，只需传入要修改的字段，修改成功后会触发 CHANNEL_UPDATE 事件。 | 字段 | 值 | | --- | --- | | HTTP URL | /ch
- [修改指令面板](pages/develop__api-v2__autogen__api__v2_panels_panel_id.put.html.md) — 修改指定指令面板的配置内容，包括面板元素列表和备注。不影响已关联的用户/群列表 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/panels/{panel_id} | | HTTP M
- [修改指令面板关联对象](pages/develop__api-v2__autogen__api__v2_panels_panel_id_target.put.html.md) — 对指定指令面板关联的用户或群进行添加或删除操作。c2c 场景操作用户 openid，group 场景操作群 openid。channel 和 dm 场景为全局配置，不支持此操作 | 字段 | 值 | | --- | --
- [入群申请列表拉取](pages/develop__api-v2__autogen__api__v2_groups_group_openid_join_request_list.get.html.md) — 拉取入群申请列表，支持分页。 机器人需拥有群管理员身份。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/join_request_list
- [入群申请审批](pages/develop__api-v2__autogen__api__v2_groups_group_openid_approval_join_request_member_openid.post.html.md) — 审批入群申请：approve 通过，decline 拒绝。 机器人需拥有群管理员身份。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/ap
- [创建入群自动审批策略](pages/develop__api-v2__autogen__api__v2_groups_join_approval_strategy.post.html.md) — 创建入群自动审批策略，指定关联群号。strategy_id 由服务端生成。一个机器人最多 20 个策略。 设置的规则只有当机器人需拥有群管理员身份时，才会生效会运行。 | 字段 | 值 | | --- | --- | |
- [创建子频道](pages/develop__api-v2__autogen__api__guilds_guild_id_channels.post.html.md) — 在指定频道下创建子频道。需要管理员权限。 需要管理员权限。私域接口，创建成功后会触发 CHANNEL_CREATE 事件。 | 字段 | 值 | | --- | --- | | HTTP URL | /guilds/{g
- [创建指令面板](pages/develop__api-v2__autogen__api__v2_panels.post.html.md) — 创建指令面板。支持 c2c（单聊）、group（群聊）、channel（文字子频道）、dm（频道私信）四种场景。其中 c2c 和 group 场景支持按指定用户或群生效（target_type=specific），cha
- [删除入群自动审批策略](pages/develop__api-v2__autogen__api__v2_groups_join_approval_strategy_strategy_id.delete.html.md) — 删除指定的入群自动审批策略。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/join_approval_strategy/{strategy_id} | | HTTP 
- [删除子频道](pages/develop__api-v2__autogen__api__channels_channel_id.delete.html.md) — 删除子频道。需要管理员权限。成功返回 HTTP 200。 需要管理员权限。私域接口，删除成功后会触发 CHANNEL_DELETE 事件。子频道删除后无法恢复。 | 字段 | 值 | | --- | --- | | HT
- [删除指令面板](pages/develop__api-v2__autogen__api__v2_panels_panel_id.delete.html.md) — 删除指定的指令面板。删除后该面板不再对任何用户或群生效 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/panels/{panel_id} | | HTTP Method | DELE
- [单聊分片上传完成](pages/develop__api-v2__autogen__api__v2_users_user_id_upload_part_finish.post.html.md) — 通知服务端某个分片已上传完成。全部分片完成后，用 upload_id 作为 MediaUpload 的 upload_id 字段调一次上传接口完成合并 分片上传第二步。每个分片 PUT 到预签名 URL 成功后调用，通知
- [单聊富媒体上传](pages/develop__api-v2__autogen__api__v2_users_user_openid_files.post.html.md) — 上传图片/视频/语音到单聊，返回 file_info 用于发送消息接口的 media 字段。 用单聊接口上传的文件仅能发送到单聊。 文件类型与大小限制: - 1=图片(png/jpg): 软限制 20MB, 硬限制 20
- [单聊富媒体预上传](pages/develop__api-v2__autogen__api__v2_users_user_id_upload_prepare.post.html.md) — 单聊大文件分片上传前的准备工作。返回 upload_id、分片预签名 URL 和上传配置。 后续将文件按 block_size 分片，逐片 PUT 到预签名 URL，每片完成后调用分片完成接口。 大文件分片上传第一步。传
- [发送单聊消息](pages/develop__api-v2__autogen__api__v2_users_user_openid_messages.post.html.md) — 向指定用户发送私聊消息。 - 被动消息有效时间 **60 分钟**，每个消息最多回复 **4 次** - 群消息私聊回复：msg_id 可传群消息的 ID，私聊回复该群消息的发送者 - 要求该用户与机器人为好友关系，且 
- [发送群聊消息](pages/develop__api-v2__autogen__api__v2_groups_group_openid_messages.post.html.md) — 向指定群发送消息。支持文本/Markdown/富媒体等类型，可附带内嵌键盘。 注意: 群消息不支持流式参数 - 被动消息有效时间 **60 分钟**，每个消息最多回复 **5 次**；机器人开发者（机器人账号的管理员）为
- [执行入群自动审批策略](pages/develop__api-v2__autogen__api__v2_groups_join_approval_strategy_strategy_id_execute.post.html.md) — 对策略关联的全部群发起全量扫描，命中白名单号码的入群申请自动审批通过。异步执行，约 10 分钟完成。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/join_appro
- [撤回单聊消息](pages/develop__api-v2__autogen__api__v2_users_user_openid_messages_message_id.delete.html.md) — 撤回机器人发送给当前用户的消息。发送超过 2 分钟的消息不可撤回。 成功返回 HTTP 200，无响应体。 - 发送超出 **2 分钟**的消息不可撤回 | 字段 | 值 | | --- | --- | | HTTP U
- [撤回群聊消息](pages/develop__api-v2__autogen__api__v2_groups_group_openid_messages_message_id.delete.html.md) — 撤回群消息。发送超过 2 分钟的消息不可撤回。 成功返回 HTTP 200，无响应体。 - 发送超出 **2 分钟**的消息不可撤回。 - 机器人如果是群管理员，可以撤回机器人自己的消息以及普通群成员的消息，群成员的消息
- [查询入群自动审批策略列表](pages/develop__api-v2__autogen__api__v2_groups_join_approval_strategy.get.html.md) — 查询当前生效中的策略列表，按创建时间倒序，支持分页。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/join_approval_strategy | | HTTP Me
- [查询全局自定义菜单](pages/develop__api-v2__autogen__api__v2_menu.get.html.md) — 查询当前已设置的自定义菜单配置 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/menu | | HTTP Method | GET | | 接口频率限制 | 30 QPM | **查
- [查询指令面板列表](pages/develop__api-v2__autogen__api__v2_panels.get.html.md) — 分页拉取指定场景下已生效的指令面板列表，按设置时间倒序排列。必须传入 scope 参数进行场景筛选 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/panels | | HTTP Me
- [查询指令面板详情](pages/develop__api-v2__autogen__api__v2_panels_panel_id.get.html.md) — 查询指定指令面板的完整配置详情，包括面板内容、生效场景、生效范围，以及关联的用户或群 openid 列表 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/panels/{panel_i
- [查询群禁言状态](pages/develop__api-v2__autogen__api__v2_groups_group_openid_restrict_chat_setting.get.html.md) — 查询群禁言状态，包含全员禁言模式与成员级禁言列表。 机器人需拥有群管理员身份。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/restri
- [流式发送单聊消息](pages/develop__api-v2__autogen__api__v2_users_user_openid_stream_messages.post.html.md) — 流式分批发送单聊消息。每个分片使用相同 stream_msg_id， index 从0递增。支持 markdown 内容格式。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/user
- [生成分享链接](pages/develop__api-v2__autogen__api__v2_generate_url_link.post.html.md) — 生成机器人分享链接，用于邀请用户添加机器人为好友。 生成带自定义参数的机器人分享链接，用于邀请用户添加机器人为好友。用户通过该链接添加机器人时，callback_data 参数会透传给开发者。callback_data 
- [群成员批量移除](pages/develop__api-v2__autogen__api__v2_groups_group_openid_batch_remove_members.post.html.md) — 批量移除群成员，单次最多 20 个openid。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/batch_remove_members 
- [群聊分片上传完成](pages/develop__api-v2__autogen__api__v2_groups_group_id_upload_part_finish.post.html.md) — 通知服务端某个分片已上传完成。需在每片 PUT 成功后调用。全部分片完成后，用 upload_id 作为 MediaUpload 的 upload_id 字段调一次上传接口完成合并 分片上传第二步。每个分片 PUT 到预
- [群聊富媒体上传](pages/develop__api-v2__autogen__api__v2_groups_group_openid_files.post.html.md) — 上传图片/视频/语音到群聊，返回 file_info 用于发送消息接口的 media 字段。 srv_send_msg=true 时直接发送消息并占用主动消息频次；false 时仅返回 file_info。 用群接口上传
- [群聊富媒体预上传](pages/develop__api-v2__autogen__api__v2_groups_group_id_upload_prepare.post.html.md) — 大文件分片上传前的准备工作。返回 upload_id、分片预签名 URL 和上传配置。 后续将文件按 block_size 分片，逐片 PUT 到预签名 URL，每片完成后调用分片完成接口。 大文件分片上传第一步。传入文
- [群黑名单操作](pages/develop__api-v2__autogen__api__v2_groups_group_openid_member_blacklist.post.html.md) — 群黑名单操作，只有在目标用户不在群中时才能加入群黑名单。 该能力正在内邀接入中，敬请期待 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/m
- [群黑名单查询](pages/develop__api-v2__autogen__api__v2_groups_group_openid_member_blacklist.get.html.md) — 查询群黑名单列表，支持分页。 该能力正在内邀接入中，敬请期待 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/member_blacklis
- [获取子频道列表](pages/develop__api-v2__autogen__api__guilds_guild_id_channels.get.html.md) — 获取指定频道下的子频道列表。 | 字段 | 值 | | --- | --- | | HTTP URL | /guilds/{guild_id}/channels | | HTTP Method | GET | | 接口频
- [获取子频道详情](pages/develop__api-v2__autogen__api__channels_channel_id.get.html.md) — 获取指定子频道的基本信息。 | 字段 | 值 | | --- | --- | | HTTP URL | /channels/{channel_id} | | HTTP Method | GET | | 接口频率限制 | 
- [获取机器人群内状态](pages/develop__api-v2__autogen__api__v2_groups_group_openid_bot_state.get.html.md) — 获取机器人在指定群中的状态信息。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/bot_state | | HTTP Method | G
- [获取机器人详情](pages/develop__api-v2__autogen__api__users_me.get.html.md) — 获取当前用户（机器人）的详情信息。 - union_openid 和 union_user_account 需特殊申请并配置后才会返回 - 这两个字段仅在单独拉取 member 信息时提供 | 字段 | 值 | | --
- [获取机器人频道列表](pages/develop__api-v2__autogen__api__users_me_guilds.get.html.md) — 获取当前用户（机器人）所加入的频道列表，支持分页。 Bot Token 获取机器人数据，Bearer Token 获取用户数据。 - limit 默认 100，最大 100 | 字段 | 值 | | --- | --- 
- [获取用户基本信息](pages/develop__api-v2__autogen__api__v2_users_user_openid_info.get.html.md) — 获取指定 openid 的用户信息。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/users/{user_openid}/info | | HTTP Method | GET | 
- [获取群基本信息](pages/develop__api-v2__autogen__api__v2_groups_group_openid_info.get.html.md) — 获取指定群的基本信息。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/info | | HTTP Method | GET | | 接口频
- [获取群成员信息](pages/develop__api-v2__autogen__api__v2_groups_group_openid_members_member_openid.get.html.md) — 获取指定群成员的详细信息。 该能力正在内邀接入中，敬请期待 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/members/{member_
- [获取群成员列表](pages/develop__api-v2__autogen__api__v2_groups_group_openid_members.get.html.md) — 获取群成员列表，每次最多返回 30 条，支持分页。 该能力正在内邀接入中，敬请期待 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/memb
- [获取通用 WSS 接入点](pages/develop__api-v2__autogen__api__gateway.get.html.md) — 获取 WSS 接入地址，通过该地址可建立 WebSocket 长连接。 | 字段 | 值 | | --- | --- | | HTTP URL | /gateway | | HTTP Method | GET | | 接
- [获取频道详情](pages/develop__api-v2__autogen__api__guilds_guild_id.get.html.md) — 获取指定频道的基本信息。 | 字段 | 值 | | --- | --- | | HTTP URL | /guilds/{guild_id} | | HTTP Method | GET | | 接口频率限制 | 50 QP
- [设置群成员禁言](pages/develop__api-v2__autogen__api__v2_groups_group_openid_restrict_chat_setting.post.html.md) — 设置群成员级禁言。 机器人需拥有群管理员身份，最大禁言时长为 30 天。 | 字段 | 值 | | --- | --- | | HTTP URL | /v2/groups/{group_openid}/restrict_

## api-v2/autogen/event

- [互动事件](pages/develop__api-v2__autogen__event__interaction_create.html.md) — 用户与机器人的互动操作触发此事件，包括消息按钮点击、快捷菜单回调、消息反馈、清空会话、进出故事集、切换模型、用户/群授权等。 收到事件后需调用 PUT /interactions/{interaction_id} 接口回
- [单聊消息事件](pages/develop__api-v2__autogen__event__c2c_message_create.html.md) — 用户给机器人发送单聊消息时触发。 为确保消息可达，相同 msg_id 可能重复推送，开发者需结合 msg_seq 做去重。 为确保消息可达，相同 msg_id 可能重复推送，需结合 message_scene.ext 中
- [单聊消息接收关闭](pages/develop__api-v2__autogen__event__c2c_msg_reject.html.md) — 用户在机器人资料卡手动关闭"主动消息"推送时触发。 用户在机器人资料卡手动关闭主动消息推送时触发。关闭后机器人无法向该用户发送主动消息。 | 字段 | 值 | | --- | --- | | 事件名 | C2C_MSG_
- [单聊消息接收开启](pages/develop__api-v2__autogen__event__c2c_msg_receive.html.md) — 用户在机器人资料卡手动开启"主动消息"推送开关时触发。 用户在机器人资料卡手动开启主动消息推送开关时触发。开启后机器人可向该用户发送主动消息。 | 字段 | 值 | | --- | --- | | 事件名 | C2C_M
- [子频道创建](pages/develop__api-v2__autogen__event__channel_create.html.md) — 子频道被创建时触发。 | 字段 | 值 | | --- | --- | | 事件名 | CHANNEL_CREATE | | Intent | GUILDS (1<<0) | | 名称 | 类型 | 描述 | | ---
- [子频道删除](pages/develop__api-v2__autogen__event__channel_delete.html.md) — 子频道被删除时触发。 | 字段 | 值 | | --- | --- | | 事件名 | CHANNEL_DELETE | | Intent | GUILDS (1<<0) | | 名称 | 类型 | 描述 | | ---
- [子频道更新](pages/develop__api-v2__autogen__event__channel_update.html.md) — 子频道信息变更时触发。 | 字段 | 值 | | --- | --- | | 事件名 | CHANNEL_UPDATE | | Intent | GUILDS (1<<0) | | 名称 | 类型 | 描述 | | --
- [机器人加入群聊](pages/develop__api-v2__autogen__event__group_add_robot.html.md) — 机器人被添加到群聊时触发。 | 字段 | 值 | | --- | --- | | 事件名 | GROUP_ADD_ROBOT | | Intent | GROUP_AND_C2C_EVENT (1<<25) | | 名称
- [机器人退出群聊](pages/develop__api-v2__autogen__event__group_del_robot.html.md) — 机器人被移出群聊时触发。 | 字段 | 值 | | --- | --- | | 事件名 | GROUP_DEL_ROBOT | | Intent | GROUP_AND_C2C_EVENT (1<<25) | | 名称 
- [用户删除好友](pages/develop__api-v2__autogen__event__friend_del.html.md) — 用户删除机器人好友时触发。 | 字段 | 值 | | --- | --- | | 事件名 | FRIEND_DEL | | Intent | GROUP_AND_C2C_EVENT (1<<25) | | 名称 | 类型
- [用户添加好友](pages/develop__api-v2__autogen__event__friend_add.html.md) — 通过传 scene_param 中的 callback_data 可区分不同来源的添加好友场景。 | 字段 | 值 | | --- | --- | | 事件名 | FRIEND_ADD | | Intent | GROU
- [用户申请加群事件](pages/develop__api-v2__autogen__event__group_join_request.html.md) — 用户申请加群请求触发此事件 1.只有当机器人是群管理员时才可以收到此事件。 | 字段 | 值 | | --- | --- | | 事件名 | GROUP_JOIN_REQUEST | | Intent | GROUP_M
- [群@机器人消息](pages/develop__api-v2__autogen__event__group_at_message_create.html.md) — 用户在群里@机器人发送消息时触发。这是机器人最常接收的事件。 content 字段已自动去除@机器人的前缀。 为确保消息可达，相同 msg_id 可能重复推送，开发者需结合 msg_seq 做去重。 | 字段 | 值 |
- [群成员加入](pages/develop__api-v2__autogen__event__group_member_add.html.md) — 有新成员加入群聊时触发。 | 字段 | 值 | | --- | --- | | 事件名 | GROUP_MEMBER_ADD | | Intent | GROUP_MEMBER_EVENT (1<<24) | | 名称 
- [群成员退出](pages/develop__api-v2__autogen__event__group_member_remove.html.md) — 群成员退出或被移出群聊时触发。 | 字段 | 值 | | --- | --- | | 事件名 | GROUP_MEMBER_REMOVE | | Intent | GROUP_MEMBER_EVENT (1<<24) |
- [群消息（全量模式）](pages/develop__api-v2__autogen__event__group_message_create.html.md) — 当机器人开启了"接收所有消息"功能后，群里的每一条消息（不限于@机器人）都会推送此事件。 各字段含义与 GROUP_AT_MESSAGE_CREATE 完全一致。 | 字段 | 值 | | --- | --- | | 事
- [群聊消息接收关闭](pages/develop__api-v2__autogen__event__group_msg_reject.html.md) — 群管理员在机器人资料页操作关闭通知时触发。 | 字段 | 值 | | --- | --- | | 事件名 | GROUP_MSG_REJECT | | Intent | GROUP_AND_C2C_EVENT (1<<2
- [群聊消息接收开启](pages/develop__api-v2__autogen__event__group_msg_receive.html.md) — 群管理员在机器人资料页操作开启通知时触发。 | 字段 | 值 | | --- | --- | | 事件名 | GROUP_MSG_RECEIVE | | Intent | GROUP_AND_C2C_EVENT (1<<
- [订阅消息授权状态变更](pages/develop__api-v2__autogen__event__subscribe_message_status.html.md) — 用户对订阅消息模板的授权状态发生变化时触发。 可用于判断用户是否允许/拒绝接收某个订阅消息模板。 | 字段 | 值 | | --- | --- | | 事件名 | SUBSCRIBE_MESSAGE_STATUS | |
- [频道创建](pages/develop__api-v2__autogen__event__guild_create.html.md) — 机器人被加入到某个频道时触发。 | 字段 | 值 | | --- | --- | | 事件名 | GUILD_CREATE | | Intent | GUILDS (1<<0) | | 名称 | 类型 | 描述 | | 
- [频道更新](pages/develop__api-v2__autogen__event__guild_update.html.md) — 频道信息变更时触发。事件内容为变更后的数据。 | 字段 | 值 | | --- | --- | | 事件名 | GUILD_UPDATE | | Intent | GUILDS (1<<0) | | 名称 | 类型 | 
- [频道解散](pages/develop__api-v2__autogen__event__guild_delete.html.md) — 频道被解散或机器人被移除时触发。事件内容为变更前的数据。 | 字段 | 值 | | --- | --- | | 事件名 | GUILD_DELETE | | Intent | GUILDS (1<<0) | | 名称 |

## api-v2/dev-prepare

- [API 调用指南](pages/develop__api-v2__dev-prepare__api-call-guide.html.md) — QQ 机器人开放平台提供了基于 HTTPS 协议的 OpenAPI 接口，开发者可以通过这些接口实现消息收发、群聊管理、频道管理等功能。 https://api.bot.qq.com 调用 API 时，需要将 acces
- [启动接入](pages/develop__api-v2__dev-prepare__getting-started.html.md) — QQ 机器人：一个机器人可以被添加到 `群聊/频道` 内互动对话，QQ 用户也可以直接跟机器人 `单独对话`。 注册地址：[QQ 开放平台官网(opens new window)](https://q.qq.com/#/
- [接口通信基础框架](pages/develop__api-v2__dev-prepare__interface-framework.md) — 接口通信基础框架，BOT 开发者对接 QQ 机器人开放平台提供的接口能力，开发出一款让普通 QQ 用户可用的机器人。 上次更新:5/20/2026, 8:38:10 PM
- [获取访问凭证](pages/develop__api-v2__dev-prepare__access-token.html.md) — QQ 机器人开放平台提供以下类型的访问凭证： | 凭证类型 | 是否需要用户授权 | 说明 | | --- | --- | --- | | access_token | 否 | 机器人身份调用 API 时使用的凭证，可读
- [错误与调试](pages/develop__api-v2__dev-prepare__error-trace.md) — 在 openapi 的返回 http 头上，有一个 `X-Tps-trace-ID` 自定义头部，是平台的链路追踪 ID，如果开发者有无法自己定位的问题，需要找平台协助的时候，可以提取这个 ID，提交给平台方。 方便查询

## api-v2/dev-prepare/error-trace

- [WebSocket](pages/develop__api-v2__dev-prepare__error-trace__websocket.html.md) — | 值 | 含义 | 是否可以重试 RESUME | 是否可以重试 IDENTIFY | | --- | --- | --- | --- | | 4001 | 无效的 opcode | 否 | 否 | | 4002 | 

## api-v2/dev-prepare/event-emit

- [WebSocket 方式](pages/develop__api-v2__dev-prepare__event-emit__websocket.html.md) — 第一步先调用 [获取通用WSS 接入点](https://bot.q.qq.com/wiki/develop/api-v2/openapi/wss/url_get.html) 或 [获取带分片WSS 接入点](https
- [Webhook 方式](pages/develop__api-v2__dev-prepare__event-emit__webhook.html.md) — QQ 机器人开放平台支持通过使用 HTTP 接口接收事件。开发者可通过[管理端(opens new window)](https://q.qq.com/qqbot/#/developer/webhook-setting)
- [通用数据结构](pages/develop__api-v2__dev-prepare__event-emit__payload.html.md) — `payload` 指的是在 `webhook` 或 `websocket` 连接上传输的数据，网关的上下行消息采用的都是同一个结构，如下： { "id":"event_id", "op": 0, "d": {}, "s

## api-v2/dev-prepare/interface-framework

- [opcode](pages/develop__api-v2__dev-prepare__interface-framework__opcode.html.md) — 所有opcode列表如下： | CODE | 名称 | 客户端操作 | 描述 | | --- | --- | --- | --- | | 0 | Dispatch | Receive | 服务端进行消息推送 | | 1 
- [事件订阅与通知](pages/develop__api-v2__dev-prepare__interface-framework__event-emit.html.md) — 说明 当用户在QQ平台内的一些行为操作或某些接口的有异步返回通知确认机制的场景的时候，QQ 会通过"事件"的方式，通知到开发者服务器，开发者可自行根据具体事件通知来进行下一步响应。譬如用户跟机器人发消息，用户添加机器人好
- [使用 Websocket 接入](pages/develop__api-v2__dev-prepare__interface-framework__reference.html.md) — payload 指的是在 websocket 连接上传输的数据，网关的上下行消息采用的都是同一个结构，如下： { "op": 0, "d": {}, "s": 42, "t": "GATEWAY_EVENT_NAME" 
- [安全和授权](pages/develop__api-v2__dev-prepare__interface-framework__sign.html.md) — 开发者需要对每一次回调请求，根据回调中的签名等信息验证请求者身份，避免安全隐患。目前签名算法使用Ed25519。 开发者平台的 Bot Secret 用于加密签名字符串和服务器端验证签名字符串的密钥。用户必须严格保管安全
- [接口调用与鉴权](pages/develop__api-v2__dev-prepare__interface-framework__api-use.html.md) — 说明 `QQ 机器人` 服务端开放的 `openapi` 接口，均使用 `https` 方式进行调用，通过 `AccessToken` 机制实现对 `openapi` 接口调用的鉴权。 - **请求** | 基本 | |

## api-v2/gateway/error

- [websocket 错误](pages/develop__api-v2__gateway__error__error.html.md) — | 值 | 含义 | 是否可以重试 RESUME | 是否可以重试 IDENTIFY | | --- | --- | --- | --- | | 4001 | 无效的 opcode | 否 | 否 | | 4002 | 

## api-v2/gateway/error/data

- [业务报错返回的数据信息(Data)](pages/develop__api-v2__gateway__error__data__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | message_audit | MessageAudited 对象 | 消息审核信息，只会填充该对象的 audit_id 字段 | 上次更新

## api-v2/openapi/emoji

- [表情对象](pages/develop__api-v2__openapi__emoji__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | id | string | 表情ID，系统表情使用数字为ID，emoji使用emoji本身为id，参考 Emoji 列表 | | type 

## api-v2/openapi/error

- [错误与调试](pages/develop__api-v2__openapi__error__error.html.md) — 错误码分为两部分： - http 状态码 - http body 返回的 json 中的 err_code 例如： { "err_code": 40034005, "message": "回复消息msg_id已过期", 

## api-v2/openapi/error/data

- [业务报错返回的数据信息(Data)](pages/develop__api-v2__openapi__error__data__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | message_audit | MessageAudited 对象 | 消息审核信息，只会填充该对象的 audit_id 字段 | 上次更新

## api-v2/openapi/member

- [删除频道成员](pages/develop__api-v2__openapi__member__delete_member.html.md) — DELETE /guilds/{guild_id}/members/{user_id} 用于删除 `guild_id` 指定的频道下的成员 `user_id`。 - 需要使用的 `token` 对应的用户具备踢人权限。如
- [成员对象(Member)](pages/develop__api-v2__openapi__member__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | user | User | 用户的频道基础信息，只有成员相关接口中会填充此信息 | | nick | string | 用户的昵称 | | 
- [获取成员详情](pages/develop__api-v2__openapi__member__get_member.html.md) — GET /guilds/{guild_id}/members/{user_id} 用于获取 `guild_id` 指定的频道中 `user_id` 对应成员的详细信息。 application/json 返回[Membe
- [获取频道成员列表](pages/develop__api-v2__openapi__member__get_members.html.md) — GET /guilds/{guild_id}/members 用于获取 `guild_id` 指定的频道中所有成员的详情列表，支持分页。 注意 - 公域机器人暂不支持申请，仅私域机器人可用，选择私域机器人后默认开通。 -

## api-v2/openapi/reaction

- [表情表态对象](pages/develop__api-v2__openapi__reaction__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | user_id | string | 用户ID | | guild_id | string | 频道ID | | channel_id | 

## api-v2/openapi/user

- [用户对象(User)](pages/develop__api-v2__openapi__user__model.html.md) — 用户对象中所涉及的 ID 类数据，都仅在机器人场景流通，与真实的 ID 无关。请不要理解为真实的 ID | 字段名 | 类型 | 描述 | | --- | --- | --- | | id | string | 用户 i
- [获取用户详情](pages/develop__api-v2__openapi__user__me.html.md) — GET /users/@me 用于获取当前用户（机器人）详情。 application/json 返回 [User](https://bot.q.qq.com/wiki/develop/api-v2/openapi/us
- [获取用户频道列表](pages/develop__api-v2__openapi__user__guilds.html.md) — GET /users/@me/guilds 用于获取当前用户（机器人）所加入的频道列表，支持分页。 当 `HTTP Authorization` 中填入 `Bot Token` 是获取机器人的数据，填入 `Bearer 

## api-v2/openapi/wss

- [获取带分片 WSS 接入点](pages/develop__api-v2__openapi__wss__shard_url_get.html.md) — GET /gateway/bot 用于获取 WSS 接入地址及相关信息，通过该地址可建立 `websocket` 长连接。相关信息包括： - 建议的分片数。 - 目前连接数使用情况。 application/json |
- [获取通用 WSS 接入点](pages/develop__api-v2__openapi__wss__url_get.html.md) — GET /gateway 用于获取 WSS 接入地址，通过该地址可建立 `websocket` 长连接。 application/json 返回一个用于连接 `websocket` 的地址。 详见[错误码](https:

## api-v2/server-inter

- [消息相关](pages/develop__api-v2__server-inter__message.md) — 上次更新:11/22/2023, 4:19:57 PM
- [用户模块](pages/develop__api-v2__server-inter__user.md) — 说明 开放平台支持的功能设置的配置项： - 添加好友后的破冰消息文案； - 主动消息变更后自动推送给用户的消息文案；
- [群组模块](pages/develop__api-v2__server-inter__group.md) — 说明 开放平台支持的功能设置的配置项： - 进群破冰消息配置
- [自定义菜单与指令面板](pages/develop__api-v2__server-inter__menu-panel.md) — 机器人可在单聊场景下配置**自定义菜单**，在单聊、群聊、文字子频道、频道私信场景下配置**指令面板**，帮助用户更便捷地发现和使用机器人能力。 | 自定义菜单 | 指令面板 | | --- | --- | | | | 
- [频道模块](pages/develop__api-v2__server-inter__channel.md) — 上次更新:11/22/2023, 4:19:57 PM

## api-v2/server-inter/channel

- [频道模块](pages/develop__api-v2__server-inter__channel__api_permissions.md) — 上次更新:11/22/2023, 4:19:57 PM
- [频道模块](pages/develop__api-v2__server-inter__channel__content.md) — 上次更新:11/22/2023, 4:19:57 PM
- [频道模块](pages/develop__api-v2__server-inter__channel__manage.md) — 上次更新:11/22/2023, 4:19:57 PM
- [频道模块](pages/develop__api-v2__server-inter__channel__miniapp.md) — 上次更新:11/22/2023, 4:19:57 PM
- [频道模块](pages/develop__api-v2__server-inter__channel__role.md) — 上次更新:11/22/2023, 4:19:57 PM
- [频道模块](pages/develop__api-v2__server-inter__channel__role-group.md) — 上次更新:11/22/2023, 4:19:57 PM
- [频道模块](pages/develop__api-v2__server-inter__channel__speak.md) — 上次更新:11/22/2023, 4:19:57 PM

## api-v2/server-inter/channel/api_permissions

- [发送机器人在频道接口权限的授权链接](pages/develop__api-v2__server-inter__channel__api_permissions__post_api_permission_demand.html.md) — POST /guilds/{guild_id}/api_permission/demand 用于创建 API 接口权限授权链接，该链接指向`guild_id`对应的频道 。 - 每天只能在一个频道内发 `3` 条（默认值
- [接口权限对象](pages/develop__api-v2__server-inter__channel__api_permissions__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | path | string | API 接口名，例如 /guilds/{guild_id}/members/{user_id} | | me
- [获取机器人在频道可用权限列表](pages/develop__api-v2__server-inter__channel__api_permissions__get_guild_api_permission.html.md) — GET /guilds/{guild_id}/api_permission 用于获取机器人在频道 `guild_id` 内可以使用的权限列表。 application/json | 字段名 | 类型 | 描述 | | -

## api-v2/server-inter/channel/content/announces

- [公告对象(Announces)](pages/develop__api-v2__server-inter__channel__content__announces__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | guild_id | string | 频道 id | | channel_id | string | 子频道 id | | message
- [创建子频道公告（2022年3月15日后废弃）](pages/develop__api-v2__server-inter__channel__content__announces__post_channel_announces.html.md) — POST /channels/{channel_id}/announces 用于将子频道 `channel_id` 内的某条消息设置为子频道公告。 - **此接口在 APP `v8.8.65` 后不保证完全兼容并且202
- [创建频道公告](pages/develop__api-v2__server-inter__channel__content__announces__post_guild_announces.html.md) — POST /guilds/{guild_id}/announces 用于创建频道全局公告，公告类型分为 **消息类型的频道公告** 和 **推荐子频道类型的频道公告** 。 - 当请求参数 `message_id` 有值
- [删除子频道公告（2022年3月15日后废弃）](pages/develop__api-v2__server-inter__channel__content__announces__delete_channel_announces.html.md) — DELETE /channels/{channel_id}/announces/{message_id} 用于删除子频道 `channel_id` 下指定 `message_id` 的子频道公告（）。 - **此接口在 
- [删除频道公告](pages/develop__api-v2__server-inter__channel__content__announces__delete_guild_announces.html.md) — DELETE /guilds/{guild_id}/announces/{message_id} 用于删除频道 `guild_id` 下指定 `message_id` 的全局公告。 - `message_id` 有值时，

## api-v2/server-inter/channel/content/audio

- [机器人上麦](pages/develop__api-v2__server-inter__channel__content__audio__put_mic.html.md) — PUT /channels/{channel_id}/mic 机器人在 `channel_id` 对应的语音子频道上麦。 音频接口：仅限音频类机器人才能使用，后续会根据机器人类型自动开通接口权限，现如需调用，需联系平台申
- [机器人下麦](pages/develop__api-v2__server-inter__channel__content__audio__delete_mic.html.md) — DELETE /channels/{channel_id}/mic 机器人在 `channel_id` 对应的语音子频道下麦。 音频接口：仅限音频类机器人才能使用，后续会根据机器人类型自动开通接口权限，现如需调用，需联系
- [语音对象](pages/develop__api-v2__server-inter__channel__content__audio__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | audio_url | string | 音频数据的url status为0时传 | | text | string | 状态文本（比如：简
- [音频控制](pages/develop__api-v2__server-inter__channel__content__audio__audio_control.html.md) — POST /channels/{channel_id}/audio 用于控制子频道 `channel_id` 下的音频。 - 音频接口：仅限**音频类机器人**才能使用，后续会根据机器人类型自动开通接口权限，现如需调用，

## api-v2/server-inter/channel/content/forum

- [删除帖子](pages/develop__api-v2__server-inter__channel__content__forum__delete_thread.html.md) — DELETE /channels/{channel_id}/threads/{thread_id} - 该接口用于删除指定子频道下的某个帖子。 注意 - 公域机器人暂不支持申请，仅私域机器人可用，选择私域机器人后默认开通
- [发表帖子](pages/develop__api-v2__server-inter__channel__content__forum__put_thread.html.md) — PUT /channels/{channel_id}/threads - 创建成功后，返回创建成功的任务ID。 注意 - 公域机器人暂不支持申请，仅私域机器人可用，选择私域机器人后默认开通。 - 注意: 开通后需要先将机
- [开放论坛事件对象(OpenForumEvent)](pages/develop__api-v2__server-inter__channel__content__forum__open_forum.html.md) — **发送时机** - 用户在话题子频道内发帖、评论、回复评论时产生该事件 - OPEN_FORUM_THREAD_CREATE - OPEN_FORUM_THREAD_UPDATE - OPEN_FORUM_THREAD
- [获取帖子列表](pages/develop__api-v2__server-inter__channel__content__forum__get_threads_list.html.md) — GET /channels/{channel_id}/threads - 该接口用于获取子频道下的帖子列表。 注意 - 公域机器人暂不支持申请，仅私域机器人可用，选择私域机器人后默认开通。 - 注意: 开通后需要先将机器
- [获取帖子详情](pages/develop__api-v2__server-inter__channel__content__forum__get_thread.html.md) — GET /channels/{channel_id}/threads/{thread_id} - 该接口用于获取子频道下的帖子详情。 注意 - 公域机器人暂不支持申请，仅私域机器人可用，选择私域机器人后默认开通。 - 注
- [论坛事件对象(ForumEvent)](pages/develop__api-v2__server-inter__channel__content__forum__forum.html.md) — - 用户在话题子频道内发帖、评论、回复评论时产生该事件 - FORUM_THREAD_CREATE - FORUM_THREAD_UPDATE - FORUM_THREAD_DELETE 事件内容为 [Thread](h
- [论坛对象(forum)](pages/develop__api-v2__server-inter__channel__content__forum__model.html.md) — - 话题频道内发表的主帖称为主题 - 该事件在话题频道内新发表主题或删除时生产事件中包含该对象 [] | 字段名 | 类型 | 描述 | | --- | --- | --- | | guild_id | string |

## api-v2/server-inter/channel/content/pins

- [删除精华消息](pages/develop__api-v2__server-inter__channel__content__pins__delete_pins_message.html.md) — DELETE /channels/{channel_id}/pins/{message_id} 用于删除子频道 `channel_id` 下指定 `message_id` 的精华消息。 - 删除子频道内全部精华消息，请将
- [添加精华消息](pages/develop__api-v2__server-inter__channel__content__pins__put_pins_message.html.md) — PUT /channels/{channel_id}/pins/{message_id} 用于添加子频道 `channel_id` 内的精华消息。 - 精华消息在一个子频道内最多只能创建 `20` 条。 - 只有可见的消
- [精华消息对象(PinsMessage)](pages/develop__api-v2__server-inter__channel__content__pins__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | guild_id | string | 频道 id | | channel_id | string | 子频道 id | | message
- [获取精华消息](pages/develop__api-v2__server-inter__channel__content__pins__get_pins_message.html.md) — GET /channels/{channel_id}/pins 用于获取子频道 `channel_id` 内的精华消息。 application/json 返回 [PinsMessage](https://bot.q.q

## api-v2/server-inter/channel/content/schedule

- [修改日程](pages/develop__api-v2__server-inter__channel__content__schedule__patch_schedule.html.md) — PATCH /channels/{channel_id}/schedules/{schedule_id} 用于修改日程子频道 `channel_id` 下 `schedule_id` 指定的日程的详情。 - 要求操作人具
- [创建日程](pages/develop__api-v2__server-inter__channel__content__schedule__post_schedule.html.md) — POST /channels/{channel_id}/schedules 用于在 `channel_id` 指定的`日程子频道`下创建一个日程。 - 要求操作人具有`管理频道`的权限，如果是机器人，则需要将机器人设置为
- [删除日程](pages/develop__api-v2__server-inter__channel__content__schedule__delete_schedule.html.md) — DELETE /channels/{channel_id}/schedules/{schedule_id} 用于删除日程子频道 `channel_id` 下 `schedule_id` 指定的日程。 - 要求操作人具有`
- [日程对象(Schedule)](pages/develop__api-v2__server-inter__channel__content__schedule__model.html.md) — 用于描述一个日程。 | 字段名 | 类型 | 描述 | | --- | --- | --- | | id | string | 日程 id | | name | string | 日程名称 | | description
- [获取日程详情](pages/develop__api-v2__server-inter__channel__content__schedule__get_schedule.html.md) — GET /channels/{channel_id}/schedules/{schedule_id} 获取日程子频道 `channel_id` 下 `schedule_id` 指定的的日程的详情。 application
- [获取频道日程列表](pages/develop__api-v2__server-inter__channel__content__schedule__get_schedules.html.md) — GET /channels/{channel_id}/schedules 用于获取`channel_id`指定的子频道中当天的日程列表。 - 若带了参数 `since`，则返回结束时间在 `since` 之后的日程列表；

## api-v2/server-inter/channel/manage/channel

- [子频道对象(Channel)](pages/develop__api-v2__server-inter__channel__manage__channel__model.html.md) — 子频道对象中所涉及的 ID 类数据，都仅在机器人场景流通，与真实的 ID 无关。请不要理解为真实的 ID | 字段名 | 类型 | 描述 | | --- | --- | --- | | id | string | 子频道

## api-v2/server-inter/channel/manage/guild

- [频道对象(Guild)](pages/develop__api-v2__server-inter__channel__manage__guild__model.html.md) — 频道对象中所涉及的 ID 类数据，都仅在机器人场景流通，与真实的 ID 无关。请不要理解为真实的 ID | 字段名 | 类型 | 描述 | | --- | --- | --- | | id | string | 频道ID

## api-v2/server-inter/channel/manage/user

- [用户对象(User)](pages/develop__api-v2__server-inter__channel__manage__user__model.html.md) — 用户对象中所涉及的 ID 类数据，都仅在机器人场景流通，与真实的 ID 无关。请不要理解为真实的 ID | 字段名 | 类型 | 描述 | | --- | --- | --- | | id | string | 用户 i

## api-v2/server-inter/channel/message

- [内嵌格式](pages/develop__api-v2__server-inter__channel__message__format.html.md) — 利用 `content` 字段发送内嵌格式的消息。 - 内嵌格式仅在 `content` 中会生效，在 `Ark` 和 `Embed` 中不生效。 - 为了区分是文本还是内嵌格式，消息抄送和发送会对消息内容进行相关的转义
- [发送子频道消息](pages/develop__api-v2__server-inter__channel__message__send.html.md) — `POST /channels/{channel_id}/messages` 用于向 `channel_id` 指定的子频道发送消息。 - 要求操作人在该子频道具有`发送消息`的权限。 - 主动消息在频道主或管理设置了情
- [撤回子频道消息](pages/develop__api-v2__server-inter__channel__message__recall.html.md) — DELETE /channels/{channel_id}/messages/{message_id}?hidetip=false | 字段名 | 类型 | 描述 | | --- | --- | --- | | hide
- [频道消息事件](pages/develop__api-v2__server-inter__channel__message__event.html.md) — [] - 用户发送消息，@当前机器人或回复机器人消息时 - 为保障消息投递的速度，消息顺序我们虽然会尽量有序，但是并不保证是严格有序的，如开发者对消息顺序有严格有序的需求，可以自行缓冲消息事件之后，基于 Message.
- [频道私信](pages/develop__api-v2__server-inter__channel__message__dms.html.md) — 机器人可与同一频道内的成员建立私信会话，通过私信接口收发消息。 POST /users/@me/dms 用于机器人和在同一个频道内的成员创建私信会话。 - 机器人和用户存在共同频道才能创建私信会话。 - 创建成功后，返回

## api-v2/server-inter/channel/miniapp

- [开放数据域加密](pages/develop__api-v2__server-inter__channel__miniapp__opendata.html.md) — 由于小程序没有用于跟平台接口进行后台鉴权使用的用户票据。 所以开发者在小程序前端鉴权会后，如果还需要将鉴权结果传递给自己的后台，做后台鉴权，这个时候在后台中需要机遇 session key 针对 rawData 进行签名
- [获取频道和当前人信息](pages/develop__api-v2__server-inter__channel__miniapp__interface.html.md) — 适用场景： 1.机器人服务打开小程序后（机器人服务需在机器人开发者端-服务配置） 2.机器人发出的`ark` 打开小程序后（`ark`模版的跳转`link`可以带上对应的参数） 开发者在开发者平台配置服务功能的时候，在 

## api-v2/server-inter/channel/role

- [获取子频道在线成员数](pages/develop__api-v2__server-inter__channel__role__get_online_nums.html.md) — GET /channels/{channel_id}/online_nums 用于查询音视频/直播子频道 `channel_id` 的在线成员数。 application/json 成功返回空对象。 { "online_
- [音视频/直播子频道成员进出事件](pages/develop__api-v2__server-inter__channel__role__audio_or_live_channel_member.html.md) — - 用户进入音视频/直播子频道时 { "guild_id": "47129941624960822", "channel_id": "1661124", "channel_type": 2, // 2-音视频子频道 5-
- [频道成员事件](pages/develop__api-v2__server-inter__channel__role__guild_member.html.md) — 在 [MemberWithGuildID](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/role/member/model.html#Mem

## api-v2/server-inter/channel/role-group

- [修改频道身份组](pages/develop__api-v2__server-inter__channel__role-group__patch_guild_role.html.md) — PATCH /guilds/{guild_id}/roles/{role_id} 用于修改频道 `guild_id` 下 `role_id` 指定的身份组。 - 需要使用的 `token` 对应的用户具备修改身份组权限。
- [创建频道身份组](pages/develop__api-v2__server-inter__channel__role-group__post_guild_role.html.md) — POST /guilds/{guild_id}/roles 用于在`guild_id` 指定的频道下创建一个身份组。 - 需要使用的 `token` 对应的用户具备创建身份组权限。如果是机器人，要求被添加为管理员。 - 
- [创建频道身份组成员](pages/develop__api-v2__server-inter__channel__role-group__put_guild_member_role.html.md) — PUT /guilds/{guild_id}/members/{user_id}/roles/{role_id} 用于将频道`guild_id`下的用户 `user_id` 添加到身份组 `role_id` 。 - 需要
- [删除频道身份组](pages/develop__api-v2__server-inter__channel__role-group__delete_guild_role.html.md) — DELETE /guilds/{guild_id}/roles/{role_id} 用于删除频道`guild_id`下 `role_id` 对应的身份组。 - 需要使用的 `token` 对应的用户具备删除身份组权限。如
- [删除频道身份组成员](pages/develop__api-v2__server-inter__channel__role-group__delete_guild_member_role.html.md) — DELETE /guilds/{guild_id}/members/{user_id}/roles/{role_id} 用于将 用户 `user_id` 从 频道 `guild_id` 的 `role_id` 身份组中移
- [获取频道身份组列表](pages/develop__api-v2__server-inter__channel__role-group__get_guild_roles.html.md) — GET /guilds/{guild_id}/roles 用于获取 `guild_id`指定的频道下的身份组列表。 application/json | 字段名 | 类型 | 描述 | | --- | --- | ---

## api-v2/server-inter/channel/role-group/channel_permissions

- [修改子频道用户权限](pages/develop__api-v2__server-inter__channel__role-group__channel_permissions__put_channel_permissions.html.md) — PUT /channels/{channel_id}/members/{user_id}/permissions 用于修改子频道 `channel_id` 下用户 `user_id` 的权限。 - 要求操作人具有`管理子
- [修改子频道身份组权限](pages/develop__api-v2__server-inter__channel__role-group__channel_permissions__put_channel_roles_permissions.html.md) — PUT /channels/{channel_id}/roles/{role_id}/permissions 用于修改子频道 channel_id 下身份组 role_id 的权限。 - 要求操作人具有`管理子频道`的权
- [子频道权限对象(ChannelPermissions)](pages/develop__api-v2__server-inter__channel__role-group__channel_permissions__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | channel_id | string | 子频道 id | | user_id/role_id | string | 用户 id 或 身份
- [获取子频道用户权限](pages/develop__api-v2__server-inter__channel__role-group__channel_permissions__get_channel_permissions.html.md) — GET /channels/{channel_id}/members/{user_id}/permissions 用于获取 子频道`channel_id` 下用户 `user_id` 的权限。 - 获取子频道用户权限。 
- [获取子频道身份组权限](pages/develop__api-v2__server-inter__channel__role-group__channel_permissions__get_channel_roles_permissions.html.md) — GET /channels/{channel_id}/roles/{role_id}/permissions 用于获取子频道 `channel_id` 下身份组 `role_id` 的权限。 - 要求操作人具有管理子频道

## api-v2/server-inter/channel/role/member

- [删除频道成员](pages/develop__api-v2__server-inter__channel__role__member__delete_member.html.md) — DELETE /guilds/{guild_id}/members/{user_id} 用于删除 `guild_id` 指定的频道下的成员 `user_id`。 - 需要使用的 `token` 对应的用户具备踢人权限。如
- [成员对象(Member)](pages/develop__api-v2__server-inter__channel__role__member__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | user | User | 用户的频道基础信息，只有成员相关接口中会填充此信息 | | nick | string | 用户的昵称 | | 
- [获取频道成员列表](pages/develop__api-v2__server-inter__channel__role__member__get_members.html.md) — GET /guilds/{guild_id}/members 用于获取 `guild_id` 指定的频道中所有成员的详情列表，支持分页。 注意 - 公域机器人暂不支持申请，仅私域机器人可用，选择私域机器人后默认开通。 -
- [获取频道成员详情](pages/develop__api-v2__server-inter__channel__role__member__get_member.html.md) — GET /guilds/{guild_id}/members/{user_id} 用于获取 `guild_id` 指定的频道中 `user_id` 对应成员的详细信息。 application/json 返回[Membe
- [获取频道身份组成员列表](pages/develop__api-v2__server-inter__channel__role__member__get_role_members.html.md) — GET /guilds/{guild_id}/roles/{role_id}/members 用于获取 `guild_id` 频道中指定`role_id`身份组下所有成员的详情列表，支持分页。 注意 - 公域机器人暂不支
- [频道身份组对象(Role)](pages/develop__api-v2__server-inter__channel__role__member__role_model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | id | string | 身份组ID | | name | string | 名称 | | color | uint32 | ARGB的H

## api-v2/server-inter/channel/speak

- [频道全员禁言](pages/develop__api-v2__server-inter__channel__speak__patch_guild_mute.html.md) — PATCH /guilds/{guild_id}/mute 用于将频道的全体成员（非管理员）禁言。 - 需要使用的 `token` 对应的用户具备管理员权限。如果是机器人，要求被添加为管理员。 该接口同样可用于解除禁言，
- [频道批量成员禁言](pages/develop__api-v2__server-inter__channel__speak__patch_guild_mute_multi_member.html.md) — PATCH /guilds/{guild_id}/mute 用于将频道的指定批量成员（非管理员）禁言。 - 需要使用的 `token` 对应的用户具备管理员权限。如果是机器人，要求被添加为管理员。 该接口同样可用于批量解
- [频道指定成员禁言](pages/develop__api-v2__server-inter__channel__speak__patch_guild_member_mute.html.md) — PATCH /guilds/{guild_id}/members/{user_id}/mute 用于禁言频道 `guild_id` 下的成员 `user_id`。 - 需要使用的 `token` 对应的用户具备管理员权限

## api-v2/server-inter/channel/speak/setting

- [获取频道消息频率的设置详情](pages/develop__api-v2__server-inter__channel__speak__setting__message_setting.html.md) — GET /guilds/{guild_id}/message/setting 用于获取机器人在频道 `guild_id` 内的消息频率设置。 application/json 返回[MessageSetting](htt
- [频道消息频率设置对象 (MessageSetting)](pages/develop__api-v2__server-inter__channel__speak__setting__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | disable_create_dm | string | 是否允许创建私信 | | disable_push_msg | string | 

## api-v2/server-inter/group

- [群管理](pages/develop__api-v2__server-inter__group__manage.md) — 上次更新:11/22/2023, 4:19:57 PM

## api-v2/server-inter/message

- [富媒体消息概述](pages/develop__api-v2__server-inter__message__rich-media.html.md) — 富媒体消息支持发送图片、视频、语音、文件等类型，需先将文件上传获取 `file_info`，再通过发消息接口（`msg_type=7`）携带 `media.file_info` 发送。 | 图片 | 语音 | 视频 | 
- [消息收发概述](pages/develop__api-v2__server-inter__message__overview.html.md) — 机器人可在 QQ 单聊、群聊、频道三种场景下收发消息。本页介绍基础概念与通用规则，具体接口与事件请参考对应子分类。 | 场景 | 发送消息 | 接收事件 | | --- | --- | --- | | QQ 单聊 | 发
- [素材管理](pages/develop__api-v2__server-inter__message__material-management.html.md) — 开发者可将 Markdown 消息所需的图片预先上传到平台，获得 `qqbot-media://` 引用后写入 Markdown 消息，无需依赖网络资源。图片在有效期内可反复引用，发送时由平台自动转存。 - `POST 

## api-v2/server-inter/message/template

- [消息对象(Message)](pages/develop__api-v2__server-inter__message__template__model.html.md) — | 字段名 | 类型 | 描述 | | --- | --- | --- | | id | string | 消息 id | | channel_id | string | 子频道 id | | guild_id | st

## api-v2/server-inter/message/trans

- [文本交互](pages/develop__api-v2__server-inter__message__trans__text-chain.html.md) — 说明 QQBot 提供文本消息的交互能力，当开发者使用指定的格式发送消息，用户即可在消息体上进行点击交互操作，例如@某人，跳转链接等。 嵌入文本使用格式： - @用户：`<qqbot-at-user id="" />` 
- [消息交互概述](pages/develop__api-v2__server-inter__message__trans__overview.html.md) — 说明 在各种消息场景内，开发者可在消息体上实现自定义一些与用户的交互方式。 | 消息按钮 | 文字链 | | --- | --- | | | | 消息按钮互动的整体流程如下： - **发送带按钮的消息**：机器人下发包含
- [消息按钮](pages/develop__api-v2__server-inter__message__trans__msg-btn.html.md) — 说明 在 markdown 消息的基础上，支持消息最底部挂载按钮。 【申请使用】按钮模版，按钮模版暂时不支持使用变量填充。 { "keyboard": { "id": "123" // 申请模版后获得 } } 【内邀开通
- [表情表态](pages/develop__api-v2__server-inter__message__trans__emoji.html.md) — 说明 目前表情表态仅支持在频道内使用 PUT /channels/{channel_id}/messages/{message_id}/reactions/{type}/{id} 对消息 `message_id` 进行表

## api-v2/server-inter/message/type

- [Embed 消息](pages/develop__api-v2__server-inter__message__type__embed.html.md) — | | 单聊 | 群聊 | 文字子频道 | 频道私信 | | --- | --- | --- | --- | --- | | 机器人接收 | - | - | - | - | | 机器人发送 | 不支持 | 不支持 | 支
- [Markdown 消息](pages/develop__api-v2__server-inter__message__type__markdown.html.md) — 2026/04/23 能力更新说明 单聊场景、群聊场景自定义 Markdown 消息能力已开放到所有机器人均可使用，无需单独申请 Markdown 模版，频道场景目前需要内邀开通。 正文 **加粗** __下划线加粗__
- [消息类型](pages/develop__api-v2__server-inter__message__type__overview.html.md) — 通过 `msg_type` 指定消息格式，不同的类型对应不同的内容字段和收发能力。 发送消息时通过 `msg_type` 指定格式： ````[](https://bot.q.qq.com/wiki/develop/ap
- [结构化卡片消息](pages/develop__api-v2__server-inter__message__type__ark.html.md) — 说明 达到准入条件的开发者，向平台运营申请后获得权限。 选择合适的 结构化卡片消息（ARK） 模板，将模板变量以 key-value 对填充后发送。每个模板定义了自己的变量（`#XXX#`），变量类型可以是字符串、数组、

## api-v2/server-inter/user

- [用户管理](pages/develop__api-v2__server-inter__user__manage.md) — 上次更新:11/22/2023, 4:19:57 PM

## api-v2/server-inter/user/manage

- [事件](pages/develop__api-v2__server-inter__user__manage__event.html.md) — - **基本概况** | 基本 | | --- | | intents | 1<<25 | | 事件类型 | FRIEND_ADD | | 触发场景 | 用户添加机器人为'好友'到消息列表 | | 权限要求 | 暂无 |

## wiki

- [启动接入](pages/develop__api-v2.md) — QQ 机器人：一个机器人可以被添加到 `群聊/频道` 内互动对话，QQ 用户也可以直接跟机器人 `单独对话`。 注册地址：[QQ 开放平台官网(opens new window)](https://q.qq.com/#/
