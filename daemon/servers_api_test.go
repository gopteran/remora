package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"nhooyr.io/websocket"

	"github.com/gopteran/remora/internal/events"
	"github.com/gopteran/remora/pkg/containers"
	"github.com/gopteran/remora/server"
)

type apiFakeEnv struct {
	containers.Environment // unimplemented methods panic if called
	mu                     sync.Mutex
	cb                     containers.ConsoleCallback
	running                bool
	written                []string
}

func (f *apiFakeEnv) SetupContainer(context.Context) error         { return nil }
func (f *apiFakeEnv) DestroyContainer(context.Context, bool) error { return nil }
func (f *apiFakeEnv) Start(context.Context) error                  { f.set(true); return nil }
func (f *apiFakeEnv) Stop(context.Context, int) error              { f.set(false); return nil }
func (f *apiFakeEnv) Kill(context.Context) error                   { f.set(false); return nil }
func (f *apiFakeEnv) GetConsole(context.Context) (io.Reader, error) {
	return strings.NewReader("old line\n"), nil
}
func (f *apiFakeEnv) GetStats(context.Context) (*containers.Stats, error) {
	return &containers.Stats{MemoryBytesUsed: 5}, nil
}
func (f *apiFakeEnv) AttachConsole(_ context.Context, cb containers.ConsoleCallback) error {
	f.mu.Lock()
	f.cb = cb
	f.mu.Unlock()
	return nil
}
func (f *apiFakeEnv) GetState(context.Context) (containers.ProcessState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running {
		return containers.ProcessRunning, nil
	}
	return containers.ProcessStopped, nil
}
func (f *apiFakeEnv) Write(_ context.Context, b []byte) error {
	f.mu.Lock()
	f.written = append(f.written, strings.TrimSpace(string(b)))
	f.mu.Unlock()
	return nil
}
func (f *apiFakeEnv) set(v bool) { f.mu.Lock(); f.running = v; f.mu.Unlock() }
func (f *apiFakeEnv) emit(line string) {
	f.mu.Lock()
	cb := f.cb
	f.mu.Unlock()
	cb(line, false)
}

type apiFakeFactory struct{ env *apiFakeEnv }

func (f *apiFakeFactory) CreateEnvironment(context.Context, *server.ServerConfig) (containers.Environment, error) {
	return f.env, nil
}

const testAuthHeader = "X-Test-Auth"

func newTestAPI(t *testing.T) (*httptest.Server, *apiFakeEnv, *server.Manager) {
	t.Helper()
	bus := events.NewEventBus()
	env := &apiFakeEnv{}
	mgr := server.NewManager(bus, serverLogger{}, &apiFakeFactory{env: env})
	ws := NewWebSocketHandler(mgr, bus, serverLogger{})

	mux := http.NewServeMux()
	(&ServerAPI{Manager: mgr, DataRoot: t.TempDir(), WS: ws}).Register(mux,
		func(h http.HandlerFunc) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(testAuthHeader) != "ok" { // stands in for the mTLS check
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				h(w, r)
			}
		})
	ts := httptest.NewServer(loggingMiddlewareForTest(mux))
	t.Cleanup(func() { ws.Close(); ts.Close(); _ = mgr.Close() })
	return ts, env, mgr
}

// loggingMiddlewareForTest runs the mux behind the real response-writer
// wrapper so the websocket upgrade is exercised through it.
func loggingMiddlewareForTest(h http.Handler) http.Handler {
	return http.HandlerFunc(loggingMiddleware(h.ServeHTTP))
}

func do(t *testing.T, ts *httptest.Server, method, path string, body any, auth bool) *http.Response {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, ts.URL+path, rd)
	if auth {
		req.Header.Set(testAuthHeader, "ok")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func waitState(t *testing.T, mgr *server.Manager, uuid string, want server.ProcessState) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if s, _ := mgr.GetServerState(uuid); s == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	s, _ := mgr.GetServerState(uuid)
	t.Fatalf("state = %s, want %s", s, want)
}

