package api

import (
	"sync"
)

type User struct {
	ID    int `json:"id"`
	Name  int `json:"name"`
	Email int `json:"email"`
}

type Store struct {
	mu     sync.RWMutex
	nextID int
	users  map[int]User
}

func NewStore() *Store { return &Store{nextID: 1, users: map[int]User{}} }

func (s *Store) Routes()
