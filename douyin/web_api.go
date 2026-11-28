package douyin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	userInfoPath       = "/aweme/v1/web/user/profile/other/"
	userPostsPath      = "/aweme/v1/web/aweme/post/"
	commentPublishPath = "/aweme/v1/web/comment/publish"
	commentListPath    = "/aweme/v1/web/comment/list/"
)

type webAPI struct {
	config Config
	http   *HTTPClient
}

func newWebAPI(config Config) *webAPI {
	return &webAPI{config: config, http: newHTTPClient(config)}
}

func (a *webAPI) getJSON(ctx context.Context, endpoint string, params url.Values, headers map[string]string, operation string) (map[string]any, error) {
	requestURL := buildURL(endpoint, params)
	ctx, cancel := timeoutContext(ctx, a.config.ConnectTimeout)
	defer cancel()
	resp, body, err := a.http.do(ctx, http.MethodGet, requestURL, nil, headers)
	if err != nil {
		return nil, err
	}
	if err := checkHTTPStatus(resp.StatusCode, operation); err != nil {
		return nil, err
	}
	return jsonMap(body)
}

func (a *webAPI) doForm(ctx context.Context, endpoint string, query url.Values, form url.Values, headers map[string]string, operation string) (map[string]any, error) {
	requestURL := buildURL(endpoint, query)
	ctx, cancel := timeoutContext(ctx, a.config.ConnectTimeout)
	defer cancel()
	if headers == nil {
		headers = map[string]string{}
	}
	headers["Content-Type"] = "application/x-www-form-urlencoded; charset=UTF-8"
	resp, body, err := a.http.do(ctx, http.MethodPost, requestURL, strings.NewReader(form.Encode()), headers)
	if err != nil {
		return nil, err
	}
	if err := checkHTTPStatus(resp.StatusCode, operation); err != nil {
		return nil, err
	}
	return jsonMap(body)
}

func (a *webAPI) webParams(extra map[string]string) url.Values {
	params := url.Values{
		"device_platform":     {"webapp"},
		"aid":                 {"6383"},
		"channel":             {"channel_pc_web"},
		"update_version_code": {"170400"},
		"pc_client_type":      {"1"},
		"pc_libra_divert":     {"Mac"},
		"support_h265":        {"1"},
		"support_dash":        {"1"},
		"cpu_core_num":        {"8"},
		"version_code":        {"170400"},
		"version_name":        {"17.4.0"},
		"cookie_enabled":      {"true"},
		"screen_width":        {"3440"},
		"screen_height":       {"1440"},
		"browser_language":    {"zh-CN"},
		"browser_platform":    {"MacIntel"},
		"browser_name":        {"Chrome"},
		"browser_version":     {"139.0.0.0"},
		"browser_online":      {"true"},
		"engine_name":         {"Blink"},
		"engine_version":      {"139.0.0.0"},
		"os_name":             {"Mac OS"},
		"os_version":          {"10.15.7"},
		"device_memory":       {"8"},
		"platform":            {"PC"},
		"downlink":            {"10"},
		"effective_type":      {"4g"},
		"round_trip_time":     {"150"},
	}
	if a.config.WebID != "" {
		params.Set("webid", a.config.WebID)
	}
	if a.config.UIFID != "" {
		params.Set("uifid", a.config.UIFID)
	}
	if a.config.MsToken != "" {
		params.Set("msToken", a.config.MsToken)
	}
	if a.config.VerifyFP != "" {
		params.Set("verifyFp", a.config.VerifyFP)
	}
	if a.config.FP != "" {
		params.Set("fp", a.config.FP)
	}
	for key, value := range extra {
		if value != "" {
			params.Set(key, value)
		}
	}
	return params
}

func (a *webAPI) signedGET(ctx context.Context, endpoint string, params url.Values, operation string) (map[string]any, error) {
	aBogus, err := a.config.generateABogus(paramsString(params))
	if err != nil {
		return nil, err
	}
	params.Set("a_bogus", aBogus)
	return a.getJSON(ctx, endpoint, params, a.webHeaders(), operation)
}

func (a *webAPI) webHeaders() map[string]string {
	return headerMap(a.config)
}

