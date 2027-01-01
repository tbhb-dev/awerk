#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

selection=all
if [[ -n ${1:-} ]]; then
  selection=$(bazel run --config=ci //cmd/awerk-dev -- lint-packages "$1")
fi

exec bazel test --config=ci --repo_env=AWERK_LINT_PACKAGES="$selection" //:golangci_lint_test
