// Package store is macflock's queue. One server process owns it, so a mutex
// is enough to make claims atomic: no two executors get the same subtask. Durable parts live
// on disk under dir/jobs/<id>/:
//
//	job.json        kind, model, params, creation time
//	input.json      the chunked items
//	out/<seq>.json  each finished chunk's output, written atomically
//
// Leases and attempt counters live in memory. After a restart every chunk
// without an output file is simply queued again; finished work is never lost.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
)

const (
	LeaseDuration = 90 * time.Second
	MaxAttempts   = 5
	onlineWindow  = 5 * time.Minute
)

var (
	ErrNotFound  = errors.New("not found")
	ErrLeaseLost = errors.New("lease lost: subtask was requeued or handed to another executor")
)

type status string

const (
	queued  status = "queued"
	running status = "running"
	done    status = "done"
	failed  status = "failed"
)

type subtask struct {
	seq        int
	items      []api.Item
	status     status
	attempts   int
	executor   string
	leaseUntil time.Time
	finishedBy string
	finishedAt time.Time
	err        string
}

type job struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Model     string         `json:"model"`
	Engine    string         `json:"engine,omitempty"` // "" means ollama (jobs from 0.2)
	Params    map[string]any `json:"params"`
	NItems    int            `json:"n_items"`
	CreatedAt int64          `json:"created_at"`
	subtasks  []*subtask
}

type executor struct {
	info     api.ExecInfo
	lastSeen time.Time
	busy     bool
}

type Store struct {
	mu        sync.Mutex
	dir       string
	jobs      map[string]*job
	order     []*job // oldest first: earlier jobs are served first
	executors map[string]*executor
	now       func() time.Time
	wake      chan struct{} // closed and replaced whenever work becomes claimable
	settings  api.Settings  // the pool's defaults for every Mac
}

func Open(dir string) (*Store, error) {
	s := &Store{dir: dir, jobs: map[string]*job{}, executors: map[string]*executor{}, now: time.Now,
		wake: make(chan struct{})}
	if err := os.MkdirAll(filepath.Join(dir, "jobs"), 0o755); err != nil {
		return nil, err
	}
	s.settings = api.DefaultSettings()
	readJSON(filepath.Join(dir, "settings.json"), &s.settings) // missing: defaults
	return s, s.load()
}

// Settings returns the pool's defaults for every Mac.
func (s *Store) Settings() api.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// SetSettings changes the pool's defaults and keeps them across restarts.
func (s *Store) SetSettings(v api.Settings) error {
	if err := v.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSON(filepath.Join(s.dir, "settings.json"), v); err != nil {
		return err
	}
	s.settings = v
	return nil
}

func (s *Store) load() error {
	entries, err := os.ReadDir(filepath.Join(s.dir, "jobs"))
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		jd := filepath.Join(s.dir, "jobs", e.Name())
		var j job
		if err := readJSON(filepath.Join(jd, "job.json"), &j); err != nil {
			continue // half-written job from a crash mid-submit; skip it
		}
		var chunks [][]api.Item
		if err := readJSON(filepath.Join(jd, "input.json"), &chunks); err != nil {
			continue
		}
		for i, c := range chunks {
			st := &subtask{seq: i, items: c, status: queued}
			if fi, err := os.Stat(s.outPath(j.ID, i)); err == nil {
				st.status, st.finishedAt, st.finishedBy = done, fi.ModTime(), "earlier run"
			}
			j.subtasks = append(j.subtasks, st)
		}
		jj := j
		s.jobs[j.ID] = &jj
		s.order = append(s.order, &jj)
	}
	sort.Slice(s.order, func(a, b int) bool { return s.order[a].CreatedAt < s.order[b].CreatedAt })
	return nil
}

func (s *Store) outPath(jobID string, seq int) string {
	return filepath.Join(s.dir, "jobs", jobID, "out", strconv.Itoa(seq)+".json")
}

