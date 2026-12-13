# Testing macflock on real Macs

Checks to run before a release, and how the numbers in the README were made.
Two Macs: **A** hosts the pool, **B** joins. Both plugged in unless a test says otherwise.

## 1. Install

| # | Do | Expect |
|---|---|---|
| 1.1 | On both Macs: the curl install from the README | bird icon in the menu bar, no Dock icon, `macflock version` works in a new Terminal |
| 1.2 | Run the install again | upgrades in place, any running services restart |
| 1.3 | `... \| sh -s -- --cli-only` on a test account | only `macflock`, no app |
| 1.4 | `... \| sh -s -- --uninstall` | app, command and services gone; `~/.macflock` kept |

## 2. Pool from the menu bar

| # | Do | Expect |
|---|---|---|
| 2.1 | A: *Start a pool* | *Host* tab appears with a join command; A is listed under *Pool* |
| 2.2 | B: paste the token into *Join a pool*, leave the address empty | B finds A by itself and both Macs are listed |
| 2.3 | Log out and back in on both | pool and workers come back on their own |
| 2.4 | A: *Stop pool*, then *Start a pool* again | same token; unfinished jobs resume |

## 3. Settings

| # | Do | Expect |
|---|---|---|
| 3.1 | A, *Host* tab: idle to *Don't wait* | within 30s both Macs say *Ready* and take work while you use them |
| 3.2 | B, *This Mac*: battery floor 30%, charger-only off | B shows *This Mac's choice*; A's *Pool* tab shows B's new rules |
| 3.3 | A, *Host*: battery floor 60% | B keeps 30% (its own choice); A follows 60% |
| 3.4 | B: *use pool's* on battery floor | B goes back to 60% |
| 3.5 | Unplug B with charger-only on | B stands by: "on battery (charger-only is on)" |
| 3.6 | Same from Terminal: `macflock config`, `config set`, `config unset`, `config --pool set` on A | same results; `config --pool set` on B is refused |

## 4. Work and recovery

| # | Do | Expect |
|---|---|---|
| 4.1 | `macflock bench -m nomic-embed-text -n 6000` with both Macs | both get a share; write down items/s |
| 4.2 | Same with B paused (`macflock pause` or the toggle) | only A works; write down items/s |
| 4.3 | Start `bench -n 20000`, close B's lid halfway | about 90s later B's chunk is requeued, A finishes, result complete and in order |
| 4.4 | Touch the keyboard on a Mac with idle at 3 min while it works | it finishes the chunk in hand within about a second, then stands by |
| 4.5 | Stop the pool server mid-job and start it again | finished chunks kept, the rest requeued, job completes |
| 4.6 | Submit with a model only one Mac has | chunks that land on the other Mac fail there and are retried; with enough retries the job finishes |

## 5. MLX engine

Install on both Macs first: `uv tool install mlx-lm`, then `macflock doctor` shows `mlx`.

| # | Do | Expect |
|---|---|---|
| 5.1 | `macflock bench --engine mlx -n 200` | the first chunk downloads the model (see `~/.macflock/logs/mlx.log`), then both Macs share the work |
| 5.2 | Same job with mlx-lm only on A | B skips the MLX job and keeps taking Ollama jobs; A does all of it |
| 5.3 | Pause A during an MLX job | A finishes its chunk and stops the MLX server; Activity Monitor shows the memory back |
| 5.4 | Leave the pool idle 5 minutes after an MLX job | the MLX server stops by itself |
| 5.5 | `submit embed --engine mlx` | refused: MLX runs text generation only |
| 5.6 | Submit with a model no online Mac has | `submit` warns that no Mac can run it yet |

Ollama vs MLX on the same model (one Mac, then both), for the README:

```bash
macflock bench --kind complete -m qwen2.5:1.5b -n 200                 # Ollama (llama.cpp on 16 GB)
macflock bench --engine mlx -m mlx-community/Qwen2.5-1.5B-Instruct-4bit -n 200
```

## 6. Benchmarks for the README

Run each twice, keep the second. Note the macOS version, chips, RAM, power and network.

```bash
# embeddings: one Mac (pause B), then both
macflock bench -m nomic-embed-text -n 6000

# text generation: same 300 prompts, one Mac then both
# (prompts.jsonl from examples/manpages)
head -300 prompts.jsonl > p300.jsonl
macflock submit complete -m qwen2.5:1.5b -i p300.jsonl --max-tokens 60

# the full cheat sheet with both Macs (one-Mac time: 15m49s on the M5)
macflock submit complete -m qwen2.5:1.5b -i prompts.jsonl --max-tokens 60 -o summaries-2mac.json
```

To make the man page workloads: `go run ./examples/manpages corpus` in an empty folder
(see the comment at the top of [examples/manpages/main.go](examples/manpages/main.go)).

## Automated

```bash
make test                    # unit tests, race detector
scripts/test-on-mac.sh       # whole flow on one Mac in a throwaway home
```
