package douyin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testConfig(serverURL string, client *http.Client) Config {
	return Config{
		SessionID:          "test-session",
		UserID:             "123456",
		WebBaseURL:         serverURL,
		CommentListBaseURL: serverURL,
		APIBaseURL:         serverURL,
		HTTPClient:         client,
		ABogusGenerator: func(params, userAgent string) (string, error) {
			return "test-a-bogus", nil
		},
	}
}

func TestWebAPIsParseResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case userInfoPath:
			if request.URL.Query().Get("a_bogus") == "" {
				t.Errorf("user info request missing a_bogus")
			}
			_, _ = writer.Write([]byte(`{"status_code":0,"user":{"uid":"9001","sec_uid":"sec-user","nickname":"tester","follower_count":12,"avatar_larger":{"uri":"avatar","url_list":["https://avatar.example/a"],"width":100,"height":100},"share_info":{"share_title":"title","share_qrcode_url":{"url_list":["https://qr.example/a"]}}}}`))
		case userPostsPath:
			if request.URL.Query().Get("sec_user_id") != "sec-user" || request.URL.Query().Get("count") != "2" {
				t.Errorf("unexpected post query: %s", request.URL.RawQuery)
			}
			_, _ = writer.Write([]byte(`{"status_code":0,"has_more":0,"max_cursor":"0","total":1,"aweme_list":[{"aweme_id":"aweme-1","desc":"hello","create_time":1700000000,"aweme_type":0,"is_top":1,"video":{"cover":{"url_list":["https://cover.example/a"]},"play_addr":{"url_list":["https://video.example/a"]}},"author":{"uid":"9001","nickname":"tester","avatar_thumb":{"url_list":["https://avatar.example/a"]}},"statistics":{"digg_count":4,"comment_count":2}}]}`))
		case commentListPath:
			_, _ = writer.Write([]byte(`{"status_code":0,"cursor":12,"has_more":0,"total":1,"comments":[{"cid":"comment-1","text":"nice","aweme_id":"aweme-1","create_time":1700000001,"digg_count":3,"user_digged":1,"user":{"uid":"9001","nickname":"tester","avatar_thumb":{"url_list":["https://avatar.example/a"]}}}]}`))
		case commentPublishPath:
			if err := request.ParseForm(); err != nil {
				t.Errorf("parse comment form: %v", err)
			}
			if request.Form.Get("aweme_id") != "aweme-1" || request.Form.Get("text") != "hello" {
				t.Errorf("unexpected comment form: %v", request.Form)
			}
			_, _ = writer.Write([]byte(`{"status_code":0,"comment":{"cid":"comment-new"}}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	sdk, err := New(testConfig(server.URL, server.Client()))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	user, err := sdk.GetUserInfo(ctx, "sec-user")
	if err != nil {
		t.Fatal(err)
	}
	if user.UID != "9001" || user.FollowerCount != 12 || user.ShareInfo == nil || user.ShareInfo.ShareQRCodeURL == "" {
		t.Fatalf("unexpected user: %+v", user)
	}
	posts, err := sdk.GetUserPosts(ctx, "sec-user", "0", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts.AwemeList) != 1 || posts.AwemeList[0].VideoURL == "" || posts.AwemeList[0].Statistics.CommentCount != 2 {
		t.Fatalf("unexpected posts: %+v", posts)
	}
	comments, err := sdk.GetVideoCommentList(ctx, "aweme-1", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments.Comments) != 1 || comments.Comments[0].User == nil || comments.Comments[0].User.AvatarThumb == "" {
		t.Fatalf("unexpected comments: %+v", comments)
	}
	commentID, err := sdk.CommentVideo(ctx, "aweme-1", "hello")
	if err != nil || commentID != "comment-new" {
		t.Fatalf("comment result: id=%q err=%v", commentID, err)
	}
}

func TestWebAPIValidation(t *testing.T) {
	sdk, err := New(testConfig("http://127.0.0.1:1", &http.Client{}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sdk.GetUserPosts(context.Background(), "sec-user", "not-a-number", 18); err == nil {
		t.Fatal("expected cursor validation error")
	}
	if _, err := sdk.GetVideoCommentList(context.Background(), "aweme", 0, 101); err == nil {
		t.Fatal("expected count validation error")
	}
	if _, err := sdk.CommentVideo(context.Background(), "", "text"); err == nil {
		t.Fatal("expected aweme validation error")
	}
}

func TestSignedWebAPIRejectsInvalidABogusConfiguration(t *testing.T) {
	sdk, err := New(Config{
		SessionID:       "test-session",
		UserID:          "123456",
		WebBaseURL:      "http://127.0.0.1:1",
		ABogusAlphabet0: "invalid",
		ABogusAlphabet1: "invalid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sdk.GetUserInfo(context.Background(), "sec-user"); err == nil {
		t.Fatal("expected invalid a_bogus configuration error")
	} else if typed, ok := err.(*Error); !ok || typed.Code != ErrConfigInvalid {
		t.Fatalf("unexpected a_bogus error: %T %v", err, err)
	}
}

func TestJSONNumberPreservesLargeIDs(t *testing.T) {
	value, err := jsonMap([]byte(`{"id":7547914245434769966}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := int64Value(value["id"]); got != 7547914245434769966 {
		t.Fatalf("large id was changed: %d", got)
	}
	if strings.TrimSpace(stringValue(value["id"])) == "" {
		t.Fatal("large id string conversion is empty")
	}
}
