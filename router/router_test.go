package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func named(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(name))
	}
}

func paramEcho(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(Param(r, "id")))
}

func serve(rt *Router, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	rt.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

// noPanic turns a panic in the test body into a test failure instead of
// aborting the whole test binary. Use as: defer noPanic(t)
func noPanic(t *testing.T) {
	if r := recover(); r != nil {
		t.Fatalf("unexpected panic: %v", r)
	}
}

func mustPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic, got none")
		}
	}()
	f()
}

func TestSplitPath(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"/", nil},
		{"/users", []string{"users"}},
		{"users/", []string{"users"}},
		{"/users/42/", []string{"users", "42"}},
	}
	for _, tt := range tests {
		if got := splitPath(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("splitPath(%q) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"":             "/",
		"/":            "/",
		"users":        "/users",
		"/users/":      "/users",
		"/users/{id}/": "/users/{id}",
	}
	for in, want := range tests {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParsePattern(t *testing.T) {
	got := parsePattern("/users/{id}/posts")
	want := []segment{
		{value: "users"},
		{value: "id", isParam: true},
		{value: "posts"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parsePattern = %#v, want %#v", got, want)
	}
}

func TestParsePatternEmptyParamPanics(t *testing.T) {
	mustPanic(t, func() { parsePattern("/users/{}") })
}

func TestMatch(t *testing.T) {
	tests := []struct {
		name       string
		pattern    string
		path       string
		wantParams map[string]string
		wantScore  int
		wantOK     bool
	}{
		{"literal", "/users", "/users", nil, 1, true},
		{"param", "/users/{id}", "/users/42", map[string]string{"id": "42"}, 1, true},
		{"root", "/", "/", nil, 0, true},
		{"length mismatch short", "/users/{id}", "/users", nil, 0, false},
		{"length mismatch long", "/users", "/users/1", nil, 0, false},
		{"literal mismatch", "/users/{id}", "/posts/1", nil, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params, score, ok := match(parsePattern(tt.pattern), splitPath(tt.path))
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if score != tt.wantScore {
				t.Errorf("score = %d, want %d", score, tt.wantScore)
			}
			if !reflect.DeepEqual(params, tt.wantParams) {
				t.Errorf("params = %#v, want %#v", params, tt.wantParams)
			}
		})
	}
}

func TestSameShape(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"/users/{id}", "/users/{name}", true},
		{"/users", "/users", true},
		{"/users", "/posts", false},
		{"/users/{id}", "/users/me", false},
		{"/users", "/users/{id}", false},
	}
	for _, tt := range tests {
		if got := sameShape(parsePattern(tt.a), parsePattern(tt.b)); got != tt.want {
			t.Errorf("sameShape(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestHandleMergesMethodsOnSamePattern(t *testing.T) {
	rt := New()
	rt.GET("/users", named("get"))
	rt.POST("/users", named("post"))

	if len(rt.routes) != 1 {
		t.Fatalf("routes = %d, want 1", len(rt.routes))
	}
	if got := serve(rt, http.MethodGet, "/users").Body.String(); got != "get" {
		t.Errorf("GET body = %q, want %q", got, "get")
	}
	if got := serve(rt, http.MethodPost, "/users").Body.String(); got != "post" {
		t.Errorf("POST body = %q, want %q", got, "post")
	}
}

func TestHandleDuplicateMethodPanics(t *testing.T) {
	rt := New()
	rt.GET("/users", named("a"))
	mustPanic(t, func() { rt.GET("/users", named("b")) })
}

func TestHandleConflictingParamNamesPanics(t *testing.T) {
	rt := New()
	rt.GET("/users/{id}", named("a"))
	mustPanic(t, func() { rt.GET("/users/{name}", named("b")) })
}

func TestServeHTTPDispatch(t *testing.T) {
	rt := New()
	rt.GET("/health", named("health"))
	rt.GET("/users", named("list"))
	rt.POST("/users", named("create"))
	rt.GET("/users/{id}", paramEcho)

	tests := []struct {
		method, path, want string
	}{
		{http.MethodGet, "/health", "health"},
		{http.MethodGet, "/users", "list"},
		{http.MethodPost, "/users", "create"},
		{http.MethodGet, "/users/7", "7"},
		{http.MethodGet, "/users/abc", "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := serve(rt, tt.method, tt.path)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if rec.Body.String() != tt.want {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.want)
			}
		})
	}
}

func TestServeHTTPLiteralBeatsParam(t *testing.T) {
	rt := New()
	rt.GET("/users/{id}", paramEcho)
	rt.GET("/users/me", named("me"))

	if got := serve(rt, http.MethodGet, "/users/me").Body.String(); got != "me" {
		t.Errorf("/users/me body = %q, want %q", got, "me")
	}
	if got := serve(rt, http.MethodGet, "/users/5").Body.String(); got != "5" {
		t.Errorf("/users/5 body = %q, want %q", got, "5")
	}
}

func TestServeHTTPTrailingSlashAndRoot(t *testing.T) {
	rt := New()
	rt.GET("/", named("root"))
	rt.GET("/users", named("users"))

	if got := serve(rt, http.MethodGet, "/").Body.String(); got != "root" {
		t.Errorf("/ body = %q, want %q", got, "root")
	}
	if got := serve(rt, http.MethodGet, "/users/").Body.String(); got != "users" {
		t.Errorf("/users/ body = %q, want %q", got, "users")
	}
}

func TestServeHTTPMethodNotAllowed(t *testing.T) {
	rt := New()
	rt.POST("/users", named("create"))
	rt.GET("/users", named("list"))

	rec := serve(rt, http.MethodDelete, "/users")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "GET, POST" {
		t.Errorf("Allow = %q, want %q", got, "GET, POST")
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body["error"] != "method not allowed" {
		t.Errorf("error = %q, want %q", body["error"], "method not allowed")
	}
}

func TestServeHTTPNotFound(t *testing.T) {
	defer noPanic(t)
	rt := New()
	rt.GET("/users", named("list"))

	rec := serve(rt, http.MethodGet, "/missing")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not a single JSON value: %v (body=%q)", err, rec.Body.String())
	}
	if body["error"] != "not found" {
		t.Errorf("error = %q, want %q", body["error"], "not found")
	}
}

func TestServeHTTPNotFoundOnEmptyRouter(t *testing.T) {
	defer noPanic(t)
	rec := serve(New(), http.MethodGet, "/anything")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestParamMissingFromContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := Param(req, "id"); got != "" {
		t.Errorf("Param = %q, want empty", got)
	}
}

func TestParamMultipleSegments(t *testing.T) {
	rt := New()
	rt.GET("/users/{uid}/posts/{pid}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s|%s", Param(r, "uid"), Param(r, "pid"))
	})
	if got := serve(rt, http.MethodGet, "/users/3/posts/9").Body.String(); got != "3|9" {
		t.Errorf("body = %q, want %q", got, "3|9")
	}
}
