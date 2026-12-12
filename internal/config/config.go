// Package config owns ~/.macflock: the join config and this Mac's own
// settings, the pool's cached settings, the worker's live state file, the
// pause flag and the server's data directory. The menu bar app reads these
// files, so their formats are a contract.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
)

func Dir() string {
	if d := os.Getenv("MACFLOCK_HOME"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".macflock")
}

func path(name string) string { return filepath.Join(Dir(), name) }

// Config is ~/.macflock/config.json: which pool this Mac belongs to and
// the settings this Mac has chosen for itself. Gate holds only the
// overrides; everything else follows the pool's defaults.
type Config struct {
	Server string         `json:"server"`
	Token  string         `json:"token"`
	Name   string         `json:"name,omitempty"`
	Gate   *api.Overrides `json:"gate,omitempty"`
}

// Overrides returns this Mac's own settings (never nil-dereferences).
func (c Config) Overrides() api.Overrides {
	if c.Gate == nil {
		return api.Overrides{}
	}
	return *c.Gate
}

// Settings returns the rules this Mac follows: built-in defaults, then the
// pool's settings as last fetched, then this Mac's overrides.
func (c Config) Settings() api.Settings {
	return c.Overrides().Apply(PoolSettings())
}

// PoolSettings is the pool's defaults as the worker last fetched them.
func PoolSettings() api.Settings {
	s := api.DefaultSettings()
	if b, err := os.ReadFile(path("pool-settings.json")); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

// SavePoolSettings caches the pool's defaults so they apply while the pool
// is unreachable and so the menu bar app can show them.
func SavePoolSettings(s api.Settings) error {
	return writeFile("pool-settings.json", s, 0o644)
}

var ErrNotJoined = errors.New("this Mac hasn't joined a pool yet: run  macflock join <token>")

// Load reads config.json. It returns ErrNotJoined, along with any settings
// this Mac kept, when the Mac isn't in a pool.
func Load() (Config, error) {
	var c Config
	b, err := os.ReadFile(path("config.json"))
	if err != nil {
		return c, ErrNotJoined
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	if c.Server == "" {
		return c, ErrNotJoined
	}
	return c, nil
}

func Save(c Config) error {
	if c.Gate != nil && *c.Gate == (api.Overrides{}) {
		c.Gate = nil
	}
	return writeFile("config.json", c, 0o600) // holds the pool token
}

// writeFile writes JSON atomically, so a reader never sees half a file.
func writeFile(name string, v any, mode os.FileMode) error {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path(name + ".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), mode); err != nil {
		return err
	}
	return os.Rename(tmp, path(name))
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

// LocalServer is written by a pool server running on this Mac, so the CLI
// and the menu bar app can find it and change the pool's settings.
type LocalServer struct {
	Port int `json:"port"`
	PID  int `json:"pid"`
}

func SaveLocalServer(ls LocalServer) error { return writeFile("server.json", ls, 0o644) }

func ClearLocalServer() { os.Remove(path("server.json")) }

// LoadLocalServer returns the pool server running on this Mac, if any.
func LoadLocalServer() (LocalServer, bool) {
	var ls LocalServer
	b, err := os.ReadFile(path("server.json"))
	if err != nil || json.Unmarshal(b, &ls) != nil || ls.Port == 0 {
		return ls, false
	}
	return ls, true
}

// WritePID records a running macflock process ("worker"), so the menu bar
// app can tell a worker started in Terminal from its own and not double up.
func WritePID(name string) func() {
	os.MkdirAll(Dir(), 0o700)
	p := path(name + ".pid")
	os.WriteFile(p, []byte(strconv.Itoa(os.Getpid())), 0o644)
	return func() {
		if b, err := os.ReadFile(p); err == nil && string(b) == strconv.Itoa(os.Getpid()) {
			os.Remove(p)
		}
	}
}

// PIDAlive reports whether the process recorded by WritePID is running.
func PIDAlive(name string) bool {
	b, err := os.ReadFile(path(name + ".pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return false
	}
	err = syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// SavedPoolToken returns the token of the pool hosted on this Mac, if any.
func SavedPoolToken() string {
	b, _ := os.ReadFile(path("pool-token"))
	return string(b)
}
