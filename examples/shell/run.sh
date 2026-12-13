#!/bin/bash
# The whole terminal assistant experiment, start to finish:
#   1. prompts from the man pages
#   2. the pool (qwen2.5-coder:7b on every idle Mac) writes task -> command pairs
#   3. keep the pairs whose commands are valid
#   4. LoRA fine-tune of a 0.5B model on this Mac (MLX)
#   5. before/after on tasks it never saw
#
#   examples/shell/run.sh                  # every command (about 1,100)
#   LIMIT=300 examples/shell/run.sh        # a quicker run
#
# Every Mac in the pool needs:  ollama pull qwen2.5-coder:7b
set -u
cd "$(dirname "$0")" || exit 1
CORPUS="${CORPUS:-$HOME/flock-test/cmds/corpus.json}"
TEACHER="${TEACHER:-qwen2.5-coder:7b}"
STUDENT="${STUDENT:-mlx-community/Qwen2.5-0.5B-Instruct-4bit}"
MF="$(command -v macflock || echo ../../bin/macflock)"
mkdir -p work
LOG="work/run-$(date +%Y%m%d-%H%M).log"
caffeinate -dimsu -w $$ &
exec > >(tee -a "$LOG") 2>&1

say() { printf '\n%s  %s\n' "$(date +%H:%M:%S)" "$*"; }

say "1/5 prompts"
python3 make_prompts.py "$CORPUS" --out work/prompts.jsonl ${LIMIT:+--limit "$LIMIT"} || exit 1

say "2/5 the pool writes training data with $TEACHER"
ollama pull "$TEACHER" >/dev/null || exit 1
t0=$SECONDS
"$MF" submit complete -m "$TEACHER" -i work/prompts.jsonl --max-tokens 300 --temperature 0.3 -o work/pairs.jsonl || exit 1
echo "  generation took $(((SECONDS - t0) / 60))m$(((SECONDS - t0) % 60))s"

say "3/5 dataset"
python3 build_dataset.py "$CORPUS" work/pairs.jsonl --out data || exit 1

say "4/5 LoRA fine-tune of $STUDENT (this Mac's worker paused meanwhile)"
"$MF" pause >/dev/null
sleep 20
t0=$SECONDS
TRAIN=(uv run --with "mlx-lm[train]" mlx_lm.lora --model "$STUDENT" --train --data data
  --num-layers 16 --mask-prompt --adapter-path adapters)
if ! "${TRAIN[@]}" --iters 800 --batch-size 8 --learning-rate 1e-4; then
  say "retrying with smaller settings"
  "${TRAIN[@]}" --iters 800 --batch-size 4 --grad-checkpoint
fi
echo "  training took $(((SECONDS - t0) / 60))m$(((SECONDS - t0) % 60))s"
"$MF" resume >/dev/null

say "5/5 before and after"
uv run --with "mlx-lm[train]" python evaluate.py --model "$STUDENT"

say "done. Try it:"
echo "  cd $(pwd) && uv run --with \"mlx-lm[train]\" python ask.py \"find files bigger than 1 GB in Downloads\""
echo "  log: $(pwd)/$LOG"
