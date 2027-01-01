#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Select the affected graph only for changes confined to tracked Bazel inputs.
# The CI job still runs full checks whenever selection is unavailable.
set -euo pipefail

result() {
  printf 'affected=%s\n' "$1" >>"${GITHUB_OUTPUT:?}"
  exit 0
}

case ${GITHUB_EVENT_NAME:-} in
  pull_request | merge_group) ;;
  *) result false ;;
esac

head=$(git rev-parse --verify HEAD 2>/dev/null) || result false
[[ $head == "${HEAD_SHA:-}" ]] || result false
base=$(git rev-parse --verify --end-of-options "${BASE_SHA:-}^{commit}" 2>/dev/null) || result false
work=$(mktemp "${RUNNER_TEMP:?}/choose-jobs.XXXXXXXX")
trap 'rm -f "$work"' EXIT

git diff --no-ext-diff --no-renames --name-only -z "$base" "$head" -- >"$work" || result false
[[ -s $work ]] || result false
while IFS= read -r -d '' file; do
  case $file in
    */MODULE.bazel* | */REPO.bazel | */.bazelrc* | */.bazelversion | */go.mod | */go.sum | \
      */package.json | */pnpm-lock.yaml | */pnpm-workspace.yaml) result false ;;
    api/* | cmd/* | docs/* | internal/* | sdk/* | test/* | web/*) ;;
    *) result false ;;
  esac
done <"$work"
result true
