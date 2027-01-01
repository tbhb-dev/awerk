#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

version=${1:?usage: build.sh VERSION OUT [PLATFORM ...]}
out=${2:?usage: build.sh VERSION OUT [PLATFORM ...]}
shift 2

system=$(uname -s)
arch=$(uname -m)
case "$system:$arch" in
  Linux:x86_64) native=linux_amd64 ;;
  Linux:aarch64|Linux:arm64) native=linux_arm64 ;;
  Darwin:arm64) native=darwin_arm64 ;;
  MINGW*:aarch64|MSYS*:aarch64|MINGW*:arm64|MSYS*:arm64) native=windows_arm64 ;;
  MINGW*:x86_64|MSYS*:x86_64) native=windows_amd64 ;;
  *) native= ;;
esac
if (($# == 0)); then
  set -- "${native:?supply an explicit target platform}"
fi

programs=(awerk awerk-server awerk-worker awerkup)
targets=()
for program in "${programs[@]}"; do
  targets+=("//cmd/$program:$program")
done

for platform; do
  suffix=
  case "$platform" in
    linux_amd64|linux_arm64|darwin_arm64) ;;
    windows_amd64|windows_arm64) suffix=.exe ;;
    *) echo "Unknown release platform: $platform" >&2; exit 1 ;;
  esac
  bazel build --config=ci --remote_download_outputs=toplevel --stamp \
    --embed_label="$version" --platforms="@rules_go//go/toolchain:$platform" "${targets[@]}"
  for program in "${programs[@]}"; do
    mkdir -p "$out/$program"
    file="$out/$program/$program-$platform$suffix"
    install -m 755 ".bazel-bin/cmd/$program/${program}_/$program$suffix" "$file"
    if [[ $platform == "$native" ]]; then
      actual=$("$file" --version)
      if [[ $actual != "$version" ]]; then
        printf '%s reports %s, expected %s\n' "$file" "$actual" "$version" >&2
        exit 1
      fi
    fi
  done
done

bazel build --config=ci //cmd/awerk-release //cmd/awerk-dev
