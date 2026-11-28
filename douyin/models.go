package douyin

import "time"

type ConnectionStatus string

const (
	StatusDisconnected ConnectionStatus = "DISCONNECTED"
	StatusConnecting   ConnectionStatus = "CONNECTING"
	StatusConnected    ConnectionStatus = "CONNECTED"
	StatusReconnecting ConnectionStatus = "RECONNECTING"
	StatusFailed       ConnectionStatus = "FAILED"
)

type Message struct {
	MessageID           string         `json:"message_id"`
	ConversationID      string         `json:"conversation_id"`
	ConversationShortID int64          `json:"conversation_short_id"`
	SenderID            int64          `json:"sender_id"`
	Content             map[string]any `json:"content"`
	RawContent          string         `json:"raw_content"`
	MessageType         int32          `json:"message_type"`
	Timestamp           time.Time      `json:"timestamp"`
	SenderNickname      string         `json:"sender_nickname,omitempty"`
	ExtraData           any            `json:"extra_data,omitempty"`
	MediaURL            string         `json:"media_url,omitempty"`
	SenderSecUID        string         `json:"sender_sec_uid,omitempty"`
	MsgType             string         `json:"msg_type,omitempty"`
}

type StrangerMessageInfo struct {
	ConversationShortID int64  `json:"conversation_short_id"`
	ConversationID      string `json:"conversation_id"`
	ContentJSON         string `json:"content_json"`
	SenderID            int64  `json:"sender_id"`
	ReceiverID          int64  `json:"receiver_id"`
	SenderSecUID        string `json:"sender_sec_uid"`
	ReceiverSecUID      string `json:"receiver_sec_uid"`
}

type ImageInfo struct {
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	FileSize int    `json:"file_size"`
	MD5      string `json:"md5,omitempty"`
	SKey     string `json:"skey,omitempty"`
	URI      string `json:"uri,omitempty"`
}

type UserInfo struct {
	UID                    string      `json:"uid"`
	SecUID                 string      `json:"sec_uid"`
	Nickname               string      `json:"nickname"`
	AccountCertInfo        string      `json:"account_cert_info,omitempty"`
	Signature              string      `json:"signature,omitempty"`
	UniqueID               string      `json:"unique_id,omitempty"`
	AvatarInfo             *AvatarInfo `json:"avatar_info,omitempty"`
	FollowingCount         int64       `json:"following_count,omitempty"`
	FollowerCount          int64       `json:"follower_count,omitempty"`
	TotalFavorited         int64       `json:"total_favorited,omitempty"`
	AwemeCount             int64       `json:"aweme_count,omitempty"`
	FollowStatus           int         `json:"follow_status,omitempty"`
	FollowerStatus         int         `json:"follower_status,omitempty"`
	CustomVerify           string      `json:"custom_verify,omitempty"`
	EnterpriseVerifyReason string      `json:"enterprise_verify_reason,omitempty"`
	IsGovMediaVIP          bool        `json:"is_gov_media_vip,omitempty"`
	IsStar                 bool        `json:"is_star,omitempty"`
	LiveStatus             int         `json:"live_status,omitempty"`
	RoomIDStr              string      `json:"room_id_str,omitempty"`
	ShareInfo              *ShareInfo  `json:"share_info,omitempty"`
}

type AvatarInfo struct {
	URI     string   `json:"uri,omitempty"`
	URLList []string `json:"url_list,omitempty"`
	Width   int      `json:"width,omitempty"`
	Height  int      `json:"height,omitempty"`
}

type ShareInfo struct {
	ShareTitle     string `json:"share_title,omitempty"`
	ShareDesc      string `json:"share_desc,omitempty"`
	ShareURL       string `json:"share_url,omitempty"`
	ShareQRCodeURL string `json:"share_qrcode_url,omitempty"`
}

