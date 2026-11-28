package douyin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type HTTPClient struct {
	client *http.Client
	config Config
}

func newHTTPClient(config Config) *HTTPClient {
	return &HTTPClient{client: config.HTTPClient, config: config}
}

func (h *HTTPClient) do(ctx context.Context, method, rawURL string, body io.Reader, headers map[string]string) (*http.Response, []byte, error) {
	if ctx == nil {
		ctx = h.config.Context
		if ctx == nil {
			ctx = context.Background()
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, nil, wrapError(ErrHTTP, "build HTTP request", err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, wrapError(ErrTimeout, "HTTP request cancelled or timed out", ctx.Err())
		}
		return nil, nil, wrapError(ErrNetwork, "HTTP request failed", err)
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return resp, nil, wrapError(ErrNetwork, "read HTTP response", readErr)
	}
	return resp, data, nil
}

func checkHTTPStatus(status int, operation string) error {
	if status >= 200 && status < 300 {
		return nil
	}
	code := ErrHTTP
	switch status {
	case http.StatusBadRequest:
		code = ErrInvalidParameter
	case http.StatusUnauthorized:
		code = ErrAuthFailed
	case http.StatusForbidden:
		code = ErrAccessDenied
	case http.StatusNotFound:
		code = ErrConversationNotFound
	case http.StatusTooManyRequests:
		code = ErrRateLimitExceeded
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		code = ErrTimeout
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable:
		code = ErrServiceUnavailable
	}
	return newError(code, fmt.Sprintf("%s: HTTP status %d", operation, status), nil)
}

func jsonMap(data []byte) (map[string]any, error) {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return nil, wrapError(ErrParse, "decode JSON response", err)
	}
	return value, nil
}

func buildURL(base string, params url.Values) string {
	if len(params) == 0 {
		return base
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	query := u.Query()
	for key, values := range params {
		for _, value := range values {
			query.Add(key, value)
		}
	}
	u.RawQuery = query.Encode()
	return u.String()
}

func paramsString(params url.Values) string {
	return params.Encode()
}

func formBody(params url.Values) string { return params.Encode() }

func stringValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case json.Number:
		return typed.String()
	case bool:
		return strconv.FormatBool(typed)
	default:
		return fmt.Sprint(typed)
	}
}

func int64Value(value any) int64 {
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int32:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	case json.Number:
		result, _ := typed.Int64()
		if result != 0 {
			return result
		}
		floatResult, _ := typed.Float64()
		return int64(floatResult)
	case string:
		result, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return result
	default:
		result, _ := strconv.ParseInt(strings.TrimSpace(stringValue(value)), 10, 64)
		return result
	}
}

func intValue(value any) int { return int(int64Value(value)) }

func boolValue(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case json.Number:
		return typed.String() == "1"
	case float64:
		return typed == 1
	case int:
		return typed == 1
	case string:
		return typed == "1" || strings.EqualFold(typed, "true")
	default:
		return false
	}
}

func objectValue(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func listValue(value any) []any {
	result, _ := value.([]any)
	return result
}

func firstURL(value any) string {
	object := objectValue(value)
	if object != nil {
		return firstString(object["url_list"])
	}
	return firstString(value)
}

func firstString(value any) string {
	if list, ok := value.([]any); ok && len(list) > 0 {
		return stringValue(list[0])
	}
	return stringValue(value)
}

func stringList(value any) []string {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(list))
	for _, item := range list {
		result = append(result, stringValue(item))
	}
	return result
}

func decodeBase64(data string) ([]byte, error) {
	result, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, wrapError(ErrMessageFormat, "decode base64 protobuf template", err)
	}
	return result, nil
}

func headerMap(config Config) map[string]string {
	return map[string]string{
		"Accept":          "application/json, text/plain, */*",
		"Accept-Language": "zh-CN,zh;q=0.9",
		"Origin":          "https://www.douyin.com",
		"Referer":         "https://www.douyin.com/",
		"User-Agent":      config.UserAgent,
		"Cookie":          config.cookieHeader(),
	}
}

func timeoutContext(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	if timeout <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, timeout)
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func trimString(value string) string { return strings.TrimSpace(value) }
