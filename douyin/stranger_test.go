package douyin

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"douyin-auto-go/proto/stranger"
	"google.golang.org/protobuf/proto"
)

func TestFetchStrangerMessages(t *testing.T) {
	templateBytes, err := proto.Marshal(&stranger.DyStrangerConversationRequest{
		Body: &stranger.GetStrangerConversationBody{
			Query_1000: &stranger.ConversationQuery{Cursor: 0, Count: 1, ShowTotalUnread: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != strangerConversationPath {
			http.NotFound(writer, request)
			return
		}
		var received stranger.DyStrangerConversationRequest
		if err := proto.Unmarshal(readBody(t, request), &received); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if received.GetBody().GetQuery_1000().GetCount() != 7 {
			t.Errorf("unexpected count: %d", received.GetBody().GetQuery_1000().GetCount())
		}
		response := &stranger.DyStrangerMsgResponse{
			Status: "OK",
			Data: &stranger.MessageData{MessageInfo: &stranger.MessageInfo{Content: []*stranger.MessageContent{{
				ConversationId:      "0:1:123:456",
				ConversationShortId: 456,
				Detail:              &stranger.MessageDetail{TextContent: `{"text":"hi"}`},
				Users:               []*stranger.UserInfo{{UserId: 123, SecUid: "receiver"}, {UserId: 789, SecUid: "sender"}},
			}}}},
		}
		body, _ := proto.Marshal(response)
		writer.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = writer.Write(body)
	}))
	defer server.Close()

	config := testConfig(server.URL, server.Client())
	config.StrangerRequestTemplateBase64 = base64.StdEncoding.EncodeToString(templateBytes)
	sdk, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	messages, err := sdk.FetchStrangerMessages(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].SenderID != 789 || messages[0].ReceiverSecUID != "receiver" {
		t.Fatalf("unexpected messages: %+v", messages)
	}
}

func readBody(t *testing.T, request *http.Request) []byte {
	t.Helper()
	data, err := io.ReadAll(request.Body)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
