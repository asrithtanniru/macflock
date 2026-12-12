package api

import "testing"

func TestCanRun(t *testing.T) {
	old := ExecInfo{} // worker from before engines were reported
	both := ExecInfo{Engines: []string{EngineOllama, EngineMLX}, Models: []string{"nomic-embed-text:latest", "qwen2.5:1.5b"}}
	ollamaOnly := ExecInfo{Engines: []string{EngineOllama}, Models: []string{"qwen2.5:1.5b"}}
	cases := []struct {
		name          string
		info          ExecInfo
		engine, model string
		want          bool
	}{
		{"old worker takes ollama jobs", old, "", "anything", true},
		{"old worker skips mlx jobs", old, "mlx", "mlx-community/x", false},
		{"implicit latest tag matches", both, "ollama", "nomic-embed-text", true},
		{"tag must match", both, "ollama", "qwen2.5:7b", false},
		{"mlx needs the engine", ollamaOnly, "mlx", "mlx-community/x", false},
		{"mlx with engine", both, "mlx", "mlx-community/Qwen2.5-1.5B-Instruct-4bit", true},
		{"missing ollama model", ollamaOnly, "", "nomic-embed-text", false},
		{"unknown engine", both, "vllm", "x", false},
	}
	for _, c := range cases {
		if got := c.info.CanRun(c.engine, c.model); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
