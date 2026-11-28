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

### 浏览器中转模式

如果 Go 直接建立 WebSocket 时遇到握手 `400`，可以把连接模式切换为
`browser`。此模式由已经登录抖音的真实浏览器建立上游 WebSocket，浏览器扩展
只把 IM WebSocket 的二进制帧转发到本机 Go relay，Go 继续复用现有的 PushFrame
和 protobuf 解码逻辑：

```yaml
connection_mode: browser
browser_relay_listen_addr: 127.0.0.1:18765
browser_relay_path: /relay
browser_relay_token: ""
```

监听消息时，浏览器模式不要求把 Cookie、`session_id`、`access_key` 或
`device_id` 复制到 Go 配置；登录态留在浏览器中。安装和加载扩展的步骤见
[`browser/README.md`](browser/README.md)。relay 默认只绑定 loopback，不能改成
公网地址；如果需要额外保护，可以在 Go 配置和 `browser/content.js` 中设置同一
个本地 token。

浏览器模式只替代“接收实时消息”的 WebSocket 链路，现有的发送消息和 Web API
仍然使用 Go 的 HTTP 实现，因此发送操作仍需要对应的 Cookie、签名参数和 protobuf
请求模板。

CLI 支持 JSON/YAML 文件和环境变量。常用环境变量如下：

```text
DOUYIN_SESSION_ID
DOUYIN_USER_ID
DOUYIN_CONNECTION_MODE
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
DOUYIN_BROWSER_RELAY_LISTEN_ADDR
DOUYIN_BROWSER_RELAY_PATH
DOUYIN_BROWSER_RELAY_TOKEN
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

## 本地检查

```bash
gofmt -w cmd douyin proto
go test ./...
go vet ./...
go test -race ./...
```

尚未配置远程 Git 地址。后续如果需要推送到自己的 GitHub 仓库，可在确认项目内容不含运行时凭据后再添加 remote。
