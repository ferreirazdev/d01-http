package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// noPanic turns a panic in the test body into a test failure instead of
// aborting the whole test binary. Use as: defer noPanic(t)
func noPanic(t *testing.T) {
	if r := recover(); r != nil {
		t.Fatalf("unexpected panic: %v", r)
	}
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func createUser(t *testing.T, h http.Handler, name, email string) User {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"name": name, "email": email})
	rec := do(t, h, http.MethodPost, "/users", string(body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %q: status = %d, body = %s", name, rec.Code, rec.Body.String())
	}
	var u User
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil {
		t.Fatalf("create %q: bad JSON: %v", name, err)
	}
	return u
}

func errorMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var m map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body is not a single JSON object: %v (body=%q)", err, rec.Body.String())
	}
	return m["error"]
}

func TestHealth(t *testing.T) {
	h := NewStore().Routes()
	rec := do(t, h, http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var m map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["status"] != "ok" {
		t.Errorf("status field = %q, want ok", m["status"])
	}
}

func TestCreateUser(t *testing.T) {
	h := NewStore().Routes()
	rec := do(t, h, http.MethodPost, "/users", `{"name":"Ada","email":"ada@example.com"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var u User
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil {
		t.Fatal(err)
	}
	want := User{ID: 1, Name: "Ada", Email: "ada@example.com"}
	if u != want {
		t.Errorf("user = %+v, want %+v", u, want)
	}
}

func TestCreateUserLocationHeader(t *testing.T) {
	h := NewStore().Routes()
	rec := do(t, h, http.MethodPost, "/users", `{"name":"Ada","email":"ada@example.com"}`)
	if got := rec.Header().Get("Location"); got != "/users/1" {
		t.Errorf("Location = %q, want %q", got, "/users/1")
	}
}

func TestCreateUserTrimsName(t *testing.T) {
	h := NewStore().Routes()
	u := createUser(t, h, "  Ada  ", "ada@example.com")
	if u.Name != "Ada" {
		t.Errorf("Name = %q, want %q", u.Name, "Ada")
	}
}

func TestCreateUserIDsIncrement(t *testing.T) {
	h := NewStore().Routes()
	a := createUser(t, h, "A", "a@x")
	b := createUser(t, h, "B", "b@x")
	if a.ID != 1 || b.ID != 2 {
		t.Errorf("IDs = %d, %d; want 1, 2", a.ID, b.ID)
	}
}

func TestCreateUserValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"empty name", `{"name":"","email":"a@x"}`, "name is required"},
		{"whitespace name", `{"name":"   ","email":"a@x"}`, "name is required"},
		{"missing name", `{"email":"a@x"}`, "name is required"},
		{"email without at", `{"name":"Ada","email":"adax"}`, "email is invalid"},
		{"missing email", `{"name":"Ada"}`, "email is invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewStore().Routes()
			rec := do(t, h, http.MethodPost, "/users", tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if got := errorMessage(t, rec); got != tt.want {
				t.Errorf("error = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCreateUserRejectsBadBody(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"malformed json", `{"name":`},
		{"unknown field", `{"name":"Ada","email":"a@x","age":3}`},
		{"wrong type", `{"name":42,"email":"a@x"}`},
		{"oversized body", `{"name":"` + strings.Repeat("x", 2<<20) + `","email":"a@x"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewStore().Routes()
			rec := do(t, h, http.MethodPost, "/users", tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
		})
	}
}

func TestCreateInvalidDoesNotStore(t *testing.T) {
	h := NewStore().Routes()
	do(t, h, http.MethodPost, "/users", `{"name":"","email":"a@x"}`)

	rec := do(t, h, http.MethodGet, "/users", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("list after invalid create = %s, want []", rec.Body.String())
	}
	if u := createUser(t, h, "Ada", "a@x"); u.ID != 1 {
		t.Errorf("first valid ID = %d, want 1", u.ID)
	}
}

func TestListEmpty(t *testing.T) {
	h := NewStore().Routes()
	rec := do(t, h, http.MethodGet, "/users", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("body = %s, want []", rec.Body.String())
	}
}

func TestListSortedByID(t *testing.T) {
	h := NewStore().Routes()
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G", "H"} {
		createUser(t, h, name, "x@x")
	}

	rec := do(t, h, http.MethodGet, "/users", "")
	var users []User
	if err := json.Unmarshal(rec.Body.Bytes(), &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 8 {
		t.Fatalf("len = %d, want 8", len(users))
	}
	for i, u := range users {
		if u.ID != i+1 {
			t.Errorf("users[%d].ID = %d, want %d", i, u.ID, i+1)
		}
	}
}

func TestGetUser(t *testing.T) {
	h := NewStore().Routes()
	created := createUser(t, h, "Ada", "ada@example.com")

	rec := do(t, h, http.MethodGet, "/users/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var u User
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil {
		t.Fatal(err)
	}
	if u != created {
		t.Errorf("user = %+v, want %+v", u, created)
	}
}

func TestGetUserInvalidID(t *testing.T) {
	for _, id := range []string{"abc", "0", "-3", "1.5"} {
		t.Run(id, func(t *testing.T) {
			h := NewStore().Routes()
			rec := do(t, h, http.MethodGet, "/users/"+id, "")
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if got := errorMessage(t, rec); got != "id must be a positive integer" {
				t.Errorf("error = %q", got)
			}
		})
	}
}

func TestGetUserNotFound(t *testing.T) {
	h := NewStore().Routes()
	rec := do(t, h, http.MethodGet, "/users/99", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := errorMessage(t, rec); got != "user not found" {
		t.Errorf("error = %q, want %q", got, "user not found")
	}
}

// get() takes a read lock and never releases it; a later write must still proceed.
func TestGetUserReleasesLock(t *testing.T) {
	h := NewStore().Routes()
	createUser(t, h, "Ada", "a@x")
	do(t, h, http.MethodGet, "/users/1", "")

	done := make(chan struct{})
	go func() {
		do(t, h, http.MethodPost, "/users", `{"name":"Bob","email":"b@x"}`)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("create blocked after get: read lock was not released")
	}
}

func TestDeleteUser(t *testing.T) {
	h := NewStore().Routes()
	createUser(t, h, "Ada", "a@x")

	rec := do(t, h, http.MethodDelete, "/users/1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/users/1", ""); rec.Code != http.StatusNotFound {
		t.Errorf("get after delete status = %d, want 404", rec.Code)
	}
}

func TestDeleteUserNotFound(t *testing.T) {
	h := NewStore().Routes()
	rec := do(t, h, http.MethodDelete, "/users/99", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestDeleteUserInvalidID(t *testing.T) {
	h := NewStore().Routes()
	rec := do(t, h, http.MethodDelete, "/users/abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestMethodNotAllowedOnUsers(t *testing.T) {
	h := NewStore().Routes()
	rec := do(t, h, http.MethodPut, "/users", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "DELETE, GET, POST" {
		t.Errorf("Allow = %q, want %q", got, "DELETE, GET, POST")
	}
}

func TestUnknownRoute(t *testing.T) {
	defer noPanic(t)
	h := NewStore().Routes()
	rec := do(t, h, http.MethodGet, "/nope", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
