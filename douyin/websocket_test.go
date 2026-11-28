package douyin

import (
	"testing"
	"time"

	"douyin-auto-go/proto/chat"
	"google.golang.org/protobuf/proto"
)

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
	frame, err := proto.Marshal(&chat.PushFrame{Payload: responsePayload})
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

func TestWebSocketBinaryMessageSkipsNonProtobufPayload(t *testing.T) {
	client := newWebsocketClient(Config{}.WithDefaults())
	errors := make(chan error, 1)
	client.setListeners(nil, func(err error) {
		errors <- err
	}, nil, nil)

	frame, err := proto.Marshal(&chat.PushFrame{
		PayloadEncoding: "utf-8",
		PayloadType:     "text/json",
		Payload:         []byte(`{"type":"control"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	client.handleBinary(frame)

	select {
	case err := <-errors:
		t.Fatalf("unexpected decode error for non-protobuf payload: %v", err)
	default:
	}
}
