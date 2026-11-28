package douyin

import (
	"context"
	"testing"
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
