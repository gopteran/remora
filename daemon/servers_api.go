package daemon

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gopteran/remora/api"
	"github.com/gopteran/remora/egg"
	"github.com/gopteran/remora/pkg/containers/docker"
	"github.com/gopteran/remora/server"
)

const maxBodyBytes = 1 << 20

// ServerAPI exposes server lifecycle over HTTP. Routes and payloads follow
// the Wings API where it makes sense (see Register for the list). Every
// route is registered through the wrap function given to Register, which is
// where the mTLS certificate check goes; nothing here is reachable without it.
type ServerAPI struct {
	Manager  *server.Manager
	DataRoot string
	WS       *WebSocketHandler
}

// Register adds the routes to mux. wrap is applied to every handler.
//
//	GET    /api/servers                 list servers
//	POST   /api/servers                 create a server (body: server.ServerConfig, or see createRequest for egg input)
//	GET    /api/servers/{uuid}          details
//	DELETE /api/servers/{uuid}          stop and remove the container (files stay)
//	POST   /api/servers/{uuid}/power    {"action": "start|stop|restart|kill"}, 202
//	POST   /api/servers/{uuid}/commands {"commands": ["..."]}, 204
//	GET    /api/servers/{uuid}/logs     recent console lines, {"data": [...]}
//	GET    /api/servers/{uuid}/ws       websocket console
func (a *ServerAPI) Register(mux *http.ServeMux, wrap func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/servers", wrap(a.list))
	mux.HandleFunc("POST /api/servers", wrap(a.create))
	mux.HandleFunc("GET /api/servers/{uuid}", wrap(a.get))
	mux.HandleFunc("DELETE /api/servers/{uuid}", wrap(a.delete))
	mux.HandleFunc("POST /api/servers/{uuid}/power", wrap(a.power))
	mux.HandleFunc("POST /api/servers/{uuid}/commands", wrap(a.commands))
	mux.HandleFunc("GET /api/servers/{uuid}/logs", wrap(a.logs))
	if a.WS != nil {
		mux.HandleFunc("GET /api/servers/{uuid}/ws", wrap(a.WS.HandleWebSocket))
	}
}

type serverSummary struct {
	UUID  string `json:"uuid"`
	Name  string `json:"name"`
	Image string `json:"image"`
	State string `json:"state"`
}

func summarize(s *server.Server) serverSummary {
	return serverSummary{UUID: s.UUID, Name: s.Name, Image: s.Config.Image, State: wingsState(s.GetState())}
}

func (a *ServerAPI) list(w http.ResponseWriter, _ *http.Request) {
	all := a.Manager.AllServers()
	out := make([]serverSummary, 0, len(all))
	for _, s := range all {
		out = append(out, summarize(s))
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *ServerAPI) get(w http.ResponseWriter, r *http.Request) {
	s, err := a.Manager.GetServer(r.PathValue("uuid"))
	if err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summarize(s))
}

func (a *ServerAPI) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if !decodeBody(w, r, &req) {
		return
	}
	cfg := req.ServerConfig
	if len(req.Egg) > 0 {
		if !applyEgg(w, &req, &cfg) {
			return
		}
	} else if len(req.Variables) > 0 || req.EggImage != "" || req.EggStartup != "" {
		writeAPIError(w, http.StatusUnprocessableEntity, "variables, egg_image and egg_startup need an egg")
		return
	}
	if !docker.ValidUUID(cfg.UUID) {
		writeAPIError(w, http.StatusBadRequest, "invalid uuid")
		return
	}
	// The data directory is always ours: a client must not pick host paths.
	cfg.FileDirectory = filepath.Join(a.DataRoot, cfg.UUID)

	_, statErr := os.Stat(cfg.FileDirectory)
	existed := statErr == nil
	if err := os.MkdirAll(cfg.FileDirectory, 0o750); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "cannot create data directory")
		return
	}

	s, err := a.Manager.CreateServer(r.Context(), &cfg)
	if err != nil {
		if !existed {
			_ = os.Remove(cfg.FileDirectory) // only removes it if still empty
		}
		// Config problems are the client's; the manager reports them as plain errors.
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, summarize(s))
}

// createRequest is server.ServerConfig plus optional egg input. With "egg"
// set, image, startup, stop_command and environment are taken from the egg
// and whatever the body says for those four fields is replaced.
type createRequest struct {
	server.ServerConfig
	Egg        json.RawMessage   `json:"egg,omitempty"`         // Pterodactyl or Pelican JSON export
	Variables  map[string]string `json:"variables,omitempty"`   // env_variable -> value
	EggImage   string            `json:"egg_image,omitempty"`   // docker_images name; default is the first
	EggStartup string            `json:"egg_startup,omitempty"` // startup command name; default is the first
}

// applyEgg fills cfg from the egg. On failure it has written the 422.
func applyEgg(w http.ResponseWriter, req *createRequest, cfg *server.ServerConfig) bool {
	e, err := egg.Parse(bytes.NewReader(req.Egg))
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
		return false
	}
	res, err := e.Resolve(req.Variables, egg.ResolveOptions{ImageName: req.EggImage, StartupName: req.EggStartup})
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
		return false
	}
	cfg.Image = res.Image
	cfg.Startup = res.Startup
	cfg.StopCommand = res.StopCommand
	cfg.Environment = res.Env
	if cfg.EggID == "" {
		cfg.EggID = e.UUID
	}
	return true
}

func (a *ServerAPI) delete(w http.ResponseWriter, r *http.Request) {
	if err := a.Manager.DeleteServer(r.Context(), r.PathValue("uuid")); err != nil {
		writeServerError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *ServerAPI) power(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action string `json:"action"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := runPower(a.Manager, a.Manager.Logger(), r.PathValue("uuid"), body.Action); err != nil {
		writeServerError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (a *ServerAPI) commands(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Commands []string `json:"commands"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	uuid := r.PathValue("uuid")
	if _, err := a.Manager.GetServer(uuid); err != nil {
		writeServerError(w, err)
		return
	}
	if state, _ := a.Manager.GetServerState(uuid); state == server.ProcessOffline {
		writeAPIError(w, http.StatusConflict, server.ErrServerNotRunning.Error())
		return
	}
	for _, c := range body.Commands {
		if err := a.Manager.SendConsoleCommand(r.Context(), uuid, c); err != nil {
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *ServerAPI) logs(w http.ResponseWriter, r *http.Request) {
	s, err := a.Manager.GetServer(r.PathValue("uuid"))
	if err != nil {
		writeServerError(w, err)
		return
	}
	size := 100
	if v := r.URL.Query().Get("size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			writeAPIError(w, http.StatusBadRequest, "size must be 1-1000")
			return
		}
		size = n
	}
	lines := []string{}
	if rd, err := s.Environment.GetConsole(r.Context()); err == nil && rd != nil {
		sc := bufio.NewScanner(rd)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			lines = append(lines, sc.Text())
		}
	}
	if len(lines) > size {
		lines = lines[len(lines)-size:]
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": lines})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(v); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func writeServerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, server.ErrServerNotFound):
		writeAPIError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, server.ErrServerAlreadyRunning), errors.Is(err, server.ErrServerNotRunning):
		writeAPIError(w, http.StatusConflict, err.Error())
	case errors.Is(err, errUnknownAction):
		writeAPIError(w, http.StatusBadRequest, err.Error())
	default:
		writeAPIError(w, http.StatusInternalServerError, err.Error())
	}
}

// Wings-style bodies: plain JSON, errors as {"error": "..."}.
func writeJSON(w http.ResponseWriter, status int, v any) {
	api.SetSecurityHeaders(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
