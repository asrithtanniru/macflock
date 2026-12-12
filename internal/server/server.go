// Package server is macflock's pool server: the HTTP API executors pull from,
// the lease watchdog, and a small dashboard.
package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
	"github.com/asrithtanniru/macflock/internal/store"
)

//go:embed dashboard.html
var dashboard []byte

type Server struct {
	st    *store.Store
	token string
	log   *log.Logger
}

func New(st *store.Store, token string, logger *log.Logger) *Server {
	return &Server{st: st, token: token, log: logger}
}

func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Pool-Token") != s.token {
				httpErr(w, http.StatusUnauthorized, "bad pool token")
				return
			}
			h(w, r)
		}
	}
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(dashboard)
	})
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })

	m.HandleFunc("POST /jobs", auth(func(w http.ResponseWriter, r *http.Request) {
		var req api.SubmitJob
		if !decode(w, r, &req) {
			return
		}
		res, err := s.st.Submit(req)
		if err != nil {
			httpErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.log.Printf("job %s: %d %s items -> %d subtasks (%s)", res.JobID, len(req.Items), req.Kind, res.Subtasks, req.Model)
		writeJSON(w, res)
	}))
	m.HandleFunc("GET /jobs", auth(func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 20
		}
		writeJSON(w, s.st.Jobs(limit))
	}))
	m.HandleFunc("GET /jobs/{id}", auth(func(w http.ResponseWriter, r *http.Request) {
		st, err := s.st.JobStatus(r.PathValue("id"))
		if err != nil {
			httpErr(w, http.StatusNotFound, "no such job")
			return
		}
		writeJSON(w, st)
	}))
	m.HandleFunc("GET /jobs/{id}/result", auth(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := s.st.WriteResult(w, r.PathValue("id")); errors.Is(err, store.ErrNotFound) {
			httpErr(w, http.StatusNotFound, "no such job")
		}
	}))

	m.HandleFunc("POST /claim", auth(func(w http.ResponseWriter, r *http.Request) {
		var c api.Claim
		if !decode(w, r, &c) {
			return
		}
		// Long poll: with ?wait=N an idle executor's request is held for up
		// to N seconds and answered the moment work arrives.
		wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
		deadline := time.After(time.Duration(min(max(wait, 0), 30)) * time.Second)
		var sub *api.Subtask
		for {
			signal := s.st.WorkSignal() // take it before claiming so no wake-up is missed
			if sub = s.st.Claim(c.Executor, c.Info); sub != nil || wait <= 0 {
				break
			}
			select {
			case <-signal:
				continue
			case <-deadline:
			case <-r.Context().Done():
			}
			break
		}
		if sub != nil {
			s.log.Printf("%s claimed %s (attempt %d, %d items)", c.Executor, sub.ID, sub.Attempt, len(sub.Items))
		}
		writeJSON(w, api.ClaimResult{Subtask: sub})
	}))
	m.HandleFunc("POST /subtasks/{id}/heartbeat", auth(func(w http.ResponseWriter, r *http.Request) {
		var l api.Lease
		if decode(w, r, &l) {
			s.reply(w, s.st.Heartbeat(r.PathValue("id"), l))
		}
	}))
	m.HandleFunc("POST /subtasks/{id}/complete", auth(func(w http.ResponseWriter, r *http.Request) {
		var c api.Complete
		if !decode(w, r, &c) {
			return
		}
		err := s.st.Complete(r.PathValue("id"), c)
		if err == nil {
			s.log.Printf("%s finished %s", c.Executor, r.PathValue("id"))
		}
		s.reply(w, err)
	}))
	m.HandleFunc("POST /subtasks/{id}/fail", auth(func(w http.ResponseWriter, r *http.Request) {
		var f api.Fail
		if !decode(w, r, &f) {
			return
		}
		s.log.Printf("%s failed %s: %s", f.Executor, r.PathValue("id"), f.Error)
		s.reply(w, s.st.Fail(r.PathValue("id"), f))
	}))
	m.HandleFunc("POST /executors/ping", auth(func(w http.ResponseWriter, r *http.Request) {
		var p api.Ping
		if decode(w, r, &p) {
			s.st.Ping(p)
			writeJSON(w, map[string]bool{"ok": true})
		}
	}))
	// The pool's default settings. Every Mac reads them; only the Mac that
	// hosts the pool can change them (the menu bar app or macflock config
	// --pool on that Mac), since every member holds the same token.
	m.HandleFunc("GET /settings", auth(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.st.Settings()) }))
	m.HandleFunc("PUT /settings", auth(func(w http.ResponseWriter, r *http.Request) {
		if !fromThisMac(r) {
			httpErr(w, http.StatusForbidden, "pool settings can only be changed on the Mac that hosts the pool")
			return
		}
		var v api.Settings
		if !decode(w, r, &v) {
			return
		}
		if err := s.st.SetSettings(v); err != nil {
			httpErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.log.Printf("pool settings changed: idle %ds, charger-only %v, battery floor %d%%, min free %.1f GB, pause when hot %v",
			v.IdleMinS, v.RequireAC, v.BatteryFloor, v.MinFreeGB, v.PauseWhenHot)
		writeJSON(w, v)
	}))
	m.HandleFunc("GET /executors", auth(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.st.Executors()) }))
	m.HandleFunc("GET /stats", auth(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.st.Stats()) }))
	return m
}

func (s *Server) reply(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		writeJSON(w, map[string]bool{"ok": true})
	case errors.Is(err, store.ErrLeaseLost):
		httpErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrNotFound):
		httpErr(w, http.StatusNotFound, "no such subtask")
	default:
		httpErr(w, http.StatusBadRequest, err.Error())
	}
}

// Watchdog requeues expired leases until ctx ends.
func (s *Server) Watchdog(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n := s.st.Reap(); n > 0 {
				s.log.Printf("watchdog: %d expired lease(s) requeued", n)
			}
		}
	}
}

func fromThisMac(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		httpErr(w, http.StatusBadRequest, "bad json: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func httpErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"detail": msg})
}
