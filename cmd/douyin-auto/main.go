package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"douyin-auto-go/douyin"
	"gopkg.in/yaml.v3"
)

type fileConfig struct {
	SessionID              string `json:"session_id" yaml:"session_id"`
	UserID                 string `json:"user_id" yaml:"user_id"`
	ConnectionMode         string `json:"connection_mode" yaml:"connection_mode"`
	AccessKey              string `json:"access_key" yaml:"access_key"`
	UserAgent              string `json:"user_agent" yaml:"user_agent"`
	WebSocketURL           string `json:"websocket_url" yaml:"websocket_url"`
	BrowserRelayListenAddr string `json:"browser_relay_listen_addr" yaml:"browser_relay_listen_addr"`
	BrowserRelayPath       string `json:"browser_relay_path" yaml:"browser_relay_path"`
	BrowserRelayToken      string `json:"browser_relay_token" yaml:"browser_relay_token"`
	APIBaseURL             string `json:"api_base_url" yaml:"api_base_url"`
	WebBaseURL             string `json:"web_base_url" yaml:"web_base_url"`
	CommentListBaseURL     string `json:"comment_list_base_url" yaml:"comment_list_base_url"`
	VODBaseURL             string `json:"vod_base_url" yaml:"vod_base_url"`
	ImageXBaseURL          string `json:"imagex_base_url" yaml:"imagex_base_url"`
	ImageServiceID         string `json:"image_service_id" yaml:"image_service_id"`
	DeviceID               string `json:"device_id" yaml:"device_id"`

	HeartbeatInterval    string `json:"heartbeat_interval" yaml:"heartbeat_interval"`
	ConnectTimeout       string `json:"connect_timeout" yaml:"connect_timeout"`
	MessageTimeout       string `json:"message_timeout" yaml:"message_timeout"`
	MaxReconnectAttempts int    `json:"max_reconnect_attempts" yaml:"max_reconnect_attempts"`
	AutoReconnect        bool   `json:"auto_reconnect" yaml:"auto_reconnect"`

	MsToken  string `json:"ms_token" yaml:"ms_token"`
	VerifyFP string `json:"verify_fp" yaml:"verify_fp"`
	FP       string `json:"fp" yaml:"fp"`
	Cookie   string `json:"cookie" yaml:"cookie"`
	WebID    string `json:"web_id" yaml:"web_id"`
	UIFID    string `json:"uifid" yaml:"uifid"`

	TSSign                string `json:"ts_sign" yaml:"ts_sign"`
	Ticket                string `json:"ticket" yaml:"ticket"`
	CertificatePEM        string `json:"certificate_pem" yaml:"certificate_pem"`
	PublicKeyPEM          string `json:"public_key_pem" yaml:"public_key_pem"`
	PrivateKeyPEM         string `json:"private_key_pem" yaml:"private_key_pem"`
	Dtrait                string `json:"dtrait" yaml:"dtrait"`
	DtraitRSAPublicKeyPEM string `json:"dtrait_rsa_public_key_pem" yaml:"dtrait_rsa_public_key_pem"`

	SendRequestTemplateBase64        string `json:"send_request_template_base64" yaml:"send_request_template_base64"`
	CreateConversationTemplateBase64 string `json:"create_conversation_template_base64" yaml:"create_conversation_template_base64"`
	StrangerRequestTemplateBase64    string `json:"stranger_request_template_base64" yaml:"stranger_request_template_base64"`
	ABogusAlphabet0                  string `json:"a_bogus_alphabet0" yaml:"a_bogus_alphabet0"`
	ABogusAlphabet1                  string `json:"a_bogus_alphabet1" yaml:"a_bogus_alphabet1"`
}

func main() {
	configPath := flag.String("config", os.Getenv("DOUYIN_CONFIG"), "JSON/YAML config file")
	listen := flag.Bool("listen", false, "connect to the WebSocket and print incoming messages")
	sendText := flag.String("send", "", "send one text message")
	conversationID := flag.String("conversation-id", "", "conversation ID used by -send")
	shortID := flag.Int64("conversation-short-id", 0, "conversation short ID used by -send")
	isGroup := flag.Bool("group", false, "send the message as a group message")
	abogusCommand := flag.String("abogus-command", os.Getenv("DOUYIN_ABOGUS_COMMAND"), "external a_bogus signer executable")
	flag.Parse()

	if !*listen && *sendText == "" {
		flag.Usage()
		return
	}

	values, err := loadConfig(*configPath)
	if err != nil {
		fatal(err)
	}
	applyEnvironment(&values)
	config, err := values.toConfig()
	if err != nil {
		fatal(err)
	}
	if *abogusCommand != "" {
		config.ABogusGenerator = commandABogusGenerator(*abogusCommand)
	}
	config = config.WithDefaults()
	if *listen && config.ConnectionMode == douyin.ConnectionModeBrowser {
		fmt.Fprintln(os.Stderr, "browser relay listening on:", config.BrowserRelayListenAddr+config.BrowserRelayPath)
	}

	sdk, err := douyin.New(config)
	if err != nil {
		fatal(err)
	}
	defer sdk.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	configureListeners(sdk)

	if *listen {
		if err := sdk.Connect(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			fatal(err)
		}
	}
	if *sendText != "" {
		if strings.TrimSpace(*conversationID) == "" || *shortID == 0 {
			fatal(errors.New("-send requires -conversation-id and -conversation-short-id"))
		}
		ok, err := sdk.SendMessage(ctx, *conversationID, *shortID, *sendText, *isGroup)
		if err != nil {
			fatal(err)
		}
		if !ok {
			fatal(errors.New("send message returned false"))
		}
		fmt.Fprintln(os.Stdout, "message sent")
	}
	if *listen {
		<-ctx.Done()
	}
}

