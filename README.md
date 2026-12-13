<div align="center">

<img src="docs/assets/icon.png" width="128" alt="macflock icon">

<h1>macflock</h1>

<p><b>Your idle Macs, put to work.</b><br>
Open-source batch inference across the Macs you already own.<br>
One command to install. Lives in your menu bar. Runs while you're away.</p>

<p>
<a href="https://github.com/asrithtanniru/macflock/releases/latest"><img alt="release" src="https://img.shields.io/github/v/release/asrithtanniru/macflock?label=release&color=ff6a2b"></a>
<a href="https://github.com/asrithtanniru/macflock/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/asrithtanniru/macflock/actions/workflows/ci.yml/badge.svg"></a>
<img alt="platform" src="https://img.shields.io/badge/platform-macOS%2013%2B%20%C2%B7%20Apple%20Silicon-2a2733">
<img alt="engines" src="https://img.shields.io/badge/engines-Ollama%20%C2%B7%20MLX-5e5b69">
<a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/license-MIT-ff6a2b"></a>
</p>

<p>
<a href="https://asrithtanniru.github.io/macflock/">Website</a> ·
<a href="#install">Install</a> ·
<a href="#start-a-pool">Usage</a> ·
<a href="#you-decide-when-a-mac-works">Settings</a> ·
<a href="#results">Results</a> ·
<a href="#limits">Limits</a> ·
<a href="#how-it-works">How it works</a> ·
<a href="#examples">Examples</a> ·
<a href="TESTING.md">Testing</a>
</p>

<img src="docs/assets/banner.png" alt="macflock: two Macs in a pool, shown in the menu bar" width="100%">

</div>

<br>

Submit 10,000 embeddings or LLM prompts; every idle Mac on your network pulls a
slice and works on it while nobody is using it. When you come back, your Mac
finishes the chunk in hand within about a second and gives the memory back.
No Docker, no Python, no cloud.