func SubtaskID(jobID string, seq int) string { return jobID + "." + strconv.Itoa(seq) }

func parseSubtaskID(id string) (string, int, error) {
	i := strings.LastIndexByte(id, '.')
	if i < 0 {
		return "", 0, ErrNotFound
	}
	seq, err := strconv.Atoi(id[i+1:])
	return id[:i], seq, err
}

// WorkSignal returns a channel that closes the next time work becomes
// claimable (a submit, a failure retry, an expired lease). Idle executors
// long-poll on it so a new job starts in milliseconds, not on the next poll.
func (s *Store) WorkSignal() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wake
}

// signal must be called with s.mu held.
func (s *Store) signal() {
	close(s.wake)
	s.wake = make(chan struct{})
}

// ---------- jobs ----------

func (s *Store) Submit(req api.SubmitJob) (api.SubmitResult, error) {
	if req.Kind != "embed" && req.Kind != "complete" {
		return api.SubmitResult{}, fmt.Errorf("kind must be embed or complete")
	}
	if len(req.Items) == 0 || req.Model == "" {
		return api.SubmitResult{}, fmt.Errorf("need a model and at least one item")
	}
	engine, err := api.NormEngine(req.Engine)
	if err != nil {
		return api.SubmitResult{}, err
	}
	if engine == api.EngineMLX && req.Kind == "embed" {
		return api.SubmitResult{}, fmt.Errorf("the MLX engine runs text generation; use Ollama for embeddings")
	}
	chunk := req.ChunkSize
	if chunk <= 0 {
		chunk = 256
		if req.Kind == "complete" {
			chunk = 8
		}
	}
	if req.Params == nil {
		req.Params = map[string]any{}
	}
	var chunks [][]api.Item
	for i := 0; i < len(req.Items); i += chunk {
		chunks = append(chunks, req.Items[i:min(i+chunk, len(req.Items))])
	}
	j := &job{ID: newID(), Kind: req.Kind, Model: req.Model, Engine: engine, Params: req.Params,
		NItems: len(req.Items), CreatedAt: s.now().UnixMilli()}
	jd := filepath.Join(s.dir, "jobs", j.ID)
	if err := os.MkdirAll(filepath.Join(jd, "out"), 0o755); err != nil {
		return api.SubmitResult{}, err
	}
	// input first, job.json last: a job without job.json is ignored on load.
	if err := writeJSON(filepath.Join(jd, "input.json"), chunks); err != nil {
		return api.SubmitResult{}, err
	}
	if err := writeJSON(filepath.Join(jd, "job.json"), j); err != nil {
		return api.SubmitResult{}, err
	}
	for i, c := range chunks {
		j.subtasks = append(j.subtasks, &subtask{seq: i, items: c, status: queued})
	}
	s.mu.Lock()
	s.jobs[j.ID] = j
	s.order = append(s.order, j)
	s.signal()
	s.mu.Unlock()
	return api.SubmitResult{JobID: j.ID, Subtasks: len(chunks), ChunkSize: chunk}, nil
}

// ---------- the lease protocol ----------

func (s *Store) touch(name string, info *api.ExecInfo, busy bool) {
	e := s.executors[name]
	if e == nil {
		e = &executor{}
		s.executors[name] = e
	}
	if info != nil {
		e.info = *info
	}
	e.lastSeen, e.busy = s.now(), busy
}

// Claim hands the oldest queued subtask to the executor, or nil if none.
func (s *Store) Claim(name string, info api.ExecInfo) *api.Subtask {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.order {
		if !info.CanRun(j.Engine, j.Model) {
			continue // another Mac has the engine or model; this one takes later jobs
		}
		for _, st := range j.subtasks {
			if st.status != queued {
				continue
			}
			st.status, st.executor = running, name
			st.attempts++
			st.leaseUntil = s.now().Add(LeaseDuration)
			s.touch(name, &info, true)
			return &api.Subtask{ID: SubtaskID(j.ID, st.seq), JobID: j.ID, Seq: st.seq,
				Attempt: st.attempts, Kind: j.Kind, Model: j.Model, Engine: j.Engine, Params: j.Params,
				Items: st.items, LeaseSeconds: int(LeaseDuration.Seconds())}
		}
	}
	s.touch(name, &info, false)
	return nil
}

