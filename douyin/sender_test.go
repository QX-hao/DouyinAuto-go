package douyin

import (
	"context"
	"encoding/base64"
	"regexp"
	"testing"

	"douyin-auto-go/proto/send"
	"google.golang.org/protobuf/proto"
)

func TestMessageOperationsRequireCapturedTemplates(t *testing.T) {
	sdk, err := New(Config{SessionID: "session", UserID: "123"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := sdk.SendMessage(context.Background(), "conversation", 42, "hello", false); err == nil {
		t.Fatal("expected send template configuration error")
	} else if typed, ok := err.(*Error); !ok || typed.Code != ErrConfigMissing {
		t.Fatalf("unexpected send error: %T %v", err, err)
	}

	if _, _, err := sdk.CreateConversation(context.Background(), 456); err == nil {
		t.Fatal("expected create-conversation template configuration error")
	} else if typed, ok := err.(*Error); !ok || typed.Code != ErrConfigMissing {
		t.Fatalf("unexpected create conversation error: %T %v", err, err)
	}
}

func TestBuildRequestBodyRefreshesDynamicMessageFields(t *testing.T) {
	template := &send.DySendMsgRequest{
		SendMessageBody: &send.SendMessageBody{
			SendMessageContent: &send.SendMessageContent{
				ConversationId:      "old-conversation",
				ConversationType:    1,
				ConversationShortId: 123,
				Content:             "old-content",
				MessageType:         7,
				ClientMessageId:     "old-client-id",
				ExtFields: []*send.ExtField{
					{Key: "s:client_message_id", Value: "old-client-id"},
					{Key: "s:stime", Value: "old-stime"},
					{Key: "other", Value: "keep"},
				},
			},
		},
	}
	templateBytes, err := proto.Marshal(template)
	if err != nil {
		t.Fatal(err)
	}

	sender := &messageSender{config: Config{SendRequestTemplateBase64: base64.StdEncoding.EncodeToString(templateBytes)}}
	body, err := sender.buildRequestBody("new-conversation", 987, "new-client-id", "1234567890123.4567", "new-content", 7, false)
	if err != nil {
		t.Fatal(err)
	}
	request := &send.DySendMsgRequest{}
	if err := proto.Unmarshal(body, request); err != nil {
		t.Fatal(err)
	}
	message := request.GetSendMessageBody().GetSendMessageContent()
	if message.GetConversationId() != "new-conversation" || message.GetConversationShortId() != 987 {
		t.Fatalf("conversation fields were not refreshed: %s/%d", message.GetConversationId(), message.GetConversationShortId())
	}
	if message.GetContent() != "new-content" || message.GetClientMessageId() != "new-client-id" {
		t.Fatalf("message fields were not refreshed: %s/%s", message.GetContent(), message.GetClientMessageId())
	}
	if got := message.GetExtFields()[0].GetValue(); got != "new-client-id" {
		t.Fatalf("s:client_message_id = %q, want %q", got, "new-client-id")
	}
	if got := message.GetExtFields()[1].GetValue(); got != "1234567890123.4567" {
		t.Fatalf("s:stime = %q, want refreshed value", got)
	}
	if got := message.GetExtFields()[2].GetValue(); got != "keep" {
		t.Fatalf("unrelated ext field changed: %q", got)
	}
}

func TestNewMessageStimeHasMillisecondsAndSuffix(t *testing.T) {
	if matched, err := regexp.MatchString(`^[0-9]{13}\.[0-9]{4}$`, newMessageStime()); err != nil || !matched {
		t.Fatalf("newMessageStime() has unexpected format: %q", newMessageStime())
	}
}