Inspired by Apple's [Minions paper](https://arxiv.org/abs/2610.12970), which
described this design for Apple's internal fleet but shipped no code and no
benchmarks.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/asrithtanniru/macflock/main/install.sh | sh
```

This puts **macflock** in your menu bar and the `macflock` command on your PATH. No
sudo; downloads are checked against the release's checksums. Models run on
[Ollama](https://ollama.com):

```bash
brew install ollama && brew services start ollama
ollama pull nomic-embed-text
```

Optional, for text generation on Apple's [MLX](https://github.com/ml-explore/mlx)
(see [Engines](#engines-ollama-and-mlx)): `uv tool install mlx-lm` (or `pip install mlx-lm`).

Only the command (servers, Intel Macs): `... | sh -s -- --cli-only`.
Remove everything: `... | sh -s -- --uninstall`.

## Start a pool

**From the menu bar:** on one Mac choose *Start a pool*. The *Host* tab shows the
join command; on every other Mac paste the token into *Join a pool*. Macs on the
same Wi-Fi find the pool by themselves (Bonjour).

The first time, macOS asks whether macflock may find devices on your local
network: choose **Allow**, or the Macs can't reach each other (on macOS 15+ every
app needs this; you can change it later in System Settings, Privacy & Security,
Local Network). The app runs the worker and the pool itself and opens at login,
so quitting the menu bar app stops this Mac from working.

**From Terminal:**

```bash
macflock server                   # one Mac: hosts the pool
macflock join <token>             # every other Mac
macflock run                      # ...and work, in that Terminal window
```

Tools run from Terminal aren't subject to macOS's local network check, so this
always works. `--daemon` (a background launch agent) also exists, but macOS 15+
can block launch agents from the local network, so for background use prefer the
menu bar app.

Then submit work from any Mac in the pool:

```bash
macflock submit embed -m nomic-embed-text -i chunks.jsonl -o embeddings.jsonl
macflock submit complete -m qwen2.5:1.5b -i prompts.jsonl --max-tokens 60 -o answers.jsonl
macflock bench -m nomic-embed-text -n 5000
```

Macs on different networks? Put them on [Tailscale](https://tailscale.com); the
server prints the Tailscale join command too.

## You decide when a Mac works

Nothing is hard-coded. The Mac hosting the pool sets **defaults for every Mac**
(menu bar *Host* tab, or `macflock config --pool set`). Each Mac can override any
of them for itself (*This Mac* tab, or `macflock config set`). Changes apply within
seconds, without restarting anything.

| Setting | Default | What it does |
|---|---|---|
| `idle-minutes` | 3 | Start only after nobody has touched the keyboard or mouse this long (0: any time) |
| `charger-only` | on | Only work while plugged in |
| `battery-floor` | 50 | With charger-only off: stop below this battery percent |
| `min-free-gb` | 6 | Always leave this much memory for the owner's apps |
| `pause-when-hot` | on | Stand by while macOS is throttling the CPU for heat |

```bash
macflock config                          # this Mac: each value and where it comes from
macflock config set battery-floor 30     # this Mac only
macflock config unset battery-floor      # back to the pool's default
macflock config --pool set idle-minutes 5   # on the host: every Mac that hasn't chosen its own
```

When a Mac is standing by, it says why: in its menu, in `macflock doctor`, and on
the host's list of Macs.

## Engines: Ollama and MLX

Each Mac runs models with **Ollama** (embeddings and text generation) and, if
`mlx-lm` is installed, **MLX**, Apple's own machine learning framework (text
generation). Ollama only switches to its built-in MLX engine on Macs with 32 GB
or more, so on a 16 GB Air, `--engine mlx` is how you get MLX speed.

```bash
macflock submit complete --engine mlx -m mlx-community/Qwen2.5-1.5B-Instruct-4bit -i prompts.jsonl --max-tokens 60
macflock bench --engine mlx -n 200
```

- With `--engine mlx`, `-m` is a Hugging Face model id (the `mlx-community`
  models are ready to run). A Mac downloads it the first time it gets a chunk.
- macflock starts the MLX server for the model a job needs, keeps it while that
  model's chunks keep coming, and stops it, freeing the memory, after 5 idle
  minutes or as soon as the owner comes back.
- Each Mac reports what it can run. The pool only hands a Mac jobs for engines
  and models it has, so a pool can mix Macs with and without MLX, or with
  different Ollama models. If no Mac online can run a job, `submit` says so.

## Results

Two MacBook Airs (M3 16 GB, M5 16 GB) on home Wi-Fi, December 2026. Every number
below is from a real run; [TESTING.md](TESTING.md) has the commands.

| Workload | One Mac | Two Macs |
|---|---|---|
| Embeddings, 6,000 items (`nomic-embed-text`) | 52 items/s (M3) | **122–130 items/s** (2.3–2.5x) |
| Text generation, 300 prompts (`qwen2.5:1.5b`, 60 tokens) | 3m34s (M3) | **1m16s** (2.8x) |
| One-line cheat sheet for 1,551 macOS commands | 15m49s (M5) | **9m51s** (1.6x) |
| Semantic search index, 1,551 man pages | | embedded in **34s** |

**MLX vs Ollama** on the same model (Qwen2.5 1.5B, 4-bit), 200 prompts on both
Macs: Ollama 36.1s, **MLX 31.1s, 16% faster**. On 16 GB Macs, Ollama runs on
llama.cpp, so `--engine mlx` is how you get MLX.

The faster Mac does more: the queue hands each Mac work at its own pace, so the
M5 took 56–71% of every job without any tuning. That's why two unequal Macs can
beat 2x of the slower one.

**Teaching a smaller model.** The pool's 1,551 cheat sheet answers (from a 1.5B
model) became training data for a 3x smaller 0.5B model, fine-tuned with LoRA on
one Air in 18 minutes. On 150 commands it never saw, its answers moved closer to
the pool's (similarity 0.917 to 0.930, closer on 88 of 150) and matched their
length (19.2 to 16.3 words, pool: 16.4). See
[`examples/lora`](examples/lora).

## Limits

What macflock doesn't do yet, so you can judge the numbers above fairly:

- **Data travels inside the job.** Inputs are sent as JSON with each chunk, which
  suits text. Large inputs (images, audio, whole datasets) aren't distributed
  yet, and every Mac downloads its own copy of each model.
- **The benchmarks are small.** Single runs on two unequal MacBook Airs over home
  Wi-Fi. They show the queue spreading real work across Macs; they aren't a
  controlled speed study, and more Macs and repeated runs would tighten them.
- **Time from idea to first result isn't measured yet.** Idle Macs pick up a new
  job within milliseconds, but the benchmark reports throughput, not how soon the
  first answer comes back.
- **Training runs on one Mac.** The pool writes training data and can run
  separate experiments side by side; it doesn't split one training run across
  Macs.
- **One shared token.** Every Mac in a pool holds the same token, and only the
  host can change the pool's settings. Run pools on networks and with people you
  trust.
- **Not notarized yet.** The app is ad-hoc signed, so install it with the curl
  command, and macOS may ask for Local Network access again after an update.

## How it works

```
 macflock submit ──▶ macflock server ◀── worker on each Mac (pulls work)
                     queue on disk           │
                     lease watchdog          ▼
                     pool settings        Ollama (local model)
