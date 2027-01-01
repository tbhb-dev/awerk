#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -eu

cd "$(dirname "$0")/.."
tokens=design/packages/tokens
generator=design/toolchain/tokens/launch.mjs
resolver=tokens.resolver.json
node "$generator" radix "$tokens/radix" slate cyan red amber blue teal iris brown grass sky indigo violet
node "$generator" css "$tokens" "$resolver" "$tokens/tokens.css" '{"prefix":"afakt","palette":""}'
node "$generator" values "$tokens" "$resolver" "$tokens/values.json" "$tokens/values.mjs" '{"mode_modifier":"mode"}'
node "$generator" bundle "$tokens" "$resolver" "$tokens/tokens.json" '{}'
mkdir -p "$tokens/extension"
(cd "$tokens" && node editor.mjs)

# Layout of the line overview in the UI package.
JS_BINARY__EXECROOT="$PWD" \
AFAKT_ELK_GRAPH=design/packages/ui/line-overview/routes.ts \
AFAKT_ELK_OUT=design/packages/ui/line-overview/layout.json \
AFAKT_ELK_OPTIONS='{
    "node": { "width": 132, "height": 132 },
    "label": { "char_width": 8.4, "padding": 16, "height": 22 },
    "layout": {
        "elk.algorithm": "layered",
        "elk.direction": "RIGHT",
        "elk.edgeRouting": "ORTHOGONAL",
        "elk.layered.cycleBreaking.strategy": "MODEL_ORDER",
        "elk.layered.considerModelOrder.strategy": "NODES_AND_EDGES",
        "elk.layered.crossingMinimization.forceNodeModelOrder": "true",
        "elk.layered.spacing.nodeNodeBetweenLayers": "8",
        "elk.spacing.edgeNode": "16",
        "elk.layered.spacing.edgeNodeBetweenLayers": "6",
        "elk.layered.spacing.edgeLabel": "6",
        "elk.layered.edgeLabels.sideSelection": "SMART_UP"
    }
}' node design/toolchain/layout/layout.mjs
