package douyin

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	signatureAlgorithm = "AWS4-HMAC-SHA256"
	aws4Request        = "aws4_request"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(data string, key []byte) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(data))
	return h.Sum(nil)
}

func hmacSHA256Hex(data string, key []byte) string { return hex.EncodeToString(hmacSHA256(data, key)) }

func signatureKey(secret, date, region, service string) []byte {
	kDate := hmacSHA256(date, []byte("AWS4"+secret))
	kRegion := hmacSHA256(region, kDate)
	kService := hmacSHA256(service, kRegion)
	return hmacSHA256(aws4Request, kService)
}

func uriEncode(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(url.QueryEscape(value), "+", "%20"), "*", "%2A"), "%7E", "~")
}

func canonicalQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, uriEncode(key)+"="+uriEncode(params[key]))
	}
	return strings.Join(parts, "&")
}

func plainParams(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+params[key])
	}
	return strings.Join(parts, "&")
}

func canonicalHeaders(headers map[string]string) string {
	type header struct{ name, value string }
	items := make([]header, 0, len(headers))
	for name, value := range headers {
		lower := strings.ToLower(name)
		if lower == "host" || lower == "x-amz-date" || lower == "x-amz-security-token" || lower == "x-amz-content-sha256" || strings.HasPrefix(lower, "x-amz-") {
			items = append(items, header{name: lower, value: strings.Join(strings.Fields(value), " ")})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].name < items[j].name })
	var builder strings.Builder
	for _, item := range items {
		builder.WriteString(item.name)
		builder.WriteByte(':')
		builder.WriteString(item.value)
		builder.WriteByte('\n')
	}
	return builder.String()
}

func signedHeaders(headers map[string]string) string {
	items := make([]string, 0, len(headers))
	for name := range headers {
		lower := strings.ToLower(name)
		if lower == "host" || lower == "x-amz-date" || lower == "x-amz-security-token" || lower == "x-amz-content-sha256" || strings.HasPrefix(lower, "x-amz-") {
			items = append(items, lower)
		}
	}
	sort.Strings(items)
	return strings.Join(items, ";")
}

func currentUTCTime() (amzDate, dateStamp string) {
	now := time.Now().UTC()
	return now.Format("20060102T150405Z"), now.Format("20060102")
}

func CurrentUTCTime() (amzDate, dateStamp string) { return currentUTCTime() }

func RandomS() string { return randomS() }

func GenerateImageUploadAuthorization(accessKeyID, secretAccessKey, sessionToken, s, fileSize string, amzDate, dateStamp string) string {
	params := map[string]string{
		"Action":       "ApplyUploadInner",
		"FileSize":     fileSize,
		"FileType":     "image",
		"IsInner":      "1",
		"NeedFallback": "true",
		"SpaceName":    "zhenzhen",
		"Version":      "2020-11-19",
		"s":            s,
	}
	return generateAuthorization(secretAccessKey, "cn-north-1", "vod", canonicalQuery(params), amzDate, sessionToken, dateStamp, accessKeyID)
}

func GenerateCommentImageUploadAuthorization(accessKeyID, secretAccessKey, sessionToken, serviceID, s, amzDate, dateStamp string) string {
	params := map[string]string{
		"Action":    "ApplyImageUpload",
		"ServiceId": serviceID,
		"Version":   "2018-08-01",
		"s":         s,
	}
	return generateAuthorization(secretAccessKey, "cn-north-1", "imagex", canonicalQuery(params), amzDate, sessionToken, dateStamp, accessKeyID)
}

func GenerateCommitUploadAuthorization(accessKeyID, secretAccessKey, sessionToken string, params map[string]string, body, amzDate, dateStamp string) string {
	return generateCommitAuthorization(secretAccessKey, "cn-north-1", "vod", params, amzDate, sessionToken, dateStamp, accessKeyID, body, true)
}

func GenerateCommentCommitUploadAuthorization(accessKeyID, secretAccessKey, sessionToken string, params map[string]string, body, amzDate, dateStamp string) string {
	return generateCommitAuthorization(secretAccessKey, "cn-north-1", "imagex", params, amzDate, sessionToken, dateStamp, accessKeyID, body, false)
}

func randomS() string {
	const chars = "0123456789abcdefghigklmnopqrstuvwxyz"
	result := make([]byte, 11)
	for i := range result {
		result[i] = chars[randomInt(0, len(chars))]
	}
	return string(result)
}

func generateAuthorization(secret, region, service, query, amzDate, sessionToken, dateStamp, accessKey string) string {
	key := signatureKey(secret, dateStamp, region, service)
	canonical := "GET\n/\n" + query + "\n" + "x-amz-date:" + amzDate + "\n" + "x-amz-security-token:" + sessionToken + "\n\n" + "x-amz-date;x-amz-security-token\n" + sha256Hex(nil)
	scope := dateStamp + "/" + region + "/" + service + "/" + aws4Request
	stringToSign := signatureAlgorithm + "\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	signature := hmacSHA256Hex(stringToSign, key)
	return signatureAlgorithm + " Credential=" + accessKey + "/" + scope + ", SignedHeaders=x-amz-date;x-amz-security-token, Signature=" + signature
}

func generateCommitAuthorization(secret, region, service string, params map[string]string, amzDate, token, dateStamp, accessKey, body string, includeContentHash bool) string {
	contentHash := sha256Hex([]byte(body))
	headers := map[string]string{"x-amz-date": amzDate, "x-amz-security-token": token}
	signed := "x-amz-date;x-amz-security-token"
	if includeContentHash {
		headers["x-amz-content-sha256"] = contentHash
		signed = "x-amz-content-sha256;" + signed
	}
	canonical := "POST\n/\n" + canonicalQuery(params) + "\n" + canonicalHeaders(headers) + "\n" + signed + "\n" + contentHash
	scope := dateStamp + "/" + region + "/" + service + "/" + aws4Request
	stringToSign := signatureAlgorithm + "\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	signature := hmacSHA256Hex(stringToSign, signatureKey(secret, dateStamp, region, service))
	return signatureAlgorithm + " Credential=" + accessKey + "/" + scope + ", SignedHeaders=" + signed + ", Signature=" + signature
}

func convertJSONToEncoded(data string) (string, error) {
	var value map[string]any
	if err := json.Unmarshal([]byte(data), &value); err != nil {
		return "", err
	}
	return encodeSignatureMap(value), nil
}

func encodeSignatureMap(values map[string]any) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		value := values[key]
		if value == nil {
			continue
		}
		encodedKey := uriEncode(key)
		if encodedKey == "" {
			continue
		}
		parts = append(parts, encodedKey+"="+uriEncode(signatureValue(value)))
	}
	return strings.Join(parts, "&")
}

func signatureValue(value any) string {
	switch value.(type) {
	case []any, map[string]any:
		return "[object Object]"
	default:
		return stringValue(value)
	}
}
