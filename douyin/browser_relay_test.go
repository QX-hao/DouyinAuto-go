package douyin

import (
	"context"
	"net/http"
	"testing"
	"time"

	"douyin-auto-go/proto/chat"
	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"
)

func TestBrowserRelayAcceptsBrowserOriginAndBinaryFrame(t *testing.T) {
	config := Config{
		ConnectionMode:         ConnectionModeBrowser,
		BrowserRelayListenAddr: "127.0.0.1:0",
		BrowserRelayPath:       "/relay",
		BrowserRelayToken:      "relay-token",
	}.WithDefaults()
	relay := newBrowserRelay(config)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := relay.start(ctx); err != nil {
		t.Fatal(err)
	}
	defer relay.close()

	endpoint := relay.endpoint()
	client, _, err := websocket.DefaultDialer.Dial(endpoint+"?token=relay-token", http.Header{
		"Origin": []string{"https://www.douyin.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	accepted, err := relay.accept(ctx, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer accepted.Close()
	want := []byte{1, 2, 3, 4}
	if err := client.WriteMessage(websocket.BinaryMessage, want); err != nil {
		t.Fatal(err)
	}
	messageType, got, err := accepted.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if messageType != websocket.BinaryMessage {
		t.Fatalf("expected binary message, got %d", messageType)
	}
	if string(got) != string(want) {
		t.Fatalf("unexpected relay payload %v", got)
	}
}

func TestBrowserRelayRejectsWrongOriginAndToken(t *testing.T) {
	config := Config{
		ConnectionMode:         ConnectionModeBrowser,
		BrowserRelayListenAddr: "127.0.0.1:0",
		BrowserRelayPath:       "/relay",
		BrowserRelayToken:      "relay-token",
	}.WithDefaults()
	relay := newBrowserRelay(config)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := relay.start(ctx); err != nil {
		t.Fatal(err)
	}
	defer relay.close()

	for _, testCase := range []struct {
		name   string
		token  string
		origin string
	}{
		{name: "wrong token", token: "wrong", origin: "https://www.douyin.com"},
		{name: "wrong origin", token: "relay-token", origin: "https://example.com"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			_, response, err := websocket.DefaultDialer.Dial(relay.endpoint()+"?token="+testCase.token, http.Header{
				"Origin": []string{testCase.origin},
			})
			if err == nil {
				t.Fatal("expected relay handshake to fail")
			}
			if response == nil || response.StatusCode < 400 {
				t.Fatalf("expected HTTP rejection, response=%v", response)
			}
		})
	}
}

func TestBrowserModeDecodesForwardedPushFrame(t *testing.T) {
	config := Config{
		ConnectionMode:         ConnectionModeBrowser,
		BrowserRelayListenAddr: "127.0.0.1:0",
		BrowserRelayPath:       "/relay",
		BrowserRelayToken:      "relay-token",
		AutoReconnect:          false,
	}.WithDefaults()
	sdk, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	defer sdk.Close()

	messages := make(chan Message, 1)
	sdk.SetMessageListener(func(message Message) { messages <- message })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	connected := make(chan error, 1)
	go func() { connected <- sdk.Connect(ctx) }()

	var endpoint string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		sdk.ws.mu.RLock()
		if sdk.ws.relay != nil {
			endpoint = sdk.ws.relay.endpoint()
		}
		sdk.ws.mu.RUnlock()
		if endpoint != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if endpoint == "" {
		t.Fatal("browser relay did not start")
	}

	client, _, err := websocket.DefaultDialer.Dial(endpoint+"?token=relay-token", http.Header{
		"Origin": []string{"https://www.douyin.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	select {
	case err := <-connected:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for browser relay connection")
	}

	responsePayload, err := proto.Marshal(&chat.Response{
		Body: &chat.ResponseBody{
			HasNewMessageNotify: &chat.NewMessageNotify{
				Message: &chat.MessageBody{
					ConversationId:      "browser-conversation",
					ConversationShortId: 17,
					ServerMessageId:     23,
					MessageType:         7,
					Sender:              29,
					Content:             `{"text":"from browser"}`,
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	frame, err := proto.Marshal(&chat.PushFrame{Payload: responsePayload})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.WriteMessage(websocket.BinaryMessage, frame); err != nil {
		t.Fatal(err)
	}

	select {
	case message := <-messages:
		if message.MessageID != "23" || message.ConversationID != "browser-conversation" {
			t.Fatalf("unexpected message: %+v", message)
		}
		if stringValue(message.Content["text"]) != "from browser" {
			t.Fatalf("unexpected content: %+v", message.Content)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for forwarded message")
	}
}