func (a *webAPI) GetUserInfo(ctx context.Context, secUserID string) (UserInfo, error) {
	if strings.TrimSpace(secUserID) == "" {
		return UserInfo{}, newError(ErrMissingParameter, "sec user id is required", nil)
	}
	params := a.webParams(map[string]string{
		"source":                      "channel_pc_web",
		"sec_user_id":                 secUserID,
		"personal_center_strategy":    "1",
		"profile_other_record_enable": "1",
		"land_to":                     "1",
		"publish_video_strategy_type": "2",
	})
	result, err := a.signedGET(ctx, joinBaseURL(a.config.WebBaseURL, userInfoPath), params, "get user info")
	if err != nil {
		return UserInfo{}, err
	}
	if status := intValue(result["status_code"]); status != 0 {
		return UserInfo{}, newError(ErrAPI, "get user info failed: "+stringValue(result["status_msg"]), nil)
	}
	user := objectValue(result["user"])
	if user == nil {
		return UserInfo{}, newError(ErrResponseFormat, "user info response has no user", nil)
	}
	return parseUserInfo(user), nil
}

func parseUserInfo(user map[string]any) UserInfo {
	info := UserInfo{
		UID:                    stringValue(user["uid"]),
		SecUID:                 stringValue(user["sec_uid"]),
		Nickname:               stringValue(user["nickname"]),
		AccountCertInfo:        stringValue(user["account_cert_info"]),
		Signature:              stringValue(user["signature"]),
		UniqueID:               stringValue(user["unique_id"]),
		FollowingCount:         int64Value(user["following_count"]),
		FollowerCount:          int64Value(user["follower_count"]),
		TotalFavorited:         int64Value(user["total_favorited"]),
		AwemeCount:             int64Value(user["aweme_count"]),
		FollowStatus:           intValue(user["follow_status"]),
		FollowerStatus:         intValue(user["follower_status"]),
		CustomVerify:           stringValue(user["custom_verify"]),
		EnterpriseVerifyReason: stringValue(user["enterprise_verify_reason"]),
		IsGovMediaVIP:          boolValue(user["is_gov_media_vip"]),
		IsStar:                 boolValue(user["is_star"]),
		LiveStatus:             intValue(user["live_status"]),
		RoomIDStr:              stringValue(user["room_id_str"]),
	}
	if avatar := objectValue(user["avatar_larger"]); avatar != nil {
		info.AvatarInfo = &AvatarInfo{
			URI:     stringValue(avatar["uri"]),
			URLList: stringList(avatar["url_list"]),
			Width:   intValue(avatar["width"]),
			Height:  intValue(avatar["height"]),
		}
	}
	if share := objectValue(user["share_info"]); share != nil {
		info.ShareInfo = &ShareInfo{
			ShareTitle:     stringValue(share["share_title"]),
			ShareDesc:      stringValue(share["share_desc"]),
			ShareURL:       stringValue(share["share_url"]),
			ShareQRCodeURL: firstURL(share["share_qrcode_url"]),
		}
	}
	return info
}

func (a *webAPI) GetUserPosts(ctx context.Context, secUserID, maxCursor string, count int) (UserPostResponse, error) {
	if strings.TrimSpace(secUserID) == "" {
		return UserPostResponse{}, newError(ErrMissingParameter, "sec user id is required", nil)
	}
	if maxCursor == "" {
		maxCursor = "0"
	}
	if _, err := strconv.ParseInt(maxCursor, 10, 64); err != nil {
		return UserPostResponse{}, newError(ErrInvalidParameter, "max cursor must be numeric", err)
	}
	if count == 0 {
		count = 18
	}
	if count < 1 || count > 50 {
		return UserPostResponse{}, newError(ErrInvalidParameter, "count must be between 1 and 50", nil)
	}
	params := a.webParams(map[string]string{
		"sec_user_id":                 secUserID,
		"max_cursor":                  maxCursor,
		"locate_query":                "false",
		"show_live_replay_strategy":   "1",
		"need_time_list":              "1",
		"time_list_query":             "0",
		"whale_cut_token":             "",
		"cut_version":                 "1",
		"count":                       strconv.Itoa(count),
		"publish_video_strategy_type": "2",
		"from_user_page":              "1",
		"version_code":                "290100",
		"version_name":                "29.1.0",
		"downlink":                    "1.25",
		"effective_type":              "3g",
		"round_trip_time":             "250",
	})
	result, err := a.signedGET(ctx, joinBaseURL(a.config.WebBaseURL, userPostsPath), params, "get user posts")
	if err != nil {
		return UserPostResponse{}, err
	}
	if status := intValue(result["status_code"]); status != 0 {
		return UserPostResponse{}, newError(ErrAPI, "get user posts failed: "+stringValue(result["status_msg"]), nil)
	}
	response := UserPostResponse{
		HasMore:    boolValue(result["has_more"]),
		MaxCursor:  stringValue(result["max_cursor"]),
		MinCursor:  stringValue(result["min_cursor"]),
		Total:      intValue(result["total"]),
		StatusCode: intValue(result["status_code"]),
		StatusMsg:  stringValue(result["status_msg"]),
	}
	for _, item := range listValue(result["aweme_list"]) {
		if aweme := parseAweme(objectValue(item)); aweme.AwemeID != "" {
			response.AwemeList = append(response.AwemeList, aweme)
		}
	}
	return response, nil
}

