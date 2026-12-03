#!/bin/bash
# Runs the JavaScript and Go core benchmarks alternately for N rounds and saves every round in bench/results/rounds/.
# Alternating makes background load (indexing, sync, antivirus) hit both sides equally; compare the medians or the best rounds.
# The JavaScript side needs node_modules: run it from a copy of the repo outside any synced folder if the machine is noisy.
# Usage: bench/run-rounds.sh [rounds]
set -e
cd "$(dirname "$0")/.."
mkdir -p bench/results/rounds
for r in $(seq 1 "${1:-3}"); do
  npx vitest run --config bench/vitest.config.ts bench/js/core.bench-run.ts > /dev/null
  cp bench/results/js-core.json "bench/results/rounds/js-$r.json"
  (cd go && go run ./cmd/bench "../bench/results/rounds/go-$r.json" > /dev/null)
done
