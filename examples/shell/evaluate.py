#!/usr/bin/env python3
"""Step 4: before and after, on tasks the model never saw in training.

Compares the small model alone, the small model with its LoRA adapter, and a
3x bigger model alone, on four questions a Terminal user cares about:

  ready to paste   the reply is just one command that zsh accepts
  right tool       it uses the same command the reference answer uses
  exact            it matches the reference command exactly
  speed            tokens per second on this Mac

    uv run --with "mlx-lm[train]" python evaluate.py
"""
import argparse
import json
import re
import subprocess
import time
from pathlib import Path

from mlx_lm import generate, load


def zsh_ok(cmd):
    try:
        return subprocess.run(["zsh", "-n", "-c", cmd], capture_output=True, timeout=5).returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


def first_tool(cmd):
    words = [w for w in re.split(r"\s+", cmd.strip()) if w]
    while words and (words[0] == "sudo" or "=" in words[0]):
        words = words[1:]
    return words[0] if words else ""


def extract(reply):
    """The command a person would copy out of the reply."""
    m = re.search(r"```(?:\w+)?\s*\n?(.*?)```", reply, re.S)
    text = m.group(1) if m else reply
    for line in text.splitlines():
        line = line.strip().strip("`").lstrip("$ ").strip()
        if line:
            return line
    return ""


def run(model_id, adapter, rows, max_tokens):
    model, tok = load(model_id, adapter_path=adapter)
    replies, tokens, t0 = [], 0, time.time()
    for r in rows:
        prompt = tok.apply_chat_template(r["messages"][:2], add_generation_prompt=True, tokenize=False)
        text = generate(model, tok, prompt=prompt, max_tokens=max_tokens, verbose=False).strip()
        tokens += len(tok.encode(text))
        replies.append(text)
    return replies, tokens / max(time.time() - t0, 1e-9)


def score(replies, refs):
    ready = right = exact = 0
    for reply, ref in zip(replies, refs):
        cmd = extract(reply)
        one_line = "\n" not in reply.strip() and "```" not in reply
        ready += one_line and zsh_ok(reply.strip())
        right += first_tool(cmd) == first_tool(ref)
        exact += " ".join(cmd.split()) == " ".join(ref.split())
    n = len(refs)
    return ready / n, right / n, exact / n


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", default="mlx-community/Qwen2.5-0.5B-Instruct-4bit")
    ap.add_argument("--bigger", default="mlx-community/Qwen2.5-1.5B-Instruct-4bit", help="'' to skip")
    ap.add_argument("--adapter", default="adapters")
    ap.add_argument("--data", default="data")
    ap.add_argument("-n", type=int, default=250)
    ap.add_argument("--max-tokens", type=int, default=80)
    args = ap.parse_args()

    rows = [json.loads(l) for l in open(Path(args.data) / "test.jsonl")][: args.n]
    refs = [r["messages"][2]["content"] for r in rows]
    runs = [("small", args.model, None), ("small + LoRA", args.model, args.adapter)]
    if args.bigger:
        runs.append(("3x bigger", args.bigger, None))

    results = {}
    for label, model_id, adapter in runs:
        replies, tps = run(model_id, adapter, rows, args.max_tokens)
        results[label] = (replies, tps, score(replies, refs))
        print(f"  {label:<13} done ({tps:.0f} tok/s)")

    with open("eval.jsonl", "w") as f:
        for i, r in enumerate(rows):
            f.write(json.dumps({"task": r["messages"][1]["content"], "reference": refs[i],
                                **{label: results[label][0][i] for label in results}}) + "\n")

    print(f"\n  {len(rows)} tasks it never saw · small = {args.model.split('/')[-1]}\n")
    print("  " + " " * 18 + "".join(f"{label:>15}" for label in results))
    for i, metric in enumerate(["ready to paste", "right tool", "exact command"]):
        print(f"  {metric:<18}" + "".join(f"{results[l][2][i]:>14.0%} " for l in results))
    print(f"  {'tokens/s':<18}" + "".join(f"{results[l][1]:>14.0f} " for l in results))
    print()
    for i in range(min(6, len(rows))):
        print(f"  task : {rows[i]['messages'][1]['content']}")
        print(f"  pool : {refs[i]}")
        for label in results:
            reply = results[label][0][i].replace("\n", " ⏎ ")
            print(f"  {label:<13}: {reply[:150]}")
        print()
    print("  every reply: eval.jsonl")


if __name__ == "__main__":
    main()
