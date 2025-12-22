package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gopteran/remora/internal/events"
	"github.com/gopteran/remora/pkg/logging"
	"github.com/gopteran/remora/server"
	"nhooyr.io/websocket"
)

// WebSocketHandler manages WebSocket connections for real-time server events
type WebSocketHandler struct {
	serverManager *server.Manager
	eventBus      *events.EventBus
	logger        logging.LoggerInterface
	connections   sync.Map // serverUUID -> []*wsConn
	mu            sync.RWMutex
}

// wsConn represents a single WebSocket connection
type wsConn struct {
	serverUUID string
	conn       *websocket.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	done       chan struct{}
}

// WebSocketMessage represents a message sent over WebSocket
type WebSocketMessage struct {
	Action string                 `json:"action"`
	Token  string                 `json:"token,omitempty"`
	Data   map[string]interface{} `json:"data,omitempty"`
}

// EventMessage represents an event sent to clients
type EventMessage struct {
	Type      string                 `json:"type"`
	Timestamp time.Time              `json:"timestamp"`
	ServerID  string                 `json:"server_id"`
	Data      map[string]interface{} `json:"data"`
}

// NewWebSocketHandler creates a new WebSocket handler
func NewWebSocketHandler(sm *server.Manager, eb *events.EventBus, logger logging.LoggerInterface) *WebSocketHandler {
	if eb == nil {
		eb = events.GlobalEventBus
	}
	return &WebSocketHandler{
		serverManager: sm,
		eventBus:      eb,
		logger:        logger,
	}
}

// HandleWebSocket handles new WebSocket connections
func (wsh *WebSocketHandler) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	serverUUID := r.URL.Query().Get("server_uuid")
	if serverUUID == "" {
		http.Error(w, "server_uuid required", http.StatusBadRequest)
		return
	}

	// Verify server exists
	_, err := wsh.serverManager.GetServer(serverUUID)
	if err != nil {
		http.Error(w, "server not found", http.StatusNotFound)
		return
	}

	// Upgrade connection
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: false,
	})
	if err != nil {
		if wsh.logger != nil {
			wsh.logger.Error(fmt.Sprintf("Failed to upgrade WebSocket: %v", err), logging.NewField("server_uuid", serverUUID))
		}
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	ws := &wsConn{
		serverUUID: serverUUID,
		conn:       conn,
		ctx:        ctx,
		cancel:     cancel,
		done:       make(chan struct{}),
	}

	// Register connection
	wsh.registerConnection(ws)
	defer wsh.unregisterConnection(ws)

	if wsh.logger != nil {
		wsh.logger.Info(fmt.Sprintf("WebSocket connected for server %s", serverUUID), logging.NewField("server_uuid", serverUUID))
	}

	// Handle connection
	wsh.handleConnection(ws)
}

// handleConnection manages a single WebSocket connection
func (wsh *WebSocketHandler) handleConnection(ws *wsConn) {
	// Get event channel for this server
	eventChan := wsh.eventBus.GetServerChannel(ws.serverUUID, 100)
	defer wsh.eventBus.CloseServerChannel(ws.serverUUID)

	// Ticker for keepalive ping
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ws.done:
			return

		case <-ws.ctx.Done():
			return

		case event := <-eventChan:
			// Forward event to client
			msg := EventMessage{
				Type:      string(event.Type),
				Timestamp: event.Timestamp,
				ServerID:  event.ServerID,
				Data:      event.Data,
			}

			data, _ := json.Marshal(msg)
			if err := ws.conn.Write(ws.ctx, websocket.MessageText, data); err != nil {
				if wsh.logger != nil {
					wsh.logger.Warn(fmt.Sprintf("Failed to send event to client: %v", err))
				}
				return
			}

		case <-ticker.C:
			// Send ping to keep connection alive
			if err := ws.conn.Ping(ws.ctx); err != nil {
				return
			}

		default:
			// Read incoming message (non-blocking)
			ctx, cancel := context.WithTimeout(ws.ctx, 100*time.Millisecond)
			_, data, err := ws.conn.Read(ctx)
			cancel()

			if err != nil {
				// Expected timeout errors are fine
				if websocket.CloseStatus(err) == websocket.StatusNormalClosure {
					return
				}
				continue
			}

			// Handle client message (console commands, etc.)
			var wsMsg WebSocketMessage
			if err := json.Unmarshal(data, &wsMsg); err != nil {
				if wsh.logger != nil {
					wsh.logger.Warn(fmt.Sprintf("Failed to parse WebSocket message: %v", err))
				}
				continue
			}

			wsh.handleClientMessage(ws, wsMsg)
		}
	}
}

