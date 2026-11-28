package douyin

import (
	"context"
	"strings"
)

// SDK is the Go equivalent of the Java project's DouyinMessageSDK entry point.
// Network operations are synchronous and accept a context so callers can set
// their own cancellation and timeout policy.
type SDK struct {
	config   Config
	sender   *messageSender
	ws       *websocketClient
	web      *webAPI
	uploader *resourceUploader
}

func New(config Config) (*SDK, error) {
	config = config.WithDefaults()
	if err := config.validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(config.MsToken) == "" {
		var token string
		var err error
		resolverConfigured := false
		switch {
		case config.MsTokenProvider != nil:
			resolverConfigured = true
			token, err = config.MsTokenProvider(config.Context)
		case config.MsTokenConfig != nil:
			resolverConfigured = true
			token, err = FetchMsToken(config.Context, *config.MsTokenConfig)
		}
		if err != nil {
			return nil, wrapError(ErrConfigMissing, "resolve msToken", err)
		}
		if resolverConfigured && strings.TrimSpace(token) == "" {
			return nil, newError(ErrConfigMissing, "resolve msToken: provider returned an empty token", nil)
		}
		if resolverConfigured {
			config.MsToken = token
		}
	}
	sender, err := newMessageSender(config)
	if err != nil {
		return nil, err
	}
	return &SDK{
		config:   config,
		sender:   sender,
		ws:       newWebsocketClient(config),
		web:      newWebAPI(config),
		uploader: newResourceUploader(config),
	}, nil
}

func (s *SDK) Connect(ctx context.Context) error {
	if ctx == nil {
		ctx = s.config.Context
	}
	return s.ws.Connect(ctx)
}

func (s *SDK) Disconnect() error { return s.ws.Disconnect() }

func (s *SDK) Close() error { return s.Disconnect() }

func (s *SDK) SetMessageListener(listener MessageListener) {
	s.ws.setListeners(listener, s.currentMessageErrorListener(), s.currentStatusListener(), s.currentConnectionErrorListener())
}

func (s *SDK) SetMessageErrorListener(listener MessageErrorListener) {
	s.ws.setListeners(s.currentMessageListener(), listener, s.currentStatusListener(), s.currentConnectionErrorListener())
}

func (s *SDK) SetConnectionListener(listener ConnectionListener) {
	s.ws.setListeners(s.currentMessageListener(), s.currentMessageErrorListener(), listener, s.currentConnectionErrorListener())
}

func (s *SDK) SetConnectionErrorListener(listener ConnectionErrorListener) {
	s.ws.setListeners(s.currentMessageListener(), s.currentMessageErrorListener(), s.currentStatusListener(), listener)
}

func (s *SDK) currentMessageListener() MessageListener {
	s.ws.mu.RLock()
	defer s.ws.mu.RUnlock()
	return s.ws.onMessage
}

func (s *SDK) currentMessageErrorListener() MessageErrorListener {
	s.ws.mu.RLock()
	defer s.ws.mu.RUnlock()
	return s.ws.onMessageError
}

func (s *SDK) currentStatusListener() ConnectionListener {
	s.ws.mu.RLock()
	defer s.ws.mu.RUnlock()
	return s.ws.onStatus
}

func (s *SDK) currentConnectionErrorListener() ConnectionErrorListener {
	s.ws.mu.RLock()
	defer s.ws.mu.RUnlock()
	return s.ws.onError
}

func (s *SDK) GetConnectionStatus() ConnectionStatus { return s.ws.currentStatus() }

func (s *SDK) IsConnected() bool { return s.GetConnectionStatus() == StatusConnected }

func (s *SDK) SendMessage(ctx context.Context, conversationID string, conversationShortID int64, content string, isGroup bool) (bool, error) {
	return s.sender.SendMessage(ctx, conversationID, conversationShortID, content, isGroup)
}

func (s *SDK) SendImageMessage(ctx context.Context, conversationID string, conversationShortID int64, md5, skey, oid string, fileSize, height, width int, isGroup bool) (bool, error) {
	return s.sender.SendImageMessage(ctx, conversationID, conversationShortID, md5, skey, oid, fileSize, height, width, isGroup)
}

func (s *SDK) SendDynamicEmojiMessage(ctx context.Context, conversationID string, conversationShortID int64, emojiName string, isGroup bool) (bool, error) {
	return s.sender.SendDynamicEmojiMessage(ctx, conversationID, conversationShortID, emojiName, isGroup)
}

func (s *SDK) SendVideoCardMessage(ctx context.Context, conversationID string, conversationShortID int64, itemID string, isGroup bool) (bool, error) {
	return s.sender.SendVideoCardMessage(ctx, conversationID, conversationShortID, itemID, isGroup)
}

func (s *SDK) SendVideoMessage(ctx context.Context, conversationID string, conversationShortID int64, videoURL string, isGroup bool) (bool, error) {
	return s.sender.SendVideoMessage(ctx, conversationID, conversationShortID, videoURL, isGroup)
}

func (s *SDK) SendAudioMessage(ctx context.Context, conversationID string, conversationShortID int64, audioURL string, isGroup bool) (bool, error) {
	return s.sender.SendAudioMessage(ctx, conversationID, conversationShortID, audioURL, isGroup)
}

func (s *SDK) SendShareMessage(ctx context.Context, conversationID string, conversationShortID int64, shareURL, title string, isGroup bool) (bool, error) {
	return s.sender.SendShareMessage(ctx, conversationID, conversationShortID, shareURL, title, isGroup)
}

