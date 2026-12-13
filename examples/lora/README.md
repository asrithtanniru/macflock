# The pool writes the training data, a smaller model learns it

`examples/manpages` had the pool (`qwen2.5:1.5b` on every idle Mac) write a
one-line explanation for every macOS command. Here those answers become a
training set for a model three times smaller, `Qwen2.5-0.5B-Instruct`, fine-tuned
with LoRA on one Mac using MLX. Then both versions of the small model answer
commands they never saw, and we measure how close each gets to the pool's answers.

This is the part of training that suits a pool: generating data is thousands of
independent prompts, which the queue spreads across Macs. Training itself runs on
one Mac.

Needs [uv](https://docs.astral.sh/uv/) (`brew install uv`) and Ollama with
`nomic-embed-text` (for scoring). `uv run --with "mlx-lm[train]"` fetches MLX's
training tools into a throwaway environment the first time.

```bash
cd ~/Developer/macflock/examples/lora

# 1. dataset: the pool's answers, 150 commands held out for the test
python3 prepare.py ~/flock-test/cmds

# 2. train (pause this Mac's worker so the two don't fight over memory)
macflock pause
uv run --with "mlx-lm[train]" mlx_lm.lora \
  --model mlx-community/Qwen2.5-0.5B-Instruct-4bit \
  --train --data data --iters 400 --batch-size 4 --num-layers 8 \
  --mask-prompt --adapter-path adapters
macflock resume

# 3. before and after, on the 150 held-out commands
uv run --with "mlx-lm[train]" python evaluate.py
```

`evaluate.py` prints the mean similarity to the pool's answers for the base and
tuned model, how many commands the tuned model got closer on, answer lengths and
a few side-by-side examples, and writes every answer to `eval.jsonl`.

## Two Macs, two experiments

To compare settings, train one on each Mac at the same time, for example
`--num-layers 8` on one and `--num-layers 16` on the other (copy `data/` across
first), then run `evaluate.py --adapter <folder>` for each. Running these as
queue jobs, so idle Macs pick up training runs by themselves, is the next step
for macflock.
