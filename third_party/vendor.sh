#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

cd "$(dirname "$0")/.."
go mod vendor
# Apply this repository's instructions and use the generated Go protobufs.
find vendor -type f \( -name AGENTS.md -o -name CLAUDE.md -o -name BUILD -o -name BUILD.bazel \) -delete
printf '%s\n' '# gazelle:proto disable_global' '# gazelle:map_kind go_library vendored_library //:vendor.bzl' 'exports_files(["modules.txt"])' >vendor/BUILD.bazel
echo 'package(default_testonly = True)' >vendor/pgregory.net/rapid/BUILD.bazel
"${1:-bazel}" run @gazelle//cmd/gazelle -- -external=vendored vendor
"${1:-bazel}" run //:gazelle_go
