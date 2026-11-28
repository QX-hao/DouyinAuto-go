package douyin

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			canvas.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestUploadImageAndCommentImage(t *testing.T) {
	imageData := testPNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == "/aweme/v1/web/im/upload/config/v2" {
			_, _ = writer.Write([]byte(`{"status_code":0,"public_image_config":{"access_key_id":"ak","secret_access_key":"sk","session_token":"token","space_name":"zhenzhen"}}`))
			return
		}
		if request.URL.Path == "/aweme/v1/web/comment/upload/auth/" {
			_, _ = writer.Write([]byte(`{"status_code":0,"service_id":"service","access_key":"cak","secret_key":"csk","session_token":"ctoken"}`))
			return
		}
		if request.URL.Path == "/upload/v1/object/1" {
			body, err := io.ReadAll(request.Body)
			if err != nil {
				t.Errorf("read uploaded file: %v", err)
			}
			if !bytes.Equal(body, imageData) {
				t.Errorf("uploaded file differs from source")
			}
			_, _ = writer.Write([]byte(`{"code":2000,"message":"ok","data":{"crc32":"deadbeef"}}`))
			return
		}
		if action := request.URL.Query().Get("Action"); action == "ApplyUploadInner" || action == "ApplyImageUpload" {
			_, _ = writer.Write([]byte(`{"ResponseMetadata":{"RequestId":"request-1"},"Result":{"InnerUploadAddress":{"UploadNodes":[{"StoreInfos":[{"StoreUri":"object/1","Auth":"upload-auth"}],"UploadHost":"` + serverURLPlaceholder(t, request) + `","SessionKey":"session-1"}]}}}`))
			return
		}
		if action := request.URL.Query().Get("Action"); action == "CommitUploadInner" {
			if request.Header.Get("X-Amz-Content-Sha256") == "" {
				t.Errorf("message commit missing content hash")
			}
			_, _ = writer.Write([]byte(`{"Result":{"Results":[{"Uri":"plain-uri","UriStatus":2000,"Encryption":{"Uri":"encrypted-uri","SecretKey":"skey","SourceMd5":"md5"}}]}}`))
			return
		}
		if action := request.URL.Query().Get("Action"); action == "CommitImageUpload" {
			_, _ = writer.Write([]byte(`{"Result":{"Results":[{"Uri":"comment-uri","UriStatus":2000,"Encryption":{"Uri":"comment-encrypted-uri","SourceMd5":"comment-md5"}}]}}`))
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()

	config := testConfig(server.URL, server.Client())
	config.VODBaseURL = server.URL
	config.ImageXBaseURL = server.URL
	config.ImageServiceID = "service"
	sdk, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	messageInfo, err := sdk.UploadImageBytes(context.Background(), imageData, false)
	if err != nil {
		t.Fatal(err)
	}
	if messageInfo.URI != "encrypted-uri" || messageInfo.SKey != "skey" || messageInfo.Width != 3 || messageInfo.Height != 2 || messageInfo.MD5 != "md5" {
		t.Fatalf("unexpected message image info: %+v", messageInfo)
	}
	commentInfo, err := sdk.UploadImageBytes(context.Background(), imageData, true)
	if err != nil {
		t.Fatal(err)
	}
	if commentInfo.URI != "comment-encrypted-uri" || commentInfo.Width != 3 || commentInfo.Height != 2 {
		t.Fatalf("unexpected comment image info: %+v", commentInfo)
	}
}

func serverURLPlaceholder(t *testing.T, request *http.Request) string {
	t.Helper()
	if request.Host == "" {
		return "127.0.0.1"
	}
	return "http://" + request.Host
}

func TestUploadAddressParserRejectsMissingNode(t *testing.T) {
	_, err := parseUploadAddress([]byte(`{"Result":{}}`))
	if err == nil {
		t.Fatal("expected missing upload node error")
	}
}

func TestCommitUploadParser(t *testing.T) {
	response, err := parseCommitUpload([]byte(`{"Result":{"Results":[{"Uri":"uri","UriStatus":2000}],"PluginResult":[{"ImageUri":"image-uri","ImageWidth":4,"ImageHeight":5}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Results) != 1 || response.Results[0].PluginResult.ImageURI != "image-uri" {
		t.Fatalf("unexpected response: %+v", response)
	}
	if _, err := json.Marshal(response); err != nil {
		t.Fatal(err)
	}
}
