#!/usr/bin/env bash
set -euo pipefail

###############################################################################
# cli.sh — Bitcoin transaction / block analyzer CLI
#
# Usage:
#   ./cli.sh <fixture.json>                    Single-transaction mode
#   ./cli.sh --block <blk.dat> <rev.dat> <xor.dat>   Block mode
#
# Transaction mode:
#   - Reads the fixture JSON (raw_tx + prevouts)
#   - Parses the transaction and computes all fields
#   - Writes JSON report to out/<txid>.json
#   - Prints JSON report to stdout
#   - Exits 0 on success, 1 on error
#
# Block mode:
#   - Reads blk*.dat, rev*.dat, and xor.dat
#   - Parses all blocks and transactions
#   - Writes JSON report per block to out/<block_hash>.json
#   - Exits 0 on success, 1 on error
###############################################################################

error_json() {
  local code="$1"
  local message="$2"
  printf '{"ok":false,"error":{"code":"%s","message":"%s"}}\n' "$code" "$message"
}

# --- Block mode ---
if [[ "${1:-}" == "--block" ]]; then
  shift
  if [[ $# -lt 3 ]]; then
    error_json "INVALID_ARGS" "Block mode requires: --block <blk.dat> <rev.dat> <xor.dat>"
    echo "Error: Block mode requires 3 file arguments: <blk.dat> <rev.dat> <xor.dat>" >&2
    exit 1
  fi

  BLK_FILE="$1"
  REV_FILE="$2"
  XOR_FILE="$3"

  for f in "$BLK_FILE" "$REV_FILE" "$XOR_FILE"; do
    if [[ ! -f "$f" ]]; then
      error_json "FILE_NOT_FOUND" "File not found: $f"
      echo "Error: File not found: $f" >&2
      exit 1
    fi
  done

  mkdir -p out
  go run ./chain_lens --block "$BLK_FILE" "$REV_FILE" "$XOR_FILE" >/dev/null || exit 1
  exit 0
fi

# --- Transaction mode ---
if [[ $# -lt 1 ]]; then
  error_json "INVALID_ARGS" "Usage: cli.sh <fixture.json> or cli.sh --block <blk> <rev> <xor>"
  echo "Error: No fixture file provided" >&2
  exit 1
fi

FIXTURE="$1"

if [[ ! -f "$FIXTURE" ]]; then
  error_json "FILE_NOT_FOUND" "Fixture file not found: $FIXTURE"
  echo "Error: Fixture file not found: $FIXTURE" >&2
  exit 1
fi

# Create output directory
mkdir -p out

TMP_JSON="out/_stdout.json"
go run ./chain_lens "$FIXTURE" > "$TMP_JSON" || {
  cat "$TMP_JSON" 2>/dev/null || true
  exit 1
}

TXID=$(python3 -c "import json; d=json.load(open('$TMP_JSON','r',encoding='utf-8')); print(d.get('txid',''))")
if [[ -z "$TXID" ]]; then
  cat "$TMP_JSON"
  exit 1
fi

mv "$TMP_JSON" "out/${TXID}.json"
cat "out/${TXID}.json"
exit 0