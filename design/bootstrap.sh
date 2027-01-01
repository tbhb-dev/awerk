#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -eu

cd "$(dirname "$0")/.."
sh design/generate.sh
pnpm install --frozen-lockfile
