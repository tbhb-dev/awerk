# `@awerk/web`

This React app uses Vite. It shows a frame and handles unknown routes.

## Build and test

Run `bazelisk run //web:dev` for Vite's development server with the built design tokens. To choose a port, run `bazelisk run //web:dev -- --port 45173`. Run `bazelisk build //web:dist` for the built page and `bazelisk test //web:all` for every check.

## Dependencies

`src/app/` wires the app together, `src/shared/` has what no one part of the product owns, and each part gets a folder of its own in `src/modules/` with its first file. Each folder imports only what its line in [`.dependency-cruiser.cjs`](.dependency-cruiser.cjs) allows. Add a line there before you add a new folder. Only `src/shared/api/` and a module's `api/` may import `@awerk/sdk`. Keep `src/app/main.tsx` to wiring. Components, colors, and spacing come from [`design/`](../design).

`apiClient()` in [`src/shared/api/client.ts`](src/shared/api/client.ts) makes the same-origin client with `@awerk/sdk`. Bazel builds the SDK and its generated OpenAPI types for the production build, development server, and checks. A transport or response failure throws an `ApiError` with a kind the screen can act on. A write can have an unknown result, and the client preserves the caller’s cancellation reason.

The Bazel checks cover linting and formatting, TypeScript, unused files and dependencies, dependency boundaries and their refusal fixtures, Vitest, the gzip budget for the entry page, and a Chromium smoke test for the development server. Bazel supplies Chromium for that test.
