# DouyinAuto-go

## 当前能力

当前 Go 包 `douyin` 已覆盖参考项目的主要调用链：

- WebSocket 连接、心跳、断线重连和 PushFrame/Response 解码；
- 文本、图片、动态表情、视频卡片、视频、音频和分享消息；
- 创建会话以及向陌生人发送消息；
- 用户信息、用户作品、评论发布和评论列表；
- 私信图片上传、评论图片上传和上传后发送/评论；
- AWS4 上传签名、BD Ticket Guard 和 `x-tt-session-dtrait` 的 Go 实现框架；
- protobuf 请求/响应模型和本地 HTTP/上传测试。

接口是非官方 Web/IM 接口，参数、签名、风控策略和 protobuf 模板都可能随抖音网页版本变化。请只在自己有权使用的账号和测试环境中验证，并遵守抖音的服务条款。

## A-Bogus 签名说明

A-Bogus 的两个自定义 64 字节编码表会随网页实现变化。Go 版本内置了与当前参考实现匹配的公开 `s3/s4` 编码表；这两张表不是账号 Cookie、session、token 或私钥。编码表来源于公开的 [ylcangel/douyin_sign](https://github.com/ylcangel/douyin_sign) Apache-2.0 实现，并且允许运行时覆盖。

需要访问带 A-Bogus 的 Web API 时，默认配置即可使用内置表；如果网页版本发生变化，可以在 `douyin.Config` 中选择：

1. 提供 `ABogusGenerator`，接入自己维护的兼容签名实现；
2. 提供 `ABogusAlphabet0` 和 `ABogusAlphabet1`，覆盖内置表并使用 Go 算法实现。

如果自定义表长度或字符重复，签名 Web API 会返回明确的配置错误，不会发送空签名。`GenerateABogus` 使用内置表，`GenerateABogusWithAlphabets` 用于版本化覆盖。

CLI 还支持 `-abogus-command` 或 `DOUYIN_ABOGUS_COMMAND`。外部程序从 stdin 接收：

```json
{"params":"...","user_agent":"..."}
```

stdout 可以是裸签名，也可以是 `{"a_bogus":"..."}`。调用外部程序时使用参数数组而不是 shell，避免把 Cookie 或签名参数交给 shell 展开。

## 配置

账号相关字段不会在源码中提供默认值。最小配置需要 `SessionID` 和 `UserID`；真实 Web API 还需要可用的 Cookie，以及参考客户端捕获的 protobuf 模板（发送消息、创建会话、陌生人消息分别配置）。当前网页版本若不再接受内置 A-Bogus 表，再通过自定义签名器或覆盖表更新。模板和 Cookie 属于运行时配置，不要提交到 Git。

CLI 支持 JSON/YAML 文件和环境变量。常用环境变量如下：

```text
DOUYIN_SESSION_ID
DOUYIN_USER_ID
DOUYIN_COOKIE
DOUYIN_MS_TOKEN
DOUYIN_VERIFY_FP
DOUYIN_FP
DOUYIN_WEB_ID
DOUYIN_UIFID
DOUYIN_TS_SIGN
DOUYIN_TICKET
DOUYIN_CERTIFICATE_PEM
DOUYIN_PUBLIC_KEY_PEM
DOUYIN_PRIVATE_KEY_PEM
DOUYIN_DTRAIT
DOUYIN_DTRAIT_RSA_PUBLIC_KEY_PEM
DOUYIN_SEND_REQUEST_TEMPLATE_BASE64
DOUYIN_CREATE_CONVERSATION_TEMPLATE_BASE64
DOUYIN_STRANGER_REQUEST_TEMPLATE_BASE64
DOUYIN_ABOGUS_ALPHABET0
DOUYIN_ABOGUS_ALPHABET1
DOUYIN_AUTO_RECONNECT
DOUYIN_MAX_RECONNECT_ATTEMPTS
DOUYIN_ABOGUS_COMMAND
```

如果不直接提供 `DOUYIN_MS_TOKEN`，也可以在 Go API 中配置 `MsTokenConfig` 或 `MsTokenProvider`。其中 endpoint、magic、version、dataType 和 strData 必须由你自己的运行时配置提供；SDK 不保存参考项目中的 msToken bootstrap 参数，也不会在失败时伪造 token。

时间配置使用 Go duration 格式，例如 `10s`、`30s` 或 `14h`。配置文件可以写成：

```yaml
session_id: ""
user_id: ""
cookie: ""
heartbeat_interval: 10s
connect_timeout: 30s
message_timeout: 14h
auto_reconnect: true
max_reconnect_attempts: 5
```

建议把敏感字段放在未纳入版本控制的本地文件，或通过环境变量传入；不要把真实 Cookie、session、token、私钥、证书和请求捕获模板写入 README、测试或提交记录。

## CLI

监听 WebSocket 并把收到的消息以 JSON 输出：

```bash
DOUYIN_SESSION_ID='...' \
DOUYIN_USER_ID='...' \
DOUYIN_ABOGUS_COMMAND='/path/to/your/signer' \
go run ./cmd/douyin-auto -listen
```

发送一条文本消息：

```bash
go run ./cmd/douyin-auto \
  -config ./config.local.yaml \
  -send '测试消息' \
  -conversation-id '0:1:...' \
  -conversation-short-id 123456789
```

CLI 只负责加载配置、连接和调用 SDK；它不会打印 Cookie、私钥或签名器配置。

## 自动续火花

`cmd/douyin-spark` 是一个独立的长期运行 CLI，与用于调试的
`cmd/douyin-auto` 分开。它只处理配置文件 `spark.targets` 中列出的用户，
未列出的用户不会被自动回复。

在本地配置文件中增加：

```yaml
spark:
  state_db: "data/spark.db"
  check_interval: 1m
  default_message: "今天也别忘了续火花"
  # 每次执行 CLI 启动进程时立即发送一次；频繁重启可能产生重复消息。
  send_on_start: false
  # 收到目标用户的新消息后立即回复；相同 message_id 不会重复回复。
  reply_on_message: false
  daily_at: "08:00"
  timezone: "Asia/Shanghai"
  max_retries: 3
  retry_backoff: 30s
  targets:
    - user_id: "目标用户的 sender_id"
      enabled: true
      # message: "可选，覆盖默认消息"
      # conversation_id: "可选；收到目标消息后也会自动记录"
      # conversation_short_id: 0
```

目标用户的 `user_id` 使用监听消息中的 `sender_id`，不是
`content.author_id`。程序按 `timezone` 所定义的自然日，在 `daily_at` 指定的时间
为每个目标发送一条消息。收到目标用户的消息只会更新会话 ID、会话短 ID和最后互动
时间，不会把当天的主动发送计划往后推。SQLite 只保存运行状态和发送记录，不保存
Cookie 或完整消息内容。

如果 `send_on_start` 为 `true`，每次执行 `go run ./cmd/douyin-spark` 启动新进程时，
所有已经具备会话信息的启用目标都会立即发送一次；之后仍按 `daily_at` 继续调度。
因此频繁重启可能在同一个自然日发送多次。程序启动时会打印调度参数、目标配置、
触发原因、计划时间、发送时间和下一次发送时间。

如果 `reply_on_message` 为 `true`，检测到目标用户的新消息后会立即发送配置的消息，
并继续保留每天 `daily_at` 的定时发送。设置为 `false` 时只关闭即时回复，不会关闭
每日定时发送。

如果程序在当天的 `daily_at` 之后才启动，或者刚收到目标的第一条消息才学到会话
信息，会立即补发当天的一条；发送成功后安排到下一个自然日的 `daily_at`。因此，
在 `send_on_start: false` 时，程序持续运行、会话信息可用且发送最终成功的前提下，
每个自然日最多一条、至少一条。开启 `send_on_start` 后，每次启动会额外发送一次，
因此同一个自然日可能超过一条。网络长期不可用、进程停止或账号无法发送时，任何
程序都不能对外部发送结果作绝对保证；`max_retries` 和 `retry_backoff` 用于这种
情况下的重试。

启动：

```bash
go run ./cmd/douyin-spark -config ./config.local.yaml
```

首次启动时，如果配置已经提供 `conversation_id` 和 `conversation_short_id`，程序
可以直接按每日计划发送；否则需要先收到目标用户的消息来学习会话信息。若首次
学习发生在当天计划时间之后，程序会立即补发当天消息。

## 本地检查

```bash
gofmt -w cmd douyin proto
go test ./...
go vet ./...
go test -race ./...
```

尚未配置远程 Git 地址。后续如果需要推送到自己的 GitHub 仓库，可在确认项目内容不含运行时凭据后再添加 remote。
