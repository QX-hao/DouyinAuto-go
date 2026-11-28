package douyin

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"net/http"
	"net/url"
	"strings"
)

type resourceUploader struct {
	config Config
	http   *HTTPClient
	web    *webAPI
}

func newResourceUploader(config Config) *resourceUploader {
	return &resourceUploader{config: config, http: newHTTPClient(config), web: newWebAPI(config)}
}

func (u *resourceUploader) uploadAuth(ctx context.Context) (UploadAuth, error) {
	params := u.web.webParams(nil)
	result, err := u.web.getJSON(ctx, joinBaseURL(u.config.WebBaseURL, "/aweme/v1/web/im/upload/config/v2"), params, u.web.webHeaders(), "get image upload auth")
	if err != nil {
		return UploadAuth{}, err
	}
	if status := intValue(result["status_code"]); status != 0 {
		return UploadAuth{}, newError(ErrUploadAuthFailed, "get image upload auth failed: "+stringValue(result["status_msg"]), nil)
	}
	config := objectValue(result["public_image_config"])
	if config == nil {
		config = objectValue(result["image_config"])
	}
	auth := UploadAuth{
		AccessKeyID:     stringValue(config["access_key_id"]),
		SecretAccessKey: stringValue(config["secret_access_key"]),
		SessionToken:    stringValue(config["session_token"]),
		ExpiredTime:     int64Value(config["expire_at"]),
		SpaceName:       stringValue(config["space_name"]),
	}
	if auth.AccessKeyID == "" || auth.SecretAccessKey == "" || auth.SessionToken == "" {
		return UploadAuth{}, newError(ErrUploadAuthFailed, "image upload auth response is incomplete", nil)
	}
	return auth, nil
}

func (u *resourceUploader) commentUploadAuth(ctx context.Context) (CommentUploadAuth, error) {
	params := u.web.webParams(map[string]string{"content_type": "0"})
	result, err := u.web.getJSON(ctx, joinBaseURL(u.config.WebBaseURL, "/aweme/v1/web/comment/upload/auth/"), params, u.web.webHeaders(), "get comment image upload auth")
	if err != nil {
		return CommentUploadAuth{}, err
	}
	if status := intValue(result["status_code"]); status != 0 {
		return CommentUploadAuth{}, newError(ErrUploadAuthFailed, "get comment image upload auth failed: "+stringValue(result["status_msg"]), nil)
	}
	auth := CommentUploadAuth{
		ServiceID:    stringValue(result["service_id"]),
		AccessKey:    stringValue(result["access_key"]),
		SecretKey:    stringValue(result["secret_key"]),
		SessionToken: stringValue(result["session_token"]),
		ExpiredTime:  int64Value(result["expired_time"]),
	}
	if auth.ServiceID == "" {
		auth.ServiceID = u.config.ImageServiceID
	}
	if auth.AccessKey == "" || auth.SecretKey == "" || auth.SessionToken == "" || auth.ServiceID == "" {
		return CommentUploadAuth{}, newError(ErrUploadAuthFailed, "comment image upload auth response is incomplete", nil)
	}
	return auth, nil
}

func (u *resourceUploader) getUploadAddress(ctx context.Context, auth UploadAuth, commentAuth CommentUploadAuth, fileSize int) (UploadAddress, error) {
	amzDate, dateStamp := CurrentUTCTime()
	s := RandomS()
	fileSizeText := fmt.Sprintf("%d", fileSize)
	var endpoint string
	var params map[string]string
	var authorization string
	var token string
	if commentAuth.AccessKey != "" {
		params = map[string]string{
			"Action":    "ApplyImageUpload",
			"ServiceId": commentAuth.ServiceID,
			"Version":   "2018-08-01",
			"s":         s,
		}
		authorization = GenerateCommentImageUploadAuthorization(commentAuth.AccessKey, commentAuth.SecretKey, commentAuth.SessionToken, commentAuth.ServiceID, s, amzDate, dateStamp)
		token = commentAuth.SessionToken
		endpoint = joinBaseURL(u.config.ImageXBaseURL, "/")
	} else {
		params = map[string]string{
			"Action":       "ApplyUploadInner",
			"FileSize":     fileSizeText,
			"FileType":     "image",
			"IsInner":      "1",
			"NeedFallback": "true",
			"SpaceName":    "zhenzhen",
			"Version":      "2020-11-19",
			"s":            s,
		}
		authorization = GenerateImageUploadAuthorization(auth.AccessKeyID, auth.SecretAccessKey, auth.SessionToken, s, fileSizeText, amzDate, dateStamp)
		token = auth.SessionToken
		endpoint = joinBaseURL(u.config.VODBaseURL, "/")
	}
	query := url.Values{}
	for key, value := range params {
		query.Set(key, value)
	}
	headers := map[string]string{
		"Accept":               "*/*",
		"Authorization":        authorization,
		"User-Agent":           u.config.UserAgent,
		"X-Amz-Date":           amzDate,
		"X-Amz-Security-Token": token,
	}
	resp, body, err := u.http.do(ctx, http.MethodGet, buildURL(endpoint, query), nil, headers)
	if err != nil {
		return UploadAddress{}, err
	}
	if err := checkHTTPStatus(resp.StatusCode, "get upload address"); err != nil {
		return UploadAddress{}, err
	}
	return parseUploadAddress(body)
}

