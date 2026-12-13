#!/usr/bin/env python3
"""Step 1: one prompt per command for the pool's teacher model.

For every man page in corpus.json (from examples/manpages), ask a strong
model for a few realistic Terminal tasks that command solves, each with the
exact one-line command. The pool runs these prompts across the idle Macs.

    python3 make_prompts.py ~/flock-test/cmds/corpus.json      # -> work/prompts.jsonl
"""
import argparse
import json
from pathlib import Path

PROMPT = """Here is part of the manual for the macOS command `{name}`:

{text}

Write up to 3 different, realistic things a person might want to do in the macOS Terminal where `{name}` is the right tool. For each, give the exact one-line zsh command.

Rules:
- use only flags that appear in the manual above
- use realistic example paths and names (~/Downloads, report.pdf, example.com)
- one line per command, no comments, no explanations
- if `{name}` is an internal service or library that people don't run by hand, answer []

Answer with JSON only, in this shape:
[{{"task": "what the person wants, in plain words", "command": "the command"}}]"""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("corpus", help="corpus.json from examples/manpages")
    ap.add_argument("--out", default="work/prompts.jsonl")
    ap.add_argument("--limit", type=int, default=0, help="only the first N commands (0: all)")
    args = ap.parse_args()

    docs = json.load(open(Path(args.corpus).expanduser()))
    # Commands people type are lowercase; CamelCase names are apps and services.
    docs = [d for d in docs if d["name"] == d["name"].lower()]
    if args.limit:
        docs = docs[: args.limit]
    Path(args.out).parent.mkdir(parents=True, exist_ok=True)
    with open(args.out, "w") as f:
        for d in docs:
            f.write(json.dumps({"id": d["id"], "prompt": PROMPT.format(name=d["name"], text=d["text"][:1400])}) + "\n")
    print(f"{len(docs)} commands -> {args.out}")


if __name__ == "__main__":
    main()
