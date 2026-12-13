#!/usr/bin/env python3
"""Before and after: the small model, alone and with its LoRA adapter, on
commands it never saw in training. Scored by how close each answer is in
meaning to the pool's answer (cosine similarity of nomic-embed-text
embeddings, from this Mac's Ollama).

    uv run --with "mlx-lm[train]" python evaluate.py --model mlx-community/Qwen2.5-0.5B-Instruct-4bit

Writes eval.jsonl (every answer) and prints the summary and a few examples.
"""
import argparse
import json
import math
import re
import time
import urllib.request
from pathlib import Path

from mlx_lm import generate, load


def answers(model_id, adapter, rows, max_tokens):
    model, tok = load(model_id, adapter_path=adapter)
    out, start, tokens = [], time.time(), 0
    for r in rows:
        msgs = [r["messages"][0]]
        prompt = tok.apply_chat_template(msgs, add_generation_prompt=True, tokenize=False)
        text = generate(model, tok, prompt=prompt, max_tokens=max_tokens, verbose=False)
        out.append(" ".join(text.split()))
        tokens += len(tok.encode(text))
    secs = time.time() - start
    return out, secs, tokens / max(secs, 1e-9)


def name_of(row):
    m = re.search(r"command `([^`]+)`", row["messages"][0]["content"])
    return m.group(1) if m else "?"


def embed(texts, model="nomic-embed-text", url="http://127.0.0.1:11434/api/embed"):
    req = urllib.request.Request(url, data=json.dumps({"model": model, "input": texts}).encode(),
                                 headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=300) as r:
        return json.load(r)["embeddings"]


def cosine(a, b):
    dot = sum(x * y for x, y in zip(a, b))
    return dot / (math.sqrt(sum(x * x for x in a)) * math.sqrt(sum(y * y for y in b)) + 1e-12)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", default="mlx-community/Qwen2.5-0.5B-Instruct-4bit")
    ap.add_argument("--adapter", default="adapters")
    ap.add_argument("--data", default="data")
    ap.add_argument("-n", type=int, default=150, help="test commands to use")
    ap.add_argument("--max-tokens", type=int, default=60)
    args = ap.parse_args()

    rows = [json.loads(l) for l in open(Path(args.data) / "test.jsonl")][: args.n]
    teacher = [r["messages"][1]["content"] for r in rows]

    print(f"  {len(rows)} held-out commands · {args.model}")
    base, base_s, base_tps = answers(args.model, None, rows, args.max_tokens)
    print(f"  base   done in {base_s:.0f}s ({base_tps:.0f} tok/s)")
    tuned, tuned_s, tuned_tps = answers(args.model, args.adapter, rows, args.max_tokens)
    print(f"  tuned  done in {tuned_s:.0f}s ({tuned_tps:.0f} tok/s)")

    e_t, e_b, e_f = embed(teacher), embed(base), embed(tuned)
    sb = [cosine(t, b) for t, b in zip(e_t, e_b)]
    sf = [cosine(t, f) for t, f in zip(e_t, e_f)]
    wins = sum(f > b for b, f in zip(sb, sf))

    with open("eval.jsonl", "w") as f:
        for r, t, b, u, x, y in zip(rows, teacher, base, tuned, sb, sf):
            f.write(json.dumps({"name": name_of(r), "teacher": t, "base": b, "tuned": u,
                                "base_sim": round(x, 4), "tuned_sim": round(y, 4)}) + "\n")

    mean = lambda v: sum(v) / len(v)
    words = lambda v: mean([len(s.split()) for s in v])
    print()
    print("                         base 0.5B   tuned 0.5B   pool answers (1.5B)")
    print(f"  similarity to pool     {mean(sb):9.3f}   {mean(sf):10.3f}")
    print(f"  words per answer       {words(base):9.1f}   {words(tuned):10.1f}   {words(teacher):10.1f}")
    print(f"  tuned closer on        {wins}/{len(rows)} commands")
    print()
    for r, t, b, u in list(zip(rows, teacher, base, tuned))[:5]:
        print(f"  {name_of(r)}")
        print(f"    pool : {t}")
        print(f"    base : {b[:160]}")
        print(f"    tuned: {u}")
        print()
    print("  every answer: eval.jsonl")


if __name__ == "__main__":
    main()
