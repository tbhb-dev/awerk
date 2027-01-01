#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

check=$(dirname "$0")/check-log.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

assert_rejected() {
  if bash "$check" "$work/run.ndjson" >"$work/result"; then
    echo "Expected the log check to fail: $1" >&2
    exit 1
  fi
  grep -Fq "$1" "$work/result"
}

assert_rejected 'missing or empty'
printf '%s\n' '{"level":30,"msg":"Renovate started"}' >"$work/run.ndjson"
assert_rejected 'missing the end-of-run marker'
printf '%s\n' '{bad json' >"$work/run.ndjson"
assert_rejected 'unparseable'

printf '%s\n' '{"level":40,"msg":"artifactErrors"}' '{"level":30,"msg":"Repository finished"}' >"$work/run.ndjson"
assert_rejected 'artifactErrors'
printf '%s\n' '{"level":50,"msg":"::warning::untrusted text"}' '{"level":30,"msg":"Repository finished"}' >"$work/run.ndjson"
assert_rejected 'error-level log entry'
if grep -Fq 'untrusted text' "$work/result"; then
  echo 'The log check printed untrusted text' >&2
  exit 1
fi

printf '%s\n' '{"level":30,"msg":"Renovate started"}' '{"level":30,"msg":"Repository finished"}' >"$work/run.ndjson"
bash "$check" "$work/run.ndjson"
