# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Collect source files for the design and documentation packages."""

load("@aspect_rules_js//js:defs.bzl", "js_library")

def site_files():
    """Stage source files in their owning package for the Storybook build."""
    js_library(
        name = "site_files",
        srcs = native.glob(
            ["**/*.tsx", "**/*.ts", "**/*.mdx", "**/*.css", "**/*.md", "**/*.html", "**/*.json", "**/*.svg", "**/*.d2", "**/*.mjs", "**/*.astro"],
            exclude = ["testdata/**", "extension/**", "radix/**", "tokens.css", "tokens.json", "values.mjs", "values.json", "layout.json"],
            allow_empty = True,
        ),
        deps = ["//" + native.package_name() + "/" + sub + ":site_files" for sub in native.subpackages(include = ["**"], allow_empty = True)],
        visibility = ["//design:__subpackages__"],
    )