func parseAweme(item map[string]any) AwemeInfo {
	aweme := AwemeInfo{
		AwemeID:    stringValue(item["aweme_id"]),
		ItemTitle:  stringValue(item["item_title"]),
		Caption:    stringValue(item["desc"]),
		CreateTime: int64Value(item["create_time"]),
		Duration:   int64Value(item["duration"]),
		ShareURL:   stringValue(item["share_url"]),
		IsTop:      boolValue(item["is_top"]),
		Type:       intValue(item["aweme_type"]),
	}
	if video := objectValue(item["video"]); video != nil {
		aweme.VideoCover = firstURL(video["cover"])
		aweme.VideoURL = firstURL(video["play_addr"])
	}
	if author := objectValue(item["author"]); author != nil {
		aweme.Author = &AuthorInfo{
			SecUID:           stringValue(author["sec_uid"]),
			UID:              stringValue(author["uid"]),
			UniqueID:         stringValue(author["unique_id"]),
			ShortID:          stringValue(author["short_id"]),
			Nickname:         stringValue(author["nickname"]),
			Signature:        stringValue(author["signature"]),
			AvatarURL:        firstURL(author["avatar_thumb"]),
			VerificationType: stringValue(author["verification_type"]),
			FollowerCount:    int64Value(author["follower_count"]),
			FollowingCount:   int64Value(author["following_count"]),
			TotalFavorited:   int64Value(author["total_favorited"]),
		}
	}
	if statistics := objectValue(item["statistics"]); statistics != nil {
		aweme.Statistics = &StatisticsInfo{
			DiggCount:    int64Value(statistics["digg_count"]),
			CommentCount: int64Value(statistics["comment_count"]),
			CollectCount: int64Value(statistics["collect_count"]),
			ShareCount:   int64Value(statistics["share_count"]),
			PlayCount:    int64Value(statistics["play_count"]),
			ForwardCount: int64Value(statistics["forward_count"]),
		}
	}
	return aweme
}

func (a *webAPI) GetUserPostsWithCount(ctx context.Context, secUserID string, totalCount int) (UserPostResponse, error) {
	if totalCount <= 0 || totalCount > 1000 {
		return UserPostResponse{}, newError(ErrInvalidParameter, "total count must be between 1 and 1000", nil)
	}
	var all []AwemeInfo
	cursor := "0"
	hasMore := true
	for hasMore && len(all) < totalCount {
		pageSize := totalCount - len(all)
		if pageSize > 50 {
			pageSize = 50
		}
		page, err := a.GetUserPosts(ctx, secUserID, cursor, pageSize)
		if err != nil {
			return UserPostResponse{}, err
		}
		remaining := totalCount - len(all)
		if len(page.AwemeList) > remaining {
			all = append(all, page.AwemeList[:remaining]...)
		} else {
			all = append(all, page.AwemeList...)
		}
		hasMore = page.HasMore && page.MaxCursor != "" && page.MaxCursor != cursor
		cursor = page.MaxCursor
		if hasMore && len(all) < totalCount {
			if err := waitContext(ctx, 200*time.Millisecond); err != nil {
				return UserPostResponse{}, err
			}
		}
	}
	return UserPostResponse{
		AwemeList:  all,
		HasMore:    hasMore,
		MaxCursor:  cursor,
		MinCursor:  "0",
		Total:      len(all),
		StatusCode: 0,
		StatusMsg:  "success",
	}, nil
}

