package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
)

func items(n int) []api.Item {
	out := make([]api.Item, n)
	for i := range out {
		out[i] = api.Item{"id": i, "text": fmt.Sprint("doc ", i)}
	}
	return out
}

func outputs(s *api.Subtask) []json.RawMessage {
	out := make([]json.RawMessage, len(s.Items))
	for i, it := range s.Items {
		out[i], _ = json.Marshal(map[string]any{"id": it["id"], "embedding": []float64{1, 2}})
	}
	return out
}

func newStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_000_000, 0)
	s.now = func() time.Time { return now }
	return s, &now
}

// Many executors claiming at once must never get the same subtask.
func TestConcurrentClaimsAreExclusive(t *testing.T) {
	s, _ := newStore(t)
	res, _ := s.Submit(api.SubmitJob{Kind: "embed", Model: "m", Items: items(1000), ChunkSize: 10})
	seen := sync.Map{}
	var wg sync.WaitGroup
	for w := 0; w < 16; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for {
				sub := s.Claim(fmt.Sprint("mac-", w), api.ExecInfo{})
				if sub == nil {
					return
				}
				if _, dup := seen.LoadOrStore(sub.ID, w); dup {
					t.Errorf("subtask %s handed out twice", sub.ID)
				}
			}
		}(w)
	}
	wg.Wait()
	n := 0
	seen.Range(func(_, _ any) bool { n++; return true })
	if n != res.Subtasks {
		t.Fatalf("claimed %d of %d subtasks", n, res.Subtasks)
	}
}

// The fencing token: after a lease expires and the work is re-claimed, the
// first executor (which slept) must not be able to complete it.
func TestFencingRejectsStaleExecutor(t *testing.T) {
	s, now := newStore(t)
	s.Submit(api.SubmitJob{Kind: "embed", Model: "m", Items: items(5), ChunkSize: 5})
	first := s.Claim("m3-air", api.ExecInfo{})
	*now = now.Add(LeaseDuration + time.Second) // m3-air's lid was closed
	if n := s.Reap(); n != 1 {
		t.Fatalf("reaped %d, want 1", n)
	}
	second := s.Claim("m5-air", api.ExecInfo{})
	if second.ID != first.ID || second.Attempt != 2 {
		t.Fatalf("expected re-claim of %s at attempt 2, got %s attempt %d", first.ID, second.ID, second.Attempt)
	}
	err := s.Complete(first.ID, api.Complete{Executor: "m3-air", Attempt: first.Attempt, Output: outputs(first)})
	if !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale completion accepted: %v", err)
	}
	if err := s.Heartbeat(first.ID, api.Lease{Executor: "m3-air", Attempt: first.Attempt}); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale heartbeat accepted: %v", err)
	}
	if err := s.Complete(second.ID, api.Complete{Executor: "m5-air", Attempt: second.Attempt, Output: outputs(second)}); err != nil {
		t.Fatal(err)
	}
	st, _ := s.JobStatus(second.JobID)
	if !st.Finished || st.ByExecutor["m5-air"] != 1 {
		t.Fatalf("job not finished by m5-air: %+v", st)
	}
}

