package router

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

type segment struct {
	value   string
	isParam bool
}

type route struct {
	pattern  string
	segments []segment
	handlers map[string]http.Handler
}

type Router struct {
	routes []*route
}

func New() *Router { return &Router{} }

type ctxKey struct{}

func Param(r *http.Request, name string) string {
	params, _ := r.Context().Value(ctxKey{}).(map[string]string)
	return params[name]
}

func (rt *Router) Handle(method, pattern string, h http.Handler) {
	segs := parsePattern(pattern)

	for _, existing := range rt.routes {
		if !sameShape(existing.segments, segs) {
			continue
		}

		if existing.pattern != normalize(pattern) {
			panic(fmt.Sprintf("router: %q conflits with %q", pattern, existing.pattern))
		}
		if _, dup := existing.handlers[method]; dup {
			panic(fmt.Sprintf("router: duplicate route %s %s", method, pattern))
		}
		existing.handlers[method] = h
		return
	}

	rt.routes = append(rt.routes, &route{
		pattern:  normalize(pattern),
		segments: segs,
		handlers: map[string]http.Handler{method: h},
	})
}

func (rt *Router) HandleFunc(method, pattern string, f http.HandlerFunc) {
	rt.Handle(method, pattern, f)
}

func (rt *Router) GET(p string, f http.HandlerFunc) {
	rt.HandleFunc(http.MethodGet, p, f)
}

func (rt *Router) POST(p string, f http.HandlerFunc) {
	rt.HandleFunc(http.MethodPost, p, f)
}

func (rt *Router) PUT(p string, f http.HandlerFunc) {
	rt.HandleFunc(http.MethodPut, p, f)
}

func (rt *Router) DELETE(p string, f http.HandlerFunc) {
	rt.HandleFunc(http.MethodDelete, p, f)
}

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := splitPath(r.URL.Path)

	var (
		best       *route
		bestParams map[string]string
		bestScore  = -1
	)

	for _, rte := range rt.routes {
		params, score, ok := match(rte.segments, parts)
		if ok && score > bestScore {
			best, bestParams, bestScore = rte, params, score
		}
	}

	if best == nil {
		writeJSONError(w, http.StatusNotFound, "not found")
	}

	h, ok := best.handlers[r.Method]
	if !ok {
		w.Header().Set("Allow", allowHeader(best.handlers))
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if len(bestParams) > 0 {
		ctx := context.WithValue(r.Context(), ctxKey{}, bestParams)
		r = r.WithContext(ctx)
	}

	h.ServeHTTP(w, r)
}

func match(segs []segment, parts []string) (map[string]string, int, bool) {
	if len(segs) != len(parts) {
		return nil, 0, false
	}
	var params map[string]string
	score := 0
	for i, s := range segs {
		if s.isParam {
			if params == nil {
				params = make(map[string]string)
			}

			params[s.value] = parts[i]
			continue
		}
		if s.value != parts[i] {
			return nil, 0, false
		}
		score++
	}

	return params, score, true
}

func parsePattern(pattern string) []segment {
	parts := splitPath(pattern)
	segs := make([]segment, len(parts))
	for i, p := range parts {
		if strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}") {
			name := p[1 : len(p)-1]
			if name == "" {
				panic(fmt.Sprintf("router: empty param name in %q", pattern))
			}
			segs[i] = segment{value: name, isParam: true}
		} else {
			segs[i] = segment{value: p}
		}
	}

	return segs
}

func sameShape(a, b []segment) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i].isParam != b[i].isParam {
			return false
		}

		if !a[i].isParam && a[i].value != b[i].value {
			return false
		}
	}

	return true
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

func normalize(p string) string { return "/" + strings.Join(splitPath(p), "/") }

func allowHeader(handlers map[string]http.Handler) string {
	methods := make([]string, 0, len(handlers))
	for m := range handlers {
		methods = append(methods, m)
	}
	sort.Strings(methods)
	return strings.Join(methods, ", ")
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
