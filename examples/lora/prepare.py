#!/usr/bin/env python3
"""Turn the pool's man page cheat sheet into a LoRA training set.

The pool (qwen2.5:1.5b on every idle Mac) wrote a one-line answer for each
man page. Those answers become the targets a smaller model learns from:

    python3 prepare.py ~/flock-test/cmds          # -> data/{train,valid,test}.jsonl

Needs: prompts.jsonl and summaries.json from examples/manpages.
Standard library only.
"""
import argparse
import json
import random
from pathlib import Path


def read_jsonl(path):
    with open(path) as f:
        return [json.loads(line) for line in f if line.strip()]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("src", help="folder with prompts.jsonl and summaries.json")
    ap.add_argument("--out", default="data")
    ap.add_argument("--test", type=int, default=150, help="commands held out for the before/after test")
    ap.add_argument("--valid", type=int, default=100)
    ap.add_argument("--seed", type=int, default=7)
    args = ap.parse_args()

    src = Path(args.src).expanduser()
    prompts = {str(p["id"]): p["prompt"] for p in read_jsonl(src / "prompts.jsonl")}
    answers = {}
    for r in read_jsonl(src / "summaries.json"):
        text = " ".join((r.get("response") or "").split())
        if 20 <= len(text) <= 400:  # skip empty, failed and runaway answers
            answers[str(r["id"])] = text

    ids = sorted(set(prompts) & set(answers), key=int)
    random.Random(args.seed).shuffle(ids)
    test, valid, train = ids[: args.test], ids[args.test : args.test + args.valid], ids[args.test + args.valid :]

    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    for split, part in (("train", train), ("valid", valid), ("test", test)):
        with open(out / f"{split}.jsonl", "w") as f:
            for i in part:
                f.write(json.dumps({"messages": [
                    {"role": "user", "content": prompts[i]},
                    {"role": "assistant", "content": answers[i]},
                ]}) + "\n")
    skipped = len(set(prompts)) - len(ids)
    print(f"{len(train)} train · {len(valid)} valid · {len(test)} test  ->  {out}/  ({skipped} skipped)")


if __name__ == "__main__":
    main()