func waitContext(ctx context.Context, duration time.Duration) error {
	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return wrapError(ErrTimeout, "operation cancelled", ctx.Err())
	}
}

func (a *webAPI) GetUserPostsByPage(ctx context.Context, secUserID string, page, pageSize int) (UserPostResponse, error) {
	if page < 1 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = 18
	}
	if pageSize < 1 || pageSize > 50 {
		return UserPostResponse{}, newError(ErrInvalidParameter, "page size must be between 1 and 50", nil)
	}
	cursor := "0"
	var result UserPostResponse
	for current := 1; current <= page; current++ {
		var err error
		result, err = a.GetUserPosts(ctx, secUserID, cursor, pageSize)
		if err != nil {
			return UserPostResponse{}, err
		}
		if current == page || !result.HasMore {
			return result, nil
		}
		cursor = result.MaxCursor
	}
	return result, nil
}

func (a *webAPI) CommentVideo(ctx context.Context, awemeID, text, imageURI string, imageWidth, imageHeight int) (string, error) {
	if strings.TrimSpace(awemeID) == "" {
		return "", newError(ErrMissingParameter, "aweme id is required", nil)
	}
	if strings.TrimSpace(text) == "" {
		return "", newError(ErrMissingParameter, "comment text is required", nil)
	}
	if len([]rune(text)) > 1000 {
		return "", newError(ErrInvalidParameter, "comment text must not exceed 1000 characters", nil)
	}
	query := a.webParams(map[string]string{
		"app_name":      "aweme",
		"enter_from":    "friend",
		"previous_page": "friend",
		"os_name":       "Mac+OS",
		"aweme_id":      awemeID,
	})
	query.Del("aweme_id")
	form := url.Values{
		"aweme_id":               {awemeID},
		"comment_send_celltime":  {strconv.FormatInt(time.Now().UnixMilli()%100000, 10)},
		"comment_video_celltime": {strconv.FormatInt(time.Now().UnixMilli()%100000, 10)},
		"one_level_comment_rank": {"-1"},
		"paste_edit_method":      {"non_paste"},
		"text":                   {text},
		"text_extra":             {"[]"},
	}
	if strings.TrimSpace(imageURI) != "" {
		form.Set("image_formats", "jpeg")
		form.Set("image_heights", strconv.Itoa(defaultDimension(imageHeight, 3024)))
		form.Set("image_uri_list", imageURI)
		form.Set("image_widths", strconv.Itoa(defaultDimension(imageWidth, 4032)))
	}
	headers := a.webHeaders()
	headers["Referer"] = joinBaseURL(a.config.WebBaseURL, "/user/self?from_tab_name=main&modal_id="+url.QueryEscape(awemeID))
	a.addCommentGuardHeaders(headers, commentPublishPath)
	result, err := a.doForm(ctx, joinBaseURL(a.config.WebBaseURL, commentPublishPath), query, form, headers, "publish comment")
	if err != nil {
		return "", err
	}
	if status := intValue(result["status_code"]); status != 0 {
		return "", newError(ErrCommentFailed, "publish comment failed: "+stringValue(result["status_msg"]), nil)
	}
	comment := objectValue(result["comment"])
	if comment == nil || stringValue(comment["cid"]) == "" {
		return "", newError(ErrResponseFormat, "publish comment response has no comment id", nil)
	}
	return stringValue(comment["cid"]), nil
}