func parseUploadAddress(data []byte) (UploadAddress, error) {
	result, err := jsonMap(data)
	if err != nil {
		return UploadAddress{}, err
	}
	if metadata := objectValue(result["ResponseMetadata"]); metadata != nil {
		if apiError := objectValue(metadata["Error"]); apiError != nil {
			return UploadAddress{}, newError(ErrUploadFailed, stringValue(apiError["Code"])+": "+stringValue(apiError["Message"]), nil)
		}
	}
	response := UploadAddress{}
	if metadata := objectValue(result["ResponseMetadata"]); metadata != nil {
		response.RequestID = stringValue(metadata["RequestId"])
		response.Action = stringValue(metadata["Action"])
		response.Version = stringValue(metadata["Version"])
		response.Service = stringValue(metadata["Service"])
		response.Region = stringValue(metadata["Region"])
	}
	resultObject := objectValue(result["Result"])
	if resultObject == nil {
		return UploadAddress{}, newError(ErrResponseFormat, "upload address response has no result", nil)
	}
	address := objectValue(resultObject["UploadAddress"])
	response.UploadAddress = parseUploadNode(address, "UploadHosts")
	inner := objectValue(resultObject["InnerUploadAddress"])
	if inner != nil {
		nodes := listValue(inner["UploadNodes"])
		if len(nodes) > 0 {
			response.InnerUploadAddress = parseUploadNode(objectValue(nodes[0]), "UploadHost")
		}
	}
	if response.UploadAddress == nil && response.InnerUploadAddress == nil {
		return UploadAddress{}, newError(ErrResponseFormat, "upload address response has no upload node", nil)
	}
	return response, nil
}

func parseUploadNode(value map[string]any, hostKey string) *UploadNode {
	if value == nil {
		return nil
	}
	storeInfos := listValue(value["StoreInfos"])
	if len(storeInfos) == 0 {
		return nil
	}
	store := objectValue(storeInfos[0])
	info := StoreInfo{
		StoreURI: stringValue(store["StoreUri"]),
		Auth:     stringValue(store["Auth"]),
		UploadID: stringValue(store["UploadID"]),
	}
	if storageHeader := objectValue(store["StorageHeader"]); storageHeader != nil {
		info.UserID = stringValue(storageHeader["USER_ID"])
	}
	host := stringValue(value[hostKey])
	if host == "" {
		hosts := stringList(value["UploadHosts"])
		if len(hosts) > 0 {
			host = hosts[0]
		}
	}
	return &UploadNode{StoreInfo: info, UploadHost: host, SessionKey: stringValue(value["SessionKey"])}
}

func (u *resourceUploader) uploadFile(ctx context.Context, address UploadAddress, data []byte) (UploadFileResult, error) {
	node := address.InnerUploadAddress
	if node == nil {
		node = address.UploadAddress
	}
	if node == nil || node.UploadHost == "" || node.StoreInfo.StoreURI == "" || node.StoreInfo.Auth == "" {
		return UploadFileResult{}, newError(ErrUploadFailed, "upload address is incomplete", nil)
	}
	host := node.UploadHost
	if !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
		host = "https://" + host
	}
	uploadURL := strings.TrimRight(host, "/") + "/upload/v1/" + strings.TrimLeft(node.StoreInfo.StoreURI, "/")
	headers := map[string]string{
		"Accept":              "*/*",
		"Authorization":       node.StoreInfo.Auth,
		"Content-CRC32":       fmt.Sprintf("%08x", crc32.ChecksumIEEE(data)),
		"Content-Disposition": "attachment; filename=\"image\"",
		"Content-Type":        "application/octet-stream",
		"Origin":              "https://www.douyin.com",
		"Referer":             "https://www.douyin.com/",
		"User-Agent":          u.config.UserAgent,
		"X-Storage-U":         u.config.UserID,
	}
	resp, body, err := u.http.do(ctx, http.MethodPost, uploadURL, strings.NewReader(string(data)), headers)
	if err != nil {
		return UploadFileResult{}, err
	}
	if err := checkHTTPStatus(resp.StatusCode, "upload image file"); err != nil {
		return UploadFileResult{}, err
	}
	result, err := jsonMap(body)
	if err != nil {
		return UploadFileResult{}, err
	}
	upload := UploadFileResult{Code: intValue(result["code"]), Message: stringValue(result["message"])}
	if dataObject := objectValue(result["data"]); dataObject != nil {
		upload.CRC32 = stringValue(dataObject["crc32"])
	}
	if upload.Code != 2000 {
		return UploadFileResult{}, newError(ErrUploadFailed, "upload image file failed: "+upload.Message, nil)
	}
	return upload, nil
}

