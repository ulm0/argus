package chime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ulm0/argus/internal/config"
)

// stateFile remembers what the chime service did last. It changes with every scheduled chime, so it is not in
// config.yaml; losing it only repeats or delays one.
type stateFile struct {
	path string
	mu   sync.Mutex
	data struct {
		LastRun  map[string]time.Time `json:"last_run"`
		LastUsed string               `json:"last_used"`
	}
}

func openState(cfg *config.Config) *stateFile {
	s := &stateFile{path: filepath.Join(cfg.GadgetDir, "chime_state.json")}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &s.data)
	}
	return s
}

func (s *stateFile) lastRun(id string) *time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.data.LastRun[id]; ok {
		return &t
	}
	return nil
}

func (s *stateFile) setLastRun(id string, t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.LastRun == nil {
		s.data.LastRun = map[string]time.Time{}
	}
	s.data.LastRun[id] = t
	return s.save()
}

func (s *stateFile) lastUsed() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.LastUsed
}

func (s *stateFile) setLastUsed(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.LastUsed = name
	return s.save()
}

func (s *stateFile) save() error {
	b, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
