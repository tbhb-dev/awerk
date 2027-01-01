# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Build vendored code only in the configurations its consumers need."""

load("@rules_go//go:def.bzl", "go_library")

def vendored_library(**kwargs):
    """Keep platform-specific dependencies out of wildcard builds."""
    go_library(tags = ["manual"], **kwargs)