type commitUploadRequest struct {
	SessionKey string           `json:"SessionKey"`
	Functions  []commitFunction `json:"Functions"`
}

type commitFunction struct {
	Name  string              `json:"name"`
	Input commitFunctionInput `json:"input"`
}

type commitFunctionInput struct {
	Config       commitConfig       `json:"Config"`
	PolicyParams commitPolicyParams `json:"PolicyParams"`
}

type commitConfig struct {
	Copies string `json:"copies"`
}

type commitPolicyParams struct {
	PolicySet string `json:"policy-set"`
}

func (u *resourceUploader) commitUpload(ctx context.Context, node *UploadNode, auth UploadAuth, commentAuth CommentUploadAuth) (CommitUploadResponse, error) {
	if node == nil || node.SessionKey == "" {
		return CommitUploadResponse{}, newError(ErrUploadFailed, "upload session key is missing", nil)
	}
	amzDate, dateStamp := CurrentUTCTime()
	var params map[string]string
	var endpoint, authorization, token, body string
	if commentAuth.AccessKey != "" {
		params = map[string]string{
			"Action":     "CommitImageUpload",
			"ServiceId":  commentAuth.ServiceID,
			"SessionKey": node.SessionKey,
			"Version":    "2018-08-01",
		}
		body = ""
		authorization = GenerateCommentCommitUploadAuthorization(commentAuth.AccessKey, commentAuth.SecretKey, commentAuth.SessionToken, params, body, amzDate, dateStamp)
		token = commentAuth.SessionToken
		endpoint = joinBaseURL(u.config.ImageXBaseURL, "/")
	} else {
		requestBody := commitUploadRequest{
			SessionKey: node.SessionKey,
			Functions: []commitFunction{{
				Name: "Encryption",
				Input: commitFunctionInput{
					Config:       commitConfig{Copies: "cipher_v2"},
					PolicyParams: commitPolicyParams{PolicySet: "check,thumb,medium,large"},
				},
			}},
		}
		encoded, err := json.Marshal(requestBody)
		if err != nil {
			return CommitUploadResponse{}, wrapError(ErrMessageFormat, "encode upload commit body", err)
		}
		body = string(encoded)
		params = map[string]string{
			"Action":    "CommitUploadInner",
			"SpaceName": "zhenzhen",
			"Version":   "2020-11-19",
		}
		authorization = GenerateCommitUploadAuthorization(auth.AccessKeyID, auth.SecretAccessKey, auth.SessionToken, params, body, amzDate, dateStamp)
		token = auth.SessionToken
		endpoint = joinBaseURL(u.config.VODBaseURL, "/")
	}
	query := url.Values{}
	for key, value := range params {
		query.Set(key, value)
	}
	headers := map[string]string{
		"Accept":               "*/*",
		"Authorization":        authorization,
		"Content-Type":         "application/json",
		"Origin":               "https://www.douyin.com",
		"Referer":              "https://www.douyin.com/",
		"User-Agent":           u.config.UserAgent,
		"X-Amz-Date":           amzDate,
		"X-Amz-Security-Token": token,
	}
	if commentAuth.AccessKey == "" {
		headers["X-Amz-Content-Sha256"] = sha256Hex([]byte(body))
		headers["Content-Type"] = "text/plain;charset=UTF-8"
	}
	resp, data, err := u.http.do(ctx, http.MethodPost, buildURL(endpoint, query), strings.NewReader(body), headers)
	if err != nil {
		return CommitUploadResponse{}, err
	}
	if err := checkHTTPStatus(resp.StatusCode, "commit image upload"); err != nil {
		return CommitUploadResponse{}, err
	}
	return parseCommitUpload(data)
}

