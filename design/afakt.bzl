# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Stage Git sources beside the files Bazel generates for each npm package."""

load("@afakt_design//:sources.bzl", "SOURCES")
load("@bazel_lib//lib:copy_file.bzl", "copy_file")

def stage_sources(name):
    """Keep the original file paths for relative imports and asset generation."""
    for path in SOURCES[name]:
        copy_file(
            name = "stage_" + path,
            src = "@afakt_design//:" + name + "/" + path,
            out = path,
        )
    native.filegroup(
        name = "sources",
        srcs = SOURCES[name],
        visibility = ["//design:__subpackages__"],
    )
