#!/usr/bin/env python3
"""Step 5: use it. Describe what you want; get the command, copied to the
clipboard. It never runs anything: read it, then paste.

    uv run --with "mlx-lm[train]" python ask.py "find files bigger than 1 GB in Downloads"
"""
import argparse
import subprocess
import sys

from mlx_lm import generate, load

SYSTEM = "You are a macOS Terminal assistant. Reply with only the command, on one line, with no explanation."


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("task", nargs="+")
    ap.add_argument("--model", default="mlx-community/Qwen2.5-0.5B-Instruct-4bit")
    ap.add_argument("--adapter", default="adapters", help="'' for the model without its fine-tune")
    args = ap.parse_args()

    model, tok = load(args.model, adapter_path=args.adapter or None)
    msgs = [{"role": "system", "content": SYSTEM}, {"role": "user", "content": " ".join(args.task)}]
    prompt = tok.apply_chat_template(msgs, add_generation_prompt=True, tokenize=False)
    cmd = generate(model, tok, prompt=prompt, max_tokens=80, verbose=False).strip()
    print(cmd)
    if sys.platform == "darwin":
        subprocess.run(["pbcopy"], input=cmd.encode())
        print("(copied)", file=sys.stderr)


if __name__ == "__main__":
    main()
