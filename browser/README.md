# Browser relay

This directory contains a small Manifest V3 extension for the `browser`
connection mode. It does not read or print cookies. The extension lets the
already logged-in Douyin page create its normal WebSocket, then forwards only
the binary frames from the Douyin IM socket to the Go process on loopback.

## Start the Go listener

Copy `config.yaml.example` to a local config file and use:

```yaml
connection_mode: browser
browser_relay_listen_addr: 127.0.0.1:18765
browser_relay_path: /relay
browser_relay_token: ""
max_reconnect_attempts: 5
auto_reconnect: true
```

For browser-mode message listening, `session_id`, `user_id`, `cookie`,
`access_key`, and `device_id` may remain empty because the logged-in browser
owns the upstream session.

Run:

```bash
go run ./cmd/douyin-auto -config ./config.local.yaml -listen
```

The process waits for the browser extension to connect and prints the relay
address on stderr.

## Load the extension

1. Open `chrome://extensions` (or the equivalent page in a Chromium browser).
2. Enable **Developer mode**.
3. Choose **Load unpacked** and select this `browser/` directory.
4. Open `https://www.douyin.com/` in a tab where the target account is already
   logged in.
5. Reload the tab after the extension is loaded.

The extension must be installed before reloading Douyin so its WebSocket hook
runs before the page creates the IM connection. Keep the tab open while the Go
listener is running.

## Optional relay token

The default loopback-only listener can run with an empty token. If you change
the Go listener address or path, update `relayUrl` in `browser/content.js` as
well. If a token is configured in the Go config, put the same local-only value
in `browser/content.js` as `relayToken` before loading or reloading the
extension. Never expose the relay listener on a public interface, and never
commit a real token or browser credentials.

The relay is for receiving messages. Existing Go HTTP APIs for sending messages
still require their own runtime credentials and captured request templates.
