# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Generate the Go catalog of documented fault modes."""

def _fault_catalog_impl(ctx):
    args = ctx.actions.args()
    args.add("gen-faults")
    args.add("-out", ctx.outputs.out)
    args.add_all(ctx.files.pages)

    ctx.actions.run(
        executable = ctx.executable._awerk_dev,
        arguments = [args],
        inputs = ctx.files.pages,
        outputs = [ctx.outputs.out],
        mnemonic = "FaultCatalog",
    )

fault_catalog = rule(
    implementation = _fault_catalog_impl,
    attrs = {
        "out": attr.output(mandatory = True),
        "pages": attr.label_list(allow_files = True, mandatory = True),
        "_awerk_dev": attr.label(
            default = Label("//cmd/awerk-dev"),
            executable = True,
            cfg = "exec",
        ),
    },
)
