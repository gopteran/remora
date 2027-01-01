package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gopteran/remora/internal/events"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/server"
	"nhooyr.io/websocket"
)

// The websocket protocol follows Wings: every frame is
// {"event": "<name>", "args": ["..."]}.
//
// Server -> client events: "auth success", "status", "console output",
// "stats", "daemon error".
// Client -> server events: "auth" (acknowledged, see below), "send logs",
// "send stats", "send command", "set state".
//
// Deviation from Wings: there is no JWT. The connection is already
// authenticated by mTLS (the route sits behind the certificate middleware),
// so "auth success" is sent right after the upgrade and a client "auth"
// event is just acknowledged again.

const (
	wsReadLimit   = 64 * 1024
	wsSendBuffer  = 256
	wsPingEvery   = 30 * time.Second
	wsWriteWait   = 10 * time.Second
	wsPowerBudget = 2 * time.Minute
	wsStopTimeout = 10
)

// WSMessage is a single websocket frame.
type WSMessage struct {
	Event string   `json:"event"`
	Args  []string `json:"args"`
}

// WebSocketHandler serves the per-server console websocket.
type WebSocketHandler struct {
	serverManager *server.Manager
	eventBus      *events.EventBus
	logger        logging.LoggerInterface

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewWebSocketHandler creates a new WebSocket handler.
func NewWebSocketHandler(sm *server.Manager, eb *events.EventBus, logger logging.LoggerInterface) *WebSocketHandler {
	if eb == nil {
		eb = events.GlobalEventBus
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &WebSocketHandler{serverManager: sm, eventBus: eb, logger: logger, ctx: ctx, cancel: cancel}
}

// Close disconnects all clients and waits for their handlers to return.
func (wsh *WebSocketHandler) Close() {
	wsh.cancel()
	wsh.wg.Wait()
}

// HandleWebSocket upgrades the request and serves one client. The server
// comes from the {uuid} path value.
func (wsh *WebSocketHandler) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	uuid := r.PathValue("uuid")
	srv, err := wsh.serverManager.GetServer(uuid)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "server not found")
		return
	}

	conn, err := websocket.Accept(w, r, nil) // default: same-origin only
	if err != nil {
		if wsh.logger != nil {
			wsh.logger.Warn(fmt.Sprintf("websocket upgrade failed: %v", err), logging.NewField("server_uuid", uuid))
		}
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(wsReadLimit)

	wsh.wg.Add(1)
	defer wsh.wg.Done()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() { // stop when the daemon shuts down
		select {
		case <-wsh.ctx.Done():
			cancel()
		case <-ctx.Done():
		}
	}()

	// Subscribe before sending anything so no event falls in the gap.
	evCh, unsub := wsh.eventBus.SubscribeServer(uuid, wsSendBuffer)
	defer unsub()

	c := &wsClient{h: wsh, srv: srv, conn: conn, ctx: ctx}
	if err := c.send(WSMessage{Event: "auth success"}); err != nil {
		return
	}
	_ = c.send(WSMessage{Event: "status", Args: []string{wingsState(srv.GetState())}})

	readErr := make(chan error, 1)
	go func() { readErr <- c.readLoop() }()

	ping := time.NewTicker(wsPingEvery)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusGoingAway, "shutting down")
			return
		case err := <-readErr:
			if websocket.CloseStatus(err) == websocket.StatusNormalClosure ||
				websocket.CloseStatus(err) == websocket.StatusGoingAway {
				_ = conn.Close(websocket.StatusNormalClosure, "")
			}
			return
		case ev := <-evCh:
			if msg, ok := eventToMessage(ev); ok {
				if err := c.send(msg); err != nil {
					return
				}
			}
		case <-ping.C:
			pctx, pcancel := context.WithTimeout(ctx, wsWriteWait)
			err := conn.Ping(pctx)
			pcancel()
			if err != nil {
				return
			}
		}
	}
}

type wsClient struct {
	h    *WebSocketHandler
	srv  *server.Server
	conn *websocket.Conn
	ctx  context.Context
}

func (c *wsClient) send(m WSMessage) error {
	if m.Args == nil {
		m.Args = []string{}
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.ctx, wsWriteWait)
	defer cancel()
	return c.conn.Write(ctx, websocket.MessageText, data)
}

func (c *wsClient) readLoop() error {
	for {
		_, data, err := c.conn.Read(c.ctx)
		if err != nil {
			return err
		}
		var msg WSMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			_ = c.send(WSMessage{Event: "daemon error", Args: []string{"invalid message"}})
			continue
		}
		c.handle(msg)
	}
}

