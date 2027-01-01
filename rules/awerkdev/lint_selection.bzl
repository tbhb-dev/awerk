# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Read the package selection reported by awerk-dev lint-packages."""

def _lint_selection(ctx):
    value = ctx.getenv("AWERK_LINT_PACKAGES", "")
    packages = value.removeprefix("only:").split(",") if value.startswith("only:") else ["*"]
    ctx.file("BUILD.bazel", "")
    ctx.file("packages.bzl", "LINT_PACKAGES = {}\n".format(repr(packages)))

lint_selection = repository_rule(implementation = _lint_selection)