func (s *SDK) CreateConversation(ctx context.Context, receiver int64) (string, int64, error) {
	return s.sender.CreateConversation(ctx, parseInt64(s.config.UserID), receiver)
}

func (s *SDK) SendMessageToStranger(ctx context.Context, secUserID, content string) (string, int64, error) {
	user, err := s.GetUserInfo(ctx, secUserID)
	if err != nil {
		return "", 0, err
	}
	receiver := parseInt64(user.UID)
	if receiver == 0 {
		return "", 0, newError(ErrResponseFormat, "user info has no numeric uid", nil)
	}
	conversationID, shortID, err := s.CreateConversation(ctx, receiver)
	if err != nil {
		return "", 0, err
	}
	if _, err := s.SendMessage(ctx, conversationID, shortID, content, false); err != nil {
		return "", 0, err
	}
	return conversationID, shortID, nil
}

func (s *SDK) GetUserInfo(ctx context.Context, secUserID string) (UserInfo, error) {
	return s.web.GetUserInfo(ctx, secUserID)
}

func (s *SDK) GetUserPosts(ctx context.Context, secUserID, maxCursor string, count int) (UserPostResponse, error) {
	return s.web.GetUserPosts(ctx, secUserID, maxCursor, count)
}

// GetUserPostsDefault is the equivalent of the Java overload that uses the
// first cursor and the default page size.
func (s *SDK) GetUserPostsDefault(ctx context.Context, secUserID string) (UserPostResponse, error) {
	return s.web.GetUserPosts(ctx, secUserID, "0", 18)
}

func (s *SDK) GetUserPostsWithCount(ctx context.Context, secUserID string, totalCount int) (UserPostResponse, error) {
	return s.web.GetUserPostsWithCount(ctx, secUserID, totalCount)
}

func (s *SDK) GetUserPostsByPage(ctx context.Context, secUserID string, page, pageSize int) (UserPostResponse, error) {
	return s.web.GetUserPostsByPage(ctx, secUserID, page, pageSize)
}

func (s *SDK) CommentVideo(ctx context.Context, awemeID, text string) (string, error) {
	return s.web.CommentVideo(ctx, awemeID, text, "", 0, 0)
}

func (s *SDK) CommentVideoWithImage(ctx context.Context, awemeID, text, imageURI string, imageWidth, imageHeight int) (string, error) {
	return s.web.CommentVideo(ctx, awemeID, text, imageURI, imageWidth, imageHeight)
}

func (s *SDK) GetVideoCommentList(ctx context.Context, awemeID string, cursor int64, count int) (VideoCommentListResponse, error) {
	return s.web.GetVideoCommentList(ctx, awemeID, cursor, count)
}

func (s *SDK) GetVideoCommentListDefault(ctx context.Context, awemeID string) (VideoCommentListResponse, error) {
	return s.web.GetVideoCommentList(ctx, awemeID, 0, 10)
}

func (s *SDK) UploadImage(ctx context.Context, path string) (ImageInfo, error) {
	return s.uploader.uploadImageFile(ctx, path, false)
}

func (s *SDK) UploadCommentImage(ctx context.Context, path string) (ImageInfo, error) {
	return s.uploader.uploadImageFile(ctx, path, true)
}

func (s *SDK) UploadImageBytes(ctx context.Context, data []byte, comment bool) (ImageInfo, error) {
	if err := validateImageData(data); err != nil {
		return ImageInfo{}, err
	}
	return s.uploader.uploadImage(ctx, data, comment)
}

// UploadImageBytesForMessage uploads an image for a private message.
func (s *SDK) UploadImageBytesForMessage(ctx context.Context, data []byte) (ImageInfo, error) {
	return s.UploadImageBytes(ctx, data, false)
}

// UploadCommentImageBytes uploads an image for a video comment.
func (s *SDK) UploadCommentImageBytes(ctx context.Context, data []byte) (ImageInfo, error) {
	return s.UploadImageBytes(ctx, data, true)
}

func (s *SDK) UploadAndSendImageMessage(ctx context.Context, conversationID string, shortID int64, path string, isGroup bool) (bool, error) {
	image, err := s.UploadImage(ctx, path)
	if err != nil {
		return false, err
	}
	return s.SendImageMessage(ctx, conversationID, shortID, image.MD5, image.SKey, image.URI, image.FileSize, image.Height, image.Width, isGroup)
}

func (s *SDK) UploadAndSendImageBytes(ctx context.Context, conversationID string, shortID int64, data []byte, isGroup bool) (bool, error) {
	image, err := s.UploadImageBytes(ctx, data, false)
	if err != nil {
		return false, err
	}
	return s.SendImageMessage(ctx, conversationID, shortID, image.MD5, image.SKey, image.URI, image.FileSize, image.Height, image.Width, isGroup)
}

func (s *SDK) UploadImageAndCommentVideo(ctx context.Context, awemeID, text, path string) (string, error) {
	image, err := s.UploadCommentImage(ctx, path)
	if err != nil {
		return "", err
	}
	return s.CommentVideoWithImage(ctx, awemeID, text, image.URI, image.Width, image.Height)
}

func (s *SDK) UploadImageBytesAndCommentVideo(ctx context.Context, awemeID, text string, data []byte) (string, error) {
	image, err := s.UploadImageBytes(ctx, data, true)
	if err != nil {
		return "", err
	}
	return s.CommentVideoWithImage(ctx, awemeID, text, image.URI, image.Width, image.Height)
}

func parseInt64(value string) int64 {
	var result int64
	for _, char := range strings.TrimSpace(value) {
		if char < '0' || char > '9' {
			return 0
		}
		result = result*10 + int64(char-'0')
	}
	return result
}
