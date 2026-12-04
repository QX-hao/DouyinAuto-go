package douyin

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"douyin-auto-go/proto/response"
	"douyin-auto-go/proto/send"
	"google.golang.org/protobuf/proto"
)

//go:embed dynamic-emoji-config.json
var dynamicEmojiConfigFS embed.FS

type messageSender struct {
	config Config
	http   *HTTPClient
	emojis map[string]DynamicEmoji
}

func newMessageSender(config Config) (*messageSender, error) {
	data, err := dynamicEmojiConfigFS.ReadFile("dynamic-emoji-config.json")
	if err != nil {
		return nil, wrapError(ErrConfigMissing, "read dynamic emoji configuration", err)
	}
	var values []DynamicEmoji
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, wrapError(ErrConfigInvalid, "decode dynamic emoji configuration", err)
	}
	emojis := make(map[string]DynamicEmoji, len(values))
	for _, value := range values {
		name := strings.TrimSpace(value.DisplayName)
		if name == "" || value.Width <= 0 || value.Height <= 0 {
			return nil, newError(ErrConfigInvalid, "dynamic emoji contains invalid metadata", nil)
		}
		value.DisplayName = name
		emojis[name] = value
	}
	return &messageSender{config: config, http: newHTTPClient(config), emojis: emojis}, nil
}

func newMessageID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s", hex.EncodeToString(bytes[0:4]), hex.EncodeToString(bytes[4:6]), hex.EncodeToString(bytes[6:8]), hex.EncodeToString(bytes[8:10]), hex.EncodeToString(bytes[10:16])), nil
}

func textMessageContent(content string) map[string]any {
	return map[string]any{
		"text":          content,
		"mention_users": []string{},
		"aweType":       700,
		"richTextInfos": []string{},
	}
}

func imageMessageContent(md5, skey, oid string, fileSize, height, width int) map[string]any {
	return map[string]any{
		"resource_url": map[string]any{
			"oid":       oid,
			"skey":      skey,
			"data_size": fileSize,
			"md5":       md5,
		},
		"cover_height": height,
		"cover_width":  width,
		"check_pics":   []string{},
		"md5":          md5,
		"from_gallery": 1,
		"aweType":      2702,
	}
}

func (s *messageSender) SendMessage(ctx context.Context, conversationID string, shortID int64, content string, isGroup bool) (bool, error) {
	return s.send(ctx, conversationID, shortID, content, textMessageContent(content), 7, isGroup)
}

func (s *messageSender) SendImageMessage(ctx context.Context, conversationID string, shortID int64, md5, skey, oid string, fileSize, height, width int, isGroup bool) (bool, error) {
	return s.send(ctx, conversationID, shortID, "", imageMessageContent(md5, skey, oid, fileSize, height, width), 7, isGroup)
}

func (s *messageSender) SendDynamicEmojiMessage(ctx context.Context, conversationID string, shortID int64, name string, isGroup bool) (bool, error) {
	content, err := s.dynamicEmojiContent(name)
	if err != nil {
		return false, err
	}
	return s.send(ctx, conversationID, shortID, "", content, 5, isGroup)
}

func (s *messageSender) SendVideoCardMessage(ctx context.Context, conversationID string, shortID int64, itemID string, isGroup bool) (bool, error) {
	if strings.TrimSpace(itemID) == "" {
		return false, newError(ErrMissingParameter, "item id is required", nil)
	}
	content := map[string]any{"aweType": 800, "itemId": itemID}
	return s.send(ctx, conversationID, shortID, "", content, 7, isGroup)
}

func (s *messageSender) SendVideoMessage(ctx context.Context, conversationID string, shortID int64, videoURL string, isGroup bool) (bool, error) {
	content := textMessageContent("[视频]")
	content["video_url"] = videoURL
	return s.send(ctx, conversationID, shortID, "[视频]", content, 7, isGroup)
}

func (s *messageSender) SendAudioMessage(ctx context.Context, conversationID string, shortID int64, audioURL string, isGroup bool) (bool, error) {
	content := textMessageContent("[语音]")
	content["audio_url"] = audioURL
	return s.send(ctx, conversationID, shortID, "[语音]", content, 7, isGroup)
}

