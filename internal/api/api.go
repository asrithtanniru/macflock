// Package api holds the wire types shared by the server, the executor and the CLI.
// FlockBar reads /stats and /jobs, so their JSON shapes are part of the contract.
package api

import "encoding/json"

type Item = map[string]any

type SubmitJob struct {
	Kind      string         `json:"kind"` // "embed" | "complete"
	Model     string         `json:"model"`
	Engine    string         `json:"engine,omitempty"` // "ollama" (default) | "mlx"
	Items     []Item         `json:"items"`            // embed: {id,text}; complete: {id,prompt}
	Params    map[string]any `json:"params,omitempty"`
	ChunkSize int            `json:"chunk_size,omitempty"`
}

type SubmitResult struct {
	JobID     string `json:"job_id"`
	Subtasks  int    `json:"subtasks"`
	ChunkSize int    `json:"chunk_size"`
}

type ExecInfo struct {
	Chip   string  `json:"chip,omitempty"`
	RAMGB  int     `json:"ram_gb,omitempty"`
	FreeGB float64 `json:"free_gb,omitempty"`
	OS     string  `json:"os,omitempty"`
	State  string  `json:"state,omitempty"`
	Power  string  `json:"power,omitempty"` // "charger" or "battery 64%"

	// What this Mac can run. Engines nil means an older worker: Ollama only,
	// any model. Models are the Ollama models it has pulled.
	Engines []string `json:"engines"` // no omitempty: [] (none) differs from absent (old worker)
	Models  []string `json:"models,omitempty"`

	// Settings are the rules this Mac is following right now (the pool's
	// defaults with its own overrides on top), so the head can see them.
	Settings *Settings `json:"settings,omitempty"`
}

type Claim struct {
	Executor string   `json:"executor"`
	Info     ExecInfo `json:"info"`
}

// Lease identifies one claim of a subtask. Attempt is the fencing token: a
// heartbeat or result is accepted only from the executor holding the current
// attempt, so a Mac that slept through its lease cannot overwrite newer work.
type Lease struct {
	Executor string `json:"executor"`
	Attempt  int    `json:"attempt,omitempty"`
}

type Subtask struct {
	ID           string         `json:"id"`
	JobID        string         `json:"job_id"`
	Seq          int            `json:"seq"`
	Attempt      int            `json:"attempt"`
	Kind         string         `json:"kind"`
	Model        string         `json:"model"`
	Engine       string         `json:"engine,omitempty"`
	Params       map[string]any `json:"params"`
	Items        []Item         `json:"items"`
	LeaseSeconds int            `json:"lease_seconds"`
}

type ClaimResult struct {
	Subtask *Subtask `json:"subtask"`
}

type Complete struct {
	Executor string            `json:"executor"`
	Attempt  int               `json:"attempt,omitempty"`
	Output   []json.RawMessage `json:"output"`
}

type Fail struct {
	Executor string `json:"executor"`
	Attempt  int    `json:"attempt,omitempty"`
	Error    string `json:"error"`
	Release  bool   `json:"release,omitempty"` // handed back unstarted; not a failed attempt
}

type Ping struct {
	Executor string   `json:"executor"`
	State    string   `json:"state"`
	Info     ExecInfo `json:"info"`
}

type JobStatus struct {
	JobID      string         `json:"job_id"`
	Kind       string         `json:"kind"`
	Model      string         `json:"model"`
	Engine     string         `json:"engine,omitempty"`
	NItems     int            `json:"n_items"`
	Subtasks   int            `json:"subtasks"`
	NoTaker    bool           `json:"no_taker,omitempty"` // queued work no online Mac can run (engine or model missing)
	Done       int            `json:"done"`
	Running    int            `json:"running"`
	Queued     int            `json:"queued"`
	Failed     int            `json:"failed"`
	Finished   bool           `json:"finished"`
	ByExecutor map[string]int `json:"by_executor"` // subtasks finished per Mac
	CreatedAt  int64          `json:"created_at"`  // unix ms
	FinishedAt int64          `json:"finished_at,omitempty"`
}

type JobRow struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Model   string `json:"model"`
	NItems  int    `json:"n_items"`
	Done    int    `json:"done"`
	Failed  int    `json:"failed"`
	Running int    `json:"running"`
	Total   int    `json:"total"`
}

type ExecutorRow struct {
	Name     string   `json:"name"`
	Busy     bool     `json:"busy"`
	Info     ExecInfo `json:"info"`
	LastSeen string   `json:"last_seen"`
}

type Counts struct {
	Queued  int `json:"queued"`
	Running int `json:"running"`
	Done    int `json:"done"`
	Failed  int `json:"failed"`
}

type Stats struct {
	Subtasks  Counts        `json:"subtasks"`
	Executors []ExecutorRow `json:"executors"`
}

type SubtaskError struct {
	Seq   int    `json:"seq"`
	Error string `json:"error"`
}
