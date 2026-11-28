package douyin

import (
	"context"
	"net/http"
	"strings"
	"time"
)

const (
	// ConnectionModeNative makes the SDK establish the upstream WebSocket from Go.
	ConnectionModeNative = "native"
	// ConnectionModeBrowser lets a real browser establish the upstream WebSocket
	// and forward its binary frames to the local browser relay.
	ConnectionModeBrowser = "browser"
)

const defaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/139.0.0.0 Safari/537.36"

// ABogusGenerator supplies the version-specific web request signature.
// Implementations may call a compatible local signer or use the built-in
// algorithm together with caller-provided alphabets.
type ABogusGenerator func(params, userAgent string) (string, error)

// Config contains the session and browser parameters used by the web APIs.
// Values that are account-specific are intentionally not populated with
// defaults: session cookies and signing material are credentials.
type Config struct {
	SessionID string
	UserID    string

	// ConnectionMode is native (the default) or browser. Browser mode keeps
	// the upstream WebSocket in a logged-in browser and only receives frames
	// through the local relay below.
	ConnectionMode         string
	AccessKey              string
	UserAgent              string
	WebSocketURL           string
	BrowserRelayListenAddr string
	BrowserRelayPath       string
	BrowserRelayToken      string
	APIBaseURL             string
	WebBaseURL             string
	CommentListBaseURL     string
	VODBaseURL             string
	ImageXBaseURL          string
	ImageServiceID         string
	DeviceID               string

	HeartbeatInterval    time.Duration
	ConnectTimeout       time.Duration
	MessageTimeout       time.Duration
	MaxReconnectAttempts int
	AutoReconnect        bool
	HTTPClient           *http.Client
	Context              context.Context

	MsToken  string
	VerifyFP string
	FP       string
	Cookie   string
	WebID    string
	UIFID    string

	// MsTokenProvider and MsTokenConfig are optional. If MsToken is empty and
	// one of them is configured, New resolves a token once during startup.
	MsTokenProvider MsTokenProvider
	MsTokenConfig   *MsTokenConfig

	TSSign                string
	Ticket                string
	CertificatePEM        string
	PublicKeyPEM          string
	PrivateKeyPEM         string
	Dtrait                string
	DtraitRSAPublicKeyPEM string

	// The Java reference project starts several protobuf requests from
	// captured templates. They contain session-specific protocol metadata, so
	// the Go port accepts them as caller-provided values instead of copying
	// stale credentials into source control.
	SendRequestTemplateBase64        string
	CreateConversationTemplateBase64 string
	StrangerRequestTemplateBase64    string

	// A-Bogus changes with the web client version. The SDK supplies a public
	// table for the current reference version; these fields allow callers to
	// override it without changing source code.
	ABogusAlphabet0 string
	ABogusAlphabet1 string
	ABogusGenerator ABogusGenerator
}

// WithDefaults returns a copy with protocol defaults applied.
func (c Config) WithDefaults() Config {
	c.ConnectionMode = strings.ToLower(strings.TrimSpace(c.ConnectionMode))
	if c.ConnectionMode == "" {
		c.ConnectionMode = ConnectionModeNative
	}
	if c.UserAgent == "" {
		c.UserAgent = defaultUserAgent
	}
	if c.WebSocketURL == "" {
		c.WebSocketURL = "wss://frontier-im.douyin.com/ws/v2"
	}
	if c.BrowserRelayListenAddr == "" {
		c.BrowserRelayListenAddr = "127.0.0.1:18765"
	}
	if c.BrowserRelayPath == "" {
		c.BrowserRelayPath = "/relay"
	}
	if c.APIBaseURL == "" {
		c.APIBaseURL = "https://imapi.douyin.com"
	}
	if c.WebBaseURL == "" {
		c.WebBaseURL = "https://www.douyin.com"
	}
	if c.CommentListBaseURL == "" {
		c.CommentListBaseURL = "https://www-hj.douyin.com"
	}
	if c.VODBaseURL == "" {
		c.VODBaseURL = "https://vod.bytedanceapi.com"
	}
	if c.ImageXBaseURL == "" {
		c.ImageXBaseURL = "https://imagex.bytedanceapi.com"
	}
	if c.ABogusAlphabet0 == "" {
		c.ABogusAlphabet0 = defaultABogusAlphabet0
	}
	if c.ABogusAlphabet1 == "" {
		c.ABogusAlphabet1 = defaultABogusAlphabet1
	}
	if c.DeviceID == "" {
		c.DeviceID = "0"
	}
	if c.HeartbeatInterval <= 0 {
		c.HeartbeatInterval = 10 * time.Second
	}
	if c.ConnectTimeout <= 0 {
		c.ConnectTimeout = 30 * time.Second
	}
	if c.MessageTimeout <= 0 {
		c.MessageTimeout = 14 * time.Hour
	}
	if c.MaxReconnectAttempts < 0 {
		c.MaxReconnectAttempts = 0
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	if c.Context == nil {
		c.Context = context.Background()
	}
	return c
}

func (c Config) validate() error {
	switch c.ConnectionMode {
	case ConnectionModeNative:
		if strings.TrimSpace(c.SessionID) == "" {
			return newError(ErrConfigInvalid, "session id is required", nil)
		}
		if strings.TrimSpace(c.UserID) == "" {
			return newError(ErrConfigInvalid, "user id is required", nil)
		}
	case ConnectionModeBrowser:
		if strings.TrimSpace(c.BrowserRelayListenAddr) == "" {
			return newError(ErrConfigInvalid, "browser relay listen address is required", nil)
		}
		if strings.TrimSpace(c.BrowserRelayPath) == "" || !strings.HasPrefix(c.BrowserRelayPath, "/") {
			return newError(ErrConfigInvalid, "browser relay path must start with /", nil)
		}
	default:
		return newError(ErrConfigInvalid, "connection mode must be native or browser", nil)
	}
	if strings.TrimSpace(c.APIBaseURL) == "" {
		return newError(ErrConfigInvalid, "api base URL is required", nil)
	}
	if strings.TrimSpace(c.WebSocketURL) == "" {
		return newError(ErrConfigInvalid, "websocket URL is required", nil)
	}
	return nil
}

func (c Config) cookieHeader() string {
	if strings.TrimSpace(c.Cookie) != "" {
		return c.Cookie
	}
	return "sessionid=" + c.SessionID + "; sessionid_ss=" + c.SessionID
}

func (c Config) generateABogus(params string) (string, error) {
	if c.ABogusGenerator != nil {
		value, err := c.ABogusGenerator(params, c.UserAgent)
		if err != nil {
			return "", wrapError(ErrConfigMissing, "generate a_bogus", err)
		}
		if strings.TrimSpace(value) == "" {
			return "", newError(ErrConfigMissing, "a_bogus generator returned an empty signature", nil)
		}
		return value, nil
	}
	if c.ABogusAlphabet0 == "" && c.ABogusAlphabet1 == "" {
		return "", newError(ErrConfigMissing, "a_bogus generator or both custom alphabets are required for signed web requests", nil)
	}
	value, err := GenerateABogusWithAlphabets(params, c.UserAgent, c.ABogusAlphabet0, c.ABogusAlphabet1)
	if err != nil {
		return "", wrapError(ErrConfigInvalid, "configure a_bogus alphabets", err)
	}
	return value, nil
}
