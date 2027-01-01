#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

script=$PWD/ci/select/choose-jobs.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export RUNNER_TEMP=$work GITHUB_OUTPUT=$work/output GITHUB_EVENT_NAME=pull_request

git init -q "$work/source"
cd "$work/source"
git config user.name Fixture
git config user.email fixture@example.invalid
git config commit.gpgsign false
mkdir internal
printf 'initial\n' >internal/first.go
git add .
git commit -qm base
BASE_SHA=$(git rev-parse HEAD)
export BASE_SHA

check() {
  : >"$GITHUB_OUTPUT"
  bash "$script"
  [[ $(<"$GITHUB_OUTPUT") == "affected=$1" ]]
}

HEAD_SHA=$BASE_SHA
export HEAD_SHA
check false

printf 'changed\n' >internal/first.go
git commit -qam change
HEAD_SHA=$(git rev-parse HEAD)
check true
GITHUB_EVENT_NAME=merge_group check true
GITHUB_EVENT_NAME=push check false
BASE_SHA=unknown check false
HEAD_SHA=$BASE_SHA check false

printf 'unknown\n' >unknown.file
git add .
git commit -qm unknown
HEAD_SHA=$(git rev-parse HEAD)
check false

git reset --quiet --hard HEAD^
mkdir -p internal/config
printf 'module resolution\n' >internal/config/MODULE.bazel
git add .
git commit -qm module
HEAD_SHA=$(git rev-parse HEAD)
check false
