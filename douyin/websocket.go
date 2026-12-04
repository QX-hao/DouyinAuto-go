package douyin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"douyin-auto-go/proto/chat"
	"github.com/gorilla/websocket"
	utls "github.com/refraction-networking/utls"
	"google.golang.org/protobuf/proto"
)

type MessageListener func(Message)
type MessageErrorListener func(error)
type ConnectionListener func(ConnectionStatus)
type ConnectionErrorListener func(error)

const (
	websocketDevicePlatform = "douyin_pc"
	websocketVersionCode    = "360000"
)

var websocketSubprotocols = []string{"binary", "base64", "pbbp2"}

type websocketClient struct {
	config Config

	mu      sync.RWMutex
	conn    *websocket.Conn
	status  ConnectionStatus
	cancel  context.CancelFunc
	stopped bool

	onMessage      MessageListener
	onMessageError MessageErrorListener
	onStatus       ConnectionListener
	onError        ConnectionErrorListener
}

func newWebsocketClient(config Config) *websocketClient {
	return &websocketClient{config: config, status: StatusDisconnected}
}

func (w *websocketClient) setListeners(onMessage MessageListener, onMessageError MessageErrorListener, onStatus ConnectionListener, onError ConnectionErrorListener) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onMessage = onMessage
	w.onMessageError = onMessageError
	w.onStatus = onStatus
	w.onError = onError
}

func (w *websocketClient) currentStatus() ConnectionStatus {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.status
}

func (w *websocketClient) setStatus(status ConnectionStatus) {
	w.mu.Lock()
	changed := w.status != status
	w.status = status
	listener := w.onStatus
	w.mu.Unlock()
	if changed && listener != nil {
		listener(status)
	}
}

func (w *websocketClient) Connect(ctx context.Context) error {
	w.mu.Lock()
	if w.status == StatusConnected || w.status == StatusConnecting {
		w.mu.Unlock()
		return nil
	}
	if w.cancel != nil {
		w.cancel()
	}
	connectionContext, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.stopped = false
	w.mu.Unlock()

	w.setStatus(StatusConnecting)
	conn, err := w.dial(connectionContext)
	if err != nil {
		w.setStatus(StatusFailed)
		w.notifyError(wrapError(ErrConnectionFailed, "connect websocket", err))
		return wrapError(ErrConnectionFailed, "connect websocket", err)
	}
	w.mu.Lock()
	w.conn = conn
	w.mu.Unlock()
	w.setStatus(StatusConnected)
	go w.run(connectionContext)
	return nil
}

func (w *websocketClient) Disconnect() error {
	w.mu.Lock()
	w.stopped = true
	cancel := w.cancel
	conn := w.conn
	w.conn = nil
	w.cancel = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	w.setStatus(StatusDisconnected)
	return nil
}

func (w *websocketClient) dial(ctx context.Context) (*websocket.Conn, error) {
	u, err := url.Parse(w.config.WebSocketURL)
	if err != nil {
		return nil, err
	}
	query := u.Query()
	if w.config.AccessKey != "" {
		query.Set("access_key", w.config.AccessKey)
	}
	query.Set("fpid", "9")
	query.Set("aid", "6383")
	query.Set("device_id", w.config.DeviceID)
	query.Set("device_platform", websocketDevicePlatform)
	query.Set("version_code", websocketVersionCode)
	u.RawQuery = query.Encode()
	dialer := websocket.Dialer{
		HandshakeTimeout: w.config.ConnectTimeout,
		Subprotocols:     websocketSubprotocols,
		NetDialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialUTLS(ctx, network, addr, u.Hostname())
		},
	}
	header := http.Header{}
	header.Set("Cookie", w.config.cookieHeader())
	header.Set("User-Agent", w.config.UserAgent)
	header.Set("Origin", "https://www.douyin.com")
	conn, response, err := dialer.DialContext(ctx, u.String(), header)
	if err != nil {
		if response != nil {
			return nil, fmt.Errorf("websocket handshake status %s: %w", response.Status, err)
		}
		return nil, err
	}
	return conn, nil
}

const websocketALPN = "http/1.1"

func dialUTLS(ctx context.Context, network, addr, serverName string) (net.Conn, error) {
	return dialUTLSWithConfig(ctx, network, addr, webSocketTLSConfig(serverName))
}

func dialUTLSWithConfig(ctx context.Context, network, addr string, config *utls.Config) (net.Conn, error) {
	tcpConn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}

	tlsConn := utls.UClient(tcpConn, config, utls.HelloChrome_Auto)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = tlsConn.Close()
		return nil, err
	}
	return tlsConn, nil
}

func webSocketTLSConfig(serverName string) *utls.Config {
	return &utls.Config{
		ServerName: serverName,
		NextProtos: []string{websocketALPN},
	}
}