func (c *wsClient) handle(msg WSMessage) {
	arg := ""
	if len(msg.Args) > 0 {
		arg = msg.Args[0]
	}
	switch msg.Event {
	case "auth":
		_ = c.send(WSMessage{Event: "auth success"})

	case "send logs":
		rd, err := c.srv.Environment.GetConsole(c.ctx)
		if err != nil || rd == nil {
			return
		}
		sc := bufio.NewScanner(rd)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			if c.send(WSMessage{Event: "console output", Args: []string{sc.Text()}}) != nil {
				return
			}
		}

	case "send stats":
		st, err := c.srv.Environment.GetStats(c.ctx)
		if err != nil {
			return // not running
		}
		b, _ := json.Marshal(map[string]any{
			"state":              wingsState(c.srv.GetState()),
			"memory_bytes":       st.MemoryBytesUsed,
			"memory_limit_bytes": st.MemoryBytesLimit,
			"cpu_absolute":       st.CPUAbsolute,
			"network":            map[string]int64{"rx_bytes": st.NetworkRxBytes, "tx_bytes": st.NetworkTxBytes},
			"uptime":             st.Uptime,
			"disk_bytes":         st.DiskBytesUsed,
		})
		_ = c.send(WSMessage{Event: "stats", Args: []string{string(b)}})

	case "send command":
		if strings.TrimSpace(arg) == "" {
			return
		}
		ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
		defer cancel()
		if err := c.h.serverManager.SendConsoleCommand(ctx, c.srv.UUID, arg); err != nil {
			_ = c.send(WSMessage{Event: "daemon error", Args: []string{err.Error()}})
		}

	case "set state":
		if err := c.h.power(c.srv.UUID, arg); err != nil {
			_ = c.send(WSMessage{Event: "daemon error", Args: []string{err.Error()}})
		}

	default:
		_ = c.send(WSMessage{Event: "daemon error", Args: []string{"unknown event"}})
	}
}

// power validates and starts a power action in the background; its
// outcome is visible through status events. Shared with the REST route.
func (wsh *WebSocketHandler) power(uuid, action string) error {
	return runPower(wsh.serverManager, wsh.logger, uuid, action)
}

var errUnknownAction = errors.New("unknown power action")

func runPower(m *server.Manager, logger logging.LoggerInterface, uuid, action string) error {
	state, err := m.GetServerState(uuid)
	if err != nil {
		return err
	}
	var fn func(context.Context) error
	switch action {
	case "start":
		if state != server.ProcessOffline {
			return server.ErrServerAlreadyRunning
		}
		fn = func(ctx context.Context) error { return m.StartServer(ctx, uuid) }
	case "stop":
		if state == server.ProcessOffline {
			return server.ErrServerNotRunning
		}
		fn = func(ctx context.Context) error { return m.StopServer(ctx, uuid, wsStopTimeout) }
	case "restart":
		fn = func(ctx context.Context) error { return m.RestartServer(ctx, uuid, wsStopTimeout) }
	case "kill":
		fn = func(ctx context.Context) error { return m.KillServer(ctx, uuid) }
	default:
		return errUnknownAction
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), wsPowerBudget)
		defer cancel()
		if err := fn(ctx); err != nil && logger != nil {
			logger.Error(fmt.Sprintf("power action %s failed: %v", action, err), logging.NewField("server_uuid", uuid))
		}
	}()
	return nil
}

// wingsState maps our process states to the names Wings clients expect.
func wingsState(s server.ProcessState) string {
	switch s {
	case server.ProcessOnline:
		return "running"
	case server.ProcessStarting, server.ProcessRestarting, server.ProcessInstalling:
		return "starting"
	case server.ProcessStopping:
		return "stopping"
	default:
		return "offline"
	}
}

// eventToMessage translates a bus event into a Wings frame.
func eventToMessage(ev events.Event) (WSMessage, bool) {
	switch ev.Type {
	case events.EventConsoleOutput:
		line, _ := ev.Data["line"].(string)
		return WSMessage{Event: "console output", Args: []string{line}}, true
	case events.EventInstallOutput:
		line, _ := ev.Data["line"].(string)
		return WSMessage{Event: "install output", Args: []string{line}}, true
	case events.EventServerStarting, events.EventServerRestarting:
		return WSMessage{Event: "status", Args: []string{"starting"}}, true
	case events.EventServerStarted:
		if _, failed := ev.Data["error"]; failed {
			return WSMessage{Event: "status", Args: []string{"offline"}}, true
		}
		return WSMessage{Event: "status", Args: []string{"running"}}, true
	case events.EventServerStopping:
		return WSMessage{Event: "status", Args: []string{"stopping"}}, true
	case events.EventServerStopped, events.EventServerCrashed:
		return WSMessage{Event: "status", Args: []string{"offline"}}, true
	}
	return WSMessage{}, false
}