func parseCommitUpload(data []byte) (CommitUploadResponse, error) {
	root, err := jsonMap(data)
	if err != nil {
		return CommitUploadResponse{}, err
	}
	if metadata := objectValue(root["ResponseMetadata"]); metadata != nil {
		if apiError := objectValue(metadata["Error"]); apiError != nil {
			return CommitUploadResponse{}, newError(ErrUploadFailed, stringValue(apiError["Code"])+": "+stringValue(apiError["Message"]), nil)
		}
	}
	resultObject := objectValue(root["Result"])
	if resultObject == nil {
		return CommitUploadResponse{}, newError(ErrResponseFormat, "commit upload response has no result", nil)
	}
	response := CommitUploadResponse{}
	for _, value := range listValue(resultObject["Results"]) {
		item := objectValue(value)
		result := UploadResult{URI: stringValue(item["Uri"]), URIStatus: intValue(item["UriStatus"])}
		if encryption := objectValue(item["Encryption"]); encryption != nil {
			result.Encryption = &UploadEncryption{
				URI:       stringValue(encryption["Uri"]),
				SecretKey: stringValue(encryption["SecretKey"]),
				SourceMD5: stringValue(encryption["SourceMd5"]),
				Algorithm: stringValue(encryption["Algorithm"]),
				Version:   stringValue(encryption["Version"]),
			}
		}
		response.Results = append(response.Results, result)
	}
	for index, value := range listValue(resultObject["PluginResult"]) {
		if index >= len(response.Results) {
			break
		}
		item := objectValue(value)
		response.Results[index].PluginResult = &UploadPluginResult{
			FileName:    stringValue(item["FileName"]),
			SourceURI:   stringValue(item["SourceUri"]),
			ImageURI:    stringValue(item["ImageUri"]),
			ImageWidth:  intValue(item["ImageWidth"]),
			ImageHeight: intValue(item["ImageHeight"]),
			ImageMD5:    stringValue(item["ImageMd5"]),
			ImageSize:   intValue(item["ImageSize"]),
			ImageFormat: stringValue(item["ImageFormat"]),
		}
	}
	if !response.IsSuccess() {
		return response, newError(ErrUploadFailed, "commit image upload failed", nil)
	}
	return response, nil
}

func (u *resourceUploader) uploadWithAuth(ctx context.Context, data []byte, comment bool) (ImageInfo, error) {
	if len(data) == 0 {
		return ImageInfo{}, newError(ErrInvalidParameter, "image data is empty", nil)
	}
	var auth UploadAuth
	var commentAuth CommentUploadAuth
	var err error
	if comment {
		commentAuth, err = u.commentUploadAuth(ctx)
	} else {
		auth, err = u.uploadAuth(ctx)
	}
	if err != nil {
		return ImageInfo{}, err
	}
	address, err := u.getUploadAddress(ctx, auth, commentAuth, len(data))
	if err != nil {
		return ImageInfo{}, err
	}
	if _, err := u.uploadFile(ctx, address, data); err != nil {
		return ImageInfo{}, err
	}
	node := address.InnerUploadAddress
	if node == nil {
		node = address.UploadAddress
	}
	commit, err := u.commitUpload(ctx, node, auth, commentAuth)
	if err != nil {
		return ImageInfo{}, err
	}
	first := commit.Results[0]
	info := ImageInfo{FileSize: len(data)}
	if comment {
		if first.PluginResult != nil {
			info.URI = first.PluginResult.ImageURI
			info.MD5 = first.PluginResult.ImageMD5
			info.Width = first.PluginResult.ImageWidth
			info.Height = first.PluginResult.ImageHeight
		}
		if first.Encryption != nil {
			if info.URI == "" {
				info.URI = first.Encryption.URI
			}
			if info.MD5 == "" {
				info.MD5 = first.Encryption.SourceMD5
			}
			info.SKey = first.Encryption.SecretKey
		}
		if info.URI == "" {
			info.URI = first.URI
		}
	} else {
		if first.Encryption == nil {
			return ImageInfo{}, newError(ErrUploadFailed, "commit response has no encryption result", nil)
		}
		info.URI = first.Encryption.URI
		info.MD5 = first.Encryption.SourceMD5
		info.SKey = first.Encryption.SecretKey
	}
	if info.URI == "" {
		return ImageInfo{}, newError(ErrUploadFailed, "commit response has no image URI", nil)
	}
	return info, nil
}