func (s *messageSender) SendShareMessage(ctx context.Context, conversationID string, shortID int64, shareURL, title string, isGroup bool) (bool, error) {
	text := "[分享] " + title
	content := textMessageContent(text)
	content["share_url"] = shareURL
	content["title"] = title
	return s.send(ctx, conversationID, shortID, text, content, 7, isGroup)
}

func (s *messageSender) send(ctx context.Context, conversationID string, shortID int64, content string, data map[string]any, messageType int32, isGroup bool) (bool, error) {
	if strings.TrimSpace(conversationID) == "" {
		return false, newError(ErrMissingParameter, "conversation id is required", nil)
	}
	if shortID == 0 {
		return false, newError(ErrMissingParameter, "conversation short id is required", nil)
	}
	messageID, err := newMessageID()
	if err != nil {
		return false, wrapError(ErrMessageFormat, "create client message id", err)
	}
	contentJSON, err := json.Marshal(data)
	if err != nil {
		return false, wrapError(ErrMessageFormat, "encode message content", err)
	}
	body, err := s.buildRequestBody(conversationID, shortID, messageID, newMessageStime(), string(contentJSON), messageType, isGroup)
	if err != nil {
		return false, err
	}

	params := url.Values{}
	if s.config.MsToken != "" {
		params.Set("msToken", s.config.MsToken)
	}
	if s.config.VerifyFP != "" {
		params.Set("verifyFp", s.config.VerifyFP)
	}
	if s.config.FP != "" {
		params.Set("fp", s.config.FP)
	}
	aBogus, err := s.config.generateABogus(paramsString(params))
	if err != nil {
		return false, err
	}
	params.Set("a_bogus", aBogus)
	endpoint := strings.TrimRight(s.config.APIBaseURL, "/") + "/v1/message/send"
	requestURL := buildURL(endpoint, params)

	ctx, cancel := timeoutContext(ctx, s.config.ConnectTimeout)
	defer cancel()
	resp, dataBytes, err := s.http.do(ctx, http.MethodPost, requestURL, strings.NewReader(string(body)), map[string]string{
		"Accept":          "application/x-protobuf",
		"Accept-Language": "zh-CN,zh;q=0.9",
		"Cache-Control":   "no-cache",
		"Content-Type":    "application/x-protobuf",
		"Origin":          "https://www.douyin.com",
		"Pragma":          "no-cache",
		"Referer":         "https://www.douyin.com/",
		"User-Agent":      s.config.UserAgent,
		"Cookie":          s.config.cookieHeader(),
	})
	if err != nil {
		return false, err
	}
	if err := checkHTTPStatus(resp.StatusCode, "send message"); err != nil {
		return false, err
	}
	result := &response.DySendMsgResponse{}
	if err := proto.Unmarshal(dataBytes, result); err != nil {
		return false, wrapError(ErrMessageFormat, fmt.Sprintf("decode send message response (bytes=%d)", len(dataBytes)), err)
	}
	if result.GetStatusMessage() != "OK" {
		return false, newError(ErrMessageSendFailed, sendResponseErrorMessage(result, len(dataBytes)), nil)
	}
	if extra := result.GetMessageData().GetMessageInfo().GetExtraInfo(); extra != "" {
		var extraData map[string]any
		if err := json.Unmarshal([]byte(extra), &extraData); err == nil {
			statusCode := int(stringNumber(extraData["status_code"]))
			if statusCode != 0 && statusCode != 8101 && statusCode != 7174 {
				return false, newError(ErrMessageSendFailed, fmt.Sprintf("send message failed: status_code=%d", statusCode), nil)
			}
		}
	}
	return true, nil
}

