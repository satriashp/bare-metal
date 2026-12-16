package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"todo-core/internal/models"
	"todo-core/internal/repository"
)

// fakeStore is an in-memory TodoStore. Setting err makes every call fail.
type fakeStore struct {
	todos  map[int]models.Todo
	nextID int
	err    error
}

func newFakeStore() *fakeStore { return &fakeStore{todos: map[int]models.Todo{}, nextID: 1} }

func (f *fakeStore) List(context.Context) ([]models.Todo, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := []models.Todo{}
	for id := f.nextID - 1; id >= 1; id-- {
		if t, ok := f.todos[id]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) Get(_ context.Context, id int) (models.Todo, error) {
	if f.err != nil {
		return models.Todo{}, f.err
	}
	t, ok := f.todos[id]
	if !ok {
		return models.Todo{}, repository.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) Create(_ context.Context, text string) (models.Todo, error) {
	if f.err != nil {
		return models.Todo{}, f.err
	}
	t := models.Todo{ID: f.nextID, Text: text}
	f.todos[t.ID] = t
	f.nextID++
	return t, nil
}

func (f *fakeStore) Update(_ context.Context, id int, text *string, done *bool) (models.Todo, error) {
	if f.err != nil {
		return models.Todo{}, f.err
	}
	t, ok := f.todos[id]
	if !ok {
		return models.Todo{}, repository.ErrNotFound
	}
	if text != nil {
		t.Text = *text
	}
	if done != nil {
		t.Done = *done
	}
	f.todos[id] = t
	return t, nil
}

func (f *fakeStore) Delete(_ context.Context, id int) error {
	if f.err != nil {
		return f.err
	}
	if _, ok := f.todos[id]; !ok {
		return repository.ErrNotFound
	}
	delete(f.todos, id)
	return nil
}

type fakePinger struct{ err error }

func (p fakePinger) PingContext(context.Context) error { return p.err }

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not a JSON error: %q", rec.Body.String())
	}
	return body.Error
}

func TestListEmptyReturnsArrayNotNull(t *testing.T) {
	h := New(newFakeStore(), fakePinger{}).Routes()
	rec := do(t, h, http.MethodGet, "/todos", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("body = %s, want []", got)
	}
}

func TestCreateValidation(t *testing.T) {
	tests := []struct {
		name, body string
		wantStatus int
		wantError  string
	}{
		{"empty body", "", 400, "request body is empty"},
		{"malformed json", "not json", 400, "invalid JSON body"},
		{"missing text", `{}`, 400, "text is required"},
		{"blank text", `{"text":"   "}`, 400, "text is required"},
		{"too long", `{"text":"` + strings.Repeat("a", maxTextLength+1) + `"}`, 400, "at most 500 characters"},
		{"unknown field", `{"txt":"typo"}`, 400, `unknown field "txt"`},
		{"body too large", `{"text":"` + strings.Repeat("a", maxBodyBytes) + `"}`, 413, "request body too large"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := New(newFakeStore(), fakePinger{}).Routes()
			rec := do(t, h, http.MethodPost, "/todos", tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.wantStatus, rec.Body)
			}
			if msg := errorMessage(t, rec); !strings.Contains(msg, tc.wantError) {
				t.Fatalf("error = %q, want it to contain %q", msg, tc.wantError)
			}
		})
	}
}

func TestCreateReturnsTodoAndLocation(t *testing.T) {
	h := New(newFakeStore(), fakePinger{}).Routes()
	rec := do(t, h, http.MethodPost, "/todos", `{"text":"  buy milk  "}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/todos/1" {
		t.Fatalf("Location = %q, want /todos/1", loc)
	}
	var got models.Todo
	json.Unmarshal(rec.Body.Bytes(), &got)
	if got != (models.Todo{ID: 1, Text: "buy milk"}) {
		t.Fatalf("todo = %+v, want trimmed text and id 1", got)
	}
}

func TestUpdateAndDeleteLifecycle(t *testing.T) {
	h := New(newFakeStore(), fakePinger{}).Routes()
	do(t, h, http.MethodPost, "/todos", `{"text":"write tests"}`)

	rec := do(t, h, http.MethodPatch, "/todos/1", `{"done":true}`)
	var got models.Todo
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || !got.Done || got.Text != "write tests" {
		t.Fatalf("PATCH: status %d, todo %+v; want done=true with text unchanged", rec.Code, got)
	}

	if rec := do(t, h, http.MethodPatch, "/todos/1", `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty PATCH: status = %d, want 400", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, "/todos/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: status = %d, want 204", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/todos/1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET after delete: status = %d, want 404", rec.Code)
	}
}

func TestRoutingErrors(t *testing.T) {
	h := New(newFakeStore(), fakePinger{}).Routes()
	tests := []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/todos/abc", http.StatusBadRequest},
		{http.MethodGet, "/todos/0", http.StatusBadRequest},
		{http.MethodDelete, "/todos/99", http.StatusNotFound},
		{http.MethodPut, "/todos", http.StatusMethodNotAllowed},
		{http.MethodGet, "/nope", http.StatusNotFound},
	}
	for _, tc := range tests {
		if rec := do(t, h, tc.method, tc.path, ""); rec.Code != tc.want {
			t.Errorf("%s %s: status = %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

func TestInternalErrorsAreNotLeaked(t *testing.T) {
	store := newFakeStore()
	store.err = errors.New(`dial tcp: lookup todo-db-rw: pq: password authentication failed for user "todo"`)
	h := New(store, fakePinger{}).Routes()

	rec := do(t, h, http.MethodGet, "/todos", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if msg := errorMessage(t, rec); msg != "internal server error" {
		t.Fatalf("error = %q, want the generic message", msg)
	}
	if strings.Contains(rec.Body.String(), "todo-db-rw") {
		t.Fatal("response leaked the internal error")
	}
}

func TestReadyz(t *testing.T) {
	ok := do(t, New(newFakeStore(), fakePinger{}).Routes(), http.MethodGet, "/readyz", "")
	down := do(t, New(newFakeStore(), fakePinger{err: errors.New("down")}).Routes(), http.MethodGet, "/readyz", "")

	if ok.Code != http.StatusOK {
		t.Errorf("db up: status = %d, want 200", ok.Code)
	}
	if down.Code != http.StatusServiceUnavailable {
		t.Errorf("db down: status = %d, want 503", down.Code)
	}
}
