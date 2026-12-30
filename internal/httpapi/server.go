// Package httpapi serves the REST API under /api/v1/, the SSE stream, and the web client.
package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jameynakama/whatnow/internal/agent"
	"github.com/jameynakama/whatnow/internal/domain"
	"github.com/jameynakama/whatnow/internal/integrations"
	"github.com/jameynakama/whatnow/internal/llm"
	"github.com/jameynakama/whatnow/internal/planner"
	"github.com/jameynakama/whatnow/internal/secrets"
	"github.com/jameynakama/whatnow/internal/service"
	"github.com/jameynakama/whatnow/internal/settings"
	"github.com/jameynakama/whatnow/internal/stream"
)

// Deps is what the API needs from the rest of the app.
type Deps struct {
	Service *service.Service
	Hub     *stream.Hub
	// DB holds the settings document.
	DB *sql.DB
	// Loc is the user's time zone, which turns a date into a day of events.
	Loc *time.Location
	Now func() time.Time
	// OnCapture is called with each task created from raw text, as it was captured.
	OnCapture func(task domain.Task)
	// Clean runs cleanup on a captured task right away, for the morning's brain dump.
	Clean func(ctx context.Context, captured domain.Task) (int64, error)
	// NewClient builds an LLM client from settings, for the connection test.
	NewClient func(context.Context, settings.Settings) (llm.Client, settings.ProviderConfig, error)
	// Keys holds the provider API keys.
	Keys    settings.Keys
	Planner *planner.Planner
	Agent   *agent.Agent
	// Static serves the web client for every GET outside the API.
	Static       http.Handler
	Integrations *integrations.Runner
	// Hosted serves one user of a shared server: the front door has already authenticated the
	// request, so there is no local-only guard and no allowed hosts to set.
	Hosted bool
}

type Server struct {
	Deps
}

// Mutation is the response to every write. It carries the batch ID so the UI can offer undo.
type Mutation struct {
	BatchID int64 `json:"batch_id"`
	Data    any   `json:"data,omitempty"`
}

func New(d Deps) http.Handler {
	s := &Server{Deps: d}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/tasks", s.listTasks)
	mux.HandleFunc("POST /api/v1/tasks", s.createTask)
	mux.HandleFunc("PUT /api/v1/tasks/{id}", s.updateTask)
	mux.HandleFunc("POST /api/v1/tasks/{id}/status", s.setTaskStatus)
	mux.HandleFunc("DELETE /api/v1/tasks/{id}", s.deleteTask)
	mux.HandleFunc("POST /api/v1/tasks/{id}/push", s.pushTask)
	mux.HandleFunc("POST /api/v1/tasks/{id}/move", s.moveTask)
	mux.HandleFunc("GET /api/v1/blockers", s.listBlockers)
	mux.HandleFunc("POST /api/v1/tasks/{id}/blockers", s.addBlocker)
	mux.HandleFunc("DELETE /api/v1/tasks/{id}/blockers/{blockedBy}", s.removeBlocker)
	mux.HandleFunc("POST /api/v1/batches/{id}/undo", s.undo)
	mux.HandleFunc("GET /api/v1/events", s.listEvents)
	mux.HandleFunc("POST /api/v1/events", s.createEvent)
	mux.HandleFunc("PUT /api/v1/events/{id}", s.updateEvent)
	mux.HandleFunc("DELETE /api/v1/events/{id}", s.deleteEvent)
	mux.HandleFunc("GET /api/v1/today", s.today)
	mux.HandleFunc("GET /api/v1/morning", s.morning)
	mux.HandleFunc("POST /api/v1/today/start", s.startDay)
	mux.HandleFunc("GET /api/v1/today/wrap", s.wrapReview)
	mux.HandleFunc("POST /api/v1/today/wrap", s.wrapUp)
	mux.HandleFunc("PUT /api/v1/today/pace", s.setPace)
	mux.HandleFunc("POST /api/v1/today/replan", s.replan)
	mux.HandleFunc("POST /api/v1/whatnow", s.whatNow)
	mux.HandleFunc("GET /api/v1/chat", s.chatHistory)
	mux.HandleFunc("POST /api/v1/chat", s.chat)
	mux.HandleFunc("GET /api/v1/stream", s.stream)
	mux.HandleFunc("GET /api/v1/settings", s.getSettings)
	mux.HandleFunc("PUT /api/v1/settings", s.putSettings)
	mux.HandleFunc("PUT /api/v1/settings/keys/{provider}", s.putKey)
	mux.HandleFunc("DELETE /api/v1/settings/keys/{provider}", s.deleteKey)
	mux.HandleFunc("POST /api/v1/settings/test", s.testConnection)
	mux.HandleFunc("GET /api/v1/integrations", s.listIntegrations)
	mux.HandleFunc("PUT /api/v1/integrations/{id}", s.saveIntegration)
	mux.HandleFunc("PUT /api/v1/integrations/{id}/enabled", s.enableIntegration)
	mux.HandleFunc("PUT /api/v1/integrations/{id}/via", s.setVia)
	mux.HandleFunc("POST /api/v1/integrations/{id}/pull", s.pullIntegration)
	mux.HandleFunc("POST /api/v1/integrations/{id}/add", s.addTickets)
	mux.HandleFunc("POST /api/v1/integrations/{id}/skipped", s.skipIntegration)
	mux.HandleFunc("DELETE /api/v1/integrations/{id}/skipped/{key}", s.unskipIntegration)
	mux.HandleFunc("GET /api/v1/chores", s.choreBoard)
	mux.HandleFunc("GET /api/v1/chores/presets", s.chorePresets)
	mux.HandleFunc("POST /api/v1/chores/send", s.sendChores)
	mux.HandleFunc("POST /api/v1/chores/return", s.returnChores)
	mux.HandleFunc("PUT /api/v1/chores/{id}", s.updateChore)
	mux.HandleFunc("DELETE /api/v1/chores/{id}", s.deleteChore)
	mux.HandleFunc("POST /api/v1/chores/{id}/done", s.completeChore)
	mux.HandleFunc("POST /api/v1/chores/{id}/level", s.setChoreLevel)
	mux.HandleFunc("POST /api/v1/rooms", s.createRoom)
	mux.HandleFunc("PUT /api/v1/rooms/{id}", s.renameRoom)
	mux.HandleFunc("DELETE /api/v1/rooms/{id}", s.deleteRoom)
	mux.HandleFunc("POST /api/v1/rooms/{id}/chores", s.createChore)
	mux.HandleFunc("DELETE /api/v1/data", s.deleteData)
	mux.HandleFunc("GET /api/v1/clock", s.clock)
	mux.HandleFunc("GET /api/v1/session", s.session)
	mux.Handle("GET /", d.Static)
	if d.Hosted {
		// Only the front door reaches this, for a push made with the user's key.
		mux.HandleFunc("POST /api/v1/integrations/{id}/received", s.receiveTickets)
		return mux
	}
	return s.localOnly(mux)
}