func sendResponseErrorMessage(result *response.DySendMsgResponse, responseBytes int) string {
	messageInfo := result.GetMessageData().GetMessageInfo()
	extraStatusCode := 0
	extraTips := ""
	if extra := messageInfo.GetExtraInfo(); extra != "" {
		var extraData map[string]any
		if err := json.Unmarshal([]byte(extra), &extraData); err == nil {
			extraStatusCode = int(stringNumber(extraData["status_code"]))
			extraTips = stringValue(extraData["tips"])
		}
	}
	return fmt.Sprintf(
		"send message failed: status_message=%q status_code=%d error_code=%d extra_status=%d response_bytes=%d request_id_present=%t message_status=%d extra_status_code=%d extra_tips=%q",
		result.GetStatusMessage(),
		result.GetStatusCode(),
		result.GetErrorCode(),
		result.GetExtraStatus(),
		responseBytes,
		result.GetRequestId() != "",
		messageInfo.GetMessageStatus(),
		extraStatusCode,
		extraTips,
	)
}

func stringNumber(value any) float64 {
	if number, ok := value.(float64); ok {
		return number
	}
	return 0
}

func newMessageStime() string {
	return fmt.Sprintf("%d.%04d", time.Now().UnixMilli(), time.Now().UnixNano()%10000)
}

func (s *messageSender) buildRequestBody(conversationID string, shortID int64, messageID, stime, content string, messageType int32, isGroup bool) ([]byte, error) {
	request := &send.DySendMsgRequest{}
	if strings.TrimSpace(s.config.SendRequestTemplateBase64) == "" {
		return nil, newError(ErrConfigMissing, "send request protobuf template is required", nil)
	}
	data, err := decodeBase64(s.config.SendRequestTemplateBase64)
	if err != nil {
		return nil, err
	}
	if err := proto.Unmarshal(data, request); err != nil {
		return nil, wrapError(ErrMessageFormat, "decode send request template", err)
	}
	s.refreshRequestMetadata(request)
	if request.SendMessageBody == nil {
		request.SendMessageBody = &send.SendMessageBody{}
	}
	if request.SendMessageBody.SendMessageContent == nil {
		request.SendMessageBody.SendMessageContent = &send.SendMessageContent{}
	}
	message := request.SendMessageBody.SendMessageContent
	message.ClientMessageId = messageID
	message.ConversationId = conversationID
	message.ConversationShortId = shortID
	message.ConversationType = 1
	if isGroup {
		message.ConversationType = 2
	}
	message.Content = content
	message.MessageType = messageType
	for _, field := range message.ExtFields {
		switch field.GetKey() {
		case "s:client_message_id":
			field.Value = messageID
		case "s:stime":
			field.Value = stime
		}
	}
	return proto.Marshal(request)
}

func (s *messageSender) refreshRequestMetadata(request *send.DySendMsgRequest) {
	if webID := strings.TrimSpace(s.config.WebID); webID != "" {
		for _, field := range request.Headers {
			switch field.GetFieldName() {
			case "identity_security_device_id", "webid":
				field.FieldValue = webID
			}
		}
	}
	fingerprint := strings.TrimSpace(s.config.FP)
	if fingerprint == "" {
		fingerprint = strings.TrimSpace(s.config.VerifyFP)
	}
	if fingerprint != "" {
		for _, field := range request.Headers {
			if field.GetFieldName() == "fp" {
				field.FieldValue = fingerprint
			}
		}
	}
	if userAgent := strings.TrimSpace(s.config.UserAgent); userAgent != "" {
		for _, field := range request.Headers {
			switch field.GetFieldName() {
			case "user_agent":
				field.FieldValue = userAgent
			case "browser_version":
				field.FieldValue = browserVersionFromUserAgent(userAgent)
			}
		}
	}
}

func browserVersionFromUserAgent(userAgent string) string {
	return strings.TrimPrefix(userAgent, "Mozilla/")
}

