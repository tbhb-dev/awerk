# API bindings

Each group's OpenAPI entry point is `<group>/v1/index.yaml`. The SDK and HTTP server directories hold the corresponding `oapi.cfg.yaml` files.

Generate the bindings from the repository root.

```sh
bazel run //api:generate
```

The build uses `awerk-dev gen-api` for resolving references and formatting Go. Redocly bundles and validates the specs, and the pinned `oapi-codegen` updates the Go SDK and server bindings.

Build `//api:openapi` for the joined public specification at `.bazel-bin/api/openapi.yaml`. Run `bazel test //api/...` to compare the Go bindings with the generated files.
