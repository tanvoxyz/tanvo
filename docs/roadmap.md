# Tanvo Roadmap

> English | [简体中文](roadmap.zh-CN.md)

> Related: [Architecture](architecture.md) · [Domain Model](domain.md) · [Parity](parity.md) · [Development](development.md) · [Testing](testing.md) · [AGENTS.md](../AGENTS.md)

---

## 1. Principles

* **Bottom-up.** Pure libraries first, so the lago-api specs with the most cases are ported against code without I/O; each layer is complete and tested before the next one builds on it.
* **Complete parity.** Every non-deprecated lago-api feature is implemented ([Parity](parity.md)); a phase is done when its rows in Parity are marked done, not when a subset works.
* **Always runnable.** From phase 3 on, `apps/server` starts and the end-to-end tests exercise what exists.

## 2. Phases

| Phase | Contents | Completion criteria | Status |
| :--- | :--- | :--- | :--- |
| 0. Foundations | Monorepo, Nx plugins, mise, lint rules, licenses, documents, CI | `pnpm nx run-many -t build test lint` passes in CI | Done |
| 1. Pure libraries (L0/L1) | `libs/money`, `libs/period`, `libs/expression` (Rust → WASM, Go host), `libs/pricing`, `libs/metering` (with the in-memory store and `storetest`), `libs/tax` | Every pure spec of their areas ported or listed as skipped with a reason | Done |
| 2. Domain core (L2) | `libs/core` (entities, repository interfaces, services' contracts), `libs/billing` (invoice generation, fees, credits, coupons, wallets, progressive billing, credit notes, commitments, thresholds, prorations, upgrades and downgrades) | Billing specs ported as pure decisions over in-memory repositories | Done |
| 3. Infrastructure (L3) | `libs/proto` (API contracts), `libs/store` (PostgreSQL schema, sqlc, RLS), `libs/eventstore` (PostgreSQL, ClickHouse), `libs/ingest` (HTTP batch, Kafka/Redpanda), `libs/jobs` (River, schedules), `libs/webhooks`, `libs/documents` (Typst, Factur-X/UBL), `libs/mail`, `libs/auth` | Conformance suites pass on every implementation; documents' golden tests pass | Done |
| 4. Server (L4) | `apps/server`: Connect + REST (Vanguard), OpenAPI, roles api/worker/consumer/all, configuration, health, metrics, migrations | End-to-end tests of every API resource and of a full billing cycle | Done |
| 5. Providers | Payment providers (Stripe, Adyen, GoCardless, Cashfree, Flutterwave, Moneyhash), accounting/CRM/tax integrations, streaming destinations | Recorded-fixture tests per provider; webhooks end to end | Done |
| 6. Console | `apps/web`: the administration console on the Connect API, customer portal | Feature coverage matching the API | Done (§3) |
| 7. Enterprise and Cloud | `ee/*` services (analytics, assistant, MCP, revenue recognition, …), cells, RLS hardening, Helm charts | Cloud deployment runs the end-to-end suite | In progress: `ee/license`, the Data API contracts and tokens, `ee/analytics`, `ee/mcp`, `ee/assistant`, `ee/pipeline`, cells, the Helm charts and `ee/cloud` are done (§5, [Cloud](cloud.md#13-implementation-plan)); the Cloud is not deployed yet |
| 8. Beyond parity | The improvements of §4, learned from OpenMeter and Flexprice | Each one has its own design decision, tests and Parity row (marked as a Tanvo addition) | In progress: the items found necessary are done (§4) |

## 3. Current Status

* Phases 1–5, the backend port of lago-api v1.55.0, are done, and the baseline moved to v1.57.0 on 2026-11-30 with every change between the releases triaged and the needed ones implemented, in the API and the console ([Parity](parity.md#alignment-baseline)). Every non-deprecated feature has its Tanvo module and is marked `done` in [Parity](parity.md), except the Enterprise (`ee/*`) rows of phase 7.
* Every upstream spec case of the ported areas is either ported with its `source:` citation or skipped with a reason, as `tools/speccov` checks (0 uncovered).
* `apps/server` runs every API resource over Connect and REST, the jobs and periodic schedule, ingestion in PostgreSQL and Kafka modes, documents, email, webhooks, payment providers, integrations and streaming destinations. End-to-end scenarios against PostgreSQL, ClickHouse and Redpanda containers cover billing cycles, charge models, progressive billing, prorations, credit notes, dunning, documents, ingestion, expressions, usage buckets and the providers.
* `pnpm nx run-many -t buf-lint lint tidy-check build test` passes on all 38 projects in CI, and the generated code and WASM module match their sources.
* Phase 8: the items of §4 found necessary are done (Kafka operations, migration safety, the ingestion barrier before periodic billing); the others are deferred or not adopted, with the reasons in §4.
* Phase 6 (console) is done: `apps/web` covers every page of the Lago front-end except staff administration and the legacy analytics page, with the customer portal and the documentation site, in three languages ([Parity §1.51](parity.md#151-console), [Web](web.md)). The API gaps the pages work around are listed there. Phase 7 has started: `ee/license`, the Data API contracts and service tokens, `ee/analytics`, `ee/mcp`, `ee/assistant` and `ee/pipeline` are done (§5); Tanvo Cloud's phases 0 to 3 and item 4.1 are built ([Cloud](cloud.md#13-implementation-plan)): cells, organization moves, the cell's Helm chart, `ee/cloud` (control plane, directory, registries and placement, regional routers, move orchestration, self-billing) with its chart, and the console's Cloud pages. The first regions (items 4.2 and 4.3) are not deployed yet.

## 4. After Parity: Lessons from OpenMeter and Flexprice

Porting lago-api comes first. The items below come from a study of OpenMeter (`openmeterio/openmeter`, Apache-2.0) and Flexprice (`flexprice/flexprice`) in October 2026, and are implemented in phase 8, once the port is complete and tested. Only ideas are taken: OpenMeter's code relies on `float64`, Ent and a CGO Kafka client, and Flexprice's billing logic (`internal/ee/`) is under a proprietary license whose code must not be copied.

Two lessons were applied at once because they are lago-api's own current design: one enriched row per event with charge filters matched at query time, and 15-minute usage buckets ([Architecture §7.2, §7.4](architecture.md#72-enrichment)).

| # | Improvement | Source | Lands in |
| :--- | :--- | :--- | :--- |
| 1 | Every billing usage query takes an ingestion-time cutoff stored on the invoice, so refreshes, progressive invoices and regenerations are reproducible and late events are picked up predictably | OpenMeter | `eventstore`, `billing` |
| 2 | Delta rating: bill the period-to-date amount minus what was already billed per price component, with explicit reversal lines when a tier changes | OpenMeter | `pricing`, `billing` |
| 3 | A deterministic key per fee with a unique index; billing runs compare the target state with the stored one, so retries and reconciliation are safe | OpenMeter | `billing`, `store` |
| 4 | Preview and execution share one code path and one request type | Flexprice | `billing` |
| 5 | Retryable internal sub-states per external invoice step (tax, rendering, sync, payment) and validation issues stored on the invoice | OpenMeter | `core`, `billing` |
| 6 | Balance checkpoints (lifetime usage, wallet ongoing balance, alerts) with a grace window, invalidated from the time a late event affects | OpenMeter, Flexprice | `billing` |
| 7 | Credits consumed in expiry order, and released by expiry in the same order | OpenMeter, Flexprice | `billing` |
| 8 | Kafka operations: a dead-letter topic per consumer group, separate lanes for backfills and noisy tenants, declared topics, consumer lag metrics, partition key equal to the dedup key | OpenMeter, Flexprice | `ingest` |
| 9 | An event deletion API that refuses invoiced periods and is audited, and an event trace explaining why an event was or was not billed | Flexprice | `ingest`, `apps/server` |
| 10 | Read replicas with writer pinning: after a request, message or job writes, its reads go to the primary | Flexprice | `store` |
| 11 | Atlas migration lint in CI, test databases cloned from a template, webhook endpoints disabled after prolonged failure | OpenMeter | `store`, `webhooks` |
| 12 | Tax-inclusive prices, customer tax exemption, windowed aggregations (maximum or sum per window, e.g. GPU hours or peak concurrency) | Flexprice | `pricing`, `tax`, `metering` |

Decisions of October 2026. An item is done only where measurements or a concrete failure showed it necessary; the others wait for such evidence. Each addition is recorded in [Parity §5](parity.md#5-tanvo-additions) with what to check when porting newer lago releases.

| # | Decision |
| :--- | :--- |
| 1 | **Partly done.** The gap that matters is a Kafka backlog at a billing boundary: the periodic billing of Kafka-mode organizations now waits for an ingestion barrier ([Architecture §7.1](architecture.md#71-ingestion-paths)). A cutoff stored on each invoice is deferred: lago's draft refreshes take late events on purpose |
| 2 | **Not adopted.** It would change amounts that lago computes over the whole period |
| 3 | **Not needed.** Invoices already have unique keys and fees are replaced atomically; lago's unique indexes of in-advance fees were added instead, scoped by subscription ([Parity §4](parity.md)) |
| 4 | **Already the case.** A preview runs the billing code in a transaction that is rolled back |
| 5 | **Done:** each external step of an invoice (tax, rendering, accounting sync, CRM sync, payment) keeps the state of its last attempt (succeeded, retrying, failed) with its error, recorded after every job attempt; the API lists them and the console shows them with a retry ([Parity §5](parity.md#5-tanvo-additions)). **Already the case:** validation issues are stored on the invoice as its error details |
| 6 | **Not needed now.** If profiling shows these balances slow, the usage buckets gain weighted-sum and unique-count states first |
| 7 | **Not needed.** Lago expires whole wallets, and its consumption order is ported |
| 8 | **Done:** consumer metrics (records by outcome, lag, retry age), isolation of rejected events and dead letter replay. **Already the case:** declared topics, partition key equal to the deduplication key. **Not adopted:** a dead-letter topic per consumer group (the dead letter records its source topic). **Deferred:** lanes for backfills and noisy tenants, per-topic configurations |
| 9 | **Done:** an event deletion API that refuses events an invoice other than a draft bills, is audited and advances the ingestion watermark, and an event trace with the reason an event is not billable, both in the console's event panel ([Parity §5](parity.md#5-tanvo-additions)) |
| 10 | **Done:** with `TANVO_DATABASE_REPLICA_URL`, the RPCs without side effects read on the replica while its lag is within a bound; one that writes runs again on the primary. Jobs and messages stay on the primary, which is where their reads after a write go ([Architecture §13.2](architecture.md#132-self-hosted)) |
| 11 | **Done:** migration lint (Atlas analyzers and PostgreSQL lock checks) and the migration and query code checks in CI, a lock timeout for migrations, files without a transaction for concurrent indexes ([Development §4.1](development.md)). **Already the case:** test databases cloned from a template. **Deferred:** disabling failing webhook endpoints, which lago never does |
| 12 | **Not adopted.** Customer tax exemption is already at parity; tax-inclusive prices and windowed aggregations would add API and amounts lago does not have |

A measurement outside the list also led to a change: River's fetch cooldown capped each queue shard at 50 jobs a second, so it is now 25 ms and tunable ([Benchmarks §1](benchmarks.md#1-job-queue-river-and-a-redis-queue)).

Not adopted: Ent with automatic migrations, uber/fx, Temporal, CEL expressions, a single encryption key, roles defined in a static file, an `environment_id` column on every row, webhook payloads built at delivery time, routing events by customer.

## 5. Phase 7 Plan: What Lago Keeps Closed

A study of lago-api v1.55.0 and its front end in October 2026 sorted Lago's non-open features into three kinds. Phase 7 starts only when it is scheduled; until then this section is the plan.

**Gated but open.** The 30 `Organization::PREMIUM_INTEGRATIONS`, `License.premium?` and the feature flags guard code that is in lago-api itself: progressive billing, lifetime usage, projected usage, previews, auto dunning, manual payments, receipts, payment authorization, NetSuite, Xero, HubSpot, Salesforce, Avalara, Okta, Entra ID, custom roles, API key permissions, security logs, multiple billing entities, revenue share, order forms, wallet-targeted events, the sender address and the watermark. All of it is ported to the AGPL core with no gate ([Parity §1.50](parity.md#150-lago-gates-and-their-tanvo-placement)). `forecasted_usage` guards nothing in v1.55.0 and is not ported ([Parity §2](parity.md#2-deprecated-and-not-ported)).

**Replaced by self-contained designs.** These are services Lago hosts that a self-hosted Tanvo must not need: the license server (`LAGO_LICENSE_URL`), Nango, the OAuth proxy, Segment tracking, and CS admin with its Slack notices. They are already replaced: no license checks in the core, direct provider clients, callbacks served by `apps/server`, no telemetry from installations, and `tanvo admin` ([Parity §3.2](parity.md#32-components)).

**Logic outside lago-api.** Only the client side is public: request filters, response fields, permissions and environment variables. These become enterprise services under `ee/`. Each runs as its own process and imports only `libs/proto` and `ee/license` ([Architecture §14](architecture.md#14-enterprise-edition-ee)). Lago's computations cannot be read, so their definitions are Tanvo's own. Each is documented in [Domain](domain.md) and tested with Tanvo's own cases, since no lago spec exists to port.

| Order | Service | Replaces in Lago | Plan |
| :--- | :--- | :--- | :--- |
| 1 | `ee/license` (library) | `LAGO_LICENSE` and the license server | **Done.** An Ed25519-signed key (`tanvo1.<payload>.<signature>`), verified offline against the public keys compiled into `ee/license`. It holds the licensee, the expiry and the services it enables. Each `ee/*` service checks it at start-up and once a day (`license.Checker`) and refuses to start without a valid one. `tanvo-license` generates signing keys, signs and inspects licenses; the production signing key is kept outside the repository. Tanvo Cloud signs a key per plan |
| 2 | Contracts in `libs/proto` | The Data API's REST interface, `FinanceAssistant*` and `AiConversation*` in GraphQL | Packages `tanvo.dataapi.v1` and `tanvo.assistant.v1` (**done**), under Apache-2.0. The core issues a short-lived signed service token (**done** for the Data API: `AnalyticsService.CreateDataApiToken`, Ed25519, `tanvo.access.v1.ServiceTokenClaims`, [Architecture §14.1](architecture.md#141-analytics-deployment); and for MCP: `ServiceTokenService.CreateMcpToken`, [Architecture §14.2](architecture.md#142-mcp-deployment)). It names the organization, the member or API key and its permissions (`data_api:read`, `ai_conversations:create`). The services verify it with the core's public keys, and never receive an API key |
| 3 | `ee/mcp` | The MCP server at `LAGO_MCP_SERVER_URL` | **Done.** The `tanvo-mcp` service ([Architecture §14.2](architecture.md#142-mcp-deployment)), generated at start-up from the descriptor set `libs/proto` embeds: one tool per public RPC, its input schema taken from the request message and its description from the doc comments. Tools that write are hidden unless the token grants writes, and the core refuses access management to every MCP token. It speaks Streamable HTTP and stdio, and calls the core's Connect API with the caller's token. Tests drive it with the MCP SDK's client against a fake core |
| 4 | `ee/analytics` | The Data API (`LAGO_DATA_API_URL`), Superset and the revenue recognition dashboard | **Done**; the console draws the charts ([Parity §1.51](parity.md#151-console)). The `tanvo-analytics` service, which the ingress serves under `/v1/data_api/` ([Architecture §14.1](architecture.md#141-analytics-deployment)). It reads the core's export views (`exports_*`, [Parity §1.43](parity.md#143-data-exports)) as a dedicated PostgreSQL role (`tanvo admin grant-analytics`), from a replica when one is configured, and writes only to its own `analytics` schema: MRR intervals per subscription, recognition schedules per fee and a catalog of plans, rebuilt per organization when its data changes. It answers the Data API reports with lago's filters and granularities: MRR and its movements, MRR by plan, revenue streams and revenue by customer and by plan, prepaid credits, usage, usage amounts and invoiced usage, plus revenue recognition (invoiced, recognized and deferred revenue by period). The definitions are in [Domain §25](domain.md#25-data-api-reports). Amounts stay exact. The console draws the charts; nothing embeds Superset. Tests run the reports over seeded organizations in PostgreSQL |
| 5 | `ee/assistant` | The finance assistant (`LAGO_FINANCE_ASSISTANT_URL`) and AI conversations (Mistral and `lib/lago_mcp_client`) | **Done.** The `tanvo-assistant` service ([Architecture §14.3](architecture.md#143-assistant-deployment)): an agent loop built with PiG over a pluggable model provider: Anthropic, OpenAI, Mistral, or any OpenAI-compatible endpoint. Its tools come from the `ee/mcp` catalog as three meta-tools (find, describe, call), and `ee/analytics` answers its numeric questions through the Data API. It stores conversations and messages per member in its own schema and streams answers over Connect server streaming. A result exports to CSV behind a 7-day link, as in lago, kept in its own schema since an enterprise service cannot reach the blob store. Its tests drive the agent with PiG's faux provider; the console's Assistant page uses it |
| 6 | `ee/pipeline` | Lago's data pipeline | **Done.** The `tanvo-pipeline` service ([Architecture §14.4](architecture.md#144-pipeline-deployment)). It copies the export views and their deletion records incrementally to customer warehouses: S3 as Parquet, BigQuery, Snowflake and ClickHouse ([Parity §1.43](parity.md#143-data-exports)) |

The core needs only items 1 and 2: the token issuer and the contracts. Services 3 to 6 are independent of each other, apart from the assistant using the MCP server. They can be built by separate agents in that order.
