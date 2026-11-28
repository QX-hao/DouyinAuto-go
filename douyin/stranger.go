package douyin

import (
	"context"
	"net/http"
	"strings"

	"douyin-auto-go/proto/stranger"
	"google.golang.org/protobuf/proto"
)

const strangerConversationPath = "/v1/stranger/get_conversation_list"

func (s *SDK) FetchStrangerMessages(ctx context.Context, count int) ([]StrangerMessageInfo, error) {
	if count < 0 || count > 100 {
		return nil, newError(ErrInvalidParameter, "count must be between 0 and 100", nil)
	}
	if count == 0 {
		count = 20
	}
	if strings.TrimSpace(s.config.StrangerRequestTemplateBase64) == "" {
		return nil, newError(ErrConfigMissing, "stranger request protobuf template is required", nil)
	}
	data, err := decodeBase64(s.config.StrangerRequestTemplateBase64)
	if err != nil {
		return nil, err
	}
	request := &stranger.DyStrangerConversationRequest{}
	if err := proto.Unmarshal(data, request); err != nil {
		return nil, wrapError(ErrMessageFormat, "decode stranger request template", err)
	}
	if request.Body == nil {
		request.Body = &stranger.GetStrangerConversationBody{}
	}
	if request.Body.Query_1000 == nil {
		request.Body.Query_1000 = &stranger.ConversationQuery{}
	}
	request.Body.Query_1000.Count = int32(count)
	requestBytes, err := proto.Marshal(request)
	if err != nil {
		return nil, wrapError(ErrMessageFormat, "encode stranger request", err)
	}

	ctx, cancel := timeoutContext(ctx, s.config.ConnectTimeout)
	defer cancel()
	endpoint := joinBaseURL(s.config.APIBaseURL, strangerConversationPath)
	headers := headerMap(s.config)
	headers["Accept"] = "application/x-protobuf"
	headers["Content-Type"] = "application/x-protobuf"
	resp, body, err := s.sender.http.do(ctx, http.MethodPost, endpoint, strings.NewReader(string(requestBytes)), headers)
	if err != nil {
		return nil, err
	}
	if err := checkHTTPStatus(resp.StatusCode, "fetch stranger messages"); err != nil {
		return nil, err
	}
	result := &stranger.DyStrangerMsgResponse{}
	if err := proto.Unmarshal(body, result); err != nil {
		return nil, wrapError(ErrMessageFormat, "decode stranger response", err)
	}
	if result.GetStatus() != "OK" {
		return nil, newError(ErrMessageSendFailed, "fetch stranger messages failed: "+result.GetStatus(), nil)
	}
	var messages []StrangerMessageInfo
	for _, item := range result.GetData().GetMessageInfo().GetContent() {
		users := item.GetUsers()
		message := StrangerMessageInfo{
			ConversationShortID: item.GetConversationShortId(),
			ConversationID:      item.GetConversationId(),
			ContentJSON:         item.GetDetail().GetTextContent(),
		}
		if len(users) > 0 {
			message.ReceiverID = users[0].GetUserId()
			message.ReceiverSecUID = users[0].GetSecUid()
		}
		if len(users) > 1 {
			message.SenderID = users[1].GetUserId()
			message.SenderSecUID = users[1].GetSecUid()
		}
		messages = append(messages, message)
	}
	return messages, nil
}
