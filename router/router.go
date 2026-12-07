package router

import "net/http"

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

func (rt *Router) GET(p string, f http.HandlerFunc) {

}

func (rt *Router) POST(p string, f http.HandlerFunc) {

}

func (rt *Router) PUT(p string, f http.HandlerFunc) {

}

func (rt *Router) DELETE(p string, f http.HandlerFunc) {

}
