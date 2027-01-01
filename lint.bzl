# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""The Go lint test for awerk."""

load("@afakt_rules_go//:defs.bzl", "golangci_lint_test_factory")

golangci_lint_test = golangci_lint_test_factory(
    config = Label("//:.golangci.yml"),
    go_mod = Label("//:go.mod"),
)
