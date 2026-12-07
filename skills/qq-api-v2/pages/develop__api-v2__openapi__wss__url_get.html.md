---
title: 获取通用 WSS 接入点
url: https://bot.q.qq.com/wiki/develop/api-v2/openapi/wss/url_get.html
section: api-v2/openapi/wss
---

# 获取通用 WSS 接入点

### 接口

GET /gateway

### 功能描述

用于获取 WSS 接入地址，通过该地址可建立 `websocket` 长连接。

### Content-Type

application/json

### 返回

返回一个用于连接 `websocket` 的地址。

### 错误码

详见[错误码](https://bot.q.qq.com/wiki/develop/api-v2/openapi/error/error.html)。

### 示例

响应数据包

{
  "url": "wss://api.bot.qq.com/websocket/"
}