// A heartbeat keeps the lease alive past its original deadline.
func TestHeartbeatExtendsLease(t *testing.T) {
	s, now := newStore(t)
	s.Submit(api.SubmitJob{Kind: "embed", Model: "m", Items: items(3)})
	sub := s.Claim("m5-air", api.ExecInfo{})
	*now = now.Add(LeaseDuration - time.Second)
	if err := s.Heartbeat(sub.ID, api.Lease{Executor: "m5-air", Attempt: sub.Attempt}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(LeaseDuration - time.Second)
	if n := s.Reap(); n != 0 {
		t.Fatalf("heartbeated lease was reaped")
	}
}

// Failing repeatedly ends in "failed", not an endless retry loop.
func TestRetriesStopAtMaxAttempts(t *testing.T) {
	s, _ := newStore(t)
	res, _ := s.Submit(api.SubmitJob{Kind: "embed", Model: "m", Items: items(2)})
	for i := 0; i < MaxAttempts; i++ {
		sub := s.Claim("m5-air", api.ExecInfo{})
		if sub == nil {
			t.Fatalf("attempt %d: nothing to claim", i+1)
		}
		s.Fail(sub.ID, api.Fail{Executor: "m5-air", Attempt: sub.Attempt, Error: "boom"})
	}
	if s.Claim("m5-air", api.ExecInfo{}) != nil {
		t.Fatal("claimable after max attempts")
	}
	if st, _ := s.JobStatus(res.JobID); st.Failed != 1 || !st.Finished {
		t.Fatalf("want 1 failed and finished, got %+v", st)
	}
}

// Finished chunks survive a server restart; unfinished ones are queued again.
func TestRestartKeepsFinishedWork(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	res, _ := s.Submit(api.SubmitJob{Kind: "embed", Model: "m", Items: items(20), ChunkSize: 10})
	a := s.Claim("m5-air", api.ExecInfo{})
	s.Complete(a.ID, api.Complete{Executor: "m5-air", Attempt: a.Attempt, Output: outputs(a)})
	s.Claim("m3-air", api.ExecInfo{}) // in flight when the server dies

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := s2.JobStatus(res.JobID)
	if st.Done != 1 || st.Queued != 1 {
		t.Fatalf("after restart want 1 done + 1 queued, got %+v", st)
	}
	var buf bytes.Buffer
	if err := s2.WriteResult(&buf, res.JobID); err != nil {
		t.Fatal(err)
	}
	var r struct{ Items []map[string]any }
	if err := json.Unmarshal(buf.Bytes(), &r); err != nil {
		t.Fatalf("result is not valid JSON: %v\n%s", err, buf.String())
	}
	if len(r.Items) != 10 {
		t.Fatalf("want 10 recovered results, got %d", len(r.Items))
	}
}

// Results come back in input order no matter which Mac finished first.
func TestResultOrder(t *testing.T) {
	s, _ := newStore(t)
	res, _ := s.Submit(api.SubmitJob{Kind: "embed", Model: "m", Items: items(30), ChunkSize: 10})
	var subs []*api.Subtask
	for sub := s.Claim("x", api.ExecInfo{}); sub != nil; sub = s.Claim("x", api.ExecInfo{}) {
		subs = append(subs, sub)
	}
	for i := len(subs) - 1; i >= 0; i-- { // finish in reverse
		s.Complete(subs[i].ID, api.Complete{Executor: "x", Attempt: subs[i].Attempt, Output: outputs(subs[i])})
	}
	var buf bytes.Buffer
	s.WriteResult(&buf, res.JobID)
	var r struct{ Items []struct{ ID float64 } }
	json.Unmarshal(buf.Bytes(), &r)
	for i, it := range r.Items {
		if int(it.ID) != i {
			t.Fatalf("item %d has id %v", i, it.ID)
		}
	}
}

// Handing back unstarted work does not use up an attempt.
func TestReleaseDoesNotCountAsAttempt(t *testing.T) {
	s, _ := newStore(t)
	s.Submit(api.SubmitJob{Kind: "embed", Model: "m", Items: items(2)})
	for i := 0; i < MaxAttempts*2; i++ {
		sub := s.Claim("m3-air", api.ExecInfo{})
		if sub == nil || sub.Attempt != 1 {
			t.Fatalf("release %d: got %+v, want attempt 1", i, sub)
		}
		s.Fail(sub.ID, api.Fail{Executor: "m3-air", Attempt: sub.Attempt, Release: true})
	}
}

func TestPoolSettingsPersist(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Settings() != api.DefaultSettings() {
		t.Fatal("a new pool should start with the default settings")
	}
	want := api.DefaultSettings()
	want.BatteryFloor, want.RequireAC = 30, false
	if err := s.SetSettings(want); err != nil {
		t.Fatal(err)
	}
	bad := want
	bad.BatteryFloor = 101
	if s.SetSettings(bad) == nil || s.Settings() != want {
		t.Fatal("invalid settings must be rejected and leave the old ones")
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Settings() != want {
		t.Fatalf("settings lost on restart: %+v", s2.Settings())
	}
}

// Each Mac only gets jobs it can run; a job no online Mac can run says so.
func TestClaimMatchesEngineAndModel(t *testing.T) {
	s, _ := newStore(t)
	mlxJob, err := s.Submit(api.SubmitJob{Kind: "complete", Model: "mlx-community/Qwen2.5-1.5B-Instruct-4bit", Engine: "mlx", Items: items(4), ChunkSize: 4})
	if err != nil {
		t.Fatal(err)
	}
	embedJob, _ := s.Submit(api.SubmitJob{Kind: "embed", Model: "nomic-embed-text", Items: items(4), ChunkSize: 4})

	ollamaMac := api.ExecInfo{Engines: []string{"ollama"}, Models: []string{"nomic-embed-text:latest"}}
	got := s.Claim("air-m3", ollamaMac)
	if got == nil || got.JobID != embedJob.JobID {
		t.Fatalf("Ollama-only Mac should skip the MLX job and take the embed job, got %+v", got)
	}
	if st, _ := s.JobStatus(mlxJob.JobID); !st.NoTaker {
		t.Fatal("MLX job with no MLX Mac online should be flagged")
	}
	mlxMac := api.ExecInfo{Engines: []string{"ollama", "mlx"}}
	got = s.Claim("air-m5", mlxMac)
	if got == nil || got.JobID != mlxJob.JobID || got.Engine != "mlx" {
		t.Fatalf("MLX Mac should take the MLX job, got %+v", got)
	}
}

func TestSubmitRejectsMLXEmbeddings(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.Submit(api.SubmitJob{Kind: "embed", Model: "x", Engine: "mlx", Items: items(1)}); err == nil {
		t.Fatal("MLX embed jobs should be rejected")
	}
	if _, err := s.Submit(api.SubmitJob{Kind: "complete", Model: "x", Engine: "tpu", Items: items(1)}); err == nil {
		t.Fatal("unknown engines should be rejected")
	}
}
