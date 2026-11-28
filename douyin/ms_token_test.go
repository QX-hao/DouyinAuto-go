package douyin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchMsToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected msToken request: method=%s content-type=%s", request.Method, request.Header.Get("Content-Type"))
		}
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Errorf("decode msToken request: %v", err)
		}
		if payload["magic"] != float64(7) || payload["version"] != float64(1) || payload["dataType"] != float64(8) || payload["strData"] != "runtime-data" {
			t.Errorf("unexpected msToken payload: %#v", payload)
		}
		if payload["tspFromClient"] == nil {
			t.Error("msToken request is missing timestamp")
		}
		writer.Header().Add("Set-Cookie", "msToken=runtime-token; Path=/")
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	token, err := FetchMsToken(context.Background(), MsTokenConfig{
		Endpoint:   server.URL,
		Magic:      7,
		Version:    1,
		DataType:   8,
		StrData:    "runtime-data",
		HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if token != "runtime-token" {
		t.Fatalf("unexpected msToken: %q", token)
	}
}

func TestNewResolvesConfiguredMsToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Add("Set-Cookie", "msToken=resolved-token; Path=/")
	}))
	defer server.Close()

	sdk, err := New(Config{
		SessionID: "session",
		UserID:    "123",
		MsTokenConfig: &MsTokenConfig{
			Endpoint:   server.URL,
			HTTPClient: server.Client(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if sdk.config.MsToken != "resolved-token" {
		t.Fatalf("unexpected resolved msToken: %q", sdk.config.MsToken)
	}
}

func TestNewRejectsEmptyMsTokenProvider(t *testing.T) {
	_, err := New(Config{
		SessionID: "session",
		UserID:    "123",
		MsTokenProvider: func(context.Context) (string, error) {
			return "", nil
		},
	})
	if err == nil {
		t.Fatal("expected empty msToken provider result to fail")
	}
	if typed, ok := err.(*Error); !ok || typed.Code != ErrConfigMissing {
		t.Fatalf("unexpected error: %T %v", err, err)
	}
}
