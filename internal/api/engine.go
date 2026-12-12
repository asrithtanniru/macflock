package api

import (
	"fmt"
	"strings"
)

// Engines run the models. Ollama is the default; MLX (Apple's framework,
// through mlx-lm) runs text generation natively on Apple Silicon.
const (
	EngineOllama = "ollama"
	EngineMLX    = "mlx"
)

// NormEngine maps "" to the default engine and checks the name.
func NormEngine(e string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(e)) {
	case "", EngineOllama:
		return EngineOllama, nil
	case EngineMLX:
		return EngineMLX, nil
	}
	return "", fmt.Errorf("unknown engine %q (ollama or mlx)", e)
}

// CanRun reports whether a Mac with this info can take work for engine and
// model, so the server only hands each Mac jobs it can actually run.
func (i ExecInfo) CanRun(engine, model string) bool {
	engine, err := NormEngine(engine)
	if err != nil {
		return false
	}
	if i.Engines == nil { // older worker: Ollama, any model
		return engine == EngineOllama
	}
	has := false
	for _, e := range i.Engines {
		if e == engine {
			has = true
		}
	}
	if !has {
		return false
	}
	if engine == EngineOllama && len(i.Models) > 0 {
		want := OllamaModelName(model)
		for _, m := range i.Models {
			if OllamaModelName(m) == want {
				return true
			}
		}
		return false
	}
	return true // MLX fetches models from Hugging Face on first use
}

// OllamaModelName gives a model its implicit ":latest" tag, so
// "nomic-embed-text" and "nomic-embed-text:latest" compare equal.
func OllamaModelName(m string) string {
	m = strings.TrimSpace(m)
	if m != "" && !strings.Contains(m, ":") {
		return m + ":latest"
	}
	return m
}
