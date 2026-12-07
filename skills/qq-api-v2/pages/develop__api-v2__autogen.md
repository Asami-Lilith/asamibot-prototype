---
title: 接口文档索引
url: https://bot.q.qq.com/wiki/develop/api-v2/autogen/
section: api-v2
---

# 接口文档索引

## 接口

### 消息/单聊消息

- [POST /v2/users/{user_openid}/stream_messages](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_stream_messages.post.html) — 流式发送单聊消息

- [POST /v2/users/{user_openid}/messages](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_messages.post.html) — 发送单聊消息

- [DELETE /v2/users/{user_openid}/messages/{message_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_messages_message_id.delete.html) — 撤回单聊消息

### 消息/群消息

- [DELETE /v2/groups/{group_openid}/messages/{message_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_messages_message_id.delete.html) — 撤回群聊消息

- [POST /v2/groups/{group_openid}/messages](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_messages.post.html) — 发送群聊消息

### 消息/富媒体

- [POST /v2/users/{user_openid}/files](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_files.post.html) — 单聊富媒体上传

- [POST /v2/groups/{group_openid}/files](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_files.post.html) — 群聊富媒体上传

- [POST /v2/users/{user_id}/upload_prepare](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_id_upload_prepare.post.html) — 单聊富媒体预上传

- [POST /v2/groups/{group_id}/upload_prepare](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_id_upload_prepare.post.html) — 群聊富媒体预上传

- [POST /v2/users/{user_id}/upload_part_finish](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_id_upload_part_finish.post.html) — 单聊分片上传完成

- [POST /v2/groups/{group_id}/upload_part_finish](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_id_upload_part_finish.post.html) — 群聊分片上传完成

### 互动/自定义菜单

- [GET /v2/menu](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_menu.get.html) — 查询全局自定义菜单

- [PUT /v2/menu](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_menu.put.html) — 修改全局自定义菜单

### 互动/指令面板

- [GET /v2/panels](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_panels.get.html) — 查询指令面板列表

- [POST /v2/panels](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_panels.post.html) — 创建指令面板

- [GET /v2/panels/{panel_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_panels_panel_id.get.html) — 查询指令面板详情

- [PUT /v2/panels/{panel_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_panels_panel_id.put.html) — 修改指令面板

- [DELETE /v2/panels/{panel_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_panels_panel_id.delete.html) — 删除指令面板

- [PUT /v2/panels/{panel_id}/target](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_panels_panel_id_target.put.html) — 修改指令面板关联对象

### 互动/互动回调

- [PUT /interactions/{interaction_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/interactions_interaction_id.put.html) — 互动事件响应

### QQ频道/频道管理

- [GET /guilds/{guild_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/guilds_guild_id.get.html) — 获取频道详情

- [GET /guilds/{guild_id}/channels](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/guilds_guild_id_channels.get.html) — 获取子频道列表

- [POST /guilds/{guild_id}/channels](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/guilds_guild_id_channels.post.html) — 创建子频道

- [GET /channels/{channel_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/channels_channel_id.get.html) — 获取子频道详情

- [PATCH /channels/{channel_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/channels_channel_id.patch.html) — 修改子频道

- [DELETE /channels/{channel_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/channels_channel_id.delete.html) — 删除子频道

### 用户/机器人

- [GET /users/@me](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/users_me.get.html) — 获取机器人详情

- [GET /users/@me/guilds](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/users_me_guilds.get.html) — 获取机器人频道列表

### 用户/网关

- [GET /gateway](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/gateway.get.html) — 获取通用 WSS 接入点

### 用户/机器人管理

- [POST /v2/generate_url_link](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_generate_url_link.post.html) — 生成分享链接

### 用户/用户信息

- [GET /v2/users/{user_openid}/info](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_info.get.html) — 获取用户基本信息

### QQ群/群信息

- [GET /v2/groups/{group_openid}/info](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_info.get.html) — 获取群基本信息

- [GET /v2/groups/{group_openid}/bot_state](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_bot_state.get.html) — 获取机器人群内状态

### QQ群/群成员

- [GET /v2/groups/{group_openid}/members](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_members.get.html) — 获取群成员列表

- [GET /v2/groups/{group_openid}/members/{member_openid}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_members_member_openid.get.html) — 获取群成员信息

- [POST /v2/groups/{group_openid}/batch_remove_members](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_batch_remove_members.post.html) — 群成员批量移除

### QQ群/入群申请

- [GET /v2/groups/{group_openid}/join_request_list](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_join_request_list.get.html) — 入群申请列表拉取

- [POST /v2/groups/{group_openid}/approval_join_request/{member_openid}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_approval_join_request_member_openid.post.html) — 入群申请审批

- [POST /v2/groups/join_approval_strategy](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_join_approval_strategy.post.html) — 创建入群自动审批策略

- [PATCH /v2/groups/join_approval_strategy/{strategy_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_join_approval_strategy_strategy_id.patch.html) — 修改入群自动审批策略

- [POST /v2/groups/join_approval_strategy/{strategy_id}/execute](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_join_approval_strategy_strategy_id_execute.post.html) — 执行入群自动审批策略

- [POST /v2/groups/join_approval_strategy/{strategy_id}/whitelist_users](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_join_approval_strategy_strategy_id_whitelist_users.post.html) — 修改入群自动审批策略的白名单号码

- [GET /v2/groups/join_approval_strategy](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_join_approval_strategy.get.html) — 查询入群自动审批策略列表

- [DELETE /v2/groups/join_approval_strategy/{strategy_id}](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_join_approval_strategy_strategy_id.delete.html) — 删除入群自动审批策略

### QQ群/群黑名单

- [GET /v2/groups/{group_openid}/member_blacklist](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_member_blacklist.get.html) — 群黑名单查询

- [POST /v2/groups/{group_openid}/member_blacklist](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_member_blacklist.post.html) — 群黑名单操作

### QQ群/群禁言

- [GET /v2/groups/{group_openid}/restrict_chat_setting](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_restrict_chat_setting.get.html) — 查询群禁言状态

- [POST /v2/groups/{group_openid}/restrict_chat_setting](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_restrict_chat_setting.post.html) — 设置群成员禁言

## 事件

### 通用/互动

- [INTERACTION_CREATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/interaction_create.html) — 互动事件

### 通用/订阅消息

- [SUBSCRIBE_MESSAGE_STATUS](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/subscribe_message_status.html) — 订阅消息授权状态变更

### 好友/好友关系

- [FRIEND_ADD](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/friend_add.html) — 用户添加好友

- [FRIEND_DEL](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/friend_del.html) — 用户删除好友

### 消息/单聊消息

- [C2C_MESSAGE_CREATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/c2c_message_create.html) — 单聊消息事件

### 好友/消息接收开关

- [C2C_MSG_RECEIVE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/c2c_msg_receive.html) — 单聊消息接收开启

- [C2C_MSG_REJECT](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/c2c_msg_reject.html) — 单聊消息接收关闭

### QQ群/机器人

- [GROUP_ADD_ROBOT](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_add_robot.html) — 机器人加入群聊

- [GROUP_DEL_ROBOT](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_del_robot.html) — 机器人退出群聊

- [GROUP_JOIN_REQUEST](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_join_request.html) — 用户申请加群事件

### QQ群/消息接收开关

- [GROUP_MSG_RECEIVE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_msg_receive.html) — 群聊消息接收开启

- [GROUP_MSG_REJECT](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_msg_reject.html) — 群聊消息接收关闭

### 消息/群聊消息

- [GROUP_AT_MESSAGE_CREATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_at_message_create.html) — 群@机器人消息

- [GROUP_MESSAGE_CREATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_message_create.html) — 群消息（全量模式）

### QQ群/群成员

- [GROUP_MEMBER_ADD](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_member_add.html) — 群成员加入

- [GROUP_MEMBER_REMOVE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_member_remove.html) — 群成员退出

### QQ频道/频道管理

- [GUILD_CREATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/guild_create.html) — 频道创建

- [GUILD_UPDATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/guild_update.html) — 频道更新

- [GUILD_DELETE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/guild_delete.html) — 频道解散

- [CHANNEL_CREATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/channel_create.html) — 子频道创建

- [CHANNEL_UPDATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/channel_update.html) — 子频道更新

- [CHANNEL_DELETE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/channel_delete.html) — 子频道删除

上次更新:11/27/2026, 3:46:41 PM
