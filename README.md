# macflock

**Your idle Macs, put to work.** A batch inference queue that runs on the Macs you
already own. Submit 10,000 embeddings or completions; every idle Mac on your network
pulls a slice and works on it while nobody is using it.

One binary. Zero dependencies. No Docker, no Python, no cloud.

Inspired by Apple's [Minions paper](https://arxiv.org/abs/2610.12970), which described
this design for Apple's internal fleet but shipped no code and no benchmarks.

## Quickstart

On every Mac (needs [Ollama](https://ollama.com)):

```bash
make build && make install          # or grab a binary from Releases
ollama pull nomic-embed-text
```

On one Mac, start the pool. It prints the exact command to join:

```bash
macflock server
```

On every Mac, join. On the same network it finds the pool by itself (Bonjour):

```bash
macflock join <token> --daemon
```

From anywhere, submit work:

```bash
macflock submit embed -m nomic-embed-text -i chunks.jsonl -o embeddings.jsonl
macflock bench -m nomic-embed-text -n 5000
```

Dashboard: the server prints its address. Macs on different networks? Put them on
[Tailscale](https://tailscale.com); the server prints the Tailscale join command too.

## How it works

```
 macflock submit ──▶ macflock server ◀── macflock run (each Mac, pulls work)
                     queue on disk           │
                     lease watchdog          ▼
                     dashboard            Ollama (local model)
```

- **Pull, not push.** Macs ask the server for work, so no Mac opens a port.
  Idle Macs long-poll, so a new job starts within milliseconds.
- **Polite.** A Mac only works when its owner has been away 3+ minutes, it is on
  power, not throttled for heat, and has free memory. When the owner comes back
  it finishes its chunk, unloads the model and hands the memory back.
- **Leases.** Every claimed chunk has a 90 second lease kept alive by heartbeats.
  Close the lid mid-job and the lease expires; another Mac finishes the chunk.
- **Fencing.** Each claim carries an attempt number. A Mac that wakes up after
  its lease expired cannot hand in a stale result: the server rejects it.
- **Durable.** Inputs and each finished chunk are written to disk atomically.
  Restart the server and finished work is kept; unfinished chunks are requeued.

## Commands

| | |
|---|---|
| `macflock server` | run the pool (`--addr`, `--data`, `--token`) |
| `macflock join <token>` / `join <url> <token>` | join this Mac (`--daemon`, `--name`) |
| `macflock run` | run the worker in the foreground |
| `macflock pause` / `resume` | stop or restart pulling work |
| `macflock submit embed\|complete -m <model> -i in.jsonl` | `--system`, `--chunk`, `-o`, `--no-watch` |
| `macflock status [job]` | pool overview or job progress |
| `macflock result <job> -o out.jsonl` | download results, in input order |
| `macflock bench -m <model> -n <items>` | measure the pool, `--json` to save |

Input is JSONL: `{"id": 1, "text": "..."}` for embed, `{"id": 1, "prompt": "..."}` for complete.

## Development

```bash
make test       # vet + race-checked tests
make release    # dist/macflock-darwin-{arm64,amd64}
```

`scripts/test-on-mac.sh` runs the whole flow end to end on a real Mac (server,
Bonjour discovery, join, worker, a benchmark if Ollama has an embedding model)
in a throwaway home, and writes `test-run.log`.

## Repository layout

```
cmd/macflock/     the CLI: server, join, run, submit, bench, doctor, ...
internal/store/   the queue: claims, leases, fencing, on-disk results
internal/server/  HTTP API, watchdog, built-in dashboard
internal/executor the worker that runs on each Mac
internal/mac/     macOS probes: idle time, power, heat, memory, Bonjour
FlockBar/         Swift menu bar app (cd FlockBar && swift run -c release)
site/             landing page (Next.js, static export)
```

MIT licensed.
