// Package handlers exposes the todo API over HTTP.
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"todo-core/internal/models"
	"todo-core/internal/repository"
)

const (
	maxTextLength = 500
	maxBodyBytes  = 64 << 10 // 64 KiB is far more than any valid request
)

// TodoStore is the storage the handlers need. *repository.TodoRepository
// implements it; tests use an in-memory fake.
type TodoStore interface {
	List(ctx context.Context) ([]models.Todo, error)
	Get(ctx context.Context, id int) (models.Todo, error)
	Create(ctx context.Context, text string) (models.Todo, error)
	Update(ctx context.Context, id int, text *string, done *bool) (models.Todo, error)
	Delete(ctx context.Context, id int) error
}

// Pinger is satisfied by *sql.DB.
type Pinger interface {
	PingContext(ctx context.Context) error
}

type Handler struct {
	store TodoStore
	db    Pinger
}

func New(store TodoStore, db Pinger) *Handler {
	return &Handler{store: store, db: db}
}

// Routes uses Go 1.22+ method patterns, so wrong methods get an automatic
// 405 with an Allow header and unknown paths get a 404.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /todos", h.listTodos)
	mux.HandleFunc("POST /todos", h.createTodo)
	mux.HandleFunc("GET /todos/{id}", h.getTodo)
	mux.HandleFunc("PATCH /todos/{id}", h.updateTodo)
	mux.HandleFunc("DELETE /todos/{id}", h.deleteTodo)

	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /readyz", h.readyz)
	mux.HandleFunc("GET /debug", h.debug)
	return mux
}

type createTodoRequest struct {
	Text string `json:"text"`
}

// Pointers distinguish "field omitted" from "field set to zero value".
type updateTodoRequest struct {
	Text *string `json:"text"`
	Done *bool   `json:"done"`
}

func (h *Handler) listTodos(w http.ResponseWriter, r *http.Request) {
	todos, err := h.store.List(r.Context())
	if err != nil {
		internalError(w, r, "list todos", err)
		return
	}
	writeJSON(w, http.StatusOK, todos)
}

func (h *Handler) getTodo(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	todo, err := h.store.Get(r.Context(), id)
	if err != nil {
		storeError(w, r, "get todo", err)
		return
	}
	writeJSON(w, http.StatusOK, todo)
}

func (h *Handler) createTodo(w http.ResponseWriter, r *http.Request) {
	var req createTodoRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	text, err := validateText(req.Text)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	todo, err := h.store.Create(r.Context(), text)
	if err != nil {
		internalError(w, r, "create todo", err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/todos/%d", todo.ID))
	writeJSON(w, http.StatusCreated, todo)
}

func (h *Handler) updateTodo(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var req updateTodoRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Text == nil && req.Done == nil {
		writeError(w, http.StatusBadRequest, "provide at least one of: text, done")
		return
	}
	if req.Text != nil {
		text, err := validateText(*req.Text)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		req.Text = &text
	}

	todo, err := h.store.Update(r.Context(), id, req.Text, req.Done)
	if err != nil {
		storeError(w, r, "update todo", err)
		return
	}
	writeJSON(w, http.StatusOK, todo)
}

func (h *Handler) deleteTodo(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := h.store.Delete(r.Context(), id); err != nil {
		storeError(w, r, "delete todo", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// healthz is the liveness probe: the process is up and serving HTTP.
// It deliberately ignores the database so a DB outage does not make
// Kubernetes restart every pod.
func (h *Handler) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz is the readiness probe: when the database is unreachable the
// pod is removed from the Service until it recovers.
func (h *Handler) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.db.PingContext(ctx); err != nil {
		slog.Warn("readiness check failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "database unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handler) debug(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]int{"goroutines": runtime.NumGoroutine()})
}

// ---- helpers ----

func validateText(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "", errors.New("text is required")
	case utf8.RuneCountInString(s) > maxTextLength:
		return "", fmt.Errorf("text must be at most %d characters", maxTextLength)
	}
	return s, nil
}

func parseID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

// decodeJSON reads a size-limited body and rejects unknown fields, so a
// typo such as {"txt": "..."} is reported instead of silently ignored.
// JSON syntax errors describe the client's own input, so they are safe
// to return.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		case errors.Is(err, io.EOF):
			writeError(w, http.StatusBadRequest, "request body is empty")
		default:
			writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		}
		return false
	}
	return true
}

// storeError maps "not found" to 404; anything else is a server error.
func storeError(w http.ResponseWriter, r *http.Request, op string, err error) {
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "todo not found")
		return
	}
	internalError(w, r, op, err)
}

// internalError logs the real cause for operators and returns a generic
// message, so hostnames, SQL and driver errors never reach the client.
func internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	slog.Error(op+" failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response failed", "err", err)
	}
}
