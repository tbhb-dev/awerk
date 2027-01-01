#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -eu

cd "$(dirname "$0")/.."
pnpm install --frozen-lockfile
sh design/generate.sh
