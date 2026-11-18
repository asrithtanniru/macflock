// Package executor is the worker that runs on every Mac in the pool.
//
//	gate check -> claim -> run on Ollama (heartbeating) -> complete -> repeat
//
// It only pulls work while the owner is away, the Mac is on power, cool and
// has free memory. When the owner comes back it finishes the chunk in hand,
// unloads the model and hands the memory back.
package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
	"github.com/asrithtanniru/macflock/internal/client"
	"github.com/asrithtanniru/macflock/internal/config"
	"github.com/asrithtanniru/macflock/internal/mac"
)

const (
	pollEvery = 10 * time.Second // while standing by or after an error
	longPoll  = 15 * time.Second // idle claim waits at the server; gate re-checked after
)

// Gate returns "" when the Mac may work, otherwise why it is standing by.
func Gate(g config.Gate) string {
	if config.Paused() {
		return "paused"
	}
	if idle := mac.IdleSeconds(); idle < float64(g.IdleMinS) {
		return fmt.Sprintf("user active (%ds idle < %ds)", int(idle), g.IdleMinS)
	}
	onAC, pct := mac.Power()
	if g.RequireAC && !onAC {
		return "on battery"
	}
	if !onAC && pct < g.BatteryFloor {
		return fmt.Sprintf("battery %d%% < %d%%", pct, g.BatteryFloor)
	}
	if mac.CPUSpeedLimit() < 80 {
		return "too warm, cooling down"
	}
	if free := mac.FreeMemoryGB(); free < g.MinFreeGB {
		return fmt.Sprintf("only %.1f GB free", free)
	}
	return ""
}

func userBack() bool { return config.Paused() || mac.IdleSeconds() < 2 }

type Executor struct {
	pool   *client.Client
	ollama string
	name   string
	gate   config.Gate
	info   api.ExecInfo
	log    *log.Logger
	hc     *http.Client
	loaded string // model we last used, to unload on return
}

func New(cfg config.Config, logger *log.Logger) *Executor {
	name := cfg.Name
	if name == "" {
		name = mac.ShortName()
	}
	ollama := os.Getenv("OLLAMA_HOST")
	if ollama == "" {
		ollama = "http://localhost:11434"
	}
	if !strings.HasPrefix(ollama, "http") {
		ollama = "http://" + ollama
	}
	return &Executor{
		pool: client.New(cfg.Server, cfg.Token), ollama: strings.TrimRight(ollama, "/"),
		name: name, gate: cfg.GateSettings(), log: logger,
		info: api.ExecInfo{Chip: mac.Chip(), RAMGB: mac.RAMGB(), OS: mac.OSVersion()},
		hc:   &http.Client{Timeout: 10 * time.Minute},
	}
}

func (e *Executor) Run(ctx context.Context) error {
	e.log.Printf("executor %q -> %s (%s, %d GB)", e.name, e.pool.Base, e.info.Chip, e.info.RAMGB)
	for ctx.Err() == nil {
		info := e.info
		info.FreeGB = round1(mac.FreeMemoryGB())

		if why := Gate(e.gate); why != "" {
			e.unload()
			config.WriteState(config.State{Status: "blocked", Reason: why})
			e.pool.Ping(api.Ping{Executor: e.name, State: "standing by: " + why, Info: info})
			sleep(ctx, pollEvery)
			continue
		}
		// Idle and allowed to work: wait at the server for a job (long poll),
		// so pickup is instant. The gate is re-checked after every wait.
		config.WriteState(config.State{Status: "idle"})
		res, err := e.waitForWork(ctx, info)
		if errors.Is(err, errGateClosed) {
			continue // owner came back or paused mid-wait: re-check from the top
		}
		if err != nil {
			config.WriteState(config.State{Status: "error", Reason: "pool unreachable"})
			e.log.Printf("pool unreachable: %v", err)
			sleep(ctx, pollEvery)
			continue
		}
		if res.Subtask == nil {
			continue
		}
		e.work(ctx, res.Subtask)
		if userBack() {
			e.unload()
		}
	}
	return ctx.Err()
}

var errGateClosed = errors.New("gate closed while waiting")

// waitForWork long-polls the server for a subtask, re-checking the gate every
// two seconds. If the owner returns or pauses mid-wait, the wait is abandoned
// at once, so no new work can be claimed after that moment.
func (e *Executor) waitForWork(ctx context.Context, info api.ExecInfo) (api.ClaimResult, error) {
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var closed atomic.Bool
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-wctx.Done():
				return
			case <-t.C:
				if Gate(e.gate) != "" {
					closed.Store(true)
					cancel()
					return
				}
			}
		}
	}()
	res, err := e.pool.Claim(wctx, api.Claim{Executor: e.name, Info: info}, longPoll)
	if closed.Load() {
		if res.Subtask != nil {
			// The claim landed just as the gate closed: hand it straight back.
			e.pool.Fail(res.Subtask.ID, api.Fail{Executor: e.name, Attempt: res.Subtask.Attempt, Error: "owner returned before work started", Release: true})
		}
		return api.ClaimResult{}, errGateClosed
	}
	return res, err
}

