# Third-party build inputs

Run `go get` and `go mod tidy` from the repository root to update Go dependencies. Then run `bash third_party/vendor.sh` to replace the contents of `vendor/` and regenerate Bazel targets. Review the changes and stage the full tree with `git add --force --all -- vendor`.

The script removes upstream agent instructions and build files. Gazelle uses the Go files from each module, including generated protobufs. Bazel builds platform-specific libraries when a target needs them. Only tests can depend on `pgregory.net/rapid`.

The `tools` build tag in `analyzers.go` keeps the Go analyzers in the module and vendor tree. Local patches to `rules_go` 0.65.0 fix coverage and analyzer facts. Bazel checks a mirror before it downloads Zig from the upstream site.

The [API generator](oapi-codegen/README.md) has its own Go module.
