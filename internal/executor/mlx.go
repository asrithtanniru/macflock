package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
	"github.com/asrithtanniru/macflock/internal/config"
)

// The MLX engine runs text generation with Apple's MLX framework through
// mlx-lm's OpenAI-compatible server. macflock starts that server for the
// model a job needs, keeps it while chunks of that model keep coming, and
// stops it (handing the memory back) when the Mac's owner returns.
//
// Install once per Mac:  uv tool install mlx-lm   (or: pip3 install mlx-lm)

// MLXServerPath finds mlx_lm.server, also where uv and pip --user put it,
// since launchd gives the worker a short PATH.
func MLXServerPath() string {
	if p := os.Getenv("MACFLOCK_MLX_SERVER"); p != "" {
		return p
	}
	if p, err := exec.LookPath("mlx_lm.server"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	cands := []string{
		filepath.Join(home, ".local", "bin", "mlx_lm.server"),
		"/opt/homebrew/bin/mlx_lm.server",
		"/usr/local/bin/mlx_lm.server",
	}
	user, _ := filepath.Glob(filepath.Join(home, "Library", "Python", "*", "bin", "mlx_lm.server"))
	for _, p := range append(cands, user...) {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

type mlxServer struct {
	model  string
	base   string
	cmd    *exec.Cmd
	exited chan struct{}
}

const (
	mlxStartTimeout = 20 * time.Minute // the first run downloads the model
	mlxIdleStop     = 5 * time.Minute  // like Ollama's keep_alive
)

// mlxFor returns the base URL of an MLX server running model, starting one
// (and stopping any other) if needed.
func (e *Executor) mlxFor(ctx context.Context, model string) (string, error) {
	if m := e.mlx; m != nil && m.model == model {
		select {
		case <-m.exited:
			e.mlx = nil // it died; start a new one below
		default:
			return m.base, nil
		}
	}
	e.stopMLX()
	bin := MLXServerPath()
	if bin == "" {
		return "", errors.New("mlx_lm.server not found (install: uv tool install mlx-lm)")
	}
	port, err := freePort()
	if err != nil {
		return "", err
	}
	os.MkdirAll(config.LogDir(), 0o755)
	logf, err := os.OpenFile(filepath.Join(config.LogDir(), "mlx.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}
	cmd := exec.Command(bin, "--model", model, "--host", "127.0.0.1", "--port", strconv.Itoa(port))
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so stopping it stops its children too
	if err := cmd.Start(); err != nil {
		logf.Close()
		return "", fmt.Errorf("starting mlx_lm.server: %w", err)
	}
	m := &mlxServer{model: model, base: "http://127.0.0.1:" + strconv.Itoa(port), cmd: cmd, exited: make(chan struct{})}
	go func() { cmd.Wait(); logf.Close(); close(m.exited) }()
	e.mlx = m
	e.log.Printf("starting MLX for %s (the first run downloads it)", model)

	start := time.Now()
	hc := &http.Client{Timeout: 2 * time.Second}
	for {
		if resp, err := hc.Get(m.base + "/v1/models"); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				e.log.Printf("MLX ready in %s", time.Since(start).Round(100*time.Millisecond))
				return m.base, nil
			}
		}
		select {
		case <-m.exited:
			e.mlx = nil
			return "", fmt.Errorf("mlx_lm.server exited while loading %s (see %s)", model, filepath.Join(config.LogDir(), "mlx.log"))
		case <-ctx.Done():
			e.stopMLX()
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
		if time.Since(start) > mlxStartTimeout {
			e.stopMLX()
			return "", fmt.Errorf("MLX didn't load %s within %s", model, mlxStartTimeout)
		}
	}
}

// stopMLX shuts the MLX server down, freeing its memory.
func (e *Executor) stopMLX() {
	m := e.mlx
	if m == nil {
		return
	}
	e.mlx = nil
	pgid := -m.cmd.Process.Pid
	syscall.Kill(pgid, syscall.SIGTERM)
	select {
	case <-m.exited:
	case <-time.After(5 * time.Second):
		syscall.Kill(pgid, syscall.SIGKILL)
		<-m.exited
	}
	e.log.Printf("stopped MLX (%s), memory handed back", m.model)
}

// inferMLX runs a complete job's prompts through the MLX server.
func (e *Executor) inferMLX(ctx context.Context, s *api.Subtask) ([]json.RawMessage, error) {
	base, err := e.mlxFor(ctx, s.Model)
	if err != nil {
		return nil, err
	}
	defer func() { e.mlxUsed = time.Now() }()
	system, _ := s.Params["system"].(string)
	opts, _ := s.Params["options"].(map[string]any)
	req := map[string]any{"model": s.Model, "stream": false}
	// Ollama option names, as the CLI sends them, mapped to the OpenAI API.
	for from, to := range map[string]string{"num_predict": "max_tokens", "temperature": "temperature",
		"top_p": "top_p", "top_k": "top_k", "repeat_penalty": "repetition_penalty", "seed": "seed"} {
		if v, ok := opts[from]; ok {
			req[to] = v
		}
	}
	out := make([]json.RawMessage, len(s.Items))
	for i, it := range s.Items {
		prompt, _ := it["prompt"].(string)
		msgs := []map[string]string{}
		if system != "" {
			msgs = append(msgs, map[string]string{"role": "system", "content": system})
		}
		req["messages"] = append(msgs, map[string]string{"role": "user", "content": prompt})
		var r struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		err := e.callJSON(ctx, "mlx", base+"/v1/chat/completions", req, &r)
		var re *replyError
		if errors.As(err, &re) && re.code != http.StatusNotFound { // the model refused this prompt: once more, then an item error
			err = e.callJSON(ctx, "mlx", base+"/v1/chat/completions", req, &r)
			if errors.As(err, &re) && re.code != http.StatusNotFound {
				out[i], _ = json.Marshal(map[string]any{"id": it["id"], "error": re.Error()})
				continue
			}
		}
		if err != nil {
			return nil, err
		}
		text := ""
		if len(r.Choices) > 0 {
			text = r.Choices[0].Message.Content
		}
		out[i], _ = json.Marshal(map[string]any{"id": it["id"], "response": text})
	}
	return out, nil
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