func (e *Executor) work(ctx context.Context, s *api.Subtask) {
	config.WriteState(config.State{Status: "busy", Job: s.JobID, Seq: s.Seq, Kind: s.Kind, Model: s.Model, Items: len(s.Items)})
	e.log.Printf("claimed %s: %d %s items on %s", s.ID, len(s.Items), s.Kind, s.Model)
	release := mac.KeepAwake()
	defer release()

	// Heartbeat every third of the lease. A 409 means we slept past the lease
	// and the work went to another Mac: stop and drop it.
	var lost atomic.Bool
	hbCtx, stopHB := context.WithCancel(ctx)
	defer stopHB()
	go func() {
		t := time.NewTicker(time.Duration(s.LeaseSeconds) * time.Second / 3)
		defer t.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-t.C:
				if errors.Is(e.pool.Heartbeat(s.ID, api.Lease{Executor: e.name, Attempt: s.Attempt}), client.ErrConflict) {
					lost.Store(true)
					stopHB()
					return
				}
			}
		}
	}()

	start := time.Now()
	out, err := e.infer(hbCtx, s)
	switch {
	case lost.Load():
		e.log.Printf("lease on %s lost mid-run (slept?); another Mac has it", s.ID)
	case err != nil:
		e.log.Printf("%s failed: %v", s.ID, err)
		e.pool.Fail(s.ID, api.Fail{Executor: e.name, Attempt: s.Attempt, Error: trunc(err.Error(), 500)})
	default:
		err := e.pool.Complete(s.ID, api.Complete{Executor: e.name, Attempt: s.Attempt, Output: out})
		if errors.Is(err, client.ErrConflict) {
			e.log.Printf("%s finished but the lease had moved on; result discarded", s.ID)
		} else if err != nil {
			e.log.Printf("could not report %s: %v", s.ID, err)
		} else {
			e.log.Printf("done %s in %s (%.0f items/s)", s.ID, time.Since(start).Round(time.Millisecond),
				float64(len(s.Items))/time.Since(start).Seconds())
		}
	}
	e.loaded = s.Model
}

// ---------- Ollama ----------

func (e *Executor) infer(ctx context.Context, s *api.Subtask) ([]json.RawMessage, error) {
	keep := "5m"
	if v, ok := s.Params["keep_alive"].(string); ok {
		keep = v
	}
	if s.Kind == "embed" {
		texts := make([]string, len(s.Items))
		for i, it := range s.Items {
			texts[i], _ = it["text"].(string)
		}
		var r struct {
			Embeddings [][]float64 `json:"embeddings"`
		}
		if err := e.ollamaCall(ctx, "/api/embed", map[string]any{"model": s.Model, "input": texts, "keep_alive": keep}, &r); err != nil {
			return nil, err
		}
		if len(r.Embeddings) != len(s.Items) {
			return nil, fmt.Errorf("ollama returned %d embeddings for %d items", len(r.Embeddings), len(s.Items))
		}
		out := make([]json.RawMessage, len(s.Items))
		for i, it := range s.Items {
			out[i], _ = json.Marshal(map[string]any{"id": it["id"], "embedding": r.Embeddings[i]})
		}
		return out, nil
	}
	system, _ := s.Params["system"].(string)
	opts, _ := s.Params["options"].(map[string]any)
	out := make([]json.RawMessage, len(s.Items))
	for i, it := range s.Items {
		prompt, _ := it["prompt"].(string)
		var r struct {
			Response string `json:"response"`
		}
		if err := e.ollamaCall(ctx, "/api/generate", map[string]any{"model": s.Model, "prompt": prompt,
			"system": system, "options": opts, "stream": false, "keep_alive": keep}, &r); err != nil {
			return nil, err
		}
		out[i], _ = json.Marshal(map[string]any{"id": it["id"], "response": r.Response})
	}
	return out, nil
}

func (e *Executor) ollamaCall(ctx context.Context, path string, in, out any) error {
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, "POST", e.ollama+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.hc.Do(req)
	if err != nil {
		return fmt.Errorf("ollama: %w (is it running? try: ollama serve)", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return fmt.Errorf("ollama %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// unload frees the model's memory the moment the owner is back.
func (e *Executor) unload() {
	if e.loaded == "" {
		return
	}
	var sink map[string]any
	e.ollamaCall(context.Background(), "/api/generate", map[string]any{"model": e.loaded, "keep_alive": 0}, &sink)
	e.log.Printf("unloaded %s, memory handed back", e.loaded)
	e.loaded = ""
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