// localOnly rejects requests another site could make through the user's browser. A Host that
// isn't loopback or allowed in settings means DNS rebinding. A write that isn't JSON means a
// cross-site form post, which skips the CORS preflight a JSON request triggers and this server
// never answers.
func (s *Server) localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r.Host) && !s.isAllowed(r) {
			writeJSON(w, http.StatusForbidden, errorBody{"requests must come from this machine or an allowed host"})
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mt != "application/json" {
				writeJSON(w, http.StatusUnsupportedMediaType, errorBody{"writes must be application/json"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopback(hostport string) bool {
	host := hostname(hostport)
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// isAllowed reports whether the request's Host is one of the allowed hosts in settings. Settings
// that can't be read allow nothing.
func (s *Server) isAllowed(r *http.Request) bool {
	saved, err := settings.Load(r.Context(), s.DB)
	if err != nil {
		log.Printf("load settings for allowed hosts: %v", err)
		return false
	}
	host := hostname(r.Host)
	return slices.ContainsFunc(saved.AllowedHosts, func(h string) bool { return strings.EqualFold(h, host) })
}

// hostname strips the port and any IPv6 brackets from a Host header.
func hostname(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	return strings.Trim(host, "[]")
}

// write runs op in a new user batch, publishes the batch, and responds with its ID.
func (s *Server) write(w http.ResponseWriter, r *http.Request, status int, op func(batch int64) (any, error)) {
	ctx := r.Context()
	batch, err := s.Service.NewBatch(ctx, domain.ActorUser)
	if err != nil {
		writeError(w, err)
		return
	}
	data, err := op(batch)
	if err != nil {
		writeError(w, err)
		return
	}
	s.publishBatch(ctx, batch)
	writeJSON(w, status, Mutation{BatchID: batch, Data: data})
}

func (s *Server) publishBatch(ctx context.Context, batch int64) {
	acts, err := s.Service.BatchActivity(ctx, batch)
	if err != nil {
		log.Printf("publish batch %d: %v", batch, err)
		return
	}
	s.Hub.PublishBatch(batch, stream.SourceUser, acts)
}

type errorBody struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalid), errors.Is(err, settings.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, errorBody{err.Error()})
	case errors.Is(err, service.ErrNotFound), errors.Is(err, planner.ErrNothingToDo):
		writeJSON(w, http.StatusNotFound, errorBody{err.Error()})
	case errors.Is(err, service.ErrConflict), errors.Is(err, planner.ErrNoDay), errors.Is(err, agent.ErrBusy):
		writeJSON(w, http.StatusConflict, errorBody{err.Error()})
	case errors.Is(err, secrets.ErrKeychain):
		writeJSON(w, http.StatusServiceUnavailable, errorBody{err.Error()})
	default:
		log.Printf("internal error: %v", err)
		writeJSON(w, http.StatusInternalServerError, errorBody{"internal error"})
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: %v", service.ErrInvalid, err)
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s must be an integer", service.ErrInvalid, name)
	}
	return id, nil
}
