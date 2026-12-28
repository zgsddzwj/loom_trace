package collector

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type AgentConfig struct {
	ServerURL   string `json:"server_url"`
	DeviceID    string `json:"device_id"`
	DeviceToken string `json:"device_token"`
	DeviceName  string `json:"device_name"`
}

type FileCursor struct {
	Size       int64 `json:"size"`
	ModTimeNS  int64 `json:"mtime_ns"`
	ByteOffset int64 `json:"byte_offset"`
	LastTS     int64 `json:"last_ts"`
	LastSeq    int64 `json:"last_seq"`
}

type CursorStore struct {
	mu      sync.Mutex
	path    string
	Cursors map[string]FileCursor `json:"cursors"`
}

func StateDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".loom-trace")
}

func ConfigPath() string {
	return filepath.Join(StateDir(), "config.json")
}

func LoadConfig() (AgentConfig, error) {
	b, err := os.ReadFile(ConfigPath())
	if err != nil {
		return AgentConfig{}, err
	}
	var cfg AgentConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		return AgentConfig{}, err
	}
	return cfg, nil
}

func SaveConfig(cfg AgentConfig) error {
	if err := os.MkdirAll(StateDir(), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigPath(), b, 0o600)
}

func LoadCursors() *CursorStore {
	p := filepath.Join(StateDir(), "cursors.json")
	cs := &CursorStore{
		path:    p,
		Cursors: make(map[string]FileCursor),
	}
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &cs.Cursors)
	}
	if cs.Cursors == nil {
		cs.Cursors = make(map[string]FileCursor)
	}
	return cs
}

func (cs *CursorStore) Get(key string) (FileCursor, bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	v, ok := cs.Cursors[key]
	return v, ok
}

func (cs *CursorStore) Set(key string, cur FileCursor) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.Cursors[key] = cur
}

func (cs *CursorStore) Clear() {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.Cursors = make(map[string]FileCursor)
}

func (cs *CursorStore) Save() error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(cs.path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(cs.Cursors)
	if err != nil {
		return err
	}
	tmp := cs.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, cs.path)
}