func defaultDimension(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

func (a *webAPI) addCommentGuardHeaders(headers map[string]string, path string) {
	if a.config.PrivateKeyPEM != "" && a.config.CertificatePEM != "" && a.config.TSSign != "" && a.config.Ticket != "" && a.config.PublicKeyPEM != "" {
		timestamp := time.Now().Unix()
		if data, err := GenerateBdTicketGuardClientData(a.config.PrivateKeyPEM, a.config.CertificatePEM, a.config.TSSign, a.config.Ticket, path, timestamp); err == nil {
			headers["bd-ticket-guard-client-data"] = data
		}
		if key, err := BdTicketGuardREEPublicKey(a.config.PublicKeyPEM); err == nil {
			headers["bd-ticket-guard-ree-public-key"] = key
		}
		headers["bd-ticket-guard-iteration-version"] = "1"
		headers["bd-ticket-guard-version"] = "2"
		headers["bd-ticket-guard-web-sign-type"] = "1"
		headers["bd-ticket-guard-web-version"] = "2"
	}
	if a.config.DtraitRSAPublicKeyPEM != "" {
		headers["x-tt-session-dtrait"] = GenerateSessionDtrait(path, a.config.Dtrait, a.config.DtraitRSAPublicKeyPEM)
	}
	headers["x-secsdk-csrf-token"] = "DOWNGRADE"
}

func (a *webAPI) GetVideoCommentList(ctx context.Context, awemeID string, cursor int64, count int) (VideoCommentListResponse, error) {
	if strings.TrimSpace(awemeID) == "" {
		return VideoCommentListResponse{}, newError(ErrMissingParameter, "aweme id is required", nil)
	}
	if cursor < 0 {
		return VideoCommentListResponse{}, newError(ErrInvalidParameter, "cursor must not be negative", nil)
	}
	if count == 0 {
		count = 10
	}
	if count < 1 || count > 100 {
		return VideoCommentListResponse{}, newError(ErrInvalidParameter, "count must be between 1 and 100", nil)
	}
	params := a.webParams(map[string]string{
		"aweme_id": awemeID,
		"cursor":   strconv.FormatInt(cursor, 10),
		"count":    strconv.Itoa(count),
	})
	result, err := a.signedGET(ctx, joinBaseURL(a.config.CommentListBaseURL, commentListPath), params, "get comment list")
	if err != nil {
		return VideoCommentListResponse{}, err
	}
	if status := intValue(result["status_code"]); status != 0 {
		return VideoCommentListResponse{}, newError(ErrResponseFormat, "get comment list failed: "+stringValue(result["status_msg"]), nil)
	}
	response := VideoCommentListResponse{
		StatusCode:    intValue(result["status_code"]),
		Cursor:        int64Value(result["cursor"]),
		HasMore:       boolValue(result["has_more"]),
		Total:         intValue(result["total"]),
		UserCommented: boolValue(result["user_commented"]),
	}
	for _, item := range listValue(result["comments"]) {
		if comment := parseComment(objectValue(item)); comment.CID != "" {
			response.Comments = append(response.Comments, comment)
		}
	}
	return response, nil
}

func parseComment(item map[string]any) Comment {
	comment := Comment{
		CID:               stringValue(item["cid"]),
		Text:              stringValue(item["text"]),
		AwemeID:           stringValue(item["aweme_id"]),
		CreateTime:        int64Value(item["create_time"]),
		DiggCount:         intValue(item["digg_count"]),
		ReplyCommentTotal: intValue(item["reply_comment_total"]),
		UserDigged:        boolValue(item["user_digged"]),
		Level:             intValue(item["level"]),
		ReplyID:           stringValue(item["reply_id"]),
		ReplyToReplyID:    stringValue(item["reply_to_reply_id"]),
		StickPosition:     intValue(item["stick_position"]),
		IsHot:             boolValue(item["is_hot"]),
		IsFolded:          boolValue(item["is_folded"]),
	}
	if user := objectValue(item["user"]); user != nil {
		comment.User = parseCommentUser(user)
	}
	return comment
}

func parseCommentUser(item map[string]any) *CommentUser {
	return &CommentUser{
		UID:              stringValue(item["uid"]),
		Nickname:         stringValue(item["nickname"]),
		UniqueID:         stringValue(item["unique_id"]),
		Signature:        stringValue(item["signature"]),
		FollowerCount:    intValue(item["follower_count"]),
		FollowingCount:   intValue(item["following_count"]),
		AwemeCount:       intValue(item["aweme_count"]),
		IsVerified:       boolValue(item["is_verified"]),
		VerificationType: intValue(item["verification_type"]),
		AvatarThumb:      firstURL(item["avatar_thumb"]),
		AvatarMedium:     firstURL(item["avatar_medium"]),
		AvatarLarger:     firstURL(item["avatar_larger"]),
		SecUID:           stringValue(item["sec_uid"]),
	}
}

func joinBaseURL(base, path string) string {
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}

func statusMessage(result map[string]any) string {
	if message := stringValue(result["status_msg"]); message != "" {
		return message
	}
	return fmt.Sprintf("status_code=%d", intValue(result["status_code"]))
}

func jsonBytes(value any) []byte {
	data, _ := json.Marshal(value)
	return data
}