type UserPostResponse struct {
	AwemeList  []AwemeInfo `json:"aweme_list"`
	HasMore    bool        `json:"has_more"`
	MaxCursor  string      `json:"max_cursor,omitempty"`
	MinCursor  string      `json:"min_cursor,omitempty"`
	Total      int         `json:"total"`
	StatusCode int         `json:"status_code"`
	StatusMsg  string      `json:"status_msg,omitempty"`
}

type AwemeInfo struct {
	AwemeID    string          `json:"aweme_id"`
	ItemTitle  string          `json:"item_title,omitempty"`
	Caption    string          `json:"caption,omitempty"`
	CreateTime int64           `json:"create_time,omitempty"`
	Author     *AuthorInfo     `json:"author,omitempty"`
	Statistics *StatisticsInfo `json:"statistics,omitempty"`
	Duration   int64           `json:"duration,omitempty"`
	VideoCover string          `json:"video_cover,omitempty"`
	VideoURL   string          `json:"video_url,omitempty"`
	ShareURL   string          `json:"share_url,omitempty"`
	IsTop      bool            `json:"is_top,omitempty"`
	Type       int             `json:"type,omitempty"`
}

type AuthorInfo struct {
	SecUID           string `json:"sec_uid,omitempty"`
	UID              string `json:"uid,omitempty"`
	UniqueID         string `json:"unique_id,omitempty"`
	ShortID          string `json:"short_id,omitempty"`
	Nickname         string `json:"nickname,omitempty"`
	Signature        string `json:"signature,omitempty"`
	AvatarURL        string `json:"avatar_url,omitempty"`
	VerificationType string `json:"verification_type,omitempty"`
	FollowerCount    int64  `json:"follower_count,omitempty"`
	FollowingCount   int64  `json:"following_count,omitempty"`
	TotalFavorited   int64  `json:"total_favorited,omitempty"`
}

type StatisticsInfo struct {
	DiggCount    int64 `json:"digg_count,omitempty"`
	CommentCount int64 `json:"comment_count,omitempty"`
	CollectCount int64 `json:"collect_count,omitempty"`
	ShareCount   int64 `json:"share_count,omitempty"`
	PlayCount    int64 `json:"play_count,omitempty"`
	ForwardCount int64 `json:"forward_count,omitempty"`
}

type Comment struct {
	CID               string       `json:"cid"`
	Text              string       `json:"text"`
	AwemeID           string       `json:"aweme_id"`
	CreateTime        int64        `json:"create_time,omitempty"`
	DiggCount         int          `json:"digg_count,omitempty"`
	ReplyCommentTotal int          `json:"reply_comment_total,omitempty"`
	UserDigged        bool         `json:"user_digged,omitempty"`
	Level             int          `json:"level,omitempty"`
	User              *CommentUser `json:"user,omitempty"`
	ReplyID           string       `json:"reply_id,omitempty"`
	ReplyToReplyID    string       `json:"reply_to_reply_id,omitempty"`
	StickPosition     int          `json:"stick_position,omitempty"`
	IsHot             bool         `json:"is_hot,omitempty"`
	IsFolded          bool         `json:"is_folded,omitempty"`
}

type CommentUser struct {
	UID              string `json:"uid"`
	Nickname         string `json:"nickname,omitempty"`
	UniqueID         string `json:"unique_id,omitempty"`
	Signature        string `json:"signature,omitempty"`
	FollowerCount    int    `json:"follower_count,omitempty"`
	FollowingCount   int    `json:"following_count,omitempty"`
	AwemeCount       int    `json:"aweme_count,omitempty"`
	IsVerified       bool   `json:"is_verified,omitempty"`
	VerificationType int    `json:"verification_type,omitempty"`
	AvatarThumb      string `json:"avatar_thumb,omitempty"`
	AvatarMedium     string `json:"avatar_medium,omitempty"`
	AvatarLarger     string `json:"avatar_larger,omitempty"`
	SecUID           string `json:"sec_uid,omitempty"`
}

type VideoCommentListResponse struct {
	StatusCode    int       `json:"status_code"`
	Comments      []Comment `json:"comments"`
	Cursor        int64     `json:"cursor"`
	HasMore       bool      `json:"has_more"`
	Total         int       `json:"total"`
	UserCommented bool      `json:"user_commented,omitempty"`
}

