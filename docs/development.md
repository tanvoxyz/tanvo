# Tanvo Development Guide

> English | [简体中文](development.zh-CN.md)

> Related: [Architecture](architecture.md) · [Domain Model](domain.md) · [Parity](parity.md) · [Testing](testing.md) · [Roadmap](roadmap.md) · [AGENTS.md](../AGENTS.md)

---

## 1. Toolchain and Setup

Tool versions are pinned in `mise.toml`:

| Tool | Purpose |
| :--- | :--- |
| go | Server, libraries, providers, enterprise services, tools |
| node + pnpm | Nx, and later the web console (`apps/web`) and the TypeScript client generated from `libs/proto` |
| buf | Protobuf lint, format, breaking-change checks and code generation |
| golangci-lint | Go linting and formatting checks |
| sqlc | Query code in `libs/store` |
| typst | Invoice, credit note and receipt PDFs (`libs/documents`) and their golden tests |

```bash
mise install            # Install the pinned toolchain
pnpm install            # Install Nx
```

`pnpm nx` runs Nx under `mise exec` (the `nx` script of `package.json`), so every target uses the pinned tools whether or not the shell activates mise. Commands run outside Nx, such as `go test` in a module, run under `mise exec --` or in a shell that activates mise.

Rust is pinned by each Cargo workspace's `rust-toolchain.toml` (today only `libs/expression`), which rustup installs on the first `cargo` command there, together with the `wasm32-unknown-unknown` target; only rustup itself is needed. Go builds never need Rust: the WASM module built from it is committed. The browser build of the same evaluator (`libs/expression/js`, wasm-bindgen bindings with the interface of lago-expression's `expression-js`) is not committed: `pnpm nx run expression:wasm-js` writes it to `libs/expression/js/pkg/`, and `pnpm nx run expression:test-js` runs the shared `testdata/` cases on it under Node.js; both use the `wasm-bindgen` CLI pinned in `mise.toml`.

Migrations are generated with Atlas used as a library from `libs/store`; no Atlas CLI is needed. Integration tests that need PostgreSQL, ClickHouse, Redpanda or Redis start containers on `DOCKER_HOST`, else on the engine of the Docker CLI's current context, else on the first engine found at the sockets of OrbStack, Docker Desktop, Colima, Rancher Desktop or Podman.

---

## 2. Monorepo and Nx

### 2.1 Projects
Nx orchestrates, caches and computes affected projects; every Go module and Cargo workspace still works on its own with `go` or `cargo`.

* Go projects are inferred by the local plugin `tools/nx-go`: every `go.mod` is a project, named after its directory (a module in a directory named `go` is named `<parent>-go`, e.g. `libs/expression/go` → `expression-go`), and the dependency graph comes from the in-repo `require` directives of `go.mod`.
* Cargo workspaces are inferred by `tools/nx-cargo`: every `Cargo.toml` with a `[workspace]` table is a project; `[workspace.metadata.nx] implicitDependencies` names the Nx projects it uses outside Cargo.
* Tags: `type:app|lib|provider|ee|tool` from the top-level directory, `lang:go|rust|ts`.

### 2.2 Inferred Targets

| Target | Go (`tools/nx-go`) | Rust (`tools/nx-cargo`) | Cached |
| :--- | :--- | :--- | :--- |
| `build` | `go build ./...` with `CGO_ENABLED=0` | `cargo build --locked --all-targets` | Yes |
| `test` | `go test ./...` | `cargo test --locked` | Yes |
| `bench` | `go test -run=NONE -bench=. -benchmem ./...` | `cargo bench --locked` | No |
| `lint` | `golangci-lint run --allow-parallel-runners ./...` | `cargo fmt --check && cargo clippy --locked --all-targets -- -D warnings` | Yes |
| `tidy-check` | `go mod tidy -diff` with `GOWORK=off` | — | Yes |
| `generate` | `buf generate` (projects with a `buf.yaml`) | — | No |
| `buf-lint` | `buf lint && buf format --diff --exit-code` (projects with a `buf.yaml`) | — | Yes |

A project adds or overrides targets with a `project.json` beside its `go.mod` or `Cargo.toml`. `libs/expression` adds `wasm`, which builds the release WASM module and copies it to `libs/expression/go/expression.wasm`; the module is committed, and CI checks that rebuilding it leaves no diff. The build runs in a `linux/amd64` `rust:1.99.0` container pinned by digest, because Cargo folds the host triple into each crate's metadata hash and a build on another host produces different bytes; the container keeps its toolchain and crates in the Docker volumes `tanvo-wasm-rustup` and `tanvo-wasm-cargo-registry`. `TANVO_WASM_BUILD=native` builds with the local toolchain for machines without Docker, but its module is not the one to commit.

