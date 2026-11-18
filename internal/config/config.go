// Package config owns ~/.macflock: the join config, the executor's live state
// file (read by FlockBar), the pause flag and the server's data directory.
// FlockBar reads state.json and the paused flag, so their formats are a contract.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

func Dir() string {
	if d := os.Getenv("MACFLOCK_HOME"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".macflock")
}

func path(name string) string { return filepath.Join(Dir(), name) }

type Gate struct {
	IdleMinS     int     `json:"idle_min_s"`
	RequireAC    bool    `json:"require_ac"`
	BatteryFloor int     `json:"battery_floor"`
	MinFreeGB    float64 `json:"min_free_gb"`
}

func DefaultGate() Gate { return Gate{IdleMinS: 180, RequireAC: true, BatteryFloor: 50, MinFreeGB: 6} }

type Config struct {
	Server string          `json:"server"`
	Token  string          `json:"token"`
	Name   string          `json:"name,omitempty"`
	Gate   json.RawMessage `json:"gate,omitempty"`
}

// GateSettings fills any field missing from the config with its default.
func (c Config) GateSettings() Gate {
	g := DefaultGate()
	if len(c.Gate) > 0 {
		json.Unmarshal(c.Gate, &g)
	}
	return g
}

var ErrNotJoined = errors.New("this Mac hasn't joined a pool yet: run  macflock join <token>")

func Load() (Config, error) {
	var c Config
	b, err := os.ReadFile(path("config.json"))
	if err != nil {
		return c, ErrNotJoined
	}
	return c, json.Unmarshal(b, &c)
}

func Save(c Config) error {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(path("config.json"), b, 0o600) // holds the pool token
}

// State is what FlockBar shows in the menu bar.
type State struct {
	Status string  `json:"status"` // busy | idle | blocked | error
	TS     float64 `json:"ts"`
	Reason string  `json:"reason,omitempty"`
	Job    string  `json:"job,omitempty"`
	Seq    int     `json:"seq,omitempty"`
	Kind   string  `json:"kind,omitempty"`
	Model  string  `json:"model,omitempty"`
	Items  int     `json:"items,omitempty"`
}

func WriteState(s State) {
	s.TS = float64(time.Now().UnixMilli()) / 1000
	b, _ := json.Marshal(s)
	os.MkdirAll(Dir(), 0o700)
	tmp := path("state.json.tmp")
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, path("state.json"))
	}
}

func Paused() bool { _, err := os.Stat(path("paused")); return err == nil }

func SetPaused(on bool) error {
	if on {
		os.MkdirAll(Dir(), 0o700)
		return os.WriteFile(path("paused"), nil, 0o644)
	}
	if err := os.Remove(path("paused")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func DataDir() string { return path("pool") }

// PoolToken returns the server's token, creating and saving one on first use.
func PoolToken(newToken func() string) (string, error) {
	p := path("pool-token")
	if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
		return string(b), nil
	}
	t := newToken()
	os.MkdirAll(Dir(), 0o700)
	return t, os.WriteFile(p, []byte(t), 0o600)
}

func LogDir() string { return path("logs") }
