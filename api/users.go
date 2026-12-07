package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/ferreirazdev/d01-http/router"
)

type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Store struct {
	mu     sync.RWMutex
	nextID int
	users  map[int]User
}

func NewStore() *Store { return &Store{nextID: 1, users: map[int]User{}} }

func (s *Store) Routes() *router.Router {
	r := router.New()
	r.GET("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.GET("/users", s.list)
	r.POST("/users", s.create)
	r.GET("/users/{id}", s.get)
	r.DELETE("/users", s.delete)

	return r
}

func (s *Store) list(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	out := make([]User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, u)
	}
	s.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, out)
}

func (s *Store) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var in struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := validate(in.Name, in.Email); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.mu.Lock()
	u := User{ID: s.nextID, Name: strings.TrimSpace(in.Name), Email: in.Email}
	s.users[u.ID] = u
	s.nextID++
	s.mu.Unlock()

	w.Header().Set("Location", "/users"+strconv.Itoa(u.ID))
	writeJSON(w, http.StatusCreated, u)
}

func (s *Store) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	s.mu.RLock()
	u, found := s.users[id]

	if !found {
		writeError(w, http.StatusNotFound, "user not found")
	}

	writeJSON(w, http.StatusOK, u)
}

func (s *Store) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	s.mu.Lock()
	_, found := s.users[id]
	delete(s.users, id)
	s.mu.Unlock()

	if !found {
		writeError(w, http.StatusNotFound, "user not found")
	}

	w.WriteHeader(http.StatusNoContent)
}

func parseID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(router.Param(r, "id"))
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}

	return id, true
}

func validate(name, email string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("name is required")
	}

	if !strings.Contains(email, "@") {
		return errors.New("email is invalid")
	}

	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
