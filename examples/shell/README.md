# A Terminal assistant the pool teaches

Describe what you want, get the macOS command:

```
$ python ask.py "find files bigger than 1 GB in Downloads"
find ~/Downloads -size +1G
```

1. **The pool writes the training data.** For each command on this Mac (from the
   man pages, see `examples/manpages`), `qwen2.5-coder:7b` writes a few realistic
   tasks with the exact one-line command. That's about 1,100 prompts, spread
   across every idle Mac.
2. **Only valid pairs are kept:** the command uses the right tool, fits on one
   line, and zsh accepts its syntax.
3. **A 0.5B model is fine-tuned with LoRA** on one Mac, with MLX.
4. **Before and after**, on tasks it never saw: the small model alone, with its
   fine-tune, and a 3x bigger model alone. Is the reply just a command you can
   paste? Does it use the right tool? Is it the reference command?

```bash
# every Mac in the pool:
ollama pull qwen2.5-coder:7b

# on one Mac, from the repo:
examples/shell/run.sh               # all ~1,100 commands
LIMIT=300 examples/shell/run.sh     # a quicker run
```

Needs [uv](https://docs.astral.sh/uv/) for MLX's training tools, and
`~/flock-test/cmds/corpus.json` from `examples/manpages` (or set `CORPUS=`).
Everything is logged to `work/`.

`ask.py` only prints the command and copies it to the clipboard. It never runs
anything: a small model can be confidently wrong, so read before you paste.