func configureListeners(sdk *douyin.SDK) {
	sdk.SetMessageListener(func(message douyin.Message) {
		data, err := json.Marshal(message)
		if err != nil {
			fmt.Fprintln(os.Stderr, "marshal message:", err)
			return
		}
		fmt.Fprintln(os.Stdout, string(data))
	})
	sdk.SetConnectionListener(func(status douyin.ConnectionStatus) {
		fmt.Fprintln(os.Stderr, "websocket status:", status)
	})
	sdk.SetConnectionErrorListener(func(err error) {
		fmt.Fprintln(os.Stderr, "websocket error:", err)
	})
	sdk.SetMessageErrorListener(func(err error) {
		fmt.Fprintln(os.Stderr, "message decode error:", err)
	})
}

func loadConfig(path string) (fileConfig, error) {
	if strings.TrimSpace(path) == "" {
		return fileConfig{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fileConfig{}, fmt.Errorf("read config %s: %w", path, err)
	}
	var values fileConfig
	extension := strings.ToLower(filepath.Ext(path))
	if extension == ".yaml" || extension == ".yml" {
		err = yaml.Unmarshal(data, &values)
	} else {
		err = json.Unmarshal(data, &values)
	}
	if err != nil {
		return fileConfig{}, fmt.Errorf("decode config %s: %w", path, err)
	}
	return values, nil
}

func applyEnvironment(values *fileConfig) {
	setEnvString(&values.SessionID, "DOUYIN_SESSION_ID")
	setEnvString(&values.UserID, "DOUYIN_USER_ID")
	setEnvString(&values.ConnectionMode, "DOUYIN_CONNECTION_MODE")
	setEnvString(&values.AccessKey, "DOUYIN_ACCESS_KEY")
	setEnvString(&values.UserAgent, "DOUYIN_USER_AGENT")
	setEnvString(&values.WebSocketURL, "DOUYIN_WEBSOCKET_URL")
	setEnvString(&values.BrowserRelayListenAddr, "DOUYIN_BROWSER_RELAY_LISTEN_ADDR")
	setEnvString(&values.BrowserRelayPath, "DOUYIN_BROWSER_RELAY_PATH")
	setEnvString(&values.BrowserRelayToken, "DOUYIN_BROWSER_RELAY_TOKEN")
	setEnvString(&values.APIBaseURL, "DOUYIN_API_BASE_URL")
	setEnvString(&values.WebBaseURL, "DOUYIN_WEB_BASE_URL")
	setEnvString(&values.CommentListBaseURL, "DOUYIN_COMMENT_LIST_BASE_URL")
	setEnvString(&values.VODBaseURL, "DOUYIN_VOD_BASE_URL")
	setEnvString(&values.ImageXBaseURL, "DOUYIN_IMAGEX_BASE_URL")
	setEnvString(&values.ImageServiceID, "DOUYIN_IMAGE_SERVICE_ID")
	setEnvString(&values.DeviceID, "DOUYIN_DEVICE_ID")
	setEnvString(&values.HeartbeatInterval, "DOUYIN_HEARTBEAT_INTERVAL")
	setEnvString(&values.ConnectTimeout, "DOUYIN_CONNECT_TIMEOUT")
	setEnvString(&values.MessageTimeout, "DOUYIN_MESSAGE_TIMEOUT")
	setEnvString(&values.MsToken, "DOUYIN_MS_TOKEN")
	setEnvString(&values.VerifyFP, "DOUYIN_VERIFY_FP")
	setEnvString(&values.FP, "DOUYIN_FP")
	setEnvString(&values.Cookie, "DOUYIN_COOKIE")
	setEnvString(&values.WebID, "DOUYIN_WEB_ID")
	setEnvString(&values.UIFID, "DOUYIN_UIFID")
	setEnvString(&values.TSSign, "DOUYIN_TS_SIGN")
	setEnvString(&values.Ticket, "DOUYIN_TICKET")
	setEnvString(&values.CertificatePEM, "DOUYIN_CERTIFICATE_PEM")
	setEnvString(&values.PublicKeyPEM, "DOUYIN_PUBLIC_KEY_PEM")
	setEnvString(&values.PrivateKeyPEM, "DOUYIN_PRIVATE_KEY_PEM")
	setEnvString(&values.Dtrait, "DOUYIN_DTRAIT")
	setEnvString(&values.DtraitRSAPublicKeyPEM, "DOUYIN_DTRAIT_RSA_PUBLIC_KEY_PEM")
	setEnvString(&values.SendRequestTemplateBase64, "DOUYIN_SEND_REQUEST_TEMPLATE_BASE64")
	setEnvString(&values.CreateConversationTemplateBase64, "DOUYIN_CREATE_CONVERSATION_TEMPLATE_BASE64")
	setEnvString(&values.StrangerRequestTemplateBase64, "DOUYIN_STRANGER_REQUEST_TEMPLATE_BASE64")
	setEnvString(&values.ABogusAlphabet0, "DOUYIN_ABOGUS_ALPHABET0")
	setEnvString(&values.ABogusAlphabet1, "DOUYIN_ABOGUS_ALPHABET1")
	setEnvBool(&values.AutoReconnect, "DOUYIN_AUTO_RECONNECT")
	setEnvInt(&values.MaxReconnectAttempts, "DOUYIN_MAX_RECONNECT_ATTEMPTS")
}

func setEnvString(target *string, name string) {
	if value, ok := os.LookupEnv(name); ok && value != "" {
		*target = value
	}
}

func setEnvBool(target *bool, name string) {
	value, ok := os.LookupEnv(name)
	if !ok || strings.TrimSpace(value) == "" {
		return
	}
	parsed, err := strconv.ParseBool(value)
	if err == nil {
		*target = parsed
	}
}

func setEnvInt(target *int, name string) {
	value, ok := os.LookupEnv(name)
	if !ok || strings.TrimSpace(value) == "" {
		return
	}
	parsed, err := strconv.Atoi(value)
	if err == nil {
		*target = parsed
	}
}

func (values fileConfig) toConfig() (douyin.Config, error) {
	heartbeat, err := parseDuration(values.HeartbeatInterval)
	if err != nil {
		return douyin.Config{}, fmt.Errorf("heartbeat_interval: %w", err)
	}
	connect, err := parseDuration(values.ConnectTimeout)
	if err != nil {
		return douyin.Config{}, fmt.Errorf("connect_timeout: %w", err)
	}
	message, err := parseDuration(values.MessageTimeout)
	if err != nil {
		return douyin.Config{}, fmt.Errorf("message_timeout: %w", err)
	}
	return douyin.Config{
		SessionID: values.SessionID, UserID: values.UserID, ConnectionMode: values.ConnectionMode, AccessKey: values.AccessKey,
		UserAgent: values.UserAgent, WebSocketURL: values.WebSocketURL, APIBaseURL: values.APIBaseURL,
		BrowserRelayListenAddr: values.BrowserRelayListenAddr, BrowserRelayPath: values.BrowserRelayPath,
		BrowserRelayToken: values.BrowserRelayToken,
		WebBaseURL:        values.WebBaseURL, CommentListBaseURL: values.CommentListBaseURL,
		VODBaseURL: values.VODBaseURL, ImageXBaseURL: values.ImageXBaseURL, ImageServiceID: values.ImageServiceID,
		DeviceID: values.DeviceID, HeartbeatInterval: heartbeat, ConnectTimeout: connect,
		MessageTimeout: message, MaxReconnectAttempts: values.MaxReconnectAttempts, AutoReconnect: values.AutoReconnect,
		MsToken: values.MsToken, VerifyFP: values.VerifyFP, FP: values.FP, Cookie: values.Cookie,
		WebID: values.WebID, UIFID: values.UIFID, TSSign: values.TSSign, Ticket: values.Ticket,
		CertificatePEM: values.CertificatePEM, PublicKeyPEM: values.PublicKeyPEM, PrivateKeyPEM: values.PrivateKeyPEM,
		Dtrait: values.Dtrait, DtraitRSAPublicKeyPEM: values.DtraitRSAPublicKeyPEM,
		SendRequestTemplateBase64:        values.SendRequestTemplateBase64,
		CreateConversationTemplateBase64: values.CreateConversationTemplateBase64,
		StrangerRequestTemplateBase64:    values.StrangerRequestTemplateBase64,
		ABogusAlphabet0:                  values.ABogusAlphabet0, ABogusAlphabet1: values.ABogusAlphabet1,
	}, nil
}

func parseDuration(value string) (time.Duration, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	result, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("must be a duration such as 10s or 30s: %w", err)
	}
	return result, nil
}

func commandABogusGenerator(path string) douyin.ABogusGenerator {
	return func(params, userAgent string) (string, error) {
		input, err := json.Marshal(map[string]string{"params": params, "user_agent": userAgent})
		if err != nil {
			return "", err
		}
		commandContext, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		command := exec.CommandContext(commandContext, path)
		command.Stdin = strings.NewReader(string(input))
		output, err := command.Output()
		if err != nil {
			if commandContext.Err() != nil {
				return "", commandContext.Err()
			}
			return "", err
		}
		value := strings.TrimSpace(string(output))
		var response struct {
			ABogus string `json:"a_bogus"`
			Value  string `json:"value"`
		}
		if json.Unmarshal(output, &response) == nil {
			if response.ABogus != "" {
				return response.ABogus, nil
			}
			value = response.Value
		}
		if value == "" {
			return "", errors.New("a_bogus command returned an empty signature")
		}
		return value, nil
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
