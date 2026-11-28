package douyin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MsTokenProvider obtains an msToken using caller-owned runtime configuration.
// The provider is called once while New constructs the SDK, unless MsToken is
// already set in Config.
type MsTokenProvider func(context.Context) (string, error)

// MsTokenConfig contains the inputs for the public msToken bootstrap request.
// No endpoint, magic value, or encrypted payload is embedded in the SDK.
type MsTokenConfig struct {
	Endpoint   string
	Magic      int
	Version    int
	DataType   int
	StrData    string
	UserAgent  string
	Timeout    time.Duration
	HTTPClient *http.Client
}

type msTokenRequest struct {
	Magic         int    `json:"magic"`
	Version       int    `json:"version"`
	DataType      int    `json:"dataType"`
	StrData       string `json:"strData"`
	TSPFromClient int64  `json:"tspFromClient"`
}

// FetchMsToken performs the bootstrap request and reads msToken from a
// Set-Cookie response header. It deliberately returns an error when the
// service does not provide a token instead of inventing a placeholder token.
func FetchMsToken(ctx context.Context, config MsTokenConfig) (string, error) {
	if strings.TrimSpace(config.Endpoint) == "" {
		return "", fmt.Errorf("msToken endpoint is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if config.UserAgent == "" {
		config.UserAgent = defaultUserAgent
	}
	if config.Timeout <= 0 {
		config.Timeout = 30 * time.Second
	}
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: config.Timeout}
	}
	requestContext, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	payload, err := json.Marshal(msTokenRequest{
		Magic:         config.Magic,
		Version:       config.Version,
		DataType:      config.DataType,
		StrData:       config.StrData,
		TSPFromClient: time.Now().UnixMilli(),
	})
	if err != nil {
		return "", fmt.Errorf("encode msToken request: %w", err)
	}
	req, err := http.NewRequestWithContext(requestContext, http.MethodPost, config.Endpoint, strings.NewReader(string(payload)))
	if err != nil {
		return "", fmt.Errorf("build msToken request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", config.UserAgent)
	resp, err := config.HTTPClient.Do(req)
	if err != nil {
		if requestContext.Err() != nil {
			return "", fmt.Errorf("msToken request timed out: %w", requestContext.Err())
		}
		return "", fmt.Errorf("request msToken: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("msToken endpoint returned HTTP status %d", resp.StatusCode)
	}
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "msToken" && strings.TrimSpace(cookie.Value) != "" {
			return cookie.Value, nil
		}
	}
	return "", fmt.Errorf("msToken cookie not found in response")
}
