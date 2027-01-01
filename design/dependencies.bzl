# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Read the three unpublished design packages from afakt's pinned Git archive."""

def _design_sources(ctx):
    ctx.download_and_extract(
        url = ctx.attr.url,
        integrity = ctx.attr.integrity,
        stripPrefix = ctx.attr.strip_prefix,
    )
    packages = {}
    for manifest in ctx.attr.manifests:
        name = manifest.package.split("/")[-1]
        if ctx.read(manifest) != ctx.read(name + "/package.json"):
            fail("Update {} to match afakt's package.json and refresh pnpm-lock.yaml".format(manifest))

        # Expose only sources. Upstream BUILD files belong to afakt's workspace.
        files = []
        pending = [ctx.path(name)]
        for _ in range(10000):
            if not pending:
                break
            for path in pending.pop().readdir():
                if path.is_dir:
                    pending.append(path)
                elif path.basename == "BUILD.bazel":
                    ctx.delete(path)
                elif path.basename != "package.json":
                    files.append(str(path).removeprefix(str(ctx.path(name)) + "/"))
        if pending:
            fail("Too many design package directories")
        packages[name] = sorted(files)
    ctx.file("BUILD.bazel", 'exports_files(glob(["tokens/**", "ui/**", "fixtures/**"]))\n')
    ctx.file("sources.bzl", "SOURCES = " + repr(packages))

design_sources = repository_rule(
    implementation = _design_sources,
    attrs = {
        "url": attr.string(mandatory = True),
        "integrity": attr.string(mandatory = True),
        "strip_prefix": attr.string(mandatory = True),
        "manifests": attr.label_list(mandatory = True),
    },
)