```

- **Pull, not push.** Macs ask the server for work, so no Mac opens a port.
  Idle Macs long-poll, so a new job starts within milliseconds.
- **Polite.** A Mac only works when its settings allow. When the owner comes back
  it finishes its chunk within about a second, unloads the model and hands the
  memory back.
- **Leases.** Every claimed chunk has a 90 second lease kept alive by heartbeats.
  Close the lid mid-job and the lease expires; another Mac finishes the chunk.
- **Fencing.** Each claim carries an attempt number. A Mac that wakes up after
  its lease expired cannot hand in a stale result: the server rejects it.
- **Durable.** Inputs and each finished chunk are written to disk atomically.
  Restart the server and finished work is kept; unfinished chunks are requeued.
- **Bad prompts don't sink a chunk.** If a model refuses one prompt, that item
  gets an error and the rest of the chunk still finishes.

## Examples

Real workloads, built from text every Mac already has (its manual pages):

| | |
|---|---|
| [`examples/manpages`](examples/manpages) | semantic search over every man page, and a one-line cheat sheet for every command |
| [`examples/lora`](examples/lora) | the pool's answers teach a 3x smaller model, LoRA on MLX |
| [`examples/shell`](examples/shell) | a Terminal assistant: the pool writes task → command pairs with a 7B coder model, a 0.5B model learns them. *"find files bigger than 1 GB in Downloads"* → `find ~/Downloads -size +1G` |

## Commands

| | |
|---|---|
| `macflock server` | run the pool (`--daemon`, `--stop`, `--addr`, `--data`, `--token`) |
| `macflock join <token>` / `join <url> <token>` | join this Mac (`--daemon`, `--name`) |
| `macflock config` | when this Mac works; `--pool` for the pool's defaults |
| `macflock run` | run the worker in the foreground |
| `macflock pause` / `resume` / `leave` | stop pulling work, restart, or leave the pool |
| `macflock submit embed\|complete -m <model> -i in.jsonl` | `--system`, `--max-tokens`, `--chunk`, `-o`, `--no-watch` |
| `macflock status [job]` | pool overview or job progress |
| `macflock result <job> -o out.jsonl` | download results, in input order |
| `macflock bench -m <model> -n <items>` | measure the pool, `--json` to save |
| `macflock doctor` | what this Mac looks like to macflock, and why it would or wouldn't work |

Input is JSONL: `{"id": 1, "text": "..."}` for embed, `{"id": 1, "prompt": "..."}` for complete.

## Development

```bash
make build      # bin/macflock
make test       # vet + race-checked tests
make app        # dist/macflock.app (needs Xcode command line tools)
make release    # the zip, binaries and SHA256SUMS for a GitHub release
```

`scripts/test-on-mac.sh` runs the whole flow end to end on one Mac in a throwaway
home and writes `test-run.log`.

## Repository layout

```
cmd/macflock/      the CLI: server, join, config, run, submit, bench, doctor, ...
internal/api/      wire types and the settings model
internal/store/    the queue: claims, leases, fencing, on-disk results, pool settings
internal/server/   HTTP API, watchdog, built-in dashboard
internal/executor/ the worker that runs on each Mac, with the Ollama and MLX engines
internal/mac/      macOS probes: idle time, power, heat, memory, Bonjour
FlockBar/          the menu bar app (make app -> dist/macflock.app)
examples/          real workloads: man page search and cheat sheet
install.sh         the curl installer
docs/assets/       README images
site/              landing page (Next.js, static export, deployed to GitHub Pages)
```

[MIT licensed](LICENSE). Made by [@asrithtanniru](https://x.com/asrithtanniru).