func (s *messageSender) CreateConversation(ctx context.Context, sender, receiver int64) (string, int64, error) {
	if sender == 0 || receiver == 0 {
		return "", 0, newError(ErrMissingParameter, "sender and receiver are required", nil)
	}
	if strings.TrimSpace(s.config.CreateConversationTemplateBase64) == "" {
		return "", 0, newError(ErrConfigMissing, "create conversation protobuf template is required", nil)
	}
	request := &send.DySendMsgRequest{}
	data, err := decodeBase64(s.config.CreateConversationTemplateBase64)
	if err != nil {
		return "", 0, err
	}
	if err := proto.Unmarshal(data, request); err != nil {
		return "", 0, wrapError(ErrMessageFormat, "decode create conversation template", err)
	}
	if request.SendMessageBody == nil {
		request.SendMessageBody = &send.SendMessageBody{}
	}
	request.SendMessageBody.CreateSessionRequest = &send.CreateSessionRequest{SessionType: 1, User: []int64{receiver, sender}}
	body, err := proto.Marshal(request)
	if err != nil {
		return "", 0, wrapError(ErrMessageFormat, "encode create conversation request", err)
	}
	endpoint := strings.TrimRight(s.config.APIBaseURL, "/") + "/v2/conversation/create"
	ctx, cancel := timeoutContext(ctx, s.config.ConnectTimeout)
	defer cancel()
	resp, dataBytes, err := s.http.do(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)), map[string]string{
		"Accept":       "application/x-protobuf",
		"Content-Type": "application/x-protobuf",
		"Origin":       "https://www.douyin.com",
		"Referer":      "https://www.douyin.com/",
		"User-Agent":   s.config.UserAgent,
		"Cookie":       s.config.cookieHeader(),
	})
	if err != nil {
		return "", 0, err
	}
	if err := checkHTTPStatus(resp.StatusCode, "create conversation"); err != nil {
		return "", 0, err
	}
	result := &response.DySendMsgResponse{}
	if err := proto.Unmarshal(dataBytes, result); err != nil {
		return "", 0, wrapError(ErrMessageFormat, "decode create conversation response", err)
	}
	if result.GetStatusMessage() != "OK" {
		return "", 0, newError(ErrConversationCreate, "create conversation failed: "+result.GetStatusMessage(), nil)
	}
	info := result.GetMessageData().GetCreateInfo().GetInfo()
	if info == nil || info.GetConversationId() == "" || info.GetConversationShortId() == 0 {
		return "", 0, newError(ErrResponseFormat, "create conversation response has no conversation info", nil)
	}
	return info.GetConversationId(), info.GetConversationShortId(), nil
}

func (s *messageSender) dynamicEmojiContent(name string) (map[string]any, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, newError(ErrMissingParameter, "dynamic emoji name is required", nil)
	}
	emoji, ok := s.emojis[name]
	if !ok {
		return nil, newError(ErrInvalidParameter, "unsupported dynamic emoji: "+name, nil)
	}
	now := time.Now().Unix()
	if emoji.VisibleStartTime != nil && now < *emoji.VisibleStartTime || emoji.VisibleEndTime != nil && now > *emoji.VisibleEndTime {
		return nil, newError(ErrInvalidParameter, "dynamic emoji is outside its visible time window: "+name, nil)
	}
	resolvedURL := emoji.AnimateURL
	if resolvedURL == "" {
		resolvedURL = emoji.StaticURL
	}
	if resolvedURL == "" {
		return nil, newError(ErrInvalidParameter, "dynamic emoji has no usable URL: "+name, nil)
	}
	imageType := emoji.AnimateType
	if imageType == "" {
		imageType = emoji.StaticType
	}
	if imageType == "" {
		imageType = "png"
	}
	urls := make([]string, 0, 2)
	if emoji.StaticURL != "" {
		urls = append(urls, emoji.StaticURL)
	}
	if emoji.AnimateURL != "" && emoji.AnimateURL != emoji.StaticURL {
		urls = append(urls, emoji.AnimateURL)
	}
	content := map[string]any{
		"display_name":           emoji.DisplayName,
		"height":                 emoji.Height,
		"width":                  emoji.Width,
		"image_id":               0,
		"image_type":             imageType,
		"package_id":             0,
		"show_notice":            false,
		"resource_type":          emoji.ResourceType,
		"updateConversationTime": true,
		"url": map[string]any{
			"height":    0,
			"data_size": 0,
			"uri":       resolvedURL,
			"url_list":  urls,
			"width":     0,
		},
		"createdAt": 0,
		"is_card":   false,
		"msgHint":   "",
		"aweType":   507,
		"version":   emoji.Version,
		"biz_type":  emoji.BizType,
	}
	if emoji.LightInteraction != "" {
		content["extra"] = map[string]any{"light_interaction": emoji.LightInteraction}
	}
	return content, nil
}
