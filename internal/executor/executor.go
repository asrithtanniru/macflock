// Package executor is the worker that runs on every Mac in the pool.
//
//	settings check -> claim -> run on Ollama (heartbeating) -> complete -> repeat
//
// It only pulls work when this Mac's settings allow it: idle long enough, on
// the charger or above the battery floor, cool, with memory to spare. The
// settings are the pool's defaults with this Mac's own choices on top, and
// are re-read while running. When the owner comes back it finishes the chunk
// in hand, unloads the model and hands the memory back.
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

// Gate returns "" when the Mac may work under s, otherwise why it is
// standing by.
func Gate(s api.Settings) string {
	if config.Paused() {
		return "paused"
	}
	if idle := mac.IdleSeconds(); idle < float64(s.IdleMinS) {
		return fmt.Sprintf("you're using this Mac; it starts after %s min away", s.Get("idle-minutes"))
	}
	onAC, pct := mac.Power()
	if s.RequireAC && !onAC {
		return "on battery, and charger-only is on"
	}
	if !onAC && pct < s.BatteryFloor {
		return fmt.Sprintf("battery at %d%%, below the %d%% floor", pct, s.BatteryFloor)
	}
	if s.PauseWhenHot && mac.CPUSpeedLimit() < 80 {
		return "running hot, cooling down first"
	}
	if free := mac.FreeMemoryGB(); free < s.MinFreeGB {
		return fmt.Sprintf("only %.1f GB free, keeping %s GB for you", free, s.Get("min-free-gb"))
	}
	return ""
}

// Describe sums settings up in one line for logs.
func Describe(s api.Settings) string {
	parts := []string{}
	if s.IdleMinS == 0 {
		parts = append(parts, "works any time")
	} else {
		parts = append(parts, "after "+api.Settings{IdleMinS: s.IdleMinS}.Get("idle-minutes")+" min idle")
	}
	if s.RequireAC {
		parts = append(parts, "charger only")
	} else {
		parts = append(parts, fmt.Sprintf("battery down to %d%%", s.BatteryFloor))
	}
	parts = append(parts, fmt.Sprintf("keeps %s GB free", s.Get("min-free-gb")))
	if s.PauseWhenHot {
		parts = append(parts, "pauses when hot")
	}
	return strings.Join(parts, ", ")
}

func powerLabel() string {
	onAC, pct := mac.Power()
	if onAC {
		return "charger"
	}
	return fmt.Sprintf("battery %d%%", pct)
}

// userBack reports whether the owner just came back, so the model should be
// unloaded now. With idle-minutes 0 the owner chose to share while working,
// so activity alone doesn't count; only pausing does.
func userBack(s api.Settings) bool {
	return config.Paused() || (s.IdleMinS > 0 && mac.IdleSeconds() < 2)
}

type Executor struct {
	pool   *client.Client
	ollama string
	name   string
	info   api.ExecInfo

	// settings are re-read while running, so changes made in the menu bar
	// app or with macflock config apply within seconds, without a restart.
	settings    atomic.Pointer[api.Settings]
	poolFetched time.Time
	log         *log.Logger
	hc          *http.Client
	loaded      string     // Ollama model we last used, to unload on return
	mlx         *mlxServer // MLX server for the model in use, if any
	mlxUsed     time.Time

	engines     []string // what this Mac can run, probed every half minute
	models      []string // Ollama models pulled here
	enginesSeen time.Time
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
	e := &Executor{
		pool: client.New(cfg.Server, cfg.Token), ollama: strings.TrimRight(ollama, "/"),
		name: name, log: logger,
		info: api.ExecInfo{Chip: mac.Chip(), RAMGB: mac.RAMGB(), OS: mac.OSVersion()},
		hc:   &http.Client{Timeout: 10 * time.Minute},
	}
	st := cfg.Settings()
	e.settings.Store(&st)
	return e
}

const poolSettingsEvery = 30 * time.Second

// refreshSettings re-reads this Mac's overrides and, every half minute, the
// pool's defaults. It logs when the rules change.
func (e *Executor) refreshSettings() api.Settings {
	if time.Since(e.enginesSeen) > poolSettingsEvery {
		e.probeEngines()
	}
	if time.Since(e.poolFetched) > poolSettingsEvery {
		if ps, err := e.pool.Settings(); err == nil {
			config.SavePoolSettings(ps)
			e.poolFetched = time.Now()
		}
	}
	next := config.PoolSettings()
	if cfg, err := config.Load(); err == nil {
		next = cfg.Settings()
	}
	if prev := e.settings.Load(); *prev != next {
		e.log.Printf("settings: %s", Describe(next))
	}
	e.settings.Store(&next)
	return next
}

