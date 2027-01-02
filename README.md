# Build awerk

awerk is an open source workflow engine in development. The design combines Open Workflow and CloudEvents with Temporal, NATS, and PostgreSQL or SQLite.

The server listens on loopback. It answers health checks and lists stored workflows by TypeID and name. A fresh database has no workflows. This bootstrap can’t execute workflows yet.

## Try the local server

Use the tool versions in [mise.toml](mise.toml). Start the server in one terminal.

```sh
go run ./cmd/awerk-server serve
```

In another terminal, list workflows.

```sh
go run ./cmd/awerk workflows list
```

By default the server uses an in-memory SQLite database. Set `AWERK_DATABASE` to a SQLite path or a PostgreSQL connection string starting with `postgres://` to keep data across restarts. Use `--web-port` with a Bazel build to serve the web app on loopback.

For private administration, set `AWERK_SERVER_SOCKET` to an absolute Unix socket path and `AWERK_SECRETS_KEY_FILE` to the path to the key. Set `AWERK_WORKER_ORIGIN` to an origin such as `https://worker.example.org` to enable worker management. The public listener doesn't expose secrets.

## Build and test

```sh
bazel build //...
bazel test //...
```

## Preview the docs and web app

Run the docs or web development server from the repository root.

```sh
bazel run //docs:dev
bazel run //web:dev
```

The docs plugins live in `docs/packages`. To run Astro directly, use `pnpm bootstrap` to stage the pinned design packages built by Bazel and install dependencies from the lockfile. Then run `pnpm --filter @awerk/docs dev`.

## Development tools

Bazel builds the docs, web app, and TypeScript client and runs their tests. Use `bazel build //docs:dist` to build the docs alone. See [third-party build inputs](third_party/README.md) for Go dependency updates.

Run `bazel run //cmd/awerk-dev -- --help` for API and fault generation, package linting, and vulnerability scanning.

## Releases

When release inputs change on `main`, the release workflow builds Linux and Windows AMD64 archives on Linux. A Windows runner checks the Windows archive and runs each program with `--version`. Manual runs build only Linux AMD64. GitHub Actions stores each archive as an artifact. Each contains `awerk`, `awerk-server`, `awerk-worker`, and `awerkup`. Use `awerk-release` to manage the metadata for each release. Until awerk has its own signing identity and trusted release feed, `awerkup` refuses remote updates.

| Target | Planned programs |
| --- | --- |
| macOS on Apple silicon | Server and worker |
| Linux AMD64 | Server and worker |
| Windows AMD64 | Server and worker |
| Linux ARM64 | Later, outside CI |
| Windows ARM64 | Later, outside CI |
