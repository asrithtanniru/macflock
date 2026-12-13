#!/usr/bin/env python3
"""Step 2: turn the pool's answers into a clean training set.

Keeps a task/command pair only if the command uses the tool it was written
for, fits on one line, and zsh accepts its syntax. Splits by task:

    python3 build_dataset.py ~/flock-test/cmds/corpus.json work/pairs.jsonl   # -> data/

Standard library only (plus zsh, which every Mac has).
"""
import argparse
import json
import random
import re
import subprocess
from pathlib import Path

SYSTEM = "You are a macOS Terminal assistant. Reply with only the command, on one line, with no explanation."


def parse_pairs(text):
    """The model was asked for a JSON array; be forgiving about what's around it."""
    text = re.sub(r"```(?:json)?", "", text or "")
    start, end = text.find("["), text.rfind("]")
    if start != -1 and end > start:
        try:
            v = json.loads(text[start : end + 1])
            if isinstance(v, list):
                return [x for x in v if isinstance(x, dict)]
        except json.JSONDecodeError:
            pass
    out = []
    for m in re.finditer(r"\{[^{}]*\}", text):
        try:
            out.append(json.loads(m.group(0)))
        except json.JSONDecodeError:
            pass
    return out


def zsh_ok(cmd):
    try:
        return subprocess.run(["zsh", "-n", "-c", cmd], capture_output=True, timeout=5).returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("corpus")
    ap.add_argument("pairs", help="the pool's results (macflock submit ... -o pairs.jsonl)")
    ap.add_argument("--out", default="data")
    ap.add_argument("--test", type=int, default=250)
    ap.add_argument("--valid", type=int, default=150)
    ap.add_argument("--seed", type=int, default=7)
    args = ap.parse_args()

    names = {str(d["id"]): d["name"] for d in json.load(open(Path(args.corpus).expanduser()))}
    seen, rows, dropped = set(), [], {"no json": 0, "wrong tool": 0, "multi-line": 0, "syntax": 0, "duplicate": 0}
    for line in open(args.pairs):
        r = json.loads(line)
        name = names.get(str(r.get("id")))
        pairs = parse_pairs(r.get("response", ""))
        if not pairs:
            dropped["no json"] += 1
            continue
        for p in pairs:
            task = " ".join(str(p.get("task", "")).split())
            cmd = str(p.get("command", "")).strip().strip("`").strip()
            if not task or not cmd or len(task) > 200 or len(cmd) > 200:
                continue
            if "\n" in cmd:
                dropped["multi-line"] += 1
                continue
            if not re.search(r"(^|[\s|;&(])(sudo\s+)?" + re.escape(name) + r"(\s|$)", cmd):
                dropped["wrong tool"] += 1
                continue
            if task.lower() in seen:
                dropped["duplicate"] += 1
                continue
            if not zsh_ok(cmd):
                dropped["syntax"] += 1
                continue
            seen.add(task.lower())
            rows.append({"tool": name, "task": task, "command": cmd})

    random.Random(args.seed).shuffle(rows)
    test, valid, train = rows[: args.test], rows[args.test : args.test + args.valid], rows[args.test + args.valid :]
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    for split, part in (("train", train), ("valid", valid), ("test", test)):
        with open(out / f"{split}.jsonl", "w") as f:
            for r in part:
                f.write(json.dumps({"messages": [
                    {"role": "system", "content": SYSTEM},
                    {"role": "user", "content": r["task"]},
                    {"role": "assistant", "content": r["command"]},
                ]}) + "\n")
    tools = len({r["tool"] for r in rows})
    print(f"{len(rows)} pairs for {tools} commands: {len(train)} train · {len(valid)} valid · {len(test)} test -> {out}/")
    print("dropped: " + ", ".join(f"{k} {v}" for k, v in dropped.items()))


if __name__ == "__main__":
    main()
