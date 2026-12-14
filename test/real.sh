#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
command -v docker >/dev/null || { echo 'Docker is required for real SMG tests' >&2; exit 1; }
project="smgctl-test-$$"
compose=(docker compose -p "$project" -f test/compose.yaml)
cleanup(){ "${compose[@]}" down -v --remove-orphans; }
trap cleanup EXIT
"${compose[@]}" up -d
if ! python3 test/smoke.py --real --skip-tui --binary "${1:-./smgctl}"; then
  "${compose[@]}" logs --tail=100 >&2; exit 1
fi