func (w *websocketClient) run(ctx context.Context) {
	w.mu.RLock()
	conn := w.conn
	w.mu.RUnlock()
	if conn == nil {
		return
	}
	conn.SetReadLimit(8 << 20)
	_ = conn.SetReadDeadline(time.Now().Add(w.config.MessageTimeout))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(w.config.MessageTimeout))
	})

	readDone := make(chan error, 1)
	go func() {
		for {
			messageType, payload, err := conn.ReadMessage()
			if err != nil {
				readDone <- err
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(w.config.MessageTimeout))
			switch messageType {
			case websocket.TextMessage:
				// The reference client receives a "hi" text heartbeat reply.
			case websocket.BinaryMessage:
				w.handleBinary(payload)
			}
		}
	}()

	ticker := time.NewTicker(w.config.HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = conn.Close()
			return
		case err := <-readDone:
			if ctx.Err() == nil {
				w.notifyError(err)
			}
			_ = conn.Close()
			w.handleClosed(ctx)
			return
		case <-ticker.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(w.config.ConnectTimeout)); err != nil {
				_ = conn.Close()
				w.handleClosed(ctx)
				return
			}
			if err := conn.WriteMessage(websocket.TextMessage, []byte("hi")); err != nil {
				_ = conn.Close()
				w.handleClosed(ctx)
				return
			}
		}
	}
}

func (w *websocketClient) handleClosed(ctx context.Context) {
	w.mu.RLock()
	stopped := w.stopped
	conn := w.conn
	w.mu.RUnlock()
	if conn != nil {
		w.mu.Lock()
		if w.conn == conn {
			w.conn = nil
		}
		w.mu.Unlock()
	}
	w.setStatus(StatusDisconnected)
	if stopped || !w.config.AutoReconnect || ctx.Err() != nil {
		return
	}
	go w.reconnect(ctx)
}

func (w *websocketClient) reconnect(ctx context.Context) {
	for attempt := 0; attempt < w.config.MaxReconnectAttempts; attempt++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(reconnectDelay(attempt)):
		}
		w.setStatus(StatusReconnecting)
		conn, err := w.dial(ctx)
		if err == nil {
			w.mu.Lock()
			if w.stopped {
				w.mu.Unlock()
				_ = conn.Close()
				return
			}
			w.conn = conn
			w.mu.Unlock()
			w.setStatus(StatusConnected)
			go w.run(ctx)
			return
		}
		w.notifyError(wrapError(ErrConnectionFailed, "reconnect websocket", err))
	}
	w.setStatus(StatusFailed)
}

func reconnectDelay(attempt int) time.Duration {
	delay := time.Second << attempt
	if delay > 30*time.Second {
		return 30 * time.Second
	}
	return delay
}

func (w *websocketClient) notifyError(err error) {
	w.mu.RLock()
	listener := w.onError
	w.mu.RUnlock()
	if listener != nil {
		listener(err)
	}
}

func (w *websocketClient) notifyMessageError(err error) {
	w.mu.RLock()
	listener := w.onMessageError
	w.mu.RUnlock()
	if listener != nil {
		listener(err)
	}
}

func (w *websocketClient) handleBinary(data []byte) {
	frame := &chat.PushFrame{}
	if err := proto.Unmarshal(data, frame); err != nil {
		w.notifyMessageError(wrapError(ErrMessageFormat, "decode websocket push frame", err))
		return
	}
	payloadType := strings.ToLower(strings.TrimSpace(frame.GetPayloadType()))
	if payloadType == "text/json" {
		// Douyin sends control frames such as empty text/json payloads. They
		// are valid PushFrames, but they do not contain a chat Response.
		return
	}
	if len(frame.GetPayload()) == 0 {
		return
	}
	result := &chat.Response{}
	if err := proto.Unmarshal(frame.GetPayload(), result); err != nil {
		w.notifyMessageError(wrapError(ErrMessageFormat, fmt.Sprintf(
			"decode websocket response payload (encoding=%q type=%q length=%d)",
			frame.GetPayloadEncoding(), frame.GetPayloadType(), len(frame.GetPayload()),
		), err))
		return
	}
	notify := result.GetBody().GetHasNewMessageNotify()
	if notify == nil || notify.GetMessage() == nil {
		return
	}
	message := notify.GetMessage()
	if message.GetMessageType() == 50001 {
		return
	}
	content := map[string]any{}
	if raw := message.GetContent(); raw != "" {
		if err := json.Unmarshal([]byte(raw), &content); err != nil {
			content = map[string]any{"raw": raw}
		}
	}
	converted := Message{
		MessageID:           fmt.Sprintf("%d", message.GetServerMessageId()),
		ConversationID:      message.GetConversationId(),
		ConversationShortID: message.GetConversationShortId(),
		SenderID:            message.GetSender(),
		Content:             content,
		RawContent:          message.GetContent(),
		MessageType:         message.GetMessageType(),
		Timestamp:           time.Now(),
		SenderSecUID:        message.GetSecSender(),
		MsgType:             "text",
	}
	w.mu.RLock()
	listener := w.onMessage
	w.mu.RUnlock()
	if listener != nil {
		listener(converted)
	}
}

var errWebsocketClosed = errors.New("websocket closed")