type DynamicEmoji struct {
	DisplayName      string `json:"display_name"`
	StaticURL        string `json:"static_url,omitempty"`
	StaticType       string `json:"static_type,omitempty"`
	AnimateURL       string `json:"animate_url,omitempty"`
	AnimateType      string `json:"animate_type,omitempty"`
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	ResourceType     int    `json:"resource_type"`
	Version          int    `json:"version"`
	BizType          int    `json:"biz_type"`
	LightInteraction string `json:"light_interaction,omitempty"`
	VisibleStartTime *int64 `json:"visible_start_time,omitempty"`
	VisibleEndTime   *int64 `json:"visible_end_time,omitempty"`
}

type UploadAuth struct {
	AccessKeyID     string `json:"access_key_id,omitempty"`
	SecretAccessKey string `json:"secret_access_key,omitempty"`
	SessionToken    string `json:"session_token,omitempty"`
	ExpiredTime     int64  `json:"expired_time,omitempty"`
	SpaceName       string `json:"space_name,omitempty"`
}

type CommentUploadAuth struct {
	ServiceID    string `json:"service_id,omitempty"`
	AccessKey    string `json:"access_key,omitempty"`
	SecretKey    string `json:"secret_key,omitempty"`
	SessionToken string `json:"session_token,omitempty"`
	ExpiredTime  int64  `json:"expired_time,omitempty"`
}

type StoreInfo struct {
	StoreURI string `json:"store_uri,omitempty"`
	Auth     string `json:"auth,omitempty"`
	UploadID string `json:"upload_id,omitempty"`
	UserID   string `json:"user_id,omitempty"`
}

type UploadNode struct {
	StoreInfo  StoreInfo `json:"store_info"`
	UploadHost string    `json:"upload_host,omitempty"`
	SessionKey string    `json:"session_key,omitempty"`
}

type UploadAddress struct {
	RequestID          string      `json:"request_id,omitempty"`
	Action             string      `json:"action,omitempty"`
	Version            string      `json:"version,omitempty"`
	Service            string      `json:"service,omitempty"`
	Region             string      `json:"region,omitempty"`
	UploadAddress      *UploadNode `json:"upload_address,omitempty"`
	InnerUploadAddress *UploadNode `json:"inner_upload_address,omitempty"`
}

type UploadFileResult struct {
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
	CRC32   string `json:"crc32,omitempty"`
}

type UploadEncryption struct {
	URI       string `json:"uri,omitempty"`
	SecretKey string `json:"secret_key,omitempty"`
	SourceMD5 string `json:"source_md5,omitempty"`
	Algorithm string `json:"algorithm,omitempty"`
	Version   string `json:"version,omitempty"`
}

type UploadPluginResult struct {
	FileName    string `json:"file_name,omitempty"`
	SourceURI   string `json:"source_uri,omitempty"`
	ImageURI    string `json:"image_uri,omitempty"`
	ImageWidth  int    `json:"image_width,omitempty"`
	ImageHeight int    `json:"image_height,omitempty"`
	ImageMD5    string `json:"image_md5,omitempty"`
	ImageSize   int    `json:"image_size,omitempty"`
	ImageFormat string `json:"image_format,omitempty"`
}

type UploadResult struct {
	URI          string              `json:"uri,omitempty"`
	URIStatus    int                 `json:"uri_status,omitempty"`
	Encryption   *UploadEncryption   `json:"encryption,omitempty"`
	PluginResult *UploadPluginResult `json:"plugin_result,omitempty"`
}

type CommitUploadResponse struct {
	Results []UploadResult `json:"results,omitempty"`
}

func (r CommitUploadResponse) IsSuccess() bool {
	if len(r.Results) == 0 {
		return false
	}
	for _, result := range r.Results {
		if result.URIStatus != 2000 {
			return false
		}
	}
	return true
}
