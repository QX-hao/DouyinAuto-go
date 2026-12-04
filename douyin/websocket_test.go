package douyin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"douyin-auto-go/proto/chat"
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
