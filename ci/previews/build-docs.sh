#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

sha=${1:?expected the build commit SHA}
out=${2:?expected the artifact directory}
[[ $sha =~ ^[0-9a-f]{40}$ ]] || { echo 'invalid build commit SHA' >&2; exit 1; }

bazel build --config=ci --remote_download_outputs=toplevel //docs:dist
root=$(bazel info --config=ci execution_root)
built=$(bazel cquery --config=ci --output=files //docs:dist)
[[ -f $root/$built/index.html ]] || { echo '//docs:dist has no index.html' >&2; exit 1; }
cp -RL "$root/$built" "$out"
chmod -R u+w "$out"
printf '%s\n' "$sha" >"$out/_sha"
