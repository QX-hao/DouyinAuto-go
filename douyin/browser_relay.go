package douyin

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const browserRelayReconnectWait = 30 * time.Second

// browserRelay is the local WebSocket endpoint used by the browser-side
// injector. The browser owns the upstream Douyin connection; this endpoint
// only receives the browser's binary frames and never handles account cookies.
type browserRelay struct {
	config Config

	upgrader websocket.Upgrader

	mu          sync.Mutex
	server      *http.Server
	listener    net.Listener
	ctx         context.Context
	cancel      context.CancelFunc
	connections chan *websocket.Conn
	pending     bool
	active      bool
}

func newBrowserRelay(config Config) *browserRelay {
	return &browserRelay{
		config: config,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  16 << 10,
			WriteBufferSize: 16 << 10,
			CheckOrigin: func(request *http.Request) bool {
				return browserRelayOriginAllowed(request.Header.Get("Origin"))
			},
		},
		connections: make(chan *websocket.Conn, 1),
	}
}

func (r *browserRelay) start(parent context.Context) error {
	if parent == nil {
		parent = context.Background()
	}
	listener, err := net.Listen("tcp", r.config.BrowserRelayListenAddr)
	if err != nil {
		return wrapError(ErrConnectionFailed, "start browser relay", err)
	}

	ctx, cancel := context.WithCancel(parent)
	mux := http.NewServeMux()
	mux.HandleFunc(r.config.BrowserRelayPath, r.handleRelay)
	if r.config.BrowserRelayPath != "/healthz" {
		mux.HandleFunc("/healthz", r.handleHealth)
	}
	server := &http.Server{Handler: mux}

	r.mu.Lock()
	r.listener = listener
	r.server = server
	r.ctx = ctx
	r.cancel = cancel
	r.mu.Unlock()

	go func() {
		if serveErr := server.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			// The waiting side observes the context or connection timeout. There is
			// no account data to expose in this background error path.
		}
	}()
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	return nil
}

func (r *browserRelay) endpoint() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listener == nil {
		return ""
	}
	host, port, err := net.SplitHostPort(r.listener.Addr().String())
	if err != nil {
		return "ws://" + r.listener.Addr().String() + r.config.BrowserRelayPath
	}
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	return "ws://" + net.JoinHostPort(host, port) + r.config.BrowserRelayPath
}

func (r *browserRelay) accept(ctx context.Context, timeout time.Duration) (*websocket.Conn, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var timer *time.Timer
	var timerC <-chan time.Time
	if timeout > 0 {
		timer = time.NewTimer(timeout)
		timerC = timer.C
		defer timer.Stop()
	}

	select {
	case conn := <-r.connections:
		r.mu.Lock()
		r.pending = false
		r.active = true
		r.mu.Unlock()
		return conn, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timerC:
		return nil, context.DeadlineExceeded
	}
}

func (r *browserRelay) release() {
	r.mu.Lock()
	r.active = false
	r.mu.Unlock()
}

func (r *browserRelay) close() error {
	r.mu.Lock()
	cancel := r.cancel
	server := r.server
	listener := r.listener
	r.cancel = nil
	r.server = nil
	r.listener = nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if server != nil {
		_ = server.Close()
	}
	if listener != nil {
		_ = listener.Close()
	}
	for {
		select {
		case conn := <-r.connections:
			_ = conn.Close()
		default:
			return nil
		}
	}
}

func (r *browserRelay) handleRelay(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != r.config.BrowserRelayPath {
		http.NotFound(writer, request)
		return
	}
	if !r.tokenMatches(request.URL.Query().Get("token")) {
		http.Error(writer, "browser relay authentication failed", http.StatusUnauthorized)
		return
	}

	conn, err := r.upgrader.Upgrade(writer, request, nil)
	if err != nil {
		return
	}
	r.mu.Lock()
	if r.active || r.pending {
		r.mu.Unlock()
		_ = conn.Close()
		return
	}
	r.pending = true
	ctx := r.ctx
	r.mu.Unlock()

	select {
	case r.connections <- conn:
	case <-ctx.Done():
		r.mu.Lock()
		r.pending = false
		r.mu.Unlock()
		_ = conn.Close()
	}
}

func (r *browserRelay) handleHealth(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writer.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(map[string]string{
		"status":  "ok",
		"service": "douyin-auto-browser-relay",
	})
}

func (r *browserRelay) tokenMatches(token string) bool {
	expected := strings.TrimSpace(r.config.BrowserRelayToken)
	if expected == "" {
		return true
	}
	provided := strings.TrimSpace(token)
	if len(expected) != len(provided) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1
}

func browserRelayOriginAllowed(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" || origin == "null" {
		return true
	}
	switch strings.ToLower(origin) {
	case "https://www.douyin.com", "https://douyin.com", "http://localhost", "http://127.0.0.1":
		return true
	default:
		return false
	}
}
