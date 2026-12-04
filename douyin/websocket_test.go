package douyin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"douyin-auto-go/proto/chat"
	"github.com/gorilla/websocket"
	utls "github.com/refraction-networking/utls"
	"google.golang.org/protobuf/proto"
)

func TestDialUTLSUsesChromeProfileAndHTTP11(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()

	tlsConfig := webSocketTLSConfig("localhost")
	tlsConfig.InsecureSkipVerify = true // local httptest certificate only
	conn, err := dialUTLSWithConfig(context.Background(), "tcp", server.Listener.Addr().String(), tlsConfig)
	if err != nil {
		t.Fatalf("dial with uTLS: %v", err)
	}
	defer conn.Close()

	tlsConn, ok := conn.(*utls.UConn)
	if !ok {
		t.Fatalf("expected uTLS connection, got %T", conn)
	}
	state := tlsConn.ConnectionState()
	if !state.HandshakeComplete {
		t.Fatal("expected completed TLS handshake")
	}
	if state.NegotiatedProtocol != websocketALPN {
		t.Fatalf("expected ALPN %q, got %q", websocketALPN, state.NegotiatedProtocol)
	}
}

func TestWebSocketDialUsesBrowserHandshakeParameters(t *testing.T) {
	type handshake struct {
		query       map[string]string
		protocols   string
		subprotocol string
		err         error
	}

	observed := make(chan handshake, 1)
	upgrader := websocket.Upgrader{
		Subprotocols: []string{"pbbp2"},
		CheckOrigin:  func(*http.Request) bool { return true },
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		conn, err := upgrader.Upgrade(writer, request, nil)
		if err != nil {
			observed <- handshake{err: err}
			return
		}
		defer conn.Close()
		observed <- handshake{
			query: map[string]string{
				"access_key":      request.URL.Query().Get("access_key"),
				"aid":             request.URL.Query().Get("aid"),
				"device_id":       request.URL.Query().Get("device_id"),
				"device_platform": request.URL.Query().Get("device_platform"),
				"fpid":            request.URL.Query().Get("fpid"),
				"version_code":    request.URL.Query().Get("version_code"),
			},
			protocols:   request.Header.Get("Sec-WebSocket-Protocol"),
			subprotocol: conn.Subprotocol(),
		}
	}))
	defer server.Close()

	config := Config{
		AccessKey:      "access-key",
		DeviceID:       "device-id",
		UserAgent:      "test-agent",
		WebSocketURL:   "ws" + strings.TrimPrefix(server.URL, "http"),
		ConnectTimeout: time.Second,
	}.WithDefaults()
	client := newWebsocketClient(config)
	conn, err := client.dial(context.Background())
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer conn.Close()

	select {
	case result := <-observed:
		if result.err != nil {
			t.Fatalf("upgrade websocket: %v", result.err)
		}
		for key, want := range map[string]string{
			"access_key":      "access-key",
			"aid":             "6383",
			"device_id":       "device-id",
			"device_platform": websocketDevicePlatform,
			"fpid":            "9",
			"version_code":    websocketVersionCode,
		} {
			if got := result.query[key]; got != want {
				t.Errorf("query %s = %q, want %q", key, got, want)
			}
		}
		if want := strings.Join(websocketSubprotocols, ", "); result.protocols != want {
			t.Errorf("Sec-WebSocket-Protocol = %q, want %q", result.protocols, want)
		}
		if result.subprotocol != "pbbp2" {
			t.Errorf("negotiated subprotocol = %q, want %q", result.subprotocol, "pbbp2")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for websocket handshake")
	}
}

func TestWebSocketBinaryMessageDecode(t *testing.T) {
	client := newWebsocketClient(Config{}.WithDefaults())
	messages := make(chan Message, 1)
	errors := make(chan error, 1)
	client.setListeners(func(message Message) {
		messages <- message
	}, func(err error) {
		errors <- err
	}, nil, nil)

	responsePayload, err := proto.Marshal(&chat.Response{
		Body: &chat.ResponseBody{
			HasNewMessageNotify: &chat.NewMessageNotify{
				Message: &chat.MessageBody{
					ConversationId:      "conversation",
					ConversationShortId: 42,
					ServerMessageId:     99,
					MessageType:         7,
					Sender:              123,
					SecSender:           "sec-sender",
					Content:             `{"text":"hello"}`,
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	frame, err := proto.Marshal(&chat.PushFrame{
		PayloadType: "application/x-protobuf",
		Payload:     responsePayload,
	})
	if err != nil {
		t.Fatal(err)
	}
	client.handleBinary(frame)

	select {
	case message := <-messages:
		if message.MessageID != "99" || message.ConversationID != "conversation" || message.SenderSecUID != "sec-sender" {
			t.Fatalf("unexpected decoded message: %+v", message)
		}
		if stringValue(message.Content["text"]) != "hello" {
			t.Fatalf("unexpected decoded content: %+v", message.Content)
		}
	case err := <-errors:
		t.Fatalf("unexpected decode error: %v", err)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for decoded message")
	}
}

func TestWebSocketBinaryMessageDecodeReportsMalformedFrame(t *testing.T) {
	client := newWebsocketClient(Config{}.WithDefaults())
	errors := make(chan error, 1)
	client.setListeners(nil, func(err error) {
		errors <- err
	}, nil, nil)
	client.handleBinary([]byte{0xff})

	select {
	case err := <-errors:
		if err == nil {
			t.Fatal("expected malformed frame error")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for malformed frame error")
	}
}

func TestWebSocketJSONStatusFrameIsIgnored(t *testing.T) {
	client := newWebsocketClient(Config{}.WithDefaults())
	errors := make(chan error, 1)
	client.setListeners(nil, func(err error) {
		errors <- err
	}, nil, nil)

	payload, err := json.Marshal(map[string]any{
		"msg_type":      1,
		"status_code":   0,
		"toast_content": "",
		"update_time":   123,
	})
	if err != nil {
		t.Fatal(err)
	}
	frame, err := proto.Marshal(&chat.PushFrame{
		PayloadEncoding: "",
		PayloadType:     "text/json",
		Payload:         payload,
	})
	if err != nil {
		t.Fatal(err)
	}

	client.handleBinary(frame)

	select {
	case err := <-errors:
		t.Fatalf("unexpected JSON status frame error: %v", err)
	default:
	}
}

func TestWebSocketEmptyJSONStatusFrameIsIgnored(t *testing.T) {
	client := newWebsocketClient(Config{}.WithDefaults())
	errors := make(chan error, 1)
	client.setListeners(nil, func(err error) {
		errors <- err
	}, nil, nil)

	frame, err := proto.Marshal(&chat.PushFrame{PayloadType: "text/json"})
	if err != nil {
		t.Fatal(err)
	}

	client.handleBinary(frame)

	select {
	case err := <-errors:
		t.Fatalf("unexpected empty JSON status frame error: %v", err)
	default:
	}
}