// owned finds a running subtask still held by this executor and attempt.
// attempt 0 skips the fence check, for clients that don't send one.
func (s *Store) owned(id string, l api.Lease) (*job, *subtask, error) {
	jobID, seq, err := parseSubtaskID(id)
	if err != nil {
		return nil, nil, ErrNotFound
	}
	j := s.jobs[jobID]
	if j == nil || seq < 0 || seq >= len(j.subtasks) {
		return nil, nil, ErrNotFound
	}
	st := j.subtasks[seq]
	if st.status != running || st.executor != l.Executor || (l.Attempt != 0 && l.Attempt != st.attempts) {
		return nil, nil, ErrLeaseLost
	}
	return j, st, nil
}

func (s *Store) Heartbeat(id string, l api.Lease) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, st, err := s.owned(id, l)
	if err != nil {
		return err
	}
	st.leaseUntil = s.now().Add(LeaseDuration)
	s.touch(l.Executor, nil, true)
	return nil
}

func (s *Store) Complete(id string, c api.Complete) error {
	s.mu.Lock()
	j, st, err := s.owned(id, api.Lease{Executor: c.Executor, Attempt: c.Attempt})
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if len(c.Output) != len(st.items) {
		return fmt.Errorf("expected %d outputs, got %d", len(st.items), len(c.Output))
	}
	// Write outside the lock (outputs can be megabytes), then re-check the
	// fence before marking done.
	if err := writeJSON(s.outPath(j.ID, st.seq), c.Output); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, _, err := s.owned(id, api.Lease{Executor: c.Executor, Attempt: c.Attempt}); err != nil {
		return err // file is identical work from a valid run; harmless to keep
	}
	st.status, st.finishedBy, st.finishedAt = done, c.Executor, s.now()
	s.touch(c.Executor, nil, false)
	return nil
}

func (s *Store) Fail(id string, f api.Fail) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, st, err := s.owned(id, api.Lease{Executor: f.Executor, Attempt: f.Attempt})
	if err != nil {
		return err
	}
	st.err, st.executor = f.Error, ""
	if f.Release {
		st.attempts-- // the next claim reuses this attempt number
		st.status = queued
		s.signal()
		s.touch(f.Executor, nil, false)
		return nil
	}
	if st.attempts >= MaxAttempts {
		st.status = failed
	} else {
		st.status = queued
		s.signal()
	}
	s.touch(f.Executor, nil, false)
	return nil
}

func (s *Store) Ping(p api.Ping) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info := p.Info
	info.State = p.State
	s.touch(p.Executor, &info, false)
}

// Reap requeues subtasks whose lease expired: the Mac slept, crashed or left.
func (s *Store) Reap() (requeued int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, j := range s.order {
		for _, st := range j.subtasks {
			if st.status != running || now.Before(st.leaseUntil) {
				continue
			}
			if st.attempts >= MaxAttempts {
				st.status, st.err = failed, "exceeded max attempts"
			} else {
				st.status, st.executor = queued, ""
				requeued++
			}
		}
	}
	if requeued > 0 {
		s.signal()
	}
	return
}

// ---------- reads ----------

