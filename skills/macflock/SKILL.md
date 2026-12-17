---
name: macflock
description: Run batch LLM work (hundreds or thousands of prompts or embeddings) on the user's own idle Macs with the macflock CLI, instead of doing it one call at a time or in the cloud. Use when a task means the same small prompt over many items (labelling, classifying, summarising, extracting, rewriting, generating test data, evals) or embedding many texts, and `macflock` is installed.
---

# macflock: send batch work to the user's idle Macs

macflock is a queue over the user's Macs. You hand it a JSONL file of prompts
or texts; every idle Mac in the pool pulls a slice and runs it on a local model
(Ollama or MLX); you get one JSONL file of results back, in input order.
It costs nothing per token and nothing leaves the user's Macs.

## When to use it

Use it when the work is **many small, independent model calls**:

- label, classify or score a list (tickets, reviews, commits, rows of a CSV)
- summarise or extract a field from many files or records
- write doc comments, test cases, translations or rewrites item by item
- generate synthetic or training data, run an eval set
- embed a folder of documents for search

Don't use it for:

- one question, or anything you can answer yourself in a step or two
- work where each step depends on the previous answer (it's a batch queue)
- a model bigger than one Mac can hold (each Mac runs the whole model)
- anything that needs internet access or tools inside the prompt

## 1. Check the pool

```bash
macflock status --json
```

Returns `executors`: one entry per Mac with `info.engines`, `info.models`
(installed Ollama models), `info.free_gb`, `info.state` and `busy`.

- Pick a model that at least one Mac lists in `info.models`. Prefer a 7B model
  (e.g. `qwen2.5-coder:7b`, `qwen2.5:7b`) when the answers must follow an exact
  format; 1–3B models are faster but drift from instructions more often.
- `state` starting with `standing by` means that Mac is following the user's
  rules (on battery, user is active, low memory, too hot). That's expected;
  don't try to change it. If no Mac can work, tell the user why, quoting `state`.
- If the command fails with "hasn't joined a pool yet", macflock isn't set up here:
  tell the user, don't try to set it up yourself.

## 2. Write the input

One JSON object per line, with a unique `id` you can map back:

```jsonl
{"id": "ticket-1042", "prompt": "Classify this support ticket as bug, billing or question. Reply with one word.\n\n<ticket text>"}
```

- `complete` jobs: `{"id", "prompt"}`. Put shared instructions in `--system`
  instead of repeating them in every prompt.
- `embed` jobs: `{"id", "text"}`.
- Ask for a short, exact output format ("one word", "one line", "JSON with keys
  a and b") and cap length with `--max-tokens`.

## 3. Submit and wait

```bash
macflock submit complete -m qwen2.5-coder:7b -i in.jsonl -o out.jsonl \
  --system "Reply with one word: bug, billing or question." \
  --max-tokens 16 --temperature 0 --json
```

```bash
macflock submit embed -m nomic-embed-text -i texts.jsonl -o vectors.jsonl --json
```

With `--json` the command blocks until the job finishes and prints one JSON
object: the job status plus `output`, `results`, `item_errors` and
`subtask_errors`. Large jobs can take minutes; run it with a generous timeout.
For a job you don't want to wait on, add `--no-watch`, keep the `job_id`, and
later run `macflock status <job_id> --json` and
`macflock result <job_id> -o out.jsonl --json`.

Engines: the default is Ollama. `--engine mlx -m mlx-community/<model>` runs on
Apple's MLX on Macs whose `info.engines` include `mlx` (text generation only).

## 4. Read and check the results

Each line of the output file is one of:

```jsonl
{"id": "ticket-1042", "response": "bug"}          // complete
{"id": "doc-7", "embedding": [0.012, -0.08, ...]}  // embed
{"id": "ticket-1043", "error": "..."}              // this item failed
```

Always check the answers before using them:

1. Count `item_errors` and lines with an `error` field.
2. Validate each `response` against the format you asked for (allowed labels,
   parses as JSON, one line, starts with the right word).
3. Put the failed and malformed items in a new JSONL file and submit them again,
   ideally with a larger model or a stricter `--system` prompt. Repeat once or
   twice, then report anything that still fails instead of guessing.
4. Join the results back to your data by `id`.

## Reporting back

Tell the user what ran where, in a sentence: how many items, which model, how
long, which Macs did the work (`by_executor`), and how many needed a retry.
