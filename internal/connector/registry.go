package connector

import (
	"sync"
)

// Registry maps deviceID → active Session.
type Registry struct {
	mu   sync.RWMutex
	byID map[string]*Session
}

func NewRegistry() *Registry {
	return &Registry{byID: make(map[string]*Session)}
}

func (r *Registry) Put(deviceID string, s *Session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if old := r.byID[deviceID]; old != nil && old != s {
		old.Close()
	}
	r.byID[deviceID] = s
}

func (r *Registry) Get(deviceID string) *Session {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byID[deviceID]
}

func (r *Registry) Remove(deviceID string, s *Session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cur := r.byID[deviceID]; cur == s {
		delete(r.byID, deviceID)
	}
}