func TestEveryRouteRequiresAuth(t *testing.T) {
	ts, _, _ := newTestAPI(t)
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/servers"},
		{"POST", "/api/servers"},
		{"GET", "/api/servers/abc"},
		{"DELETE", "/api/servers/abc"},
		{"POST", "/api/servers/abc/power"},
		{"POST", "/api/servers/abc/commands"},
		{"GET", "/api/servers/abc/logs"},
		{"GET", "/api/servers/abc/ws"},
	} {
		if got := do(t, ts, c.method, c.path, nil, false).StatusCode; got != http.StatusForbidden {
			t.Errorf("%s %s without auth = %d, want 403", c.method, c.path, got)
		}
	}
}

func TestServerLifecycle(t *testing.T) {
	ts, env, mgr := newTestAPI(t)

	cfg := map[string]any{
		"uuid": "abc-123", "name": "test", "image": "busybox", "memory": 128,
		"file_directory": "/etc", // must be ignored
	}
	resp := do(t, ts, "POST", "/api/servers", cfg, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	s, _ := mgr.GetServer("abc-123")
	if strings.HasPrefix(s.Config.FileDirectory, "/etc") || !strings.HasSuffix(s.Config.FileDirectory, "abc-123") {
		t.Fatalf("client-chosen directory leaked through: %s", s.Config.FileDirectory)
	}
	if got := do(t, ts, "POST", "/api/servers", cfg, true).StatusCode; got == http.StatusCreated {
		t.Fatal("duplicate create succeeded")
	}
	if got := do(t, ts, "POST", "/api/servers", map[string]any{"uuid": "../x", "name": "n", "image": "i", "memory": 1}, true).StatusCode; got != http.StatusBadRequest {
		t.Fatalf("bad uuid = %d", got)
	}

	if got := do(t, ts, "POST", "/api/servers/abc-123/power", map[string]string{"action": "nope"}, true).StatusCode; got != http.StatusBadRequest {
		t.Fatalf("bad action = %d", got)
	}
	if got := do(t, ts, "POST", "/api/servers/abc-123/power", map[string]string{"action": "start"}, true).StatusCode; got != http.StatusAccepted {
		t.Fatalf("start = %d", got)
	}
	waitState(t, mgr, "abc-123", server.ProcessOnline)
	if got := do(t, ts, "POST", "/api/servers/abc-123/power", map[string]string{"action": "start"}, true).StatusCode; got != http.StatusConflict {
		t.Fatalf("second start = %d", got)
	}

	if got := do(t, ts, "POST", "/api/servers/abc-123/commands", map[string]any{"commands": []string{"say hi"}}, true).StatusCode; got != http.StatusNoContent {
		t.Fatalf("commands = %d", got)
	}
	env.mu.Lock()
	if len(env.written) != 1 || env.written[0] != "say hi" {
		t.Fatalf("stdin = %v", env.written)
	}
	env.mu.Unlock()

	var logs struct{ Data []string }
	if err := json.NewDecoder(do(t, ts, "GET", "/api/servers/abc-123/logs", nil, true).Body).Decode(&logs); err != nil || len(logs.Data) != 1 {
		t.Fatalf("logs = %v %v", logs, err)
	}

	if got := do(t, ts, "POST", "/api/servers/abc-123/power", map[string]string{"action": "stop"}, true).StatusCode; got != http.StatusAccepted {
		t.Fatalf("stop = %d", got)
	}
	waitState(t, mgr, "abc-123", server.ProcessOffline)

	if got := do(t, ts, "DELETE", "/api/servers/abc-123", nil, true).StatusCode; got != http.StatusNoContent {
		t.Fatalf("delete = %d", got)
	}
	if got := do(t, ts, "GET", "/api/servers/abc-123", nil, true).StatusCode; got != http.StatusNotFound {
		t.Fatalf("get after delete = %d", got)
	}
}

func dialWS(t *testing.T, ts *httptest.Server, uuid string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := http.Header{}
	h.Set(testAuthHeader, "ok")
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/api/servers/"+uuid+"/ws",
		&websocket.DialOptions{HTTPHeader: h})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

func readMsg(t *testing.T, c *websocket.Conn) WSMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var m WSMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func sendMsg(t *testing.T, c *websocket.Conn, m WSMessage) {
	t.Helper()
	b, _ := json.Marshal(m)
	if err := c.Write(context.Background(), websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
}

func TestWebSocketConsoleAndPower(t *testing.T) {
	ts, env, mgr := newTestAPI(t)
	do(t, ts, "POST", "/api/servers", map[string]any{"uuid": "ws1", "name": "n", "image": "i", "memory": 1}, true)

	c1 := dialWS(t, ts, "ws1")
	if m := readMsg(t, c1); m.Event != "auth success" {
		t.Fatalf("first frame = %+v", m)
	}
	if m := readMsg(t, c1); m.Event != "status" || m.Args[0] != "offline" {
		t.Fatalf("second frame = %+v", m)
	}

	// A second client disconnecting must not affect the first (the old bus
	// closed a shared channel).
	c2 := dialWS(t, ts, "ws1")
	readMsg(t, c2)
	readMsg(t, c2)
	_ = c2.Close(websocket.StatusNormalClosure, "")

	sendMsg(t, c1, WSMessage{Event: "set state", Args: []string{"start"}})
	waitState(t, mgr, "ws1", server.ProcessOnline)

	env.emit("hello world")
	var sawLine, sawRunning bool
	for i := 0; i < 6 && (!sawLine || !sawRunning); i++ {
		m := readMsg(t, c1)
		switch {
		case m.Event == "console output" && m.Args[0] == "hello world":
			sawLine = true
		case m.Event == "status" && m.Args[0] == "running":
			sawRunning = true
		}
	}
	if !sawLine || !sawRunning {
		t.Fatalf("line=%v running=%v", sawLine, sawRunning)
	}

	sendMsg(t, c1, WSMessage{Event: "send command", Args: []string{"list"}})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		env.mu.Lock()
		n := len(env.written)
		env.mu.Unlock()
		if n == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("command never reached stdin")
}

func TestWebSocketUnknownServer(t *testing.T) {
	ts, _, _ := newTestAPI(t)
	if got := do(t, ts, "GET", "/api/servers/nope/ws", nil, true).StatusCode; got != http.StatusNotFound {
		t.Fatalf("status = %d", got)
	}
}

func TestCreateFromEgg(t *testing.T) {
	ts, _, mgr := newTestAPI(t)
	raw, err := os.ReadFile("../egg/testdata/pterodactyl-paper.json")
	if err != nil {
		t.Fatal(err)
	}

	body := map[string]any{
		"uuid": "egg-1", "name": "paper", "memory": 1024,
		"egg":         json.RawMessage(raw),
		"variables":   map[string]string{"MINECRAFT_VERSION": "1.21.4"},
		"egg_image":   "Java 21",
		"image":       "ignored", // the egg wins
		"startup":     "ignored",
		"environment": map[string]string{"X": "ignored"},
	}
	if got := do(t, ts, "POST", "/api/servers", body, true).StatusCode; got != http.StatusCreated {
		t.Fatalf("create = %d", got)
	}
	s, _ := mgr.GetServer("egg-1")
	c := s.Config
	if c.Image != "ghcr.io/pterodactyl/yolks:java_21" || c.StopCommand != "stop" ||
		!strings.Contains(c.Startup, "{{SERVER_JARFILE}}") ||
		c.Environment["MINECRAFT_VERSION"] != "1.21.4" || c.Environment["SERVER_JARFILE"] != "server.jar" ||
		c.Environment["X"] != "" {
		t.Fatalf("config = %+v", c)
	}

	for name, b := range map[string]map[string]any{
		"bad variable":     {"uuid": "egg-2", "name": "n", "egg": json.RawMessage(raw), "variables": map[string]string{"MINECRAFT_VERSION": strings.Repeat("x", 30)}},
		"unknown variable": {"uuid": "egg-3", "name": "n", "egg": json.RawMessage(raw), "variables": map[string]string{"NOPE": "1"}},
		"bad egg":          {"uuid": "egg-4", "name": "n", "egg": map[string]string{"name": "x"}},
		"variables no egg": {"uuid": "egg-5", "name": "n", "image": "busybox", "variables": map[string]string{"A": "1"}},
	} {
		resp := do(t, ts, "POST", "/api/servers", b, true)
		var e map[string]string
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if resp.StatusCode != http.StatusUnprocessableEntity || e["error"] == "" {
			t.Errorf("%s: status %d, body %v", name, resp.StatusCode, e)
		}
	}
	if _, err := mgr.GetServer("egg-2"); err == nil {
		t.Error("server created despite 422")
	}
}
