#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

log=$1
if [[ ! -s $log ]]; then
  echo '::error::Renovate log is missing or empty'
  exit 1
fi

if ! report=$(jq -s '
  ["Error updating branch", "artifactErrors", "Failed to update MODULE.bazel.lock"] as $errors
  | if length == 0 or any(.[]; type != "object" or (.level | type) != "number" or (.msg | type) != "string")
    then error("Invalid log records") else . end
  | {
      completed: any(.[]; .msg == "Repository finished"),
      entries: length,
      failures: [.[] | select(.level >= 50 or (.msg as $msg | $errors | index($msg)))
        | if .level >= 50 then "error-level log entry" else .msg end]
    }
  ' "$log" 2>/dev/null); then
  echo '::error::Renovate log is unparseable'
  exit 1
fi

jq -r '.failures[] | "::error::Renovate: \(.)"' <<< "$report"
if ! jq -e .completed <<< "$report" >/dev/null; then
  echo '::error::Renovate log is missing the end-of-run marker'
  exit 1
fi
jq -e '.failures | length == 0' <<< "$report" >/dev/null
jq -r '"Renovate log check: \(.entries) entries, \(.failures | length) failures"' <<< "$report"
