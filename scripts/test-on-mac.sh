#!/bin/bash
# End-to-end test of macflock on this Mac. Takes about a minute.
# Run from anywhere: bash scripts/test-on-mac.sh (builds bin/macflock if needed).
# Uses a throwaway home and port 8123, so your real ~/.macflock is untouched.
# Everything is also written to test-run.log next to this script's folder.
cd "$(dirname "$0")/.." || exit 1
LOG="$PWD/test-run.log"
exec > >(tee "$LOG") 2>&1

MF="$PWD/bin/macflock"
T=$(mktemp -d /tmp/macflock-test.XXXX)
PORT=8123
TOKEN=mactest$RANDOM
PIDS=()
cleanup() { for p in "${PIDS[@]}"; do kill "$p" 2>/dev/null; done; wait 2>/dev/null; }
trap cleanup EXIT
step() { printf '\n=== %s\n' "$*"; }

step "binary"
if [ ! -x "$MF" ]; then make build || { echo "FAIL: could not build (is Go installed?)"; exit 1; }; fi
xattr -d com.apple.quarantine "$MF" 2>/dev/null
chmod +x "$MF"
"$MF" version || { echo "FAIL: binary does not run"; exit 1; }
uname -m; sw_vers -productVersion

step "doctor (what macflock sees on this Mac)"
"$MF" doctor

step "server"
MACFLOCK_HOME=$T/server MACFLOCK_TOKEN=$TOKEN "$MF" server --addr :$PORT --data "$T/server/pool" > "$T/server.log" 2>&1 &
PIDS+=($!)
sleep 2
cat "$T/server.log"
curl -s "http://127.0.0.1:$PORT/healthz" && echo "  <- healthz"

step "join by discovery (Bonjour, no URL)"
MACFLOCK_HOME=$T/discover "$MF" join "$TOKEN" --name discovery-test || echo "(discovery did not find the pool)"

step "join by address"
MACFLOCK_HOME=$T/mac "$MF" join "http://127.0.0.1:$PORT" "$TOKEN" --name this-mac

step "wrong token is rejected"
MACFLOCK_HOME=$T/bad "$MF" join "http://127.0.0.1:$PORT" wrong-token && echo "FAIL: bad token accepted" || echo "ok: rejected"

step "worker (gate opened for the test, since you are at the keyboard)"
python3 - "$T/mac/config.json" <<'EOF'
import json, sys
p = sys.argv[1]; c = json.load(open(p))
c["gate"] = {"idle_min_s": 0, "require_ac": False, "battery_floor": 0, "min_free_gb": 0}
json.dump(c, open(p, "w"))
EOF
MACFLOCK_HOME=$T/mac "$MF" doctor | grep -E "gate|pool"
MACFLOCK_HOME=$T/mac "$MF" run > "$T/worker.log" 2>&1 &
PIDS+=($!)
sleep 2
MACFLOCK_HOME=$T/mac "$MF" status
echo "state.json for FlockBar:"; cat "$T/mac/state.json"; echo

step "benchmark (real Ollama)"
MODEL=$(curl -s localhost:11434/api/tags | python3 -c "
import json, sys
try:
    names = [m['name'] for m in json.load(sys.stdin).get('models', [])]
except Exception:
    names = []
emb = [n for n in names if 'embed' in n or 'minilm' in n or 'bge' in n]
print(emb[0] if emb else '')" 2>/dev/null)
if [ -z "$MODEL" ]; then
  echo "SKIPPED: no embedding model in Ollama. Run: ollama pull nomic-embed-text"
else
  echo "model: $MODEL"
  MACFLOCK_HOME=$T/mac "$MF" bench -m "$MODEL" -n 1000 --json "$PWD/bench-result.json"
  JOB=$(ls "$T/server/pool/jobs" | head -1)
  MACFLOCK_HOME=$T/mac "$MF" result "$JOB" -o "$T/out.jsonl"
  python3 -c "
import json
rows = [json.loads(l) for l in open('$T/out.jsonl')]
dims = len(rows[0]['embedding']) if rows else 0
print('results:', len(rows), '| in order:', [r['id'] for r in rows] == list(range(len(rows))), '| embedding dims:', dims)"
fi

step "pause / resume"
MACFLOCK_HOME=$T/mac "$MF" pause; sleep 11
MACFLOCK_HOME=$T/mac "$MF" status | head -3
MACFLOCK_HOME=$T/mac "$MF" resume

step "logs"
echo "--- server"; tail -15 "$T/server.log"
echo "--- worker"; tail -15 "$T/worker.log"
echo; echo "DONE. Log saved to $LOG"