func (s *Store) JobStatus(id string) (api.JobStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil {
		return api.JobStatus{}, ErrNotFound
	}
	st := api.JobStatus{JobID: j.ID, Kind: j.Kind, Model: j.Model, Engine: j.Engine, NItems: j.NItems,
		Subtasks: len(j.subtasks), ByExecutor: map[string]int{}, CreatedAt: j.CreatedAt}
	var last time.Time
	for _, t := range j.subtasks {
		switch t.status {
		case queued:
			st.Queued++
		case running:
			st.Running++
		case done:
			st.Done++
			st.ByExecutor[t.finishedBy]++
			if t.finishedAt.After(last) {
				last = t.finishedAt
			}
		case failed:
			st.Failed++
		}
	}
	st.Finished = st.Done+st.Failed == st.Subtasks
	if st.Finished {
		st.FinishedAt = last.UnixMilli()
	}
	if st.Queued > 0 && st.Running == 0 {
		st.NoTaker = true
		for _, e := range s.executors {
			if s.now().Sub(e.lastSeen) <= onlineWindow && e.info.CanRun(j.Engine, j.Model) {
				st.NoTaker = false
				break
			}
		}
	}
	return st, nil
}

func (s *Store) Jobs(limit int) []api.JobRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []api.JobRow
	for i := len(s.order) - 1; i >= 0 && len(rows) < limit; i-- {
		j := s.order[i]
		r := api.JobRow{ID: j.ID, Kind: j.Kind, Model: j.Model, NItems: j.NItems, Total: len(j.subtasks)}
		for _, t := range j.subtasks {
			switch t.status {
			case done:
				r.Done++
			case failed:
				r.Failed++
			case running:
				r.Running++
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// WriteResult streams a job's outputs, in order, as a JSON object
// {"items":[...],"errors":[...]} without loading every chunk into memory.
func (s *Store) WriteResult(w io.Writer, id string) error {
	s.mu.Lock()
	j := s.jobs[id]
	type ref struct {
		seq  int
		st   status
		errm string
	}
	var refs []ref
	if j != nil {
		for _, t := range j.subtasks {
			refs = append(refs, ref{t.seq, t.status, t.err})
		}
	}
	s.mu.Unlock()
	if j == nil {
		return ErrNotFound
	}
	io.WriteString(w, `{"items":[`)
	first := true
	var errs []api.SubtaskError
	for _, r := range refs {
		if r.st == failed {
			errs = append(errs, api.SubtaskError{Seq: r.seq, Error: r.errm})
			continue
		}
		if r.st != done {
			continue
		}
		var out []json.RawMessage
		if err := readJSON(s.outPath(id, r.seq), &out); err != nil {
			return err
		}
		for _, o := range out {
			if !first {
				io.WriteString(w, ",")
			}
			first = false
			w.Write(o)
		}
	}
	io.WriteString(w, `],"errors":`)
	if errs == nil {
		errs = []api.SubtaskError{}
	}
	b, err := json.Marshal(errs)
	if err != nil {
		return err
	}
	w.Write(b)
	_, err = io.WriteString(w, "}\n")
	return err
}

func (s *Store) Stats() api.Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	var st api.Stats
	for _, j := range s.order {
		for _, t := range j.subtasks {
			switch t.status {
			case queued:
				st.Subtasks.Queued++
			case running:
				st.Subtasks.Running++
			case done:
				st.Subtasks.Done++
			case failed:
				st.Subtasks.Failed++
			}
		}
	}
	st.Executors = s.executorRows(true)
	return st
}

func (s *Store) Executors() []api.ExecutorRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.executorRows(false)
}

func (s *Store) executorRows(onlineOnly bool) []api.ExecutorRow {
	rows := []api.ExecutorRow{}
	for name, e := range s.executors {
		if onlineOnly && s.now().Sub(e.lastSeen) > onlineWindow {
			continue
		}
		rows = append(rows, api.ExecutorRow{Name: name, Busy: e.busy, Info: e.info,
			LastSeen: e.lastSeen.UTC().Format(time.RFC3339)})
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a].Name < rows[b].Name })
	return rows
}

// ---------- helpers ----------

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(path string, v any) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(v); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path) // atomic: readers see the old file or the new one
}

func readJSON(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(v)
}
