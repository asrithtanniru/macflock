package executor

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asrithtanniru/macflock/internal/api"
)

// A stand-in for mlx_lm.server: same flags, same two endpoints.
const fakeMLX = `#!/usr/bin/env python3
import json, sys
from http.server import BaseHTTPRequestHandler, HTTPServer
port = int(sys.argv[sys.argv.index("--port") + 1])
model = sys.argv[sys.argv.index("--model") + 1]
class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def reply(self, code, obj):
        b = json.dumps(obj).encode()
        self.send_response(code); self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        self.reply(200, {"data": [{"id": model}]})
    def do_POST(self):
        req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        prompt = req["messages"][-1]["content"]
        if prompt == "bad":
            return self.reply(500, {"error": "repeat limit"})
        self.reply(200, {"choices": [{"message": {"content": "%s|%s|%s" % (req["model"], prompt, req.get("max_tokens"))}}]})
HTTPServer(("127.0.0.1", port), H).serve_forever()
`

func TestMLXEngine(t *testing.T) {
	if _, err := os.Stat("/usr/bin/python3"); err != nil {
		t.Skip("needs python3")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "mlx_lm.server")
	os.WriteFile(bin, []byte(fakeMLX), 0o755)
	t.Setenv("MACFLOCK_MLX_SERVER", bin)
	t.Setenv("MACFLOCK_HOME", dir)

	e := &Executor{log: log.New(io.Discard, "", 0), hc: http.DefaultClient}
	s := &api.Subtask{Kind: "complete", Engine: "mlx", Model: "mlx-community/test-4bit",
		Params: map[string]any{"options": map[string]any{"num_predict": 48}},
		Items:  []api.Item{{"id": 0, "prompt": "hello"}, {"id": 1, "prompt": "bad"}}}
	out, err := e.infer(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	var first, second map[string]any
	json.Unmarshal(out[0], &first)
	json.Unmarshal(out[1], &second)
	if first["response"] != "mlx-community/test-4bit|hello|48" {
		t.Fatalf("unexpected response %v", first)
	}
	if !strings.Contains(second["error"].(string), "500") {
		t.Fatalf("a refused prompt should be an item error, got %v", second)
	}
	if e.mlx == nil {
		t.Fatal("server should stay up for the next chunk")
	}
	pid := e.mlx.cmd.Process.Pid
	e.unload()
	if e.mlx != nil {
		t.Fatal("unload should stop the MLX server")
	}
	if p, _ := os.FindProcess(pid); p != nil && p.Signal(nil) == nil {
		// Signal(nil) succeeds only for live processes on Unix
		t.Fatalf("MLX server %d still running after unload", pid)
	}
}
