# Tanvo Architecture Blueprint

> English | [简体中文](architecture.zh-CN.md)

> Related: [Domain Model](domain.md) · [Feature Parity](parity.md) · [Development](development.md) · [Testing](testing.md) · [Roadmap](roadmap.md) · [AGENTS.md](../AGENTS.md)

> Tanvo is an open-source usage-based billing and metering platform with a Go server at its core. It reimplements the functionality of [lago-api](https://github.com/getlago/lago-api) — metering, pricing, subscriptions, invoicing, credits, payments, integrations — on a modern stack. It is not compatible with Lago's API or data; wherever Lago carries legacy designs, Tanvo takes the best design available today.

---

## 1. Positioning and Principles

### 1.1 Goals
* **Feature parity with lago-api**: every lago-api feature that is not deprecated is implemented; [Feature Parity](parity.md) tracks each one.
* **One codebase, two deployments**: the same binary runs a single-tenant self-hosted installation (Tanvo plus PostgreSQL) and the multi-tenant Tanvo Cloud on Kubernetes; the difference lies only in configuration and in which implementations are wired behind the ports (§13).
* **Correct money**: amounts are exact decimals end to end; every state change and the work it triggers commit atomically (§6, §9).
* **Strongly typed contracts**: Protobuf + Connect for every API, with a resource-style REST/JSON surface transcoded from the same contracts (§4).
* **Scale by design**: high-volume event ingestion through Kafka/Redpanda into ClickHouse, horizontal workers, and cells for Tanvo Cloud (§7, §13).
* **Small operational footprint**: the minimal installation is one `CGO_ENABLED=0` binary, PostgreSQL and the `typst` executable; Redis or Valkey, Kafka, ClickHouse and object storage are optional.

### 1.2 Non-goals
* API, webhook or database compatibility with Lago, or migration tooling from Lago (may come later as a separate tool).
* Legacy Lago features that Lago itself deprecated (listed in [Feature Parity §2](parity.md)).
* Databases other than PostgreSQL for business data.

### 1.3 Engineering Principles
1. **Bottom-up**: pure-function libraries (money, periods, expressions, pricing, metering, tax) come first, each complete with tests ported from lago-api before the next layer is built on top.
2. **No CGO**: native capabilities come from child processes (`typst`) or WASM modules on wazero (`libs/expression`).
3. **Libraries are usable on their own**: every Go library is an independent module that `go test`s without Nx; Nx only orchestrates and caches.
4. **Contract first**: `libs/proto` is the single source of truth for every API and cross-process boundary.
5. **Ports and adapters**: `libs/core` defines the domain and the ports; infrastructure (`store`, `eventstore`, `jobs`, providers) implements them; only `apps/server` wires.
6. **Tenant scoping everywhere**: every business row carries `organization_id`, and every query is scoped by it (§5.4).

### 1.4 License
Tanvo is derived from lago-api and lago-expression, both distributed under the **GNU AGPL-3.0**; the repository's code is therefore licensed under **AGPL-3.0-or-later**, with these exceptions:

| Path | License | Why |
| :--- | :--- | :--- |
| everything not listed below | AGPL-3.0-or-later | Derived from Lago |
| `libs/proto` (contracts, generated code) and published client SDKs | Apache-2.0 | Designed from scratch; clients and enterprise services link them |
| `ee/` (enterprise services) | Elastic License 2.0 | Source-available enterprise features (§14) |

Rules that follow from this:
* Code under `ee/` runs as **separate processes** and talks to the core only through `libs/proto` contracts and read-only data views; it **never imports an AGPL Go package or crate** (enforced by depguard, §3.2).
* `libs/proto` contains only contracts designed for Tanvo, never code ported from Lago.
* Third-party dependencies must be compatible with AGPL-3.0: MIT, BSD, ISC, Apache-2.0, MPL-2.0, LGPL, GPL-3.0, AGPL-3.0. GPL-2.0-only and proprietary libraries (River Pro, Sidekiq Pro, …) are not allowed.
* Contributions are accepted under a CLA so that the project can keep its licensing structure.
* `NOTICE` records the upstream copyrights and the changes.

---

## 2. Technology Choices

| Area | Choice | Notes |
| :--- | :--- | :--- |
| Server language | **Go (latest stable, currently 1.27)** | `iter.Seq`, `log/slog`, `testing/synctest`, `testing.B.Loop`, go.mod `tool` directive |
| Contracts and RPC | **Protobuf (edition 2023) + buf + Connect** (`connect-go`; `protobuf-es` / `connect-es` for TypeScript) | `buf lint` + `buf breaking`; **protovalidate** for request validation |
| REST | **[Vanguard](https://github.com/connectrpc/vanguard-go)** transcoding from `google.api.http` annotations | One implementation serves Connect, gRPC, gRPC-Web and REST/JSON (§4.2) |
| API reference | **protoc-gen-connect-openapi** + Scalar | OpenAPI 3.1 from the same annotations |
| HTTP | Standard library `net/http` (routing patterns, `http.Protocols` for h2c) | Provider webhooks and file downloads are plain HTTP handlers |
| Database | **PostgreSQL 17+** | `pgx/v5` native driver, numeric for decimals, partitioned tables, advisory locks |
| Queries and migrations | **sqlc** (pgx) + **Atlas** (declarative schema → versioned migrations) | Explicit SQL, generated type-safe Go; no ORM (§5) |
| Identifiers | **UUIDv7** | Time-ordered, index friendly |
| Decimals | **`cockroachdb/apd/v3`** wrapped by `libs/money` | Arbitrary precision, explicit rounding (§6) |
| Background jobs | **River** (PostgreSQL) | Transactional enqueue, unique and periodic jobs, leader election; Redis backend is a later option (§9) |
| Event streaming | **Kafka API (Redpanda / Kafka)** with **franz-go** | Optional high-throughput ingestion path (§7) |
| Event analytics store | **ClickHouse** (`clickhouse-go/v2`) | Optional; PostgreSQL partitions are the default (§7.4) |
| Cache | In-process by default; **Redis or Valkey** optional (`valkey-go`) | Behind the `Cache` port, in `libs/cache` (§13.6) |
| Expressions | **lago-expression ported to Rust** → WASM, run on **wazero** in Go and in the browser | Exact decimal semantics, one implementation for every host (§7.3) |
| Documents | **Typst** (child process) | PDF/A-3 with embedded e-invoice XML (Factur-X / ZUGFeRD); deterministic output (§10) |
| E-invoicing | UBL 2.1 and UN/CEFACT CII generated in Go | Peppol BIS, Factur-X, XRechnung profiles |
| Email | SMTP (`net/smtp` via `wneessen/go-mail`), `html/template` | Provider APIs (SES, …) behind the `Mailer` port |
| Outbound webhooks | **Standard Webhooks** signatures (HMAC-SHA256, `webhook-id` / `webhook-timestamp` / `webhook-signature`) | Replaces Lago's JWT/HMAC variants |
| Authentication | API keys (hashed), OIDC (Google, Okta, Entra ID, any OIDC IdP), email + password (argon2id), sessions | `coreos/go-oidc`, `golang.org/x/oauth2` |
| Authorization | Permission strings per role and per API key | Same permission model for users and keys (§4.4) |
| Encryption at rest | AES-256-GCM envelope encryption for secrets (provider credentials, tokens) | Keys from configuration or a KMS |
| Observability | **OpenTelemetry** (traces, metrics, logs) over OTLP, `log/slog` bridged to OTel logs; optional Prometheus endpoint | Standard `OTEL_*` configuration; other backends (Sentry, …) through the OTel Collector (§15) |
| Command line and settings | **Cobra** + **koanf** | Flags, `TANVO_*` environment variables, `tanvo.toml` |
| Web UI | TanStack Start (Router, Query, Form, Table) + Base UI + Tailwind CSS v4 + connect-query; Fumadocs for `/docs` (`apps/web`, see [Web console](web.md)) | Uses the same Connect contracts; runs on Node or Cloudflare Workers |

Engineering tooling — Nx, mise, buf, golangci-lint, CI — is described in [Development](development.md).

---

## 3. Repository Structure

### 3.1 Directory Structure

```text
tanvo/
├── go.work                       # Aggregates all Go modules
├── nx.json  package.json  pnpm-workspace.yaml  mise.toml
├── LICENSE  NOTICE
│
├── apps/
│   ├── server/                   # [Go] cmd/tanvo: wiring, configuration, roles, Connect services, REST, provider webhooks
│   └── web/                      # [TS] Admin console, customer portal and documentation
│
├── libs/
│   ├── proto/                    # [Go + TS] Contracts (Apache-2.0): *.proto, buf config, generated code
│   ├── money/                    # [Go] Decimals, currencies, amounts, rounding, allocation
│   ├── period/                   # [Go] Billing intervals, billing periods, anniversaries, time zones, proration ratios
│   ├── expression/               # [Rust → WASM] Event expressions; Go host package on wazero (go/)
│   ├── pricing/                  # [Go] Charge models: standard, graduated, graduated %, package, percentage, volume, dynamic; filters, grouping
│   ├── metering/                 # [Go] Aggregations: count, sum, max, unique count, weighted sum, latest; prorated and recurring variants
│   ├── tax/                      # [Go] Tax application, VAT identifiers, VIES client
│   ├── core/                     # [Go] Domain model and ports; no infrastructure dependencies
│   ├── billing/                  # [Go] Billing engine: fees, invoices, coupons, credits, wallets, credit notes, progressive billing, commitments
│   ├── store/                    # [Go] PostgreSQL schema (Atlas), sqlc queries, repository implementations
│   ├── eventstore/               # [Go] Event stores: PostgreSQL partitions and ClickHouse; aggregation queries
│   ├── ingest/                   # [Go] Event ingestion: validation, deduplication, enrichment, Kafka producer and consumers
│   ├── jobs/                     # [Go] River setup, job kinds, periodic schedules, per-tenant fairness
│   ├── webhooks/                 # [Go] Outbound webhook delivery and signing; inbound webhook storage and retries
│   ├── documents/                # [Go] Typst rendering, document templates, e-invoice XML
│   ├── mail/                     # [Go] Email templates and the Mailer port's SMTP implementation
│   ├── auth/                     # [Go] API keys, sessions, OIDC, password hashing, permissions
│   ├── cache/                    # [Go] The Cache port's implementations: in-process LRU, Redis/Valkey
│   └── dockertest/               # [Go] Test containers on the Docker Engine API: lifetime cap, reaping of dead owners' containers
│
├── providers/
│   ├── stripe/ adyen/ gocardless/ cashfree/ flutterwave/ moneyhash/   # [Go] Payment providers
│   ├── anrok/ avalara/                                                 # [Go] Tax providers
│   └── netsuite/ xero/ salesforce/ hubspot/                            # [Go] Accounting and CRM integrations
│
├── ee/                           # Enterprise services (ELv2), separate processes (§14)
│
├── tools/
│   ├── nx-go/  nx-cargo/         # Local Nx plugins
│   └── testport/                 # Extracts lago-api rspec cases into testdata
│
└── docs/
```

Directories are created when their step of the [roadmap](roadmap.md) starts.

### 3.2 Dependency Direction

```text
apps/server ──▶ billing ──▶ pricing / metering / tax / period / money / expression(go)
     │             │
     │             └──▶ core ──▶ money / period
     ├──▶ ingest ──▶ expression(go) / metering / core
     ├──▶ store / eventstore / jobs / webhooks / documents / mail / auth / cache ──▶ core
     │                                                       auth ──▶ proto (service token claims)
     ├──▶ providers/* ──▶ core
     └──▶ proto

ee/* ──▶ proto / ee/*  (never any other in-repo module)
```

* `money`, `period`, `expression`, `pricing`, `metering` and `tax` are pure libraries: they depend only on each other in the order shown and on the standard library or vetted third-party packages, never on `core`, storage or I/O (except `tax`'s VIES client behind an interface).
* `core` depends only on `money` and `period`.
* `billing` reaches storage, events, documents and providers only through ports in `core`; it evaluates metric expressions with `expression` (a pure library).
* Infrastructure libraries depend on `core` but not on each other, with one exception: `ingest` uses `expression` (a pure library, like `metering`, whose event type it writes). Integration tests may use another library's backends; the depguard rules exempt test files.
* `dockertest` is a leaf test helper with no in-repo imports; only test files, `store/pgtest` and the store's tools import it.
* Only `apps/server` wires implementations to ports.
* `auth` imports `proto` for one message, the service token claims (`tanvo.access.v1.ServiceTokenClaims`), the contract the enterprise services decode (§14.1, §14.2).
* The rules are enforced by depguard in `.golangci.yml`; changing them starts with this section.

---

## 4. Contracts and API (libs/proto, apps/server)

### 4.1 Contracts
* Sources live in `libs/proto/tanvo/<domain>/v1/` with `edition = "2023"`; packages are `tanvo.<domain>.v1`.
* Go code uses the Opaque API; Connect handlers use simple signatures.
* Every field that must be present is marked `(buf.validate.field).required = true`; protovalidate runs in an interceptor.
* Read-only RPCs carry `idempotency_level = NO_SIDE_EFFECTS`.
* Money is a message `{ string currency; string amount; }` with the amount as a decimal string; quantities are decimal strings; timestamps are `google.protobuf.Timestamp`; dates are `google.type.Date`.

### 4.2 REST through Vanguard
* Every public RPC has a `google.api.http` annotation following Google AIP resource conventions: `GET /v1/customers/{customer_id}`, `POST /v1/customers`, `PATCH /v1/customers/{customer.id}`, custom methods for lifecycle actions (`POST /v1/subscriptions/{id}:terminate`, `POST /v1/invoices/{id}:void`).
* Vanguard serves REST/JSON, Connect, gRPC and gRPC-Web from one `http.Handler`.
* JSON uses the proto field names (**snake_case**) on every protocol: the Connect JSON codec and Vanguard's codec are configured with `UseProtoNames`. The REST `update_mask` query parameter takes the proto field names too (`?update_mask=short_name,email_settings.invoice_finalized`): protojson accepts only lowerCamelCase paths in a `google.protobuf.FieldMask`, so a middleware in front of Vanguard (`rpc.RESTFieldMasks`) rewrites each snake_case path segment to lowerCamelCase; lowerCamelCase paths are accepted as they are.
* Numbers in event properties stay exact over JSON. `Event.properties` is a `google.protobuf.Struct`, whose numbers are doubles, so both JSON codecs (`apps/server/internal/rpc`) rewrite each number in the properties of a request's events as a string of its exact decimal text in plain notation (`1e3` → `"1000"`) before protojson decodes it; that is the text the intake stores for a number. Binary protobuf and gRPC clients send doubles, and send strings for values a double cannot hold (integers above 2^53, more than 15 significant digits).
* Resources are addressed by Tanvo IDs; where Lago used customer-provided identifiers (`external_id`, `code`), Tanvo keeps them as unique, filterable fields and accepts them in place of an ID through an `{id}` that starts with a prefix (`external_id:acme-42`, `code:api_calls`).
* Lists use cursor pagination (`page_size`, `page_token`, `next_page_token`) and AIP-160 style filters.
* Errors are Connect error codes with `google.rpc.ErrorInfo` / `BadRequest` details; REST maps them to HTTP status codes with a JSON body.
* Writes accept an `Idempotency-Key` header ([§4.5](#45-idempotency)).

### 4.3 Non-RPC HTTP
Provider webhooks (`POST /webhooks/{provider}/{org_id}/{connection_id}`), the x402 invoice payment links (`GET|POST /x402/invoice_payments/{org_id}.{token}`, public, speaking the x402 v2 headers), document downloads (`GET /documents/{org_id}/{ref}`), health (`/healthz`, `/readyz`) and metrics (`/metrics`) are plain `net/http` handlers.

### 4.4 Authentication and Authorization
* **Principals**: an API key (organization-scoped, hashed with SHA-256, shown once, with optional expiry, rotation with overlap, last-used tracking) or a user session (organization membership).
* **Permissions**: strings such as `customers:read`, `invoices:write`. Roles (built-in and custom) are sets of permissions; an API key carries its own set. Every RPC declares the permission it needs in a proto option; an interceptor checks it.
* **Users** sign in with email and password (argon2id) or OIDC (Google, Okta, Entra ID, generic). A session has an opaque refresh token, stored hashed in PostgreSQL (`sessions`), revocable and purged once expired ([domain §5.7](domain.md#57-session-and-sign-in-state)), and short-lived Ed25519-signed access tokens, verified without a lookup; only `AuthService.RefreshSession` reads `sessions` ([Cloud §4.1](cloud.md#41-signed-access-tokens)).
* **OIDC** uses the authorization code flow with state, nonce and PKCE. The flow's state is a single-use row of `oidc_states`, keyed by the SHA-256 of the `state` parameter, so any replica can finish a sign-in. Google is one installation-wide connection configured from the environment; Okta, Entra ID and generic connections are `auth` integrations of an organization ([domain §17.1](domain.md#171-integration)) whose claimed email domains route sign-ins, looked up across organizations.
* **OIDC client**: one standards-based client in libs/auth (go-oidc and x/oauth2) serves every connection; Google, Okta and Entra ID are presets that fix the issuer, scopes and claim rules, and a generic `oidc` connection (a Tanvo extension) takes any OpenID provider by `issuer_url`.
  * *Discovery*: `/.well-known/openid-configuration` must report exactly the configured issuer, offer the `code` response type and an accepted signing algorithm, and use https for the issuer and every endpoint unless `TANVO_OIDC_ALLOW_PRIVATE` (dev mode). Documents are cached per issuer for 1 hour and kept when a refetch fails.
  * *Keys*: the JWKS is cached for 1 hour; a token with an unknown `kid` refetches it at most once a minute, so key rotation needs no restart and forged `kid`s cannot flood the provider.
  * *Network*: apps/server injects the SSRF-guarded client of libs/webhooks (private, loopback and link-local addresses refused unless `TANVO_OIDC_ALLOW_PRIVATE`; redirects never followed); every response is capped at 1 MiB and every request at 10 seconds.
  * *ID tokens*: signatures in the RS, ES and PS families or EdDSA (never `none`, never HMAC); `iss`, `aud`, `azp` when there are several audiences, `exp`, `nbf` and `iat` with 30 seconds of leeway, and the nonce compared in constant time. The token endpoint auth method is the connection's, else the first of `client_secret_basic` and `client_secret_post` in discovery.
  * *Identity*: the email and name come from configurable claims (default `email`, `name`); generic connections require `email_verified` to be true unless `allow_unverified_email`, while the presets keep their behaviour (refused only when false). Userinfo is fetched when the email or a required `email_verified` is missing; its `sub` must match.
  * *Configuration*: creating or updating a generic connection fetches discovery once and fails with a field error on `issuer_url` (`https_required`, `issuer_unreachable`, `issuer_mismatch`, `discovery_incomplete`) or `token_endpoint_auth_method` (`unsupported_by_provider`). Extra authorization parameters may not override protocol parameters (`state`, `nonce`, `redirect_uri`, …).
  * *Session binding*: a session signed in through an organization's Okta, Entra ID or generic connection records that organization and the connection's issuer (the Okta host, the Entra ID host and tenant, or the issuer URL; none for a multi-tenant Entra ID tenant). Another organization accepts the session only when it has a connection of the same method and issuer, so one organization's identity provider cannot open another's data. An existing user signs in through a connection only when one of their organizations would accept that session; others are joined by invite. `TANVO_SSO_CROSS_ORGANIZATION_SESSIONS` lifts both checks for an installation whose organizations share one identity provider ([domain §5.7](domain.md#57-session-and-sign-in-state)).
* **Devices**: every sign-in records the client in `user_devices` (fingerprint = SHA-256 of the user agent); apps/server parses the user agent into browser, OS and device type. A new device is written to the security log ([domain §5.8](domain.md#58-user-device)).
* **Emails** from libs/auth are `mail.send` jobs carrying data, not links: a password reset carries its token, and libs/mail builds the URL from the application URL.
* **Customer portal**: short-lived signed tokens scoped to one customer (HMAC-SHA256, 12 hours, key derived from `TANVO_SECRET_KEY`), sent as the bearer credential of `portal` RPCs; a token is accepted only while its customer exists and is not deleted.
* **Credentials on the wire**: every credential is `Authorization: Bearer <token>`. An API key acts in its organization. A session, sending its access token, acts in the organization named by the `X-Tanvo-Organization` header, where the user must have an active membership and the organization must allow the session's sign-in method; without the header it can call only the RPCs marked `authenticated` (current user, sign-out, server information, data export download) and fails elsewhere with `PermissionDenied` / `organization_required`.
* **Access rules**: the `tanvo.common.v1.access` option of each RPC is one of `anonymous`, `portal`, `authenticated` or a `permission` (with an `api_resource` when API keys may call it). An API key needs `read` on the resource for `NO_SIDE_EFFECTS` RPCs and `write` otherwise; a refusal is `PermissionDenied` with the reason `<level>_action_not_allowed_for_<resource>`.
* **Session purge**: the hourly clock job `clock.purge_sessions` deletes the sessions expired or revoked more than 24 hours earlier.

### 4.5 Idempotency
* A unary RPC with side effects called with an `Idempotency-Key` header (at most 255 bytes) by an API key or a session acting in an organization is run once per organization and key. The interceptor, after authentication and validation, claims the key in `idempotency_keys` with the procedure and the SHA-256 of the deterministic request encoding; the successful response is stored and replayed to every retry for 24 hours after the first request.
* A retry with another RPC or request fails with `InvalidArgument` / `idempotency_key_reused`; one sent while the first is running fails with `Aborted` / `idempotency_key_in_progress` (a claim expires after 5 minutes, so a crashed request frees its key). A failed request releases the key, so the client can retry it.
* `NO_SIDE_EFFECTS`, streaming and anonymous RPCs ignore the header. The hourly clock job `clock.purge_idempotency_keys` enqueues a per-organization `idempotency.purge` job that deletes the expired records.

### 4.6 Server Layering
* **Domain services** live in the libraries: `libs/billing/<area>` (catalog, customers, subscriptions, invoices, …) and `libs/auth`. A service takes `kernel.Deps` (or `auth.Deps`), runs each operation in one `Store.InTx` with its jobs and webhooks, validates with `core.Validator` (field errors carry Lago-style codes such as `value_already_exist`), and returns domain types. It knows nothing of proto or HTTP and is tested on `memstore`.
* **RPC handlers** (`apps/server/internal/rpc`) are thin: they read the principal, convert the request with the shared helpers (references, filters, pagination, update masks, money, times, enums), call one service method, convert the result and map errors with `rpc.Error`. They hold no business rules.
* **Wiring** (`apps/server/internal/app/api.go`) builds the services over the store and registers every handler behind the shared interceptors: telemetry, panic recovery, authentication and authorization, protovalidate, idempotency.
* **Tests**: services port Lago's service specs; handlers port its request specs against a real server (`apps/server/internal/rpctest`), over REST and Connect. The step-by-step playbook is in [development §8](development.md#8-rpc-playbook) and the `rpc` package comment.

---

## 5. Storage (libs/store)

### 5.1 PostgreSQL Only
Billing relies on exact `numeric` arithmetic, transactions spanning many tables, advisory locks and partitioning; PostgreSQL is the only supported database for business data.

### 5.2 Schema and Migrations
* The schema is declared in SQL under `libs/store/schema/` (one file per domain) and is the single source of truth.
* Atlas computes versioned migrations from it into `libs/store/migrations/`; merged migrations are never modified.
* Until the first public release, nothing is kept for compatibility: the schemas, the event store DDL and the protos change in place, and the migrations may be squashed into one baseline again. From the first release on, merged migrations are never modified and `buf breaking` runs against the release.
* The schema also declares the read-only export views (`exports_*`, [Feature Parity §1.43](parity.md#143-data-exports)), the contract of the warehouse sync. They are `security_invoker`, so that the reader's row-level security applies. The open-source Atlas planner ignores views, row-level security and some constraint changes, so `migrate-diff` (`libs/store/internal/cmd/migrate-diff`) diffs them itself: a changed view, or one reading a table whose planned change it would block, is dropped before the table changes and created after them.
* Migrations run with `tanvo migrate` (a Kubernetes Job in Tanvo Cloud) and, for self-hosted installations, automatically at startup unless disabled.
* The same database holds two migration histories, so that jobs can be inserted in the business transaction: Atlas owns the `public` schema, and River's own migrations (rivermigrate) own the `river` schema. River's tables stay out of Atlas so that Atlas's diff, lint and drift checks see only Tanvo's schema and a River upgrade brings its migrations without copying them by hand. `tanvo migrate` is the single entry point: it applies Atlas's migrations, then River's, each under its own advisory lock, and both are idempotent.
* The PostgreSQL event store (§7) has a third history in its own schema (`eventstore` by default): its migrations are idempotent DDL applied by the same command, which also creates the partitions of the coming months; the ClickHouse schema is applied by `tanvo migrate` too when ClickHouse is configured.
* Migrations are expand-only within a release, so that the previous release keeps running during a rolling deploy; they are applied before the new release rolls out. At startup a process checks that the schemas are applied and refuses to start otherwise: every River migration, and every Atlas migration of the release with its checksum (`store.CheckSchema`; versions of a newer release are accepted, as during a rolling deploy), are applied, and the event store exists.
* Applying a migration must not stop the writes of the running release. `store.Migrate` runs each file in a transaction with a `lock_timeout` (`TANVO_MIGRATE_LOCK_TIMEOUT`, 5 s by default): a statement that cannot get its lock, behind a long transaction, fails instead of queueing every later lock request on the table behind it, and the whole file rolls back, ready to be retried. A file whose header has `-- atlas:txmode none` runs outside a transaction, one statement at a time, so that it can build and drop indexes `CONCURRENTLY` (those statements run without the `lock_timeout`, since they never block writes; the others keep it). Its revision is recorded only once every statement has succeeded, so a failed file runs again from its first statement: its statements are idempotent (`IF NOT EXISTS`, `IF EXISTS`), and an invalid index that a failed concurrent build left behind is dropped before the `CREATE INDEX CONCURRENTLY` of the same name runs again.
* CI enforces these rules on the migrations a branch adds: `store:migrate-check` fails on a schema change without its migration, and `store:migrate-lint` replays the migrations that the merge base with `$NX_BASE` does not have and analyzes each statement. It runs Atlas's destructive, backward-incompatible, data-dependent and constraint-drop analyzers, and its own lock checks: an index of an existing table must be created and dropped `CONCURRENTLY` in a non-transactional file (PG101–PG104), a check or foreign key added to an existing table must be `NOT VALID` and validated in a later statement (PG301), and a column type change (PG302) or a new `NOT NULL` on an existing column (PG303) is refused. A finding that was reviewed and accepted is opted out of with `-- atlas:nolint <analyzer or code>` before the statement, or in the file header for the whole file. Merged migrations are never linted again.

### 5.3 Queries
* sqlc generates type-safe Go from SQL in `libs/store/queries/` against the pgx/v5 driver.
* Optional list filters use `sqlc.narg` parameters; full-text search uses PostgreSQL `tsvector` columns.
* `Store.InTx` runs a function in one transaction and gives it repositories and the River client bound to the same `pgx.Tx`.
* sqlc and pgx types never leave `libs/store`; upward it exposes the repository ports of `libs/core`.

### 5.4 Tenancy
* Every business table has `organization_id` as the first column of its primary key or of a unique index, and every query filters by it.
* The exceptions are the x402 settlement's payment digest and transaction hash, which are unique across all organizations so that two organizations sharing a payout address are never both credited for one transfer ([Domain §24](domain.md#24-design-decisions), item 14), and the invoice's x402 payment token, a column with a unique index that the invoice payment link sets ([Domain §11.1](domain.md#111-fields)). Reads still filter by organization.
* Every table with `organization_id` except the `job_outbox` (read by the relay across organizations) has row-level security enabled with the policy `tenant_isolation`, bound to the transaction setting `tanvo.organization_id` (`set_config(…, true)`, like `SET LOCAL`); `*` admits every organization for the explicitly cross-organization lookups. The policies are not forced, so the owner role bypasses them: self-hosted installations connect as the owner with `TANVO_DATABASE_ROW_LEVEL_SECURITY` off, and Tanvo Cloud serves as a role without `BYPASSRLS` with it on, as defense in depth. The store's conformance suite, the RPC suite and the CLI smoke test run as such a role, and a test checks that a transaction without the setting, or scoped to another organization, sees no row.
* Each organization has a lifecycle state (`active`, `read_only`, `moved`) and a placement epoch, enforced on the RPCs, the provider webhooks, the jobs and the clock; self-hosted operators set them with `tanvo admin org set-state` for maintenance, and Tanvo Cloud for moves ([Cloud §7.2](cloud.md#72-organization-lifecycle)).

### 5.5 Conventions
* IDs are UUIDv7; customer-facing identifiers (`external_id`, `code`) are unique per organization.
* Amounts in minor units are `bigint`; precise amounts, unit prices and quantities are `numeric`.
* Enumerations are `text` with `CHECK` constraints, mirrored by Go string types.
* Deletion is explicit: resources with a lifecycle have a status (`terminated`, `archived`, `voided`); hard deletes are used where nothing references the row. There is no blanket soft delete.
* Changes that clients are notified of are recorded as domain events in the `domain_events` table in the same transaction, which feeds webhooks; activity logs are written to `activity_logs` by the activity producer (`auditlog.ActivityLogger`, through `kernel.Deps.ActivityLogs`), also in the same transaction, and moved to ClickHouse when the installation runs it (§7.4).

---

## 6. Money and Numbers (libs/money)

* `money.Decimal` is an immutable decimal on `apd.Decimal`, with a fixed operation context (precision 40, explicit rounding modes: half-up, half-even, up, down, ceiling, floor).
* `money.Currency` covers ISO 4217 (code, minor unit exponent) plus custom pricing units (§ Pricing units in [Domain](domain.md)).
* `money.Amount` pairs a currency with a decimal; conversion to minor units rounds explicitly.
* Allocation (splitting an amount across lines without losing a cent) and proportional distribution (coupon and credit distribution across fees) live here.
* Every rounding in the billing engine names its mode and its step; nothing rounds implicitly.

---

## 7. Events and Metering

### 7.1 Ingestion Paths
```text
POST /v1/events, /v1/events:batch
        │ validate, normalize, deduplicate (organization_id, external_subscription_id, transaction_id)
        ├── mode "postgres": insert raw + enriched rows in one transaction
        └── mode "kafka":    produce to events.raw
                               └─ ingest consumers: enrich → events.enriched ─┬→ ClickHouse writer (batched)
                                                                              ├→ in-advance charges → billing
                                                                              └→ usage refresh signals
```
* The mode is a per-installation setting with per-organization overrides in Tanvo Cloud.
* Each event keeps the metadata of its API request, the `User-Agent` and the client address: in the raw log (`public.events.metadata`) on the PostgreSQL path, and in ClickHouse's `events_raw` on the Kafka path, which carries it in the raw and enriched messages. lago-api keeps it only in PostgreSQL (its Kafka payload leaves it out); the API returns it as the event's `user_agent` and `ip_address`. The client address is resolved like Rails' `request.remote_ip`: the nearest `X-Forwarded-For` (then `Client-Ip`) address that is not a trusted proxy, the headers being read only when the peer is one; trusted are the loopback and private ranges and `TANVO_TRUSTED_PROXIES`.
* Connectors for HTTP, SQS and Kinesis sources produce to `events.raw`: Redpanda Connect configurations in `libs/ingest/connectors/`, keying their records as the API does. The intake consumer evaluates the metric's expression of their events, which the API evaluates at intake.
* A message the consumers cannot process goes to `events.dead_letter` with the reason (`ingest.DeadLetter`): at once when it will never succeed, and when it is retried (its partition rewound to it, a second apart) once it is older than 12 hours by its ingestion time (`kafka.MaxRetryAge`). A consumer of that topic (group `<prefix>-dead-letters`) stores each one in ClickHouse's `events_dead_letter`, with the event's keys, for inspection and replay. A failed store is retried until it succeeds, so no dead letter is itself dead-lettered.
* **Rejected events.** The ClickHouse writer stores a polled batch (up to 1,000 records) in one write. When the store rejects a value of the batch (the error wraps `core.ErrInvalidValue`: an event without an organization, a value the driver cannot convert to its column, such as a decimal wider than `Decimal(76, 26)`, or a server exception that a value causes, such as `CANNOT_PARSE_TEXT` or `DECIMAL_OVERFLOW`; `clickhouse` `rejected`), the writer splits the batch in halves, each written on its own, down to the records the store rejects alone: those go to the dead letters with `reject_event` and the others are stored. Connection failures, timeouts, overload (`MEMORY_LIMIT_EXCEEDED`, `TOO_MANY_PARTS`, …) and errors of the schema or the statement are not rejections: they retry the part of the batch not stored yet. The halves deduplicate like any write, so the isolation keeps the exactly-once storage of the deduplication keys; a rejected record costs about 2·log₂(batch) writes instead of stalling its partition for 12 hours and then dead-lettering the whole batch.
* **Replay.** `tanvo events replay-dead-letters --organization <id> [--from <RFC 3339>] [--to <RFC 3339>] [--error-code <code>] [--replay] [--batch-size 500]` counts the organization's dead letters that were not replayed, by error code and source topic, optionally those that failed in [`--from`, `--to`) with one code; without `--replay` it is a dry run. With `--replay` it produces each original message again to its recorded topic, keyed as its producer keys it (`events.raw` by `ingest.PartitionKey`, `events.enriched` by `ingest.SubscriptionPartitionKey`, `usage.refresh` by organization and customer; a dead letter of another topic or without its organization is skipped), and records the replay in ClickHouse's `events_dead_letter_replays` (by topic, partition and offset of the original message) once the page is acknowledged, so that a dead letter, or one stored twice, is replayed once (`kafka.Replayer`). A replay stops at the dead letters that failed before it started: a message that fails again is dead-lettered again with its new offset and waits for the next replay. Replays are idempotent: the writer keeps the first copy of a deduplication key and in-advance billing is unique on it, so a replay run again after it stopped between producing and recording stores and bills each event once.
* **Usage refresh signals** carry the customer, the subscriptions and the event watermark. Signals are sent after the events are stored, and the usage buckets are maintained in the same write, so a signal never runs ahead of the buckets (on replicated ClickHouse the refresh reads with sequential consistency). Each signal goes to billing, in the ingestion transaction on the PostgreSQL path and through the `usage.refresh` consumer on the Kafka path: it schedules the activity of each subscription (lifetime usage, usage thresholds and alerts, one delayed job per subscription and minute, so a signal that arrives while a run is in progress lands in the next minute's job; a failed run is retried at once, four attempts in all, like lago-api's `ProcessSubscriptionActivityJob`), flags the customer `awaiting_wallet_refresh` and enqueues the refresh of its wallets (one pending job per customer). The wallet refresh does not wait for the buckets. lago-api's realtime wallet refresh (`app/services/wallets/realtime_refresh_service.rb:9-13, 31-34, 70-94`) polls its buckets for up to 5 seconds before refreshing, because its trigger and its bucket upsert are two unordered sinks of the same stream epoch, and a refresh on buckets that have not caught up would write a stale balance and clear the flag the sweep selects on. It gives up at once on a watermark more than 30 seconds old, since that means the consumer is behind rather than ClickHouse, and leaves the customer flagged for the sweep. Only the wallet refresh does this; the subscription activity has no such check. Tanvo sends the signal after the bucket write, so the buckets of a signal are always caught up, the refresh never reads a stale balance, and no signal needs to be deferred to the sweep. The 5-minute sweeps of the flagged lifetime usages and customers stay authoritative ([Domain §14.1](domain.md#141-wallet)).
* **In-advance charges** are billed after the event is stored, since their fee aggregates over the stored events: in the ingestion transaction on the PostgreSQL path, and by the ClickHouse writer for the records it stored on the Kafka path. Either enqueues one billing job per event, unique on its subscription and transaction ID. lago-api bills them from a separate topic, 15 seconds later to let ClickHouse merge (`app/consumers/events_charged_in_advance_consumer.rb`, `app/services/events/stores/clickhouse_store.rb:11`).
* **Ingestion barrier.** On the Kafka path an event is stored some time after the API accepted it, so a periodic billing run at once could leave out the events of the closed period still in the topics. The periodic billing of an organization that ingests through Kafka (`billing.bill_subscriptions`) therefore waits until the events produced to `events.raw` before its billing instant are stored (`kafka.Barrier`): 30 seconds after the instant, it lists the raw offsets at the instant and waits for the enrichment group to commit past them on every partition; it then takes the end offsets of `events.enriched` (the enrichment consumer commits a raw record only after its enriched record is acknowledged, so these cover every enriched record of those events) and waits for the writer group to commit past them. The job snoozes 15 seconds between checks. Each process keeps the enriched offsets per instant in memory; a process without them takes newer ones, which wait longer but are never short. After `TANVO_BILLING_INGEST_BARRIER_MAX_WAIT` (1 hour by default; `0` disables the barrier) the billing runs anyway, logs an error and counts `tanvo.billing.ingest_barrier.overruns`; a failing barrier check counts as not reached. Events stamped before the instant but received after it are not waited for, as on the PostgreSQL path; a draft invoice in its grace period still takes them when it is refreshed.

### 7.2 Enrichment
Enrichment resolves an event to its subscription(s) by `external_subscription_id` / `external_customer_id` and timestamp and to the billable metric by `code`, evaluates the metric's expression, extracts the aggregated value, the grouping keys and the precise amount, and writes **one enriched row per event**, with no charge or filter column. It looks up the metric's charges only to decide whether the event goes to in-advance billing. Charge filters are matched from the raw properties when usage is queried and when usage buckets are maintained, not by expanding the event into one row per filter: lago-api dropped its expanded table (`events_enriched_expanded`) in September 2026 for this reason, since a catalog change would otherwise require rewriting stored events and the row count grew with the number of filters. The API and ingest consumers keep an in-memory cache of the catalog (metrics, charges, subscriptions). Every store transaction that changes it sends `pg_notify('tanvo_catalog_changes', …)` before it commits, so the notification is delivered on commit and never for a rolled-back write; each process LISTENs and evicts the organization's entries, purges the whole cache whenever it (re)connects, and the writing process evicts at once after commit. A TTL bounds staleness should a notification still be missed. A renamed subscription evicts its old external ID too. LISTEN holds one connection per process in session state, so it runs on `TANVO_DATABASE_DIRECT_URL` when that is set (§13.2). ClickHouse and Kafka modes read the catalog from PostgreSQL as well, so the same channel covers them.

Since the enriched row holds no charge or filter, a catalog change rewrites no stored event. Events ingested before a metric existed, or enriched under another definition of it, are enriched again by `tanvo events reprocess`: it lists the active subscriptions of an organization whose plan gained a charge or a charge filter after they started and, with `--reprocess`, enqueues a re-enrichment job per subscription. The job enriches the subscription's stored events again, in batches, and stores them back through `eventstore.Replacer` on the organization's event store (PostgreSQL or ClickHouse); it neither bills in advance nor signals a usage refresh.

### 7.3 Expressions (libs/expression)
* The language is lago-expression's: decimal arithmetic, `event.timestamp`, `event.code`, `event.properties.<name>`, strings, `concat`, `round`, `ceil`, `floor`, `least`, `greatest`.
* It is implemented once in Rust and compiled to `wasm32-unknown-unknown`. The Go package `libs/expression/go` runs the module on wazero with a batch interface (many events per call), and the web UI loads a wasm-bindgen build of the same crate (`libs/expression/js`: `parseExpression`, `evaluateExpression`, as in lago-expression's `expression-js`) for live previews.

### 7.4 Event Stores (libs/eventstore)
* The `EventStore` port offers the aggregation queries the metering library needs: counts, sums, max, latest, unique counts with add/remove semantics, weighted sums over time, grouped variants, prorated variants and breakdowns, all bounded by a billing period and filters.
* **PostgreSQL**: enriched events in a table partitioned by month and hash of organization.
* **ClickHouse**: `events_raw` (the ledger, deduplicated by (organization, external subscription, transaction ID)) and `events_enriched` as `ReplacingMergeTree` tables, written in batches by the ingest consumers (`events_enriched` also keeps the value enrichment gave each event, as a decimal, and when it was written, which the enriched events API returns, and the attribution labels of the event, which the attributed usage query groups by, parity §1.42). Aggregated values are read as `Decimal(76, 26)`, so ingestion rejects a numeric property with more than 50 integer digits rather than let ClickHouse read it as zero. `events.raw` is keyed by the deduplication key and `events.enriched` by (organization, external subscription), so every copy of a key is ordered on one partition and one writer consumer at a time stores a subscription's events and maintains its buckets: the writer sees the first copy of a key before the later ones and no resolution between writers is needed. This caps one subscription's throughput at one writer consumer, and an organization's events without a subscription share one key. Lago produces raw events without a key (fec71c637); the keys are a deliberate difference.
* **ClickHouse deployments.** A single node needs nothing more. On ClickHouse Cloud, the database's Shared engine turns the tables into `SharedReplacingMergeTree` and `SharedMergeTree` by itself. On a self-managed cluster, the database must be of the `Replicated` engine (`CREATE DATABASE … ENGINE = Replicated('/clickhouse/databases/<name>', '{shard}', '{replica}')`); `tanvo migrate` detects it and creates every table with the replicated variant of its engine (`ReplicatedReplacingMergeTree`, …, at the server's `default_replica_path`), since a Replicated database replicates its DDL but not the data of plain MergeTree tables. Migrate refuses a Replicated database that holds non-replicated tables, created before it was replicated. Every insert waits for the quorum (`insert_quorum = 'auto'`) and every read is sequentially consistent (`select_sequential_consistency = 1`), which the bucket maintenance relies on (above); `TANVO_TEST_CLICKHOUSE_REPLICATED=1` (Nx target `eventstore:test-replicated`, run in CI) runs the whole ClickHouse suite against two replicas and Keeper, with the connections spread over both replicas, and checks that a read through one replica sees at once the events and buckets written through the other, which it does not without those settings. ClickHouse Cloud is not covered by the tests. One ClickHouse database per cell (§13.3) keeps the clusters small; Tanvo does not shard a table with `Distributed`.
* **Statement settings.** Every statement carries `max_query_size = 4 MiB` and `max_ast_elements = 500 000` (a charge with thousands of filters or a large price lookup is past the defaults; lago raises them only when a query fails on them, `app/services/events/stores/utils/clickhouse_connection.rb`), a `log_comment` with the trace and span IDs of the statement (`{"trace_id":…,"span_id":…}`), which ties a query in `system.query_log` to its trace, and the trace context itself, which ClickHouse records in `system.opentelemetry_span_log` when the server traces. The reads that answer a caller (usage, buckets, events, dead letters) are bounded by `TANVO_CLICKHOUSE_READ_MAX_EXECUTION_TIME` and `TANVO_CLICKHOUSE_READ_MAX_MEMORY_USAGE` (`clickhouse.ReadLimits`), so that one organization's query cannot hold a node; the statements of a write (the deduplication lookup, the bucket maintenance, repairs and backfills) are never bounded, as a write that fails on a limit fails on every retry. The attributed usage query keeps its own limits. Server-side settings profiles and workloads remain the place for limits per user, and storage tiering (old monthly partitions of `events_enriched` and `usage_buckets_15m` on object storage) is the server's: Tanvo sets no TTL on events, because the `events_raw` ledger is what recognizes a resent event.
* **Audit logs** (parity §1.45): without ClickHouse, activity, API and security logs are stored in PostgreSQL (`23_audit_log.sql`). With ClickHouse (`TANVO_CLICKHOUSE_URL`), those tables hold each log from the transaction of its change until a worker moves it (`store.ArchiveLogs`: up to 1,000 logs of each kind per transaction, claimed with `FOR UPDATE SKIP LOCKED`, written to ClickHouse, then deleted) to the `security_logs`, `api_logs` and `activity_logs` tables of `clickhouse.LogStore`. These have lago's columns (maps hold each top-level key with its value in JSON) and are `ReplacingMergeTree` tables sorted by (organization, logged_at, ID), so a move retried after its insert stores no duplicate; they have no TTL, as retention is applied by the queries, as in lago. The log repositories (`auditlog.Archive`, `store.WithLogArchive`) create logs in PostgreSQL and read both stores, merging pages by (logged_at, ID) with one page token format, so a log is readable at once and while it moves. Lago produces the logs to Kafka after commit, for ClickHouse's Kafka engine tables; Tanvo writes them in the transaction and needs no Kafka for them.
* **Usage buckets** of **15 minutes** (UTC) back current-usage queries in both stores. A bucket definition names a metric code, the property that is aggregated and the dimensions (the filter, pricing-group and presentation keys of its charges, and always `target_wallet_code`); a bucket row is keyed by (organization, external subscription ID, code, definition, bucket, dimension values), and the values of filter keys outside the metric's declared values fold into one "other" value, which bounds the rows and keeps charge filters exact, as they only take declared values. Rows store `units`, `events_count`, `precise_total_amount`, the last event and ingestion instants. Charge filters are matched on the dimensions at read time, so changing a charge never makes the buckets stale.
* Buckets serve the aggregations that can be combined across buckets (count, sum, max, latest) and the charge models that only need their totals (standard, graduated, package, volume, graduated percentage, dynamic); in-advance, prorated and recurring charges, charges that accept a target wallet and the other aggregations read the events. A query reads the whole buckets inside its window and the partial buckets at its two edges from the events, so its result equals the event path exactly (lago-api widens the window to whole buckets, which is safe for it only because its buckets carry the internal subscription; Tanvo's external subscription IDs are shared across upgrades).
* Buckets are maintained in the write that stores the events, so there is no lag to wait for. On PostgreSQL every write updates the touched buckets in its transaction under advisory locks; replacing an event rebuilds its buckets; a new definition is backfilled in chunks while writers already maintain it, and serves reads once ready. On ClickHouse each write merges its events into the current rows of the touched buckets one version up (replacements recompute them from `events_enriched FINAL`), checks after its insert for conflicting writes, and recomputes a conflicting bucket; reads keep the highest version. On replicated tables the maintenance inserts with `insert_quorum` and reads with `select_sequential_consistency`. A periodic `RepairBuckets` sweep, required for correctness, recomputes the buckets of recently stored events: it repairs a write that failed between storing events and updating buckets, and conflicts a background merge hid from the checks. It runs every 10 minutes (`clock.repair_usage_buckets`) with its watermark, the writers' clock, a margin (10 minutes) before the start of the previous sweep; each completed sweep records its start in ClickHouse (`bucket_repairs`, kept 30 days), so the watermark survives restarts and leader changes, and the first sweep repairs every bucket. A write's cost is proportional to its batch and the rows of its buckets, not to the events already in them.
* `BucketStats` reports rows per definition; the hourly `clock.report_usage_bucket_stats` job records them in histograms (by store, never by organization) and blocks the oversized definitions (below).
* **Definition lifecycle** (Tanvo design: lago-api v1.55.0 has no definitions, as its RisingWave sink keys the buckets by charge). Reads define the definitions they need (`billing.define_usage_buckets`; the hourly usage defines its own inline), and nothing else does. Each definition records when it was defined and when a read was last served from its buckets, at most once an hour per process (PostgreSQL `read_at`; ClickHouse `usage_bucket_reads`, kept 400 days). The rule is to drop only what nothing can read, or what is cheap to rebuild: every drop is safe, since a read that still needs the definition falls back to the events and defines it again, at the cost of one backfill.
  * **Sweep**: `billing.sweep_usage_buckets` (`Engine.SweepUsageBuckets`) drops a definition of the organization when no kept metric has its code (`metric_deleted`); when the metric's aggregated property or filters changed, so that no read builds it any more (`definition_outdated`, `metering.BucketDefinitionCurrent`); when no kept charge of the metric is served from the buckets (`no_bucket_charges`); or when no read used it for `TANVO_USAGE_BUCKETS_IDLE_TTL` (45 days by default, longer than a monthly period), counted from its last read or its definition (`idle`). The daily `clock.sweep_usage_buckets` (02:40 UTC) dispatches one sweep per organization with definitions (unique per organization) and itself drops the definitions an organization left in the store it no longer ingests into. A metric update that changes its code, aggregation, property, filters or recurrence, and a metric deletion, enqueue the sweep of the organization in their transaction; charge and plan deletions wait for the daily sweep.
  * **Oversized definitions**: a definition with more than `TANVO_USAGE_BUCKETS_MAX_ROWS_PER_BUCKET` rows (10 000 by default) in one bucket of one subscription has unbounded dimensions. The define job checks it after the backfill and the hourly report checks every definition; past the limit, the definition is blocked (`BlockBuckets`): dropped, with a block recorded (`usage_bucket_blocks`). Its reads go back to the events (the hourly usage, which has no event path, answers `feature_unavailable`), and defining it again fails with `metering.ErrBucketsBlocked`, which the define job counts as done, so the definition is not re-created in a loop. The idle rule does not apply to blocks; a block goes with its metric or its bucket charges (the first three rules), and `DropBuckets` lifts one. `0` disables the limit, and the report then only warns past 10 000 rows.
  * **Concurrency**: every definition has a generation (PostgreSQL: a sequence; ClickHouse: the version of its first write). On PostgreSQL, a drop takes the definitions lock exclusively and deletes the definition and its rows in one transaction; a backfill checks its generation in each chunk and marks ready its own generation only, so a ready mark never undoes a drop, and a read checks the ready definition of the same generation in the snapshot of its rows. On ClickHouse, a drop writes a tombstone above every version of the definition, so that a backfill's later ready write loses, and deletes the rows of the dropped generations; each generation keys its rows apart (`definition_id.generation`), so a definition defined again never reads rows a writer of a dropped generation left, and a read checks after its rows that the same generation is still ready. In both stores, a read overlapping a drop answers from the events, never from part of the buckets.

### 7.5 Metering (libs/metering)
`metering` implements the aggregation semantics (including proration, recurring metrics carried over periods, rounding) over an `iter.Seq` of events or over aggregates returned by an `EventStore`, so that the same rules are tested in memory with ported lago-api cases and run in the database in production.

---

## 8. Billing Engine (libs/billing)

* **Periods** (`libs/period`): calendar and anniversary billing, weekly to yearly intervals, trial periods, time zones of the organization, billing entity or customer, proration ratios, in-advance and in-arrears boundaries.
* **Pricing** (`libs/pricing`): every charge model computes an amount and its details from an aggregation result; fixed charges and add-ons use the same machinery.
* **Fees → invoices**: the engine builds fees for subscriptions (base fee, fixed charges, usage charges, commitments' true-ups), applies taxes (internal or provider), coupons, prepaid credits, credit notes and wallet credits in a defined order, and produces invoices with exact totals.
* **Scheduling**: each subscription's next billing instant is computed and a River job is scheduled for it; an hourly reconciliation job catches anything missed. This replaces Lago's hourly scans of every subscription.
* **Lifecycle**: draft invoices with a grace period, finalization, numbering, voiding, regeneration, progressive billing, usage thresholds and one-off invoices; see [Domain](domain.md).
* **Current-usage cache**: the fees of each charge bucket (a charge, or one of its filters, for one subscription) computed for a current usage are kept in the usage cache (`kernel.UsageCache` on the `port.Cache` of §13.6, `TANVO_USAGE_CACHE_ENTRIES` entries in the process) until the end of the charges period. Full usage has its own entries. An entry is validated lazily when it is read: it records the ingestion watermark of the events it aggregated (`metering.Watermark`: the latest `ingested_at`, or the latest write of a replaced or re-enriched copy, `written_at` in PostgreSQL and `enriched_at` in ClickHouse), and it is recomputed once a later event is stored. An aggregation whose latest event is less than one second old is not kept, since a sibling written at the same instant may not have been visible to it. The key holds the charge's `updated_at` and a fingerprint of the filter, so catalog changes miss the old entries. Reads answered from the usage buckets, reads capped by a timestamp, previews and the daily usage history are never cached. Validation needs no invalidation message, only the store's watermark, so the cache is exact whether it lives in each process (one cold cache per API replica) or on the shared Redis or Valkey server (§13.6), where every replica reuses the fees any of them computed.
* All writes of one billing run happen in a transaction with the jobs they trigger (documents, webhooks, payments).

---

## 9. Jobs and Scheduling (libs/jobs)

* **River** runs every background job; jobs are enqueued in the same transaction as the state change that requires them.
* `libs/store` inserts jobs through River's `InsertTx` on its own `pgx.Tx` (`store.WithJobInserter`), so a rollback leaves no job; without an inserter they go to the `job_outbox` table for a relay. River's tables live in their own `river` schema, migrated by River (they hold every organization's jobs and carry no row-level security). A unique key is scoped by organization and kind.
* **Retries**: an error that no rule of its kind classifies is not retried, since a job may have had effects outside its transaction (a payment, an email, a provider call) that a second run would repeat. Each kind declares the errors safe to retry, with their attempts and backoff (`ErrRetriable` 20 times, lock and sequence conflicts, provider rate limits). A job that stops retrying with an error is left `cancelled` in River, kept for inspection and manual retry, and counts as a failure in monitoring.
* Queues separate workloads (`billing`, `payments`, `webhooks`, `webhooks_high_priority`, `documents`, `integrations`, `exports`, `alerts`, `alerts_high_priority`, `wallets`, `streaming`, `default`), each with its own concurrency, so that a deployment can run workers per queue; `TANVO_JOBS_QUEUE_CONCURRENCY` overrides the concurrency of any of them. The subscription activity and lifetime usage alerts run on `alerts`, the wallet alerts on `alerts_high_priority`, the fan-out and every attempt, retries included, of `alert.triggered` and `alert.resolved` webhooks on `webhooks_high_priority` (`app/jobs/send_webhook_job.rb`, `app/jobs/send_http_webhook_job.rb`), the wallet balance refresh on `wallets` and the streaming destination deliveries on `streaming`, as in lago-api (`app/jobs/usage_monitoring/process_subscription_activity_job.rb`, `process_lifetime_usage_alert_job.rb`, `process_wallet_alerts_job.rb`, `app/jobs/customers/refresh_wallet_job.rb`, `app/jobs/deliver_event_job.rb`), so that a backlog of usage refreshes does not delay billing. lago-api uses these queues only when `SIDEKIQ_ALERTS` or `SIDEKIQ_WALLETS` is set and otherwise falls back to `default` or `low_priority`; Tanvo always uses them, since a deployment that does not size them separately still works them with the defaults.
* Periodic jobs (reconciliation, expirations, dunning, cleanups) are River periodic jobs inserted by its elected leader; no separate clock process is needed. They run on their own `clock` queue, unsharded and without token buckets, worked by every process that carries the schedule. A periodic job only scans and dispatches: it enqueues the due work as jobs of the organizations concerned on the workload queues, with the tick's time as their "now" and a unique key so that ticks over a backlog add no duplicates. A backlog on a workload queue therefore does not delay the schedule, and a failure in one organization does not stop the others. Retention cleanups of tables under row-level security dispatch one job per organization as well (webhook deliveries); the others run their batched deletes in the periodic job itself. Besides lago-api's schedule, Tanvo has its own periodic jobs: the webhook sweep and the usage bucket repair, report and sweep (§7.4, §11).
* **Tenant fairness**: jobs carry the organization; per-organization concurrency is bounded by sharding queues by organization hash and by token buckets at enqueue time, so that one tenant cannot starve others. The token buckets are per process, so with several API replicas an organization's effective rate is the sum of theirs. The integration sync jobs share 5 concurrency slots per organization (`port.Slots`), so that one organization's backlog does not hold the slots of the others. A slot is a lease with a 30-second TTL that its holder renews every 10 seconds, so a crashed holder's slot frees itself: rows of `concurrency_slots` in PostgreSQL, or a sorted set on the cache server when `TANVO_CACHE_URL` is set (§13.6). A job without a free slot snoozes for one second; one whose slot cannot be acquired because the backend does not answer logs a warning and snoozes for five seconds, neither consuming an attempt.
* **Outcomes**: after every attempt the client calls `Config.Observer` with the job's kind, organization, arguments, attempt, error and whether another attempt follows. A handler that completes a job after a business failure it handled (a tax provider error, a declined charge) reports it with `port.ReportJobFailure`, so the outcome still carries it. The server records the state of each external invoice step from it (`invoice_steps`, [Parity §5](parity.md#5-tanvo-additions)).
* Per-event work (enrichment, the ClickHouse write) runs in the Kafka consumers, not in River; the consumers enqueue the per-event billing (in-advance charges) and the per-subscription activity as River jobs.
* **Fetching**: River fetches a queue at most once per fetch cooldown and takes as many jobs as it has free workers, so a shard runs at most its workers per cooldown in a process, however light its jobs. The cooldown is 25 ms (`TANVO_JOBS_FETCH_COOLDOWN`; River's own default, 100 ms, caps a shard of 5 workers at 50 jobs a second); shorter ones make the fetches contend with the inserts. `TANVO_JOBS_SHARD_CONCURRENCY` sets a queue's workers per shard, the bound of one organization's jobs in a process.
* A Redis-backed queue is a later option behind the same narrow interface (transactional enqueue through an outbox, delays, periodic and unique jobs); it is added only if measurements show PostgreSQL as the bottleneck. The measurements so far ([Benchmarks §1](benchmarks.md#1-job-queue-river-and-a-redis-queue)) found River with a tuned cooldown on par with a Valkey Streams queue in throughput, both bound by the PostgreSQL transactions that enqueue, and a transactional Redis queue (through an outbox) with the same tail latency as River.

---

## 10. Documents (libs/documents)

* Invoices, credit notes, payment receipts and payment requests are rendered by **Typst** run as a child process with the document's data as JSON input; templates and fonts are embedded in the binary and written to a private directory at startup.
* Output is PDF/A-3b; e-invoices embed their XML (Factur-X / ZUGFeRD CII) as an attachment. UBL 2.1 and CII XML are also served on their own.
* Fonts: the binary embeds Inter (SIL OFL) for the Latin-script locales. The templates fall back to Noto Sans CJK SC / Noto Sans SC for zh-CN and Noto Sans CJK TC / Noto Sans TC for zh-TW, which are not embedded: the renderer searches the system font directories (or `Options.FontPaths`), and the container image installs `fonts-noto-cjk`. A zh-CN or zh-TW document rendered without one of these fonts fails with `documents.ErrMissingFont` rather than producing missing glyphs. Text in other scripts that no font covers (customer data) still renders, as a plain PDF with a warning.
* Documents are stored through the `BlobStore` port (`libs/documents/blob`): the local disk, any S3-compatible service (AWS S3, MinIO, R2) or Google Cloud Storage through its S3 interoperability API (`TANVO_BLOB_BACKEND`). Every stored file has a permanent link, `TANVO_API_URL/files/<token>` signed with a key derived from `TANVO_SECRET_KEY`, that redirects to a short-lived download URL (`TANVO_BLOB_URL_TTL`): a presigned URL of the bucket, or `TANVO_API_URL/blobs/…` for the local disk. The links are what the API, the emails and the integrations hand out (invoice `file_url`, HubSpot's invoice file, the payment request email, Flutterwave's logo). Without a backend no document is rendered: the documents jobs succeed without files and the emails go without attachments or links.
* `libs/billing/docgen` drives generation. The `documents` queue runs `documents.generate_invoice`, `documents.generate_credit_note` and `documents.generate_payment_receipt`: each renders the UBL XML when the billing entity issues e-invoices and it is missing, then the PDF unless `TANVO_DISABLE_PDF_GENERATION` (with the CII XML embedded for e-invoicing), stores both, emits `invoice.generated`, `credit_note.generated` or `payment_receipt.generated` with its activity log, and, when asked, enqueues the document's email. Existing files are kept unless the job is forced (the admin regeneration), which replaces them and deletes the old ones. A failure of the renderer or the blob store is retried 6 times; a draft or a missing document fails for good.
* `mail.send_document` (on `default`) renders a missing PDF, composes the invoice, credit note or payment receipt email with the PDF attached (unless PDFs are disabled) and its link, honours the billing entity's email settings and the resend's recipients, sends it and records `email.sent` (sent, resent or failed, with the email and the document). A receipt whose files are not ready is retried 8 times, an SMTP 4xx reply 25 times, a timeout or broken connection 6 times; the failure is logged only after the last attempt. The payment request email links each invoice's PDF, rendering it first. Completed data exports are stored in the blob store and emailed to their requester.
* Rendering runs in the `documents` queue; in Tanvo Cloud a dedicated Deployment runs that queue. Typst (`TANVO_TYPST_PATH`) is required whenever a blob backend is configured.

---

## 11. Webhooks (libs/webhooks)

* **Outbound**: each organization has webhook endpoints; every domain event that is subscribed is delivered as a River job with retries and exponential backoff, signed per the Standard Webhooks specification, with delivery attempts recorded and replayable.
* Deliveries are kept 90 days: the daily clean-up (`clock.clean_webhooks`) enqueues one purge job per organization with endpoints, which deletes its deliveries last updated before the cutoff, 1 000 per transaction, under the organization's row-level security. A sweep every 5 minutes (`clock.sweep_webhooks`) enqueues the due deliveries whose job was lost.
* **Inbound**: provider webhooks are verified, stored and processed by jobs; failures are retried and kept for inspection.
* Private network targets are refused unless explicitly allowed (SSRF protection).
* **Streaming destinations** (parity §1.40): an operator-configured destination (`streaming_destinations`, written in SQL; there is no API, as in lago-api) claims event types, one destination per type and organization, and may exclude plans from the full-usage event. When a customer's wallet balances are refreshed, `libs/billing/streaming` produces `customer_usage.refreshed.v1` (inline after commit, from the usage the refresh computed) and `customer_full_usage.refreshed.v1` (a `streaming.deliver_event` job on the `streaming` queue, one attempt). A delivery lock per organization, customer and type (`streaming_delivery_locks`, held 10 minutes) drops a refresh while a delivery waits and logs it `superseded`. Records go through the `port.StreamProducer` port, implemented by `libs/webhooks/kinesis`: a Kinesis `PutRecord` client signed with SigV4, assuming each destination's role through STS from the workers' ambient AWS identity (environment, web identity, container or instance credentials), through `TANVO_STREAMING_INTERMEDIATE_ROLE_ARN` when set, with the destination's partition key. Every delivery is logged with `log/slog` with an outcome: `delivered`, `skipped`, `failed`, `superseded`, `throttled` or `dropped`.

---

## 12. Providers (providers/*)

Each provider is a Go module implementing ports of `libs/core`:

| Port | Providers |
| :--- | :--- |
| `PaymentProvider` (customers, payment methods, checkout, charges, refunds, webhooks) | Stripe, Adyen, GoCardless, Cashfree, Flutterwave, Moneyhash |
| `integration.TaxGateway` (quotes, reports, voids, negations, refunds) | Anrok, Avalara |
| `integration.AccountingGateway` / `CRMGateway` (contacts, items, invoices, credit notes, payments, CRM records) | NetSuite, Xero, HubSpot; Salesforce (connection only) |
| `IdentityProvider` (OIDC) | Google, Okta, Entra ID, generic OIDC |
| `x402.Facilitators` (verify, settle, supported) and `x402.ChainReaders` (EVM and Solana JSON-RPC) | Coinbase CDP (`providers/x402`) |

Integrations call the vendors' APIs directly; Tanvo does not depend on an integration broker.

### 12.1 Payment providers

`port.PaymentProvider` is `payment.Gateway`, composed of six capabilities: `ConnectionGateway` (validation, webhook endpoint registration and refresh), `CustomerGateway` (create, update, remove), `MethodGateway` (list, default, details, set default, detach, setup URL), `ChargeGateway` (payment, authorization, status, cancel, payment URL and its expiry, reference update), `RefundGateway` and `WebhookGateway` (signature verification and parsing into typed `payment.Event`s); `FundingGateway` is optional and found by type assertion. apps/server builds a `port.PaymentProviderSet` keyed by vendor.

* Every call takes the `payment.Connection` (organization, integration, settings and decrypted secrets); adapters hold no per-connection state.
* Idempotency keys come from the domain: a payment's from its payable and payment ID (`PaymentParams.IdempotencyKey`), a refund's is the credit note ID (mandatory), a customer's is its ID and update time.
* Errors are `*payment.ProviderError` with a `payment.ErrorKind` and a class, `payment.ErrRejected` (final: card declined, invalid request, not found) or `payment.ErrRetryable` (rate limits, outages, conflicts; the caller's job retries with the same key); `payment.ErrAuthentication` marks a connection whose credentials fail. Errors of the adapter itself (missing country, no payment method) pass through unclassified.
* Adapters keep provider objects out of the domain: results carry the provider's status, the mapped `payment.State` and, for `requires_action`, the next-action URL. Webhook events carry `payment.Refs` read from the metadata (`tanvo_*` keys); resolving them against records is apps/server's.
* Each adapter rate-limits per connection, and instruments its HTTP client with the injected OTel providers (spans carry the organization and integration IDs; metrics do not).

### 12.2 Tax, accounting and CRM integrations

`port.IntegrationProviders` is a `port.IntegrationProviderSet` keyed by vendor. Every adapter is an `integration.Gateway` (vendor, connection validation) and implements the gateway of its category: `TaxGateway` (Anrok, Avalara: quotes, reports, voids, negations and refunds of tax transactions, Avalara's company lookup), `AccountingGateway` (NetSuite, Xero: contacts, items and accounts, invoices, credit notes and payments; NetSuite's subsidiaries through `SubsidiaryLister`) or `CRMGateway` (HubSpot: the custom objects and properties, companies or contacts, invoice and subscription records and their associations). Salesforce's adapter only validates the connection: the Salesforce package reads Tanvo's API. `OAuthGateway` connects Xero, HubSpot and GoCardless's payment connections by OAuth 2.0 with the installation's applications (§13.5).

* `libs/billing/integrations` orchestrates them. Credentials are sealed with the installation's secret box (`auth.SecretBox`) and never returned, except the webhook secrets Tanvo generates for GoCardless and Flutterwave. `StartOAuth` keeps a random state and the redirect URI with the connection's secrets until `CompleteOAuth` exchanges the code; the adapters store refreshed grants at once through the service (`integration.ConnectionStore`).
* A connection queues its follow-up jobs in its transaction: items fetched for accounting, objects deployed and the account saved for HubSpot, the webhook endpoint registered for payment providers.
* The syncs are queued with the webhooks that start them: `integrations.Service.Triggers` wraps the webhook emitter of the billing and payments services, so `invoice.created`, `credit_note.created`, `subscription.started` and the others queue the provider's sync in the same transaction. Every synced record is an `integration.Resource` (the provider's ID per invoice, credit note, payment or subscription).
* `integrations.Taxes` is the billing engine's `kernel.TaxProvider`: drafts and previews are quoted (Anrok's answers kept in the cache, §13.6), finalized invoices and credit notes reported, voided invoices voided or negated.
* Each job kind has the retry rules of its lago job (`integrations.RetryRules`: request limits, provider failures, timeouts after which NetSuite is searched before the record is created again, incomplete documents); other errors fail the job and deliver `integration.provider_error` or the customer error webhooks.
* Errors are `*integration.ProviderError` with an `integration.ErrorKind`; `ErrRequestLimit` and `ErrRetryable` classify what is retried, `ErrAuthentication` a connection whose credentials fail. The API answers a provider's refusal with FailedPrecondition and the provider's code, and an operation the provider lacks with Unimplemented.
* The adapters share `providers/apiclient`: one HTTP client per vendor, a rate limiter per connection (per tenant for Xero) that waits rather than fails, counted across processes on the cache server when there is one (§13.6), and the injected OTel providers.

---

## 13. Deployment

### 13.1 Roles
The single binary `tanvo serve` runs any combination of roles:

| Role | Runs |
| :--- | :--- |
| `api` | Connect/REST server, provider webhooks, document downloads |
| `worker` | River workers for the queues it is given (`--queues`) |
| `consumer` | Kafka consumers: enrichment, ClickHouse writer with in-advance charges, usage refresh |
| `all` | Everything (default for self-hosted installations); `consumer` only when Kafka brokers are configured |

`tanvo migrate`, `tanvo admin …`, `tanvo events reprocess` (§7.2), `tanvo events replay-dead-letters` (§7.1) and `tanvo version` are separate commands.

### 13.2 Self-hosted
* Minimal: `tanvo serve` + PostgreSQL. Typst and the `fonts-noto-cjk` package (zh-CN and zh-TW documents, §10) are included in the container image; installations outside it need both.
* Optional: Redpanda/Kafka + ClickHouse for high event volumes, Redis/Valkey for caches shared by the replicas (§13.6), S3-compatible storage. Kafka and ClickHouse go together: the `kafka` ingestion mode and the `consumer` role need both, while ClickHouse alone only holds the audit logs (§7.4). The supported versions are those CI tests, and older ones are not supported:

  | Service | Versions | Requirements |
  | :--- | :--- | :--- |
  | PostgreSQL | 17 or later | Required. Behind a pooler, see below |
  | ClickHouse | 25.8 or later | The native protocol (`clickhouse://`, port 9000) to one database. Its user creates and alters tables there (`tanvo migrate`), runs lightweight `DELETE` and `ALTER TABLE … DELETE` mutations, and sets per statement `max_query_size`, `max_ast_elements`, `log_comment`, `insert_quorum`, `select_sequential_consistency`, `mutations_sync` and, when configured, `max_execution_time` and `max_memory_usage`, so its settings profile must not make them read-only. A single node needs nothing more; a self-managed cluster needs a database of the `Replicated` engine, and ClickHouse Cloud is untested (§7.4). Tanvo sets no TTL on events |
  | Kafka API | Apache Kafka or Redpanda (tested: Redpanda 25.2) | The topics `events.raw`, `events.enriched`, `events.dead_letter` and `usage.refresh` (after `TANVO_KAFKA_TOPIC_PREFIX`), created beforehand or by `TANVO_KAFKA_CREATE_TOPICS`; their partitions bound the consumers' parallelism, and one subscription's events stay on one partition. The principal produces to and consumes the topics, joins the consumer groups `<TANVO_KAFKA_CONSUMER_GROUP_PREFIX>-*` and commits their offsets, lists the topics' offsets (by time too) and fetches the groups' committed offsets for the ingestion barrier (§7.1), and creates the topics when it creates them. A new group starts at the oldest record kept. Retention must outlast the longest backlog the consumers may fall behind by and the 12 hours a failing record is retried before it is dead-lettered; Kafka's default of 7 days is ample |
  | Redis or Valkey | Valkey 8.1, Redis 7.4 or later | One server, a cluster or a Sentinel-managed server. Every key has a TTL. Besides the caches it holds the only copy of the concurrency slots and the x402 reservations (§13.6), so size its memory for the caches rather than rely on eviction; persistence is not needed |

* **Behind PgBouncer.** `TANVO_DATABASE_URL` may point at PgBouncer (or another pooler) in transaction mode when `TANVO_DATABASE_DIRECT_URL` points straight at PostgreSQL. What the main pool runs is transaction-scoped: row-level-security settings use `set_config(…, true)`, billing locks are `pg_advisory_xact_lock`, and `pg_notify` is sent inside the writing transaction. Session state lives on the direct pool ("direct"): the `LISTEN` connection of the catalog changes (§7.2), River's notification listener (River queries through the main pool and listens on a direct connection, so new jobs are still picked up at once), and the migrations, which serialize on session advisory locks; each serving process keeps at most four direct connections. The concurrency slots of the integration syncs (§9) are leases written in single statements, so they go through the pooler. pgx caches named prepared statements per connection, so PgBouncer must be 1.21 or later with `max_prepared_statements` above zero; an older pooler needs `default_query_exec_mode=exec` in `TANVO_DATABASE_URL`, at a round trip per query. PgBouncer's `default_pool_size` covers the main pools (`TANVO_DATABASE_MAX_CONNS` per process); the direct connections count against PostgreSQL's `max_connections` apart.
* **Read replica.** With `TANVO_DATABASE_REPLICA_URL` set to a streaming replica of the primary, the RPCs without side effects (`idempotency_level = NO_SIDE_EFFECTS`, the Get and List methods) run their store transactions there as read-only transactions; everything else (writes, jobs, ingestion, billing, the event stores) stays on the primary. The store measures the replica's replay lag at most every second and sends these reads to the primary while it exceeds `TANVO_DATABASE_REPLICA_MAX_LAG` or the replica does not answer. Writer pinning: should a read RPC write after all, the write fails on the replica and, when nothing was sent yet, the RPC runs once more on the primary, where all its reads then go, and a warning names it. A read may trail the client's own write of an earlier request by up to the allowed lag; the replica's pool counts against its own `max_connections`
* Distributed as a container image (`apps/server/Dockerfile`; each `ee/*` service from `ee/Dockerfile`) and a Docker Compose file for one host (`deploy/compose`: PostgreSQL, the server, the console, optionally Redpanda, ClickHouse and Valkey, and Caddy for HTTPS); the console has its own image (`apps/web/Dockerfile`) or runs on Cloudflare Workers; the Helm chart `deploy/helm/tanvo`, console included, serves both self-hosted Kubernetes and Tanvo Cloud, whose cells differ only in their values.

### 13.3 Tanvo Cloud
* Kubernetes: one Deployment per role (and per heavy queue), migrations as a Job, horizontal autoscaling of `api` and `consumer`.
* **Cells**: a cell is one Tanvo installation (a PostgreSQL cluster with its River workers, its Kafka topics and its ClickHouse database) serving a set of organizations. A thin control plane holds identity and maps organizations to regions and cells; growth adds cells. A large customer can get a dedicated cell. The design of the control plane, cells, regions, routing, organization moves and releases, which keeps self-hosted Tanvo a single cell with no Cloud component, is in [Cloud](cloud.md).
* Tanvo Cloud is billed by Tanvo itself.

### 13.4 Process Wiring
`apps/server` is the only module that builds concrete implementations; `internal/app` wires one component per file (`postgres.go`, `migrate.go`, `jobs.go`, `eventstore.go`, `ingest.go`, `kafka.go`, `webhooks.go`, `mail.go`, `api.go`, `health.go`). At startup a process:

1. Loads and validates the configuration (§13.5), failing with every problem at once, and installs telemetry (§15).
2. Opens the PostgreSQL pool and, when `TANVO_CLICKHOUSE_URL` is set, the ClickHouse connection.
3. Applies the schemas (`TANVO_MIGRATE_ON_START`, the self-hosted default) or checks them and refuses to start (§5.2). The PostgreSQL event store lives in its own schema (`TANVO_EVENTSTORE_SCHEMA`, `eventstore`), apart from the store's raw event log (`public.events`); the event store qualifies every table, function and lock key with that schema (`postgres.WithSchema`), on the main pool and inside the ingestion transaction alike (`store.InPgxTx` hands the store transaction's `pgx.Tx` to the event store), so no connection changes its `search_path`.
4. Builds the store with River as its job inserter (jobs commit with the business transaction), registers the job kinds whose services are wired, and creates the River client: workers on the configured queues plus the clock queue for the `worker` role, insert-only otherwise.
5. Selects each organization's event store from its ingestion mode: PostgreSQL in postgres mode, ClickHouse in kafka mode.
6. Creates the Kafka producer when an organization ingests through Kafka or the `consumer` role runs, and for that role the enrichment (`<prefix>-enrich`: raw → enriched) and ClickHouse writer (`<prefix>-write`: enriched → ClickHouse, usage signals) consumer groups.
7. Serves HTTP on every role: `/healthz` (liveness), `/readyz` (PostgreSQL, the event store pool, ClickHouse and Kafka when used; unavailable while shutting down), `/metrics` when enabled, and on the `api` role the Connect handlers and their REST transcoding under `/v1/` (Vanguard), behind interceptors for telemetry, panic recovery, API key authentication and authorization by each RPC's access option, and protovalidate.

On SIGINT or SIGTERM it shuts down within `TANVO_SHUTDOWN_TIMEOUT`: readiness turns unavailable, the HTTP server drains, workers finish their jobs, consumers commit and stop, the API role records the API key uses it collected (also recorded every minute, in `api_key_uses`; the hourly `clock.track_api_key_usage` job applies them to the keys per organization), and the connections close.

### 13.5 Configuration
Settings are `TANVO_*` environment variables over an optional TOML file (`--config` or `TANVO_CONFIG`) whose keys are the variable names without the prefix, in lower case; the environment wins. Unknown `TANVO_*` variables and file keys are logged as warnings. Lists are comma-separated. OpenTelemetry is configured by the standard `OTEL_*` variables (§15).

| Variable | Default | Meaning |
| :--- | :--- | :--- |
| `TANVO_ROLE` | `all` | Roles of `tanvo serve` (`api`, `worker`, `consumer`, `all`); `--role` overrides it. `all` includes `consumer` only when Kafka brokers are set |
| `TANVO_ENVIRONMENT` | | `deployment.environment.name` |
| `TANVO_CELL_ID` | | The `tanvo.cell.id` resource attribute: the cell this installation is in Tanvo Cloud ([Cloud §2](cloud.md#2-topology)) |
| `TANVO_REGION` | | The `cloud.region` resource attribute: the region code of the cell (`fra`) |
| `TANVO_CELL_ADMIN_PUBLIC_KEYS` | | Comma-separated `<key id>:<public key>` Ed25519 keys whose cell admin tokens this cell accepts; set, it mounts `CellAdminService` ([Cloud §7.4](cloud.md#74-moving-between-cells)) |
| `TANVO_CLOUD_URL` | | The internal URL of Tanvo Cloud's control plane: set, this installation is a cell or the identity of Tanvo Cloud and makes its global claims there ([Cloud §3](cloud.md#3-bounded-contexts-what-is-global)) |
| `TANVO_CLOUD_TOKEN` | | The bearer token presented to the control plane; required with `TANVO_CLOUD_URL` |
| `TANVO_IDENTITY_ONLY` | `false` | Run as Tanvo Cloud's identity ([Cloud §4](cloud.md#4-identity-and-sessions)): a sign-up creates only the user, and a sign-in asks for no membership |
| `TANVO_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `TANVO_LOG_FORMAT` | `json` | `json` or `text` |
| `TANVO_HTTP_ADDR` | `:8080` | Listen address (API, health, metrics) |
| `TANVO_HTTP_READ_HEADER_TIMEOUT` | `10s` | Bound on reading request headers |
| `TANVO_HTTP_MAX_BODY_BYTES` | `8388608` | Bound on a request body |
| `TANVO_TRUSTED_PROXIES` | empty | Extra proxies (addresses or CIDR ranges, comma-separated) trusted to report the client address, besides the loopback and private ranges |
| `TANVO_SHUTDOWN_TIMEOUT` | `30s` | Bound on the graceful shutdown |
| `TANVO_METRICS_ENDPOINT` | `false` | Serve metrics in the Prometheus format at `/metrics` |
| `TANVO_DATABASE_URL` | required | PostgreSQL URL (`postgres://…`) |
| `TANVO_DATABASE_MAX_CONNS` | pgx default | Pool size |
| `TANVO_DATABASE_DIRECT_URL` | — | Direct (session) PostgreSQL URL, bypassing any pooler, for what needs session state: the `LISTEN` connections of the catalog changes and of River, and the migrations (`tanvo migrate`, `TANVO_MIGRATE_ON_START`). Set it when `TANVO_DATABASE_URL` goes through PgBouncer in transaction mode (§13.2); empty, `TANVO_DATABASE_URL` serves everything. Its pool holds two listeners and two for the migrations |
| `TANVO_DATABASE_REPLICA_URL` | — | Streaming read replica of the primary for the RPCs without side effects (§13.2); empty, the primary serves every read |
| `TANVO_DATABASE_REPLICA_MAX_CONNS` | pgx default | Size of the replica's pool |
| `TANVO_DATABASE_REPLICA_MAX_LAG` | `1s` | Replay lag beyond which the primary serves the replica's reads |
| `TANVO_DATABASE_ROW_LEVEL_SECURITY` | `false` | Set the tenant for the row-level security policies (§5.4) |
| `TANVO_MIGRATE_ON_START` | `true` | Apply the migrations at startup; otherwise check them |
| `TANVO_MIGRATE_LOCK_TIMEOUT` | `5s` | How long a migration statement waits for a lock before the migration fails, so that it does not queue the writes of the running release behind it (§5.2); `0` waits indefinitely |
| `TANVO_JOBS_SCHEMA` | `river` | Schema of River's tables |
| `TANVO_WORKER_QUEUES` | every queue | Queues of the `worker` role; `--queues` overrides it |
| `TANVO_JOBS_DISABLE_PERIODIC` | `false` | Keep the workers out of the periodic schedule |
| `TANVO_JOBS_CLOCK_CONCURRENCY` | library default | Concurrency of the clock queue |
| `TANVO_JOBS_QUEUE_CONCURRENCY` | library defaults | Comma-separated `queue=n` overrides of the workload queues' concurrency (1 to 10000), e.g. `alerts=20,wallets=5` |
| `TANVO_JOBS_SHARD_CONCURRENCY` | the queue's concurrency over its shards | Comma-separated `queue=n` workers per shard (1 to 10000), in place of the concurrency spread over the shards, e.g. `billing=10` (§9) |
| `TANVO_JOBS_FETCH_COOLDOWN` | `25ms` | Shortest interval between two fetches of a queue (1 ms to 10 s); a shard runs at most its workers per cooldown (§9) |
| `TANVO_JOBS_FETCH_POLL_INTERVAL` | `1s` | How often a queue is fetched without an insert notification (from the cooldown to 1 h) |
| `TANVO_SUBSCRIPTION_TERMINATION_ALERT_DAYS` | `15,45` | Days before its ending date a subscription gets `subscription.termination_alert` (comma-separated); empty sends none |
| `TANVO_DAILY_USAGE_SCHEDULING_JITTER` | 30 minutes | Window the daily usage computations of one hourly run are spread over |
| `TANVO_USAGE_CACHE_ENTRIES` | `100000` | Charge buckets of current usage kept per server process without a cache server (§8, §13.6); `0` turns the cache off |
| `TANVO_USAGE_BUCKETS_MAX_ROWS_PER_BUCKET` | `10000` | Rows of one bucket of one subscription past which a usage bucket definition is blocked and its reads stay on the events (§7.4); `0` blocks none |
| `TANVO_USAGE_BUCKETS_IDLE_TTL` | `1080h` (45 days) | Time without a read after which the daily sweep drops a usage bucket definition (§7.4); `0` keeps them, otherwise at least `24h` |
| `TANVO_DISABLE_EVENTS_VALIDATION` | false | Leaves the hourly post-validation of events (`events.errors`) out of the schedule |
| `TANVO_INGEST_MODE` | `postgres` | Default ingestion mode, `postgres` or `kafka` |
| `TANVO_INGEST_KAFKA_ORGANIZATIONS` | | Organizations ingesting through Kafka whatever the mode |
| `TANVO_BILLING_INGEST_BARRIER_MAX_WAIT` | `1h` | Longest wait of the periodic billing of a Kafka-mode organization for the events received before its billing instant (§7.1), up to `168h`; `0` bills at once |
| `TANVO_INGEST_POSTGRES_ORGANIZATIONS` | | Organizations ingesting in PostgreSQL whatever the mode |
| `TANVO_EVENTS_MAX_PAST` | | Refuses events whose timestamp is further than this before their ingestion, as `timestamp` `value_is_out_of_range` (for example `720h`); unset or `0` turns it off. Timestamps before 1970 or from 2300 are always refused |
| `TANVO_EVENTS_MAX_FUTURE` | | Refuses events whose timestamp is further than this after their ingestion (for example `24h`, catching milliseconds sent as seconds); unset or `0` turns it off |
| `TANVO_INGEST_ENRICH_CONCURRENCY` | `4` | Enrichment concurrency of a consumer |
| `TANVO_EVENTSTORE_SCHEMA` | `eventstore` | Schema of the PostgreSQL event store |
| `TANVO_EVENTSTORE_HASH_PARTITIONS` | `4` | Hash partitions of the PostgreSQL event store, fixed at creation |
| `TANVO_CLICKHOUSE_URL` | | ClickHouse DSN (`clickhouse://…`); required by kafka ingestion and the `consumer` role |
| `TANVO_CLICKHOUSE_READ_MAX_EXECUTION_TIME` | `0` (the server's profile) | Bound of a ClickHouse read's time (usage, buckets, events), rounded up to a second; writes are never bounded (§7.4) |
| `TANVO_CLICKHOUSE_READ_MAX_MEMORY_USAGE` | `0` (the server's profile) | Bound of a ClickHouse read's memory, in bytes (§7.4) |
| `TANVO_KAFKA_BROKERS` | | Seed brokers; required by kafka ingestion and the `consumer` role |
| `TANVO_KAFKA_CLIENT_ID` | `tanvo` | Kafka client ID |
| `TANVO_KAFKA_TLS` | `false` | Connect with TLS |
| `TANVO_KAFKA_SASL_MECHANISM` | | `plain`, `scram-sha-256` or `scram-sha-512` |
| `TANVO_KAFKA_SASL_USERNAME`, `TANVO_KAFKA_SASL_PASSWORD` | | SASL credentials |
| `TANVO_KAFKA_TOPIC_PREFIX` | | Prefix of the topic names (`events.raw`, `events.enriched`, `events.dead_letter`, `usage.refresh`) |
| `TANVO_KAFKA_CONSUMER_GROUP_PREFIX` | `tanvo` | Prefix of the consumer groups |
| `TANVO_KAFKA_CREATE_TOPICS` | `false` | Create missing topics at startup |
| `TANVO_KAFKA_TOPIC_PARTITIONS` | `6` | Partitions of created topics |
| `TANVO_KAFKA_TOPIC_REPLICAS` | `-1` | Replication factor of created topics (broker default) |
| `TANVO_WEBHOOKS_ALLOW_PRIVATE` | `false` | Let deliveries reach private addresses and plain HTTP |
| `TANVO_OIDC_ALLOW_PRIVATE` | `false` | Let OIDC providers be reached at private addresses and over plain HTTP (dev mode) |
| `TANVO_STREAMING_INTERMEDIATE_ROLE_ARN` | | Role the workers assume before each streaming destination's role (role chaining); unset assumes the destination roles directly |
| `TANVO_STREAMING_KINESIS_ENDPOINT` | | Kinesis endpoint overriding the regional one (tests, LocalStack, VPC endpoints) |
| `TANVO_STREAMING_STS_ENDPOINT` | | STS endpoint overriding the regional one |
| `TANVO_WEBHOOKS_TIMEOUT` | `30s` | Bound on one delivery attempt |
| `TANVO_API_URL` | | Public API URL; payment providers deliver their webhooks to `TANVO_API_URL/webhooks/{provider}/{org_id}/{connection_id}`, registered at the provider when a connection is created; unset registers none. Invoices link their x402 payment at `TANVO_API_URL/x402/invoice_payments/<org_id>.<token>`, where agents pay it; unset renders no link and serves no payment link |
| `TANVO_GOCARDLESS_CLIENT_ID` | | Client ID of the GoCardless partner application merchants connect to by OAuth; unset, GoCardless cannot be connected |
| `TANVO_GOCARDLESS_CLIENT_SECRET` | | Its client secret |
| `TANVO_GOCARDLESS_SANDBOX` | `false` | Connect merchants through the GoCardless sandbox |
| `TANVO_X402_RPC_URLS` | | JSON object mapping a CAIP-2 network to the JSON-RPC endpoint the workers read x402 settlements through; networks left out use their public endpoint |
| `TANVO_XERO_CLIENT_ID` | | Client ID of the Xero app merchants connect their organizations to by OAuth; unset, Xero cannot be connected |
| `TANVO_XERO_CLIENT_SECRET` | | Its client secret |
| `TANVO_HUBSPOT_CLIENT_ID` | | Client ID of the HubSpot app merchants connect their portals to by OAuth; unset, HubSpot cannot be connected |
| `TANVO_HUBSPOT_CLIENT_SECRET` | | Its client secret |
| `TANVO_ANROK_DRAFT_TAXES_CACHE_TTL` | `24h` | How long Anrok's taxes of a draft invoice are kept for the same request; `0` turns the cache off |
| `TANVO_ANALYTICS_CACHE_TTL` | `4h` | How long a computed analytics report is reused (§13.6); `0` turns the cache off |
| `TANVO_CACHE_URL` | | Redis or Valkey server of every cache and of the provider rate limits (§13.6): `redis://`, `rediss://`, `valkey://`, `valkeys://` or `unix://`; unset keeps the caches in each process |
| `TANVO_CACHE_PREFIX` | `tanvo:` | Prefix of every key on the cache server, for installations sharing one |
| `TANVO_CACHE_CLIENT_SIDE_TTL` | `0` | Client-side caching (RESP3 tracking) of the cache server's entries for at most this long; `0` turns it off |
| `TANVO_CACHE_SENTINEL_USERNAME`, `TANVO_CACHE_SENTINEL_PASSWORD` | | Credentials of the sentinels of a `TANVO_CACHE_URL` with `master_set`, independent of the server's credentials in the URL |
| `TANVO_API_KEY_CACHE_TTL` | `1h` | How long the API key of event ingestion and instant fee estimates is kept on the cache server, at most until it expires; `0` turns the cache off, as does the lack of a cache server |
| `TANVO_APP_URL` | | Web console URL used in email links |
| `TANVO_MAIL_FROM` | | Sender address; required with `TANVO_SMTP_HOST` |
| `TANVO_SMTP_HOST` | | SMTP server; empty logs and drops emails |
| `TANVO_SMTP_PORT` | `587` | SMTP port |
| `TANVO_SMTP_USERNAME`, `TANVO_SMTP_PASSWORD` | | SMTP credentials |
| `TANVO_SMTP_SECURITY` | `starttls` | `starttls`, `starttls_optional`, `tls` or `none` |
| `TANVO_BLOB_BACKEND` | | Blob store of the documents, logos, quote files and data exports: `local`, `s3` or `gcs`; empty stores nothing and renders no document. Requires `TANVO_SECRET_KEY` and `TANVO_API_URL` |
| `TANVO_BLOB_LOCAL_ROOT` | | Directory of the `local` backend |
| `TANVO_BLOB_ENDPOINT` | `https://storage.googleapis.com` for `gcs` | Service URL of the `s3` backend (required), e.g. `https://s3.eu-west-1.amazonaws.com` |
| `TANVO_BLOB_REGION` | `auto` for `gcs` | Signing region (required by `s3`) |
| `TANVO_BLOB_BUCKET` | | Bucket of the `s3` and `gcs` backends |
| `TANVO_BLOB_ACCESS_KEY_ID`, `TANVO_BLOB_SECRET_ACCESS_KEY` | | Access key and secret (HMAC keys for `gcs`) |
| `TANVO_BLOB_SESSION_TOKEN` | | Session token of temporary credentials |
| `TANVO_BLOB_PATH_STYLE` | `false` | Path-style bucket addressing (MinIO) |
| `TANVO_BLOB_PREFIX` | | Key prefix inside the bucket |
| `TANVO_BLOB_URL_TTL` | `15m` | Lifetime of the download URLs the permanent file links redirect to (at most 7 days) |
| `TANVO_TYPST_PATH` | `typst` in `PATH` | Typst executable rendering the PDFs |
| `TANVO_DOCUMENTS_FONT_PATHS` | system font directories | Font directories for the scripts the embedded font does not cover (Noto CJK for zh-CN and zh-TW) |
| `TANVO_DISABLE_PDF_GENERATION` | `false` | Render no PDF and attach none to emails; e-invoice XML is still made |
| `TANVO_DISABLE_SIGNUP` | `false` | turns off self sign-up |
| `TANVO_GOOGLE_AUTH_CLIENT_ID`, `TANVO_GOOGLE_AUTH_CLIENT_SECRET` | | OAuth client of Google sign-in, redirected to `TANVO_APP_URL/auth/google/callback`; unset disables it |
| `TANVO_SECRET_KEY` | | installation secret, base64 of at least 32 bytes; HKDF-SHA256 derives the key signing customer portal tokens and the AES-256-GCM key sealing integration secrets (SSO client secrets and x402 connection credentials) from it. Unset disables the customer portal and the SSO connections, and fails every x402 facilitator call; changing it invalidates portal links and makes sealed secrets undecryptable |
| `TANVO_ACCESS_TOKEN_KEYS` | | Ed25519 keys signing the access tokens of sessions ([Cloud §4.1](cloud.md#41-signed-access-tokens)), in the form of `TANVO_SERVICE_TOKEN_KEYS`; the first signs, the others still verify during a rotation. Unset signs with a key derived from `TANVO_SECRET_KEY`, and without it with a key of the process, which suits a single process only |
| `TANVO_ACCESS_TOKEN_PUBLIC_KEYS` | | Public keys verifying access tokens signed elsewhere, such as by Tanvo Cloud's identity service, `<key_id>:<base64url key>[,…]` |
| `TANVO_SERVICE_TOKEN_KEYS` | | Ed25519 keys signing the service tokens of the enterprise services (§14.1), `<key_id>:<base64url seed>[,…]`; the first signs, the others still verify during a rotation. `tanvo admin service-token-key generate` makes one and `public` prints the public keys for `TANVO_ANALYTICS_TOKEN_KEYS` and `TANVO_MCP_TOKEN_KEYS`. Unset makes `CreateDataApiToken` and `CreateMcpToken` fail with `not_configured` |


### 13.6 Caches
Every cache sits behind one port, `port.Cache` (bytes in, bytes out, a TTL; best effort, so a failure is a miss), implemented in `libs/cache`. The choice of backend is one switch for the whole installation:

* Without `TANVO_CACHE_URL`, each cache is an in-process LRU (`cache.Memory`). Nothing is shared, so every replica warms its own caches.
* With `TANVO_CACHE_URL`, every cache lives on that one Redis or Valkey server (`cache.Valkey`, on `valkey-go`, with optional client-side caching), shared by every server process. The URL also reaches a cluster (more seed addresses in `addr`) or a Sentinel-managed server (`master_set`), over TLS with `rediss://` or `valkeys://`.

Each use keeps its namespace (`<prefix><name>:<key>`) and its own switch:

| Cache | Contents | Switch | Without a cache server |
| :--- | :--- | :--- | :--- |
| `usage` | Fees of the charge buckets of current usage, validated by the ingestion watermark (§8) | `TANVO_USAGE_CACHE_ENTRIES=0` | In-process, `TANVO_USAGE_CACHE_ENTRIES` entries |
| `analytics` | Computed analytics reports; a customer's reports of one kind are invalidated together by a version token | `TANVO_ANALYTICS_CACHE_TTL=0` | In-process |
| `anrok-draft-taxes` | Anrok's taxes of a draft invoice, keyed by the request's digest (§12) | `TANVO_ANROK_DRAFT_TAXES_CACHE_TTL=0` | In-process |
| `api-keys` | API keys of the event ingestion and instant fee estimate RPCs, keyed by the token's SHA-256, never the secret | `TANVO_API_KEY_CACHE_TTL=0` | Off |

* **Correctness does not depend on the backend.** Each cached value is either validated when it is read (the usage watermark, the analytics version) or deleted where it changes. The API key cache is the exception that needs every process to see the deletion: a key rotated or destroyed on one replica must stop working on the others at once. It therefore runs only on the shared server, and an update, rotation or destruction of a key fails, changing nothing, when the server cannot remove the key's entry (`core.ErrUnavailable`, Connect `unavailable`): the entry is removed as the last step of the change's transaction and again after the commit. Its entries live at most until the key expires, and the expiry is checked again on every read.
* **Versions.** The billing caches encode their entries with one codec (`libs/billing/internal/cachecodec`). Each key covers a fingerprint of the entry's Go type, so during a rolling upgrade, processes whose entry shapes differ never read each other's entries.
* **Stampedes.** Every cache that computes on a miss (current-usage bucket fees, analytics reports, Anrok draft tax quotes, API key lookups) shares concurrent misses on one key within a process in one computation (`golang.org/x/sync/singleflight`, one group per cache). The caller that ran it keeps its result; the others decode their own copy, and usage fees get fresh identifiers and timestamps as on a hit. Usage computations are shared only between callers that read the same ingestion watermark. A waiter whose context ends stops waiting at once; one whose shared computation was cut short by another caller's context computes again. A waiter computes on its own after waiting a second: callers wait inside their transactions, holding a pooled connection and perhaps locks the shared computation needs (its event store read takes another connection), so the bound turns such a cycle into a delay instead of a deadlock. Across processes the same key is computed at most once per replica.
* **Compression.** On the shared server each value carries a one-byte header: values of 1 KiB or more are stored DEFLATE-compressed (BestSpeed) when that makes them smaller, raw otherwise. A value with an unknown header or that fails to decode, such as one written by an earlier version, is a miss counted under `tanvo.cache.operation="decode"` and replaced by the next write. The in-process cache stores values as they are, and the counters are plain integers.
* **Availability.** The cache is not a dependency of readiness (`/readyz`). An unreachable server does not fail the start: the client reconnects in the background with backoff, and until then every read misses and every write is dropped. What Redis or Valkey holds as the only copy fails meanwhile instead of falling back on another backend, which would count apart: the API key changes, the provider calls (a request limit, retried) and the concurrency slots (the jobs snooze), each counted in `tanvo.cache.errors` for alerting.
* **x402 reservations.** The x402 gate checks reserve each call's estimated cost on a counter per wallet (`x402:{<customer>}:reserved:<wallet>`, an hour after its last change), so that concurrent calls cannot spend the same balance; a wallet refresh claims the customer (`x402:{<customer>}:refreshing`, five minutes) before it reads the usage and, once the refreshed balances are saved, subtracts the reservations it captured and frees the claim in one script. The keys carry the customer as a hash tag so that a claim and its counters share a cluster slot. The counters live only on the shared server: without `TANVO_CACHE_URL`, or while the server fails, a gate check passes only when the wallet covers 1,000 estimated calls, as Lago's does without a Redis cache.
* **Telemetry.** `tanvo.cache.reads` (attributes `tanvo.cache.name`, `tanvo.cache.result`) and `tanvo.cache.errors` (`tanvo.cache.operation`), plus the client's spans and metrics through `valkeyotel`.
* **Not cached.**
  * The price lookup of a subscription's charges is built from the charges the billing engine has already loaded.
  * Lists use cursor pagination, so there are no counts to cache.
  * Jobs stay in River on PostgreSQL (§9).
* **Counters.** The provider rate limits (§12) are counted on the same server, under `rate-limits:`, with one atomic increment per fixed window (`Valkey.Incr`), so that the replicas together keep to each vendor's limit. Unlike a cache, a failed increment is an error, and the call fails as a request limit retried after five seconds (`apiclient.CodeUncounted`): with a shared server set, it is the only count.
* **Slots.** The concurrency slots (`port.Slots`, §9) are leases on the same server: one sorted set per slot name under `slots:`, whose members are random holder tokens scored by their expiry on the server's clock, changed by single-key Lua scripts (cluster-safe). When `TANVO_CACHE_URL` is set these are the only slots, with no fallback to PostgreSQL; without it they are rows of `concurrency_slots`.

---

## 14. Enterprise Edition (ee/)

Features behind Lago's premium license (progressive billing, wallets' advanced rules, integrations, e-invoicing, …) are part of the AGPL core with no gate. Only what Lago runs as private cloud services is implemented as enterprise services under ELv2, each a separate process that uses `libs/proto` contracts and read-only data (PostgreSQL views or ClickHouse), plus a schema of its own for derived data where a service needs one (§14.1):

* Analytics and dashboards (MRR movements, revenue streams, prepaid credits, usage, revenue recognition), replacing Lago's private Data API and Superset.
* An MCP server exposing Tanvo's API as tools, generated from the `libs/proto` descriptors (§14.2).
* The billing assistant: an AI agent over a pluggable model provider, calling the API through the MCP server's tools and tokens, replacing Lago's finance assistant and AI conversations (§14.3).
* Warehouse sync: copying the core's read-only export views, with their deletion tombstones, to customer data warehouses, replacing Lago's private data pipeline (§14.4, [Feature Parity §1.43](parity.md#143-data-exports)).
* Customer-success tooling and the other private services listed in [Feature Parity §1.50](parity.md#150-lago-gates-and-their-tanvo-placement).

Self-hosted installations enable them with an offline-verifiable license key (Ed25519-signed); Tanvo Cloud enables them per plan. The AGPL core contains no license checks; it only issues the short-lived tokens these services accept. The order and design of each service are planned in [Roadmap §5](roadmap.md#5-phase-7-plan-what-lago-keeps-closed).

### 14.1 Analytics Deployment

`ee/analytics` builds the `tanvo-analytics` binary: a stateless HTTP server of the Data API (`tanvo.dataapi.v1.DataApiService`, over Connect, gRPC and REST) that also refreshes its derived data, run as one or more replicas beside `tanvo serve`.

```
clients ─▶ ingress ─┬─ /v1/*            ─▶ tanvo serve (api)      issues Data API tokens
                    └─ /v1/data_api/*   ─▶ tanvo-analytics        verifies them with the core's public keys
                                              │ reads exports_* views  (replica when configured)
                                              └ reads and writes the analytics schema (primary)
```

* **Routing and authentication.** The ingress routes `/v1/data_api/` (and the Connect path `/tanvo.dataapi.v1.DataApiService/`) to `tanvo-analytics` under the same host, so the console and API clients see one API. A caller first calls `AnalyticsService.CreateDataApiToken` on the core (`POST /v1/analytics/data_api_tokens`) with its session or API key. The token lives 15 minutes and names the organization, the caller (`user:<id>` or `api_key:<id>`) and the caller's Data API permissions (`data_api:read`: the admin and finance roles, and API keys granted the `analytic` resource). It is the deterministic encoding of `tanvo.access.v1.ServiceTokenClaims` and its Ed25519 signature, signed by the first key of `TANVO_SERVICE_TOKEN_KEYS` (`tanvo admin service-token-key generate`). `tanvo-analytics` verifies it offline with the public keys of `TANVO_ANALYTICS_TOKEN_KEYS` (`tanvo admin service-token-key public`), so it never sees an API key, a session or the core's secrets, and the core never proxies Data API traffic. Without signing keys the RPC fails with `not_configured`.
* **Reading the core.** A dedicated PostgreSQL role connects to the core database. `tanvo admin grant-analytics <role>` creates the `analytics` schema owned by it and grants `SELECT` on the `exports_*` views and, since the views are `security_invoker`, on the columns of the tables they read, never on the others (API keys, integration secrets). The command refuses superusers, roles that bypass row-level security and owners of the core tables. Every transaction sets `tanvo.organization_id` to the token's organization, so row-level security applies as in the core (§5.4); the token's organization must be a UUID. Row-level security is defense in depth here: a role with these grants could set the wildcard itself, so the role's credentials are as sensitive as the core's. With `TANVO_ANALYTICS_REPLICA_URL` the reports read a replica, so they never compete with billing writes.
* **Its own schema.** MRR movements need each subscription's MRR on any day, and revenue recognition needs each fee spread over its service period. The service therefore owns the `analytics` schema, the only place it writes: each subscription's MRR as intervals of constant MRR per currency (a fee changes it, a termination ends it), recognition schedules per fee, a catalog of the plans seen (so that reports keep the code and name of plans deleted since), and each organization's refresh state. All are derived data, never altered by hand. An organization is built on its first report, in one transaction; every `TANVO_ANALYTICS_REFRESH_INTERVAL` (5 minutes by default) the service rebuilds the organizations whose core data changed since, by the views' `updated_at` watermarks and the deletion records ([Feature Parity §1.49](parity.md#149-platform-services)). `tanvo-analytics rebuild --organization <id>` rebuilds one on demand. The schema has its own migrations under `ee/analytics/store/migrations`, applied by `tanvo-analytics migrate` and at start-up. It never alters the core's schema, and the core never reads it. Its writes go to the primary; a report right after a build reads the primary too, since the replica may lag.
* **Reports.** The intervals answer MRR and MRR by plan, the schedules revenue recognition; the views answer revenue streams, prepaid credits and invoiced usage directly, and the daily usage increments (`exports_daily_usages`) answer usage. Their definitions are in [Domain §25](domain.md#25-data-api-reports). Amounts are exact decimals.
* **Self-hosted.** Without a license nothing changes: `tanvo serve` and PostgreSQL, with the core's analytics (§13.6, [Feature Parity §1.44](parity.md#144-analytics)). With one, the deployment adds the `tanvo-analytics` service with its license key (`TANVO_LICENSE_KEY`), checked by `ee/license` at start-up and daily. It refuses to start without a valid key, and answers `Unavailable` once the key expires.
* **Tanvo Cloud.** One `tanvo-analytics` Deployment per cell, next to the cell's replica; its `analytics` schema lives in the cell's PostgreSQL cluster.
* **Telemetry.** The service follows §15: the OTel SDK configured by the `OTEL_*` variables, RPC spans and the `rpc.server.call.duration` histogram, a span per rebuild, and JSON logs bridged to OTel; organization IDs go on spans and logs only.

| Variable | Use |
| :--- | :--- |
| `TANVO_ANALYTICS_DATABASE_URL` | The core database's primary, as the analytics role (required) |
| `TANVO_ANALYTICS_REPLICA_URL` | A replica serving the reports (optional) |
| `TANVO_ANALYTICS_TOKEN_KEYS` | The core's service token public keys, `<key_id>:<base64url key>,…` |
| `TANVO_LICENSE_KEY` | The license key |
| `TANVO_ANALYTICS_LISTEN` | The listen address, `:8090` by default |
| `TANVO_ANALYTICS_REFRESH_INTERVAL` | The refresh interval, `5m` by default |
| `TANVO_LOG_LEVEL` | `debug`, `info` (default), `warn` or `error` |

### 14.2 MCP Deployment

`ee/mcp` builds the `tanvo-mcp` binary, which serves Tanvo's API as [Model Context Protocol](https://modelcontextprotocol.io) tools. It runs stateless as one or more replicas beside `tanvo serve` (`tanvo-mcp serve`, Streamable HTTP at `/mcp`). A member can also run it on their own machine as a local server of their MCP client (`tanvo-mcp stdio`).

```
MCP client ─▶ ingress ─┬─ /v1/*  ─▶ tanvo serve (api)   issues MCP tokens, authorizes every call
                       └─ /mcp   ─▶ tanvo-mcp           verifies the token, calls the core with it
```

* **Tools.** The tools are generated at start-up from the descriptor set that `libs/proto` embeds with its doc comments. There is one tool per public unary RPC of the core: an RPC with an HTTP route and an access rule that names a permission (not anonymous, portal or session-only). Each tool is named after the method in snake_case (`list_plans`). Its input schema is the request message in the JSON mapping, with proto field names; output-only fields are left out, and fields required by protovalidate are marked required. Its description is the method's doc comment, followed by the RPC, its route and the permission it needs. RPCs without side effects (`NO_SIDE_EFFECTS`) are marked read-only, and deletes, terminations and voids destructive. The Data API (served by `tanvo-analytics`), the RPCs that mint tokens and the writes of access management are not tools. `TANVO_MCP_DOMAINS` narrows the tools to some API domains (`catalog,customer,invoice`) for clients that handle few tools; `tanvo-mcp tools` lists them.
* **Tokens.** A member creates an MCP token in the console or with `ServiceTokenService.CreateMcpToken` (`POST /v1/mcp_tokens`, permission `ai_conversations:create`). The token is valid for one day by default and at most 30 days, and is read-only unless created with `allow_writes`. It is a service token (§14.1) with audience `mcp`, subject `user:<id>` and the permissions `mcp:read` and, with writes, `mcp:write`. `tanvo-mcp` verifies it offline with `TANVO_MCP_TOKEN_KEYS` and lists the write tools only when it carries `mcp:write`. It calls the core's Connect API with the same token, so the core decides every call: it resolves the member on each request (a removed member's tokens stop working at once), applies the member's role, refuses writes to a read-only token (`read_only_token`), and refuses writes to `tanvo.access.v1` (API keys, roles, members, invites, SSO) to every MCP token, so that a prompt injection cannot grant an agent lasting access. API keys cannot mint MCP tokens, and MCP tokens cannot mint tokens. There is no list of tokens to revoke one by one: a token ends with its expiry, the member's removal or the rotation of the signing keys.
* **Calls.** A call turns the arguments into the request message with `protojson` (unknown fields are refused) and calls the core over Connect with dynamic messages. It returns the response as JSON with the proto field names. An error is a tool result marked as an error (`invalid_argument: …`, or the arguments' error with a pointer to the schema), so the model can correct itself.
* **Self-hosted.** Without a license nothing changes. With one, the deployment adds `tanvo-mcp` with `TANVO_LICENSE_KEY`, checked by `ee/license` at start-up and daily. It refuses to start without a valid key, and answers `503` (HTTP) or an error result (stdio) once the key expires.
* **Telemetry.** §15: a span per tool call (`tools/call <tool>`, with `gen_ai.tool.name` and the organization), the `mcp.server.operation.duration` histogram by tool and error type, HTTP spans in and out with trace propagation to the core, and JSON logs bridged to OTel. Over stdio the logs go to stderr, and the SDK is off unless an OTLP endpoint or exporter is configured.

| Variable | Use |
| :--- | :--- |
| `TANVO_MCP_CORE_URL` | The core's API URL, such as `https://api.tanvo.example` (required) |
| `TANVO_MCP_TOKEN_KEYS` | The core's service token public keys, `<key_id>:<base64url key>,…` (`serve`; `stdio` verifies its token with them when set) |
| `TANVO_MCP_TOKEN` | The MCP token of the client (`stdio`) |
| `TANVO_MCP_DOMAINS` | The API domains offered, comma-separated; all by default |
| `TANVO_LICENSE_KEY` | The license key |
| `TANVO_MCP_LISTEN` | The listen address, `:8091` by default (`serve`) |
| `TANVO_LOG_LEVEL` | `debug`, `info` (default), `warn` or `error` |

### 14.3 Assistant Deployment

`ee/assistant` builds the `tanvo-assistant` binary, which serves the billing assistant (`tanvo.assistant.v1.AssistantService`, over Connect, gRPC and gRPC-Web; the unary RPCs also over REST). It runs as one or more replicas beside `tanvo serve`, keeps its conversations in a PostgreSQL schema of its own, and calls a model provider through [PiG](https://pi-in-go.dev), a Go agent runtime.

```
console ─▶ ingress ─┬─ /v1/*            ─▶ tanvo serve (api)    issues MCP and Data API tokens, authorizes every call
                    ├─ /v1/data_api/*   ─▶ tanvo-analytics
                    └─ /v1/assistant/*  ─▶ tanvo-assistant ──▶ model provider (Anthropic, OpenAI, Mistral, OpenAI-compatible)
                                               │ calls the core and tanvo-analytics with the member's tokens
                                               └ reads and writes the assistant schema
```

* **Authentication.** A request carries the member's MCP token (§14.2) as its bearer token, and optionally a Data API token (§14.1) of the same member in `X-Tanvo-Data-Api-Token`. `tanvo-assistant` verifies both offline with `TANVO_ASSISTANT_TOKEN_KEYS`, accepts only a member's token (`user:<id>`) with `mcp:read`, and refuses a Data API token of another member or organization. The console mints both tokens for the member when it opens the assistant. A conversation belongs to its member: no one else reads it, not even an admin.
* **Tools.** The agent gets three tools, not hundreds: `find_tools` searches the RPCs of the MCP catalog (§14.2) by keywords, `describe_tool` returns one's description and input schema, and `call_tool` calls it with the member's token. With a Data API token the Data API's RPCs are added, named with the prefix `data_api_` (`data_api_get_mrr`). The tools that write are offered only when the MCP token carries `mcp:write`; the core decides every call as for `tanvo-mcp`. A result longer than 48 KiB is cut for the model, which is told the member can export it.
* **Conversations.** `SendMessage` streams the answer: the conversation, the text as it is written, each tool call and result, and each message once saved. Every message (the member's, the assistant's, the tool results) is saved as it ends, in PiG's JSON form, so a closed stream keeps what was said and the next message replays the history. A conversation answers one message at a time: a claim of 15 minutes refuses a second one (`failed_precondition`) until the first ends. An answer stops after `TANVO_ASSISTANT_MAX_TURNS` model turns (24 by default, `resource_exhausted`), and a conversation after 600 messages. A provider's failure ends the answer with an error message saved in the conversation. A message may carry the console page the member is on (`page`: its path and title); the system prompt names it as data, so that "this customer" refers to the page, and it is not saved.
* **Exports.** `ExportResult` exports the full result behind a read-only tool call as CSV: the assistant calls the RPC again with the same arguments as the member, at the largest page size, follows `next_page_token` up to 100,000 rows, and writes one row per element of the response's list, nested fields as dotted columns; cells that a spreadsheet would read as formulas are prefixed with `'`. The file is stored in the assistant schema and served at `/v1/assistant/exports/<token>` for 7 days, as in Lago; only the SHA-256 of the 256-bit token is stored, and an hourly job deletes expired files. Unlike Lago, the file is not in the core's blob store, since an enterprise service has no access to it.
* **Model providers.** `TANVO_ASSISTANT_PROVIDER` selects Anthropic (Messages API), OpenAI (Responses API), Mistral (Conversations API) or any OpenAI-compatible Chat Completions endpoint (`TANVO_ASSISTANT_BASE_URL`, such as a self-hosted model). Each but the last has a default model. Prompt caching is short-lived; no state is kept at the provider between calls, so replicas share nothing but the database.
* **Self-hosted.** Without a license nothing changes. With one, the deployment adds `tanvo-assistant` with `TANVO_LICENSE_KEY`, checked by `ee/license` at start-up and daily. It refuses to start without a valid key, and answers `Unavailable` once the key expires. The schema has its own migrations under `ee/assistant/store/migrations`, applied by `tanvo-assistant migrate` and at start-up; the database may be the core's or another.
* **Telemetry.** §15: RPC spans and the `rpc.server.call.duration` histogram, HTTP spans out to the core, `tanvo-analytics` and the provider with trace propagation, the `gen_ai.client.token.usage` histogram by provider, model and token type, and JSON logs bridged to OTel. Prompts and answers are never logged.

| Variable | Use |
| :--- | :--- |
| `TANVO_ASSISTANT_DATABASE_URL` | The PostgreSQL database of the assistant schema (required) |
| `TANVO_ASSISTANT_CORE_URL` | The core's API URL, such as `https://api.tanvo.example` (required) |
| `TANVO_ASSISTANT_ANALYTICS_URL` | `tanvo-analytics`' URL, to answer with the Data API (optional) |
| `TANVO_ASSISTANT_PUBLIC_URL` | The origin of the export links; the core's API URL by default |
| `TANVO_ASSISTANT_TOKEN_KEYS` | The core's service token public keys, `<key_id>:<base64url key>,…` (required) |
| `TANVO_ASSISTANT_PROVIDER` | `anthropic`, `openai`, `mistral` or `openai-compatible` (required) |
| `TANVO_ASSISTANT_MODEL` | The provider's model; each provider but `openai-compatible` has a default |
| `TANVO_ASSISTANT_API_KEY` | The provider's API key (required but for `openai-compatible`) |
| `TANVO_ASSISTANT_BASE_URL` | The provider's API URL; required by `openai-compatible` |
| `TANVO_ASSISTANT_MAX_TURNS` | The model's turns per message, `24` by default |
| `TANVO_LICENSE_KEY` | The license key |
| `TANVO_ASSISTANT_LISTEN` | The listen address, `:8092` by default |
| `TANVO_LOG_LEVEL` | `debug`, `info` (default), `warn` or `error` |

### 14.4 Pipeline Deployment

`ee/pipeline` builds the `tanvo-pipeline` binary, which copies the core's export views and their deletion records to an organization's data warehouse: S3 (or an S3-compatible store) as Parquet files, BigQuery, Snowflake or ClickHouse. It runs as one process beside `tanvo serve`; a second replica is safe, as each sync runs under a PostgreSQL advisory lock.

```
tanvo-pipeline ──┬─ reads exports_* views as its role, one organization per sync
                 ├─ reads and writes the pipeline schema (syncs, cursors, copied IDs)
                 └─ writes ─▶ S3 (Parquet) │ BigQuery (load jobs) │ Snowflake (SQL API) │ ClickHouse (HTTP)
```

* **Syncs.** `TANVO_PIPELINE_CONFIG` names a JSON file of syncs. A sync copies one organization's views (all by default, or the tables it lists, such as `invoices`) to one destination every `interval` (1 hour by default, at least 1 minute), in batches of `batch_size` rows (10,000 by default). `${VAR}` in the file is replaced by the environment variable, for secrets. A destination table is named after its view without `exports_`, after an optional `table_prefix`; every sync copies `record_deletions`.
* **Reading the core.** The pipeline connects as a dedicated role prepared like the analytics role (§14.1): `tanvo admin grant-analytics <role> --schema pipeline`. Every read sets `tanvo.organization_id` in a read-only transaction, so row-level security applies.
* **Incremental copies.** Each run reads every view by `(updated_at, id)` after the sync's cursor, up to the database's clock less `lag` (5 minutes by default), writes each batch, then advances the cursor in the `pipeline` schema. Delivery is at least once: a run that fails between a write and its cursor writes the batch again. A destination table is therefore a change log: a row is written again each time it changes, and a reader keeps the copy with the latest `updated_at` for each `id` and leaves out the IDs of `record_deletions` for that table. The lag leaves transactions in progress the time to commit; a transaction that commits later than the lag with an older `updated_at` is missed until the row changes again, or until `tanvo-pipeline reset` copies everything again.
* **Deletions.** The core writes deletion records for fees, invoice subscriptions and applied taxes ([Feature Parity §1.49](parity.md#149-platform-services)); they are copied like any view. Other rows leave the views without one, such as deleted plans and billable metrics. The pipeline keeps the IDs each sync copied, and every `reconcile_interval` (24 hours by default) writes a deletion record to the destination's `record_deletions` for each ID a view no longer has, with the view's table name and the record's ID, as the core does.
* **Types.** Strings, integers, floats, booleans, timestamps (UTC, microseconds) and dates keep their types. Decimals are `Decimal(38, 15)` in Parquet, ClickHouse and Snowflake and `BIGNUMERIC` in BigQuery; a value that does not fit fails the run instead of being rounded. JSON and arrays are JSON in BigQuery, `VARIANT` in Snowflake and strings elsewhere. New view columns are added to the destination tables; dropped ones stay.
* **Destinations.** S3 writes one zstd Parquet file per batch under `<prefix>/<table>/date=<day>/`, signed with SigV4 and a key pair from the file. BigQuery appends each batch with a load job that creates the table (partitioned by the day of `updated_at`, clustered by organization and ID) and adds missing columns; it authenticates with a service account key file or the application default credentials. Snowflake inserts with the SQL API, authenticated with an RSA key pair (an unencrypted PKCS #8 key file); the user needs a warehouse and a schema it may create tables in. ClickHouse creates `ReplacingMergeTree(updated_at)` tables ordered by organization and ID, which merge the copies of a row.
* **Commands.** `serve` runs every sync on its interval and answers `/healthz`; `sync -name S` runs one sync once; `reset -sync S [-view T]…` forgets the cursors and copied IDs of a sync (or of some tables) so the next run copies them again; `migrate` applies the schema's migrations under `ee/pipeline/store/migrations`, which `serve` also applies. A sync whose organization or destination changed refuses to run until it is reset.
* **Self-hosted.** Without a license nothing changes. With one, the deployment adds `tanvo-pipeline` with `TANVO_LICENSE_KEY`, checked by `ee/license` at start-up and daily; once the key expires, runs stop and `/healthz` answers `503`.
* **Telemetry.** §15: a span per run, the `tanvo.pipeline.rows` counter by sync and table, `tanvo.pipeline.runs` by sync and outcome, the `tanvo.pipeline.run.duration` histogram, HTTP spans to the destinations, and JSON logs bridged to OTel. Organization IDs go on spans and logs only.

| Variable | Use |
| :--- | :--- |
| `TANVO_PIPELINE_DATABASE_URL` | The core database, as the pipeline's role (required) |
| `TANVO_PIPELINE_CONFIG` | The JSON file of the syncs (`serve`, `sync`) |
| `TANVO_LICENSE_KEY` | The license key (`serve`, `sync`) |
| `TANVO_PIPELINE_LISTEN` | The health check's listen address, `:8093` by default |
| `TANVO_LOG_LEVEL` | `debug`, `info` (default), `warn` or `error` |

The file holds `lag` and `reconcile_interval` (durations such as `"5m"`) and the `syncs`:

```json
{
  "syncs": [{
    "name": "acme-bigquery",
    "organization_id": "0b5f…",
    "interval": "30m",
    "views": ["invoices", "fees", "credit_notes"],
    "destination": {"bigquery": {"project": "acme-data", "dataset": "billing", "location": "EU",
                                 "credentials_file": "/secrets/bigquery.json"}}
  }]
}
```

A destination is one of `s3` (`bucket`, `prefix`, `region`, `endpoint`, `access_key_id`, `secret_access_key`, `session_token`, `path_style`), `bigquery` (`project`, `dataset`, `location`, `credentials_file`), `snowflake` (`account`, `user`, `private_key_file`, `role`, `warehouse`, `database`, `schema`) and `clickhouse` (`url`, `database`, `user`, `password`).

---

## 15. Security and Observability

* Secrets are encrypted with AES-256-GCM envelopes; data keys are encrypted by a key from configuration or a KMS. Today `auth.SecretBox` seals integration secrets with one AES-256-GCM key derived from `TANVO_SECRET_KEY` (HKDF-SHA256), with the organization ID as additional data; envelopes and KMS keys come later.
* Security-relevant actions (sign-ins, key creation, role changes) are written to the security log.
* **Observability follows OpenTelemetry** for traces, metrics and logs:
  * Libraries depend only on the OTel API and take their `TracerProvider` and `MeterProvider` through constructor options, no-op by default; only `apps/server` and the `ee/*` binaries import the SDK and the exporters (enforced by depguard) and install the global providers.
  * The SDK is configured by the standard `OTEL_*` environment variables (`OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_EXPORTER_OTLP_*`, `OTEL_TRACES_SAMPLER`, …). OTLP over gRPC or HTTP is the default exporter; a Prometheus `/metrics` endpoint is an optional metric reader for pull-based setups.
  * The resource carries `service.name` (`tanvo`), `service.version`, `service.instance.id`, `deployment.environment.name` and the process role (`tanvo.role`); Kubernetes attributes come from the environment or the Collector.
  * Instrumentation uses maintained instrumentation libraries and the semantic conventions: `otelhttp` and a Connect interceptor emitting the RPC semantic conventions for the API, `otelpgx` for PostgreSQL, `kotel` for franz-go, River's OpenTelemetry middleware, spans around ClickHouse statements (`clickhouse.WithTracerProvider`: `db.system.name`, `db.operation.name`, `db.collection.name` and the parameterized `db.query.text`) and provider calls. Names and units follow the semantic conventions (`http.server.request.duration` in seconds); Tanvo's own instruments and attributes use the `tanvo.` prefix (`tanvo.jobs.duration`, `tanvo.ingest.records`).
  * The ingest consumers (§7.1) report, besides kotel's client metrics: `tanvo.ingest.records` (counter, `{record}`), the records by consumer group (`messaging.consumer.group.name`), outcome (`tanvo.ingest.outcome`: `done`, `retry` or `dead`) and, for the last two, `error.type`, the dead letter code bounded to the known codes (`other` beyond them); `tanvo.ingest.consumer.lag` (gauge, `{record}`), the records of a topic (`messaging.destination.name`) the group has not committed, read with kadm every 15 seconds by each process that runs the consumer, so the series of one group agree and are aggregated with max; `tanvo.ingest.retry.age` (gauge, `s`), the age from its ingestion of the oldest record the consumer retries, zero when none, which alerts before the 12-hour limit dead-letters it.
  * The workers report `tanvo.billing.ingest_barrier.overruns` (counter, `{job}`): the periodic billings of Kafka-mode organizations that ran at the end of their maximum wait without the ingestion barrier (§7.1); any increase deserves an alert.
  * Context propagates as W3C Trace Context and Baggage, also across asynchronous boundaries: Kafka record headers and job metadata carry the `traceparent`. A consumer or job span is a child of the producing span when it handles one request's work, and has a span link to it for batches, fan-outs and periodic jobs.
  * Logs are `slog` records written as JSON to stdout and bridged to OTel logs (`otelslog`), carrying `trace_id` and `span_id`; the organization, request and job IDs are attributes.
  * The organization ID is an attribute of spans and logs (`tanvo.organization.id`) but never of metrics: metric attributes are bounded (role, queue, kind, status, provider). Per-tenant analysis uses traces and exemplars.
  * API keys, credentials, payment details, personal data and event properties are never written to span, metric or log attributes.
  * Other backends (Sentry, Datadog, …) are reached through the OTel Collector, not through vendor SDKs.
  * Health (`/healthz`, `/readyz`) is separate from telemetry: readiness checks PostgreSQL, the event store pool and, when used, ClickHouse and the Kafka connection (§13.4).
