# callback-server

智研告警回调中转服务，参考文档 <https://iwiki.woa.com/p/4007004460>。

## 当前能力

- 接收 POST + JSON 告警回调（曲线告警 / 事件告警）
- 完整打印请求方法、URL、Header、Body（原始 + 美化 JSON）
- 始终返回成功响应 `{"msg":"ok","code":0}`，不阻塞告警链路
- 健康检查 `GET /healthz`

## 运行

```bash
cd callback-server
go run . -addr :9000 -path /callback
```

参数：

- `-addr` 监听地址，默认 `:9000`
- `-path` 回调路径，默认 `/callback`

## 本地自测

```bash
curl -X POST http://127.0.0.1:9000/callback \
  -H 'Content-Type: application/json' \
  -d '{"event_id":"x1","event_type":"curve","level":2,"content":"test"}'
```

期望响应：

```json
{"msg":"ok","code":0}
```

## 协议速览

### 响应结构

```json
{
  "msg": "ok",
  "code": 0,
  "data": {
    "isSendAlarm": "send | down_send | not_send",
    "receivers": "user1;user2",
    "customize_data": "...",
    "customize_type": "url | text | urlencode",
    "receiver_rtx_group": "group1;group2"
  }
}
```

`code=0` 成功，非 0 视为失败（按文档失败不影响告警自然流程）；`data` 字段全部可选，不输出即按默认流程处理。

## 注意

- 智研服务部署在 IDC 网络，回调服务必须与 IDC 互通（详见 <https://iwiki.woa.com/p/372684313>）。
- 支持的回调地址类型：域名、IP、北极星服务名（`polaris://service_name/callback`）。