func (e *Executor) Run(ctx context.Context) error {
	e.log.Printf("executor %q -> %s (%s, %d GB)", e.name, e.pool.Base, e.info.Chip, e.info.RAMGB)
	e.log.Printf("settings: %s", Describe(*e.settings.Load()))
	defer e.stopMLX()
	lastWhy := ""
	for ctx.Err() == nil {
		set := e.refreshSettings()
		if e.mlx != nil && time.Since(e.mlxUsed) > mlxIdleStop {
			e.stopMLX() // no MLX work for a while: give the memory back
		}
		info := e.info
		info.FreeGB = round1(mac.FreeMemoryGB())
		info.Power = powerLabel()
		info.Settings = &set
		info.Engines, info.Models = e.engines, e.models

		why := Gate(set)
		if why != lastWhy {
			if why != "" {
				e.log.Printf("standing by: %s", why)
			} else if lastWhy != "" {
				e.log.Printf("ready for work")
			}
			lastWhy = why
		}
		if why != "" {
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
		if userBack(set) {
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
				if Gate(*e.settings.Load()) != "" {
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
	if s.Engine != api.EngineMLX {
		e.loaded = s.Model
	}
}

// ---------- Ollama ----------

func (e *Executor) infer(ctx context.Context, s *api.Subtask) ([]json.RawMessage, error) {
	if s.Engine == api.EngineMLX {
		return e.inferMLX(ctx, s)
	}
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
		req := map[string]any{"model": s.Model, "prompt": prompt,
			"system": system, "options": opts, "stream": false, "keep_alive": keep}
		var r struct {
			Response string `json:"response"`
		}
		err := e.ollamaCall(ctx, "/api/generate", req, &r)
		var oe *replyError
		if errors.As(err, &oe) && oe.code != http.StatusNotFound { // 404: model missing here; another Mac may have it
			// Ollama answered but refused this prompt (e.g. the model got stuck
			// repeating itself). Try once more, then record the error on this
			// item alone: retrying the whole chunk would fail the same way.
			err = e.ollamaCall(ctx, "/api/generate", req, &r)
			if errors.As(err, &oe) && oe.code != http.StatusNotFound {
				out[i], _ = json.Marshal(map[string]any{"id": it["id"], "error": oe.Error()})
				continue
			}
		}
		if err != nil {
			return nil, err // Ollama down or unreachable: hand the chunk back for a retry
		}
		out[i], _ = json.Marshal(map[string]any{"id": it["id"], "response": r.Response})
	}
	return out, nil
}

// replyError is an error answer from an engine, as opposed to the engine
// being unreachable.
type replyError struct {
	engine string
	code   int
	status string
	msg    string
}

func (r *replyError) Error() string { return r.engine + " " + r.status + ": " + r.msg }

func (e *Executor) ollamaCall(ctx context.Context, path string, in, out any) error {
	err := e.callJSON(ctx, "ollama", e.ollama+path, in, out)
	var re *replyError
	if err != nil && !errors.As(err, &re) {
		return fmt.Errorf("%w (is it running? try: ollama serve)", err)
	}
	return err
}

func (e *Executor) callJSON(ctx context.Context, engine, url string, in, out any) error {
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", engine, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return &replyError{engine: engine, code: resp.StatusCode, status: resp.Status, msg: strings.TrimSpace(string(msg))}
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// probeEngines checks which engines this Mac can run and which Ollama
// models it has, so the pool only sends it work it can do.
func (e *Executor) probeEngines() {
	e.enginesSeen = time.Now()
	var engines, models []string
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.ollama+"/api/tags", nil)
	if resp, err := e.hc.Do(req); err == nil {
		var tags struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&tags) == nil {
			engines = append(engines, api.EngineOllama)
			for _, m := range tags.Models {
				models = append(models, m.Name)
			}
		}
		resp.Body.Close()
	}
	if MLXServerPath() != "" {
		engines = append(engines, api.EngineMLX)
	}
	if strings.Join(engines, ",") != strings.Join(e.engines, ",") {
		e.log.Printf("engines: %s", firstNonEmpty(strings.Join(engines, " + "), "none (install Ollama, or mlx-lm for MLX)"))
	}
	if engines == nil {
		engines = []string{} // "none", not "unknown": don't get Ollama jobs
	}
	e.engines, e.models = engines, models
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// unload frees the model's memory the moment the owner is back.
func (e *Executor) unload() {
	e.stopMLX()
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
