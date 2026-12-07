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
