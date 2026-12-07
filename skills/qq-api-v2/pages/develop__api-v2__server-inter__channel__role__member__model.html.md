---
title: 成员对象(Member)
url: https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/role/member/model.html
section: api-v2/server-inter/channel/role/member
---

# 成员对象(Member)

## Member[](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/manage/user/model.html#user)[](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/role/member/role_model.html#DefaultRoles)

| 字段名 | 类型 | 描述 |
| --- | --- | --- |
| user | User | 用户的频道基础信息，只有成员相关接口中会填充此信息 |
| nick | string | 用户的昵称 |
| roles | string 数组 | 用户在频道内的身份组ID, 默认值可参考DefaultRoles |
| joined_at | ISO8601 timestamp | 用户加入频道的时间 |

## MemberWithGuildID[](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/manage/user/model.html#user)

| 字段名 | 类型 | 描述 |
| --- | --- | --- |
| guild_id | string | 频道id |
| user | User | 用户的频道基础信息 |
| nick | string | 用户的昵称 |
| roles | string 数组 | 用户在频道内的身份 |
| joined_at | ISO8601 timestamp | 用户加入频道的时间 |

上次更新:11/22/2023, 4:19:57 PM