```bash
pnpm nx run-many -t build test lint tidy-check buf-lint      # Everything
pnpm nx affected -t build test lint tidy-check buf-lint      # Projects affected since main
pnpm nx run money:test                              # One target of one project
pnpm nx graph                                       # Dependency graph
```

---

## 3. Go Modules

* Module path `github.com/tanvoxyz/tanvo/<dir>`, `go 1.27.1` everywhere, every module listed in `go.work`.
* In-repo dependencies are declared in `go.mod` as `require … v0.0.0` plus a relative `replace`, so that each module tidies and builds with `GOWORK=off`:

  ```bash
  go mod edit -require=github.com/tanvoxyz/tanvo/libs/money@v0.0.0 -replace=github.com/tanvoxyz/tanvo/libs/money=../money
  GOWORK=off go mod tidy
  ```
* New module: create the directory, `go mod init github.com/tanvoxyz/tanvo/<dir>`, set `go 1.27.1`, add it to `go.work`, add its depguard rule to `.golangci.yml` (§5).
* Third-party libraries must have AGPL-compatible licenses and work without CGO.

---

## 4. Code Generation

| Source | Generator | Output | Command |
| :--- | :--- | :--- | :--- |
| `libs/proto/tanvo/**/*.proto` | buf remote plugins (pinned in `buf.gen.yaml`): protoc-gen-go (Opaque API), connect-go v2, connect-openapi (`sudorandom/protoc-gen-connect-openapi`, OpenAPI 3.1), protoc-gen-es v2; `buf build` for the descriptor set with doc comments that `libs/proto/descriptor` embeds (the MCP server's tools) | `libs/proto/gen/`, `libs/proto/descriptor/tanvo.binpb` | `pnpm nx run proto:generate` |
| `libs/store/schema/*.sql` | Atlas (as a library) | `libs/store/migrations/` | `pnpm nx run store:migrate-diff` |
| `libs/store/queries/*.sql` | sqlc | `libs/store/internal/db/` | `pnpm nx run store:sqlc` |
| `libs/expression/crates/**` | cargo (wasm32-unknown-unknown, release) | `libs/expression/go/expression.wasm` | `pnpm nx run expression:wasm` |

Generated files are committed and never edited by hand; CI fails when they are stale (§6).

### 4.1 Migrations

`store:migrate-diff --name=<name>` writes the migration of a schema change. A migration must be safe to apply while the previous release runs ([Architecture §5.2](architecture.md#52-schema-and-migrations)); `pnpm nx run store:migrate-lint` checks the migrations of the branch (those the merge base with `$NX_BASE`, else `origin/main`, does not have) and runs in CI:

* An index of an existing table is built `CONCURRENTLY` in a file of its own whose header is `-- atlas:txmode none` followed by an empty line, with `IF NOT EXISTS` (`DROP INDEX CONCURRENTLY IF EXISTS` to drop one). Edit the generated file accordingly, then run `pnpm nx run store:migrate-hash` to rewrite `atlas.sum`.
* A check or foreign key added to an existing table is added `NOT VALID`, then validated with `ALTER TABLE … VALIDATE CONSTRAINT`.
* Dropping or renaming a table or column, changing a column type and setting a column `NOT NULL` are contract steps: they wait for the release after the one that stopped using the old shape.
* A finding that was reviewed and is safe (a unique index on data known to be unique, a table known to be small) is opted out of with a comment right before the statement, naming the analyzer or the code and, on the line above, why: `-- atlas:nolint MF101`. In the file header, the directive covers the whole file.

---

## 5. Code Quality

* `golangci-lint` with the root `.golangci.yml`: the standard linters plus `depguard`, `errorlint`, `misspell`, `nolintlint`, `unconvert` and `usestdlibvars`; formatters `gofumpt` and `goimports` with this repository as the local prefix.
* **depguard** enforces the dependency direction of [Architecture §3.2](architecture.md#32-dependency-direction). Each layer has a rule naming what it may not import; a new module gets a rule in the same commit. The most important ones:
  * `libs/money` imports nothing in-repo; `libs/period` and `libs/expression/go` only `money`; `libs/pricing`, `libs/metering` and `libs/tax` only `money`, `period` and each other.
  * `libs/billing` does not import `store`, `eventstore`, `jobs`, `documents` or `webhooks`; it works on interfaces of `libs/core`.
  * Infrastructure libraries do not import `billing`.
  * `ee/*` imports only `libs/proto` and other `ee/*` modules (such as `ee/license`).
* Rust: `cargo fmt`, `cargo clippy -D warnings`, `unsafe` only in the WASM ABI module.
* Protobuf: `buf lint` and `buf format`; `buf breaking` against the release from the first public release on. Until then, nothing is kept for compatibility: protos drop fields without `reserved`, schemas change in place, and the migrations may be squashed into one baseline again ([Architecture §5.2](architecture.md#52-schema-and-migrations)).

---

## 6. Continuous Integration

`.github/workflows/ci.yml` runs on pull requests and on `main`:

1. Set up mise (pinned tools) and the Go, pnpm and Cargo caches.
2. `pnpm nx affected -t buf-lint lint tidy-check build test e2e test-replicated migrate-check migrate-lint sqlc-check` (`run-many` on `main` and when the CI or the toolchain changed). `store:migrate-check` fails when `libs/store/schema/` has a change without its migration, `store:sqlc-check` (`sqlc diff`) when `libs/store/internal/db/` is stale, and `store:migrate-lint` on an unsafe new migration (§4.1).
3. Regenerate (`generate` targets such as `proto:generate`, and `expression:wasm`) and fail on `git diff`.
4. Integration tests with PostgreSQL, ClickHouse and Redpanda containers (Linux runners).
5. The `deploy` job lints the Helm charts with their example values, builds the server and console images (`apps/server/Dockerfile`, `apps/web/Dockerfile`), and runs `deploy/helm/tanvo/ci/smoke.sh` on a kind cluster: the chart is installed with a throwaway PostgreSQL, an organization is bootstrapped and its API key used, its admin signs in through the console, and the release is upgraded. The script runs on any Kubernetes context that can run the images `tanvo:smoke` and `tanvo-web:smoke`, such as OrbStack's or Docker Desktop's. It then checks the Compose files of `deploy/compose` in each combination and runs `deploy/compose/ci/smoke.sh` on the same images: `compose.yaml` with `compose.events.yaml` under a throwaway project, an organization bootstrapped and its API key used, its admin signed in through the console and an event sent through Redpanda to ClickHouse. The script runs on any local Docker engine, and builds the images itself unless `TANVO_IMAGE` and `TANVO_WEB_IMAGE` name local ones.

---

## 7. Commits and Pull Requests

* Conventional Commits: `feat(pricing): …`, `fix(billing): …`, `docs: …`, `chore: …`; the scope is the project name.
* One logical change per commit; documents and their translations change in the same commit.
* No `Co-Authored-By` trailers.
* A feature commit updates [Parity](parity.md); a phase change updates [Roadmap](roadmap.md).
* Contributions require the CLA ([Architecture §1.4](architecture.md#14-license)).

---

## 8. RPC Playbook

The layering is [architecture §4.6](architecture.md#46-server-layering); `BillableMetricService` (`libs/billing/metrics`, `apps/server/internal/rpc/metrics.go`, `metrics_test.go`) is the reference implementation. To implement a service:

1. **Read the Lago sources** at the parity target (v1.57.0): the controller, its services, serializer and request spec. List every deviation with its `file:line`.
2. **Write the domain service** in `libs/billing/<area>` (or the owning library): a `Service` over `kernel.Deps` with one method per operation, each in one `Store.InTx`, validating with `core.Validator` and emitting webhooks through `Deps.Webhooks` and jobs through `Repos.Jobs` in the same transaction. Port the service specs to its tests on `memstore`, with `source:` lines.
3. **Write the handler** in `apps/server/internal/rpc/<service>.go`: embed the generated `Unimplemented…Handler`, read the principal with `principal(ctx)`, and use the helpers:
   * references: `Lookup{ByID, ByCode, ByExternalID}.Find(ctx, field, ref)` and `ParseID` for fields that take only IDs;
   * lists: `Page(size, token)`, `Items(page, convert)`, `ParseFilter` + `Equalities` + `FilterEnum` / `FilterBool` / `FilterSingle`;
   * updates: `UpdatePaths(mask, allowed, set)` with the `Has…` presence of the resource;
   * values: `Opt`, `OptInt`, `Timestamp` / `Time`, `Date` / `FromDate`, `Money` / `FromMoney`, `Decimal` / `ParseDecimal`, `Metadata`, `Struct`, `NewEnum`;
   * errors: return `Error(ctx, err)`; prefix a service's field paths onto the request message with `validationViolations` as `metricError` does.
4. **Register** the handler in `newAPI` (`apps/server/internal/app/api.go`); the interceptors apply the access option, validation and idempotency.
5. **Port the request spec** to `apps/server/internal/rpc/<service>_test.go` with `rpctest`: `s := rpctest.New(t)` starts the API on a fresh database with an organization, a full-access key (`s.APIKey`), an admin user and its session (`s.Session`); create fixtures with `s.Fixtures` (billingtest), call `s.REST(t, cred, method, path, body)` or a generated client over `s.Connect(cred)`, and read the emitted webhooks with `s.Webhooks(t)`. Cover the `requires API permission` examples with keys created with restricted permissions. Run with `TANVO_STORE_TEST_SCHEMA=source` to load the schema sources instead of the migrations.
6. **Update** [Parity](parity.md) and its translation.