// handleClientMessage processes messages from the client
func (wsh *WebSocketHandler) handleClientMessage(ws *wsConn, msg WebSocketMessage) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	switch msg.Action {
	case "console":
		// Send console command
		if command, ok := msg.Data["command"].(string); ok {
			if err := wsh.serverManager.SendConsoleCommand(ctx, ws.serverUUID, command); err != nil {
				if wsh.logger != nil {
					wsh.logger.Error(fmt.Sprintf("Failed to send console command: %v", err))
				}
			}
		}

	case "power":
		// Power action
		if action, ok := msg.Data["action"].(string); ok {
			wsh.handlePowerAction(ctx, ws.serverUUID, action)
		}

	case "ping":
		// Respond to ping
		response := EventMessage{
			Type:      "pong",
			Timestamp: time.Now(),
			ServerID:  ws.serverUUID,
		}
		data, _ := json.Marshal(response)
		ws.conn.Write(ctx, websocket.MessageText, data)

	default:
		if wsh.logger != nil {
			wsh.logger.Warn(fmt.Sprintf("Unknown WebSocket action: %s", msg.Action))
		}
	}
}

// handlePowerAction processes power actions
func (wsh *WebSocketHandler) handlePowerAction(ctx context.Context, serverUUID, action string) {
	switch action {
	case "start":
		if err := wsh.serverManager.StartServer(ctx, serverUUID); err != nil {
			if wsh.logger != nil {
				wsh.logger.Error(fmt.Sprintf("Failed to start server: %v", err))
			}
		}

	case "stop":
		if err := wsh.serverManager.StopServer(ctx, serverUUID, 10); err != nil {
			if wsh.logger != nil {
				wsh.logger.Error(fmt.Sprintf("Failed to stop server: %v", err))
			}
		}

	case "restart":
		if err := wsh.serverManager.RestartServer(ctx, serverUUID, 10); err != nil {
			if wsh.logger != nil {
				wsh.logger.Error(fmt.Sprintf("Failed to restart server: %v", err))
			}
		}

	case "kill":
		if err := wsh.serverManager.KillServer(ctx, serverUUID); err != nil {
			if wsh.logger != nil {
				wsh.logger.Error(fmt.Sprintf("Failed to kill server: %v", err))
			}
		}
	}
}

// registerConnection registers a new connection
func (wsh *WebSocketHandler) registerConnection(ws *wsConn) {
	conns, _ := wsh.connections.LoadOrStore(ws.serverUUID, make([]*wsConn, 0))
	list := conns.([]*wsConn)
	list = append(list, ws)
	wsh.connections.Store(ws.serverUUID, list)
}

// unregisterConnection removes a connection
func (wsh *WebSocketHandler) unregisterConnection(ws *wsConn) {
	conns, ok := wsh.connections.Load(ws.serverUUID)
	if !ok {
		return
	}

	list := conns.([]*wsConn)
	for i, conn := range list {
		if conn == ws {
			list = append(list[:i], list[i+1:]...)
			break
		}
	}

	if len(list) == 0 {
		wsh.connections.Delete(ws.serverUUID)
	} else {
		wsh.connections.Store(ws.serverUUID, list)
	}

	ws.cancel()
	close(ws.done)
	ws.conn.Close(websocket.StatusNormalClosure, "")

	if wsh.logger != nil {
		wsh.logger.Info(fmt.Sprintf("WebSocket disconnected for server %s", ws.serverUUID))
	}
}

// BroadcastEvent sends an event to all connected clients for a server
func (wsh *WebSocketHandler) BroadcastEvent(serverUUID string, event events.Event) {
	conns, ok := wsh.connections.Load(serverUUID)
	if !ok {
		return
	}

	list := conns.([]*wsConn)
	msg := EventMessage{
		Type:      string(event.Type),
		Timestamp: event.Timestamp,
		ServerID:  event.ServerID,
		Data:      event.Data,
	}

	data, _ := json.Marshal(msg)

	for _, ws := range list {
		go func(w *wsConn) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			w.conn.Write(ctx, websocket.MessageText, data)
		}(ws)
	}
}

// CloseAllConnections closes all WebSocket connections
func (wsh *WebSocketHandler) CloseAllConnections() {
	wsh.connections.Range(func(key, value interface{}) bool {
		list := value.([]*wsConn)
		for _, ws := range list {
			ws.cancel()
		}
		return true
	})
	wsh.connections.Range(func(key, value interface{}) bool {
		wsh.connections.Delete(key)
		return true
	})
}
