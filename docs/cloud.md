# Tanvo Cloud: Cells, Regions and Self-hosting

> English | [简体中文](cloud.zh-CN.md)

This document designs Tanvo Cloud as one system: the control plane, cells, regions, routing, identity, placement, organization moves, releases and the console. It also keeps self-hosted Tanvo first-class. It extends [Architecture §13](architecture.md#13-deployment). Where this document and the architecture blueprint disagree about the Cloud, this document wins and the blueprint must be corrected.

Status: **design**, written 2026-11-30. Nothing of it is built yet; [§13](#13-delivery-plan) orders the work.

## 1. Goals and Principles

### 1.1 Goals

* **Scale out by adding cells**, never by growing one database without bound.
* **Bounded failures.** A broken cell, region or release harms a known, small set of organizations.
* **Data residency.** An organization's billing data, events, documents, backups and logs stay in the region it chose.
* **Static stability.** If the control plane is down, billing, ingestion, API keys and signed-in members keep working. Only sign-up, sign-in and organization creation stop.
* **Move organizations between cells online**, with a write pause of seconds to a minute.
* **Self-hosted stays clean.** One binary and one PostgreSQL still make a complete Tanvo. No feature of the AGPL core exists only in the Cloud.

### 1.2 Principles

1. **A cell is a self-hosted installation.** A cell runs the same `tanvo serve` binary, the same migrations and the same Helm chart as a self-hosted Kubernetes install. Everything a cell needs from the Cloud arrives through ports that self-hosted wires to local implementations. The core never contains the words "cell", "region" or "control plane" in its business logic. They appear only as telemetry attributes and configuration.
2. **The Cloud is a composition of open parts, not a fork.** What only the Cloud needs (the control plane, the router, the cell operator) lives in `ee/cloud/*` under ELv2. It talks to cells only through proto contracts in `libs/proto`, as every `ee/*` service does ([Architecture §14](architecture.md#14-enterprise-edition-ee)).
3. **One code path.** When the Cloud needs a seam in the core, such as signed access tokens, routable credentials or an organization lifecycle state, self-hosted uses the same seam in-process. Nothing is tested only in the Cloud.
4. **The organization is the unit of everything.** Every business row already carries `organization_id` ([Architecture §5.4](architecture.md#54-tenancy)). Placement, routing, moves, rate limits, residency and the Cloud's own billing are all keyed by it.
5. **Globals are few, small and off the hot path.** Only identity and the organization directory are global. Billing, ingestion and the API never wait on a cross-region call.
6. **No automatic cross-region failover.** Billing must never run twice. An organization lives in exactly one cell at a time, fenced by an epoch ([§7.3](#73-fencing)).

## 2. Topology

```text
                         ┌──────────────────────── Global ────────────────────────┐
                         │  Edge: GeoDNS / anycast, TLS, WAF, the console (Workers) │
                         │  Control plane (home region, read replicas everywhere): │
                         │    identity · directory · placement · Cloud billing    │
                         └───────────────┬───────────────────────────┬────────────┘
                                         │ directory snapshot + feed │
              ┌──────────────── Region eu-central ───────────┐  ┌── Region us-east ──┐
              │ Regional router (stateless, directory in RAM) │  │       …            │
              │ Regional Kafka cluster · ClickHouse cluster   │  └────────────────────┘
              │ Blob bucket · OTel backend · egress IPs       │
              │                                               │
              │  ┌── Cell eu1-a ─┐ ┌── Cell eu1-b ─┐ ┌ Cell eu1-acme (dedicated) ┐
              │  │ PG HA cluster │ │ PG HA cluster │ │ PG · own Kafka · own CH   │
              │  │ api·worker·   │ │ …             │ │ …                         │
              │  │ consumer·ee/* │ │               │ │                           │
              │  │ CH database,  │ │               │ │                           │
              │  │ topic prefix, │ │               │ │                           │
              │  │ Valkey, prefix│ │               │ │                           │
              │  └───────────────┘ └───────────────┘ └───────────────────────────┘
              └───────────────────────────────────────────────┘
```

| Level | What it is | Holds | Failure domain |
| :--- | :--- | :--- | :--- |
| **Global** | The edge plus the control plane | Users, sessions, SSO connections, the organization directory, placement, Tanvo's own billing | Its outage stops sign-up, sign-in and organization creation only ([§9](#9-failure-modes)) |
| **Region** | A jurisdiction and its infrastructure (`eu-central`, `us-east`, `ap-southeast`) | The regional router, shared Kafka and ClickHouse clusters, the blob bucket, telemetry | Its outage stops the organizations placed in it; there is no failover out of it |
| **Cell** | One Tanvo installation across three availability zones | One PostgreSQL HA cluster with its River queue; its own ClickHouse database, Kafka topic prefix, cache prefix and blob prefix; the `api`, `worker` and `consumer` roles; the per-cell `ee/*` services | Its outage stops only its organizations |

### 2.1 What a Cell Owns

The PostgreSQL cluster is the cell's hard boundary. It holds the business data, River's jobs, billing locks and the raw event log, and it is what limits a cell's size. The cell owns it exclusively.

The heavy infrastructure that scales on its own is shared regionally and partitioned per cell with settings that already exist:

| Resource | Cloud layout | Setting that partitions it |
| :--- | :--- | :--- |
| Kafka | One regional cluster, topics per cell | `TANVO_KAFKA_TOPIC_PREFIX=cell-eu1-a.`, `TANVO_KAFKA_CONSUMER_GROUP_PREFIX` |
| ClickHouse | One regional cluster (`Replicated` databases), one database per cell | `TANVO_CLICKHOUSE_URL` database |
| Cache | One regional Valkey, a prefix per cell | `TANVO_CACHE_PREFIX` |
| Blob store | One regional bucket, a prefix per cell | `TANVO_BLOB_PREFIX` |

A **dedicated cell** gets its own Kafka and ClickHouse clusters, too. It serves one large customer, or one that asks for isolation. The same chart and settings point it at different clusters.

### 2.2 Cell Size

A cell is kept small enough that its worst day stays short: restoring its backup, rebuilding a replica, a major PostgreSQL upgrade, or a full logical copy of its largest organization. These are starting targets, revisited with [benchmarks](benchmarks.md):

* PostgreSQL data at most 2 TB, and a restore within 1 hour.
* Write load at most 50% of the primary's measured capacity at the billing-day peak.
* At most about 2,000 organizations, so that the periodic jobs of the 1st of the month fit the billing window.

A cell that reaches a target is **closed**: it keeps serving its organizations but gets no new ones ([§6](#6-placement-and-capacity)).

## 3. Bounded Contexts: What Is Global

The core's tables split into three contexts. The split is the main design decision. It is also the main change to the core, since today every table lives in one database.

| Context | Where it lives in the Cloud | Tables and concepts | Why |
| :--- | :--- | :--- | :--- |
| **Identity** | Control plane (global) | `users`, `sessions`, `user_devices`, `password_resets`, `oidc_states`, Google sign-in, SSO connections (`auth` integrations) and their email-domain claims | A person signs in once and may belong to organizations in several cells and regions. Email and SSO domains are unique across all organizations |
| **Directory** | Control plane (global) | Organization ID, name, slug, region, cell, lifecycle state, epoch; an index of memberships (user → organizations, for the organization switcher) | Routing, global slug uniqueness, placement |
| **Tenant** | The organization's cell | Everything else, including `memberships`, `roles`, `api_keys` and `invites` | Authorization stays local to the organization and is checked without leaving the cell |

Cross-organization invariants that cells cannot check alone go to the control plane as **global claims**. A claim is an idempotent insert into a unique key, made before the cell commits its own row:

* organization slugs;
* user emails;
* SSO email domains;
* x402 settlements: the payment digest and `(network, transaction_hash)` are unique across all organizations ([Architecture §5.4](architecture.md#54-tenancy)), so that one transfer is never credited twice. In the Cloud the two organizations may sit in different cells.

Self-hosted keeps these as the unique indexes they are today. The claim is a port (`port.GlobalClaims`) whose self-hosted implementation does nothing, because the cell's own unique index already decides.

### 3.1 What Leaves the Region

Only identity and directory data leave the region: a member's email, name, password hash, devices, sessions and SSO configuration, and an organization's name, slug, region and state. Billing data, customers, events, invoices, documents, backups, logs and traces never do. Tanvo's own billing of a Cloud account ([§11](#11-tanvo-cloud-bills-itself)) lives in the control plane's home region. It holds only what Tanvo invoices the account for, never the account's customers.

## 4. Identity and Sessions

### 4.1 Signed Access Tokens

Today a session is an opaque token looked up in `sessions` in the same database ([Architecture §4.4](architecture.md#44-authentication-and-authorization)). A cell cannot look up a session stored in the control plane on every request without breaking static stability. So identity issues two credentials:

* **Refresh token**: opaque, stored hashed by identity, revocable. Its lifetime is the session's. Only the identity service sees it.
* **Access token**: Ed25519-signed, valid for 10 minutes. It carries the user ID, session ID, sign-in method, SSO issuer binding and expiry, and nothing about organizations. A cell verifies it offline with the identity service's public keys, which are distributed like `TANVO_SERVICE_TOKEN_KEYS` ([Architecture §14.1](architecture.md#141-analytics-deployment)). The cell then checks the membership and the organization's allowed sign-in methods locally, exactly as today.

Revocation (sign-out, password change, a member removed) takes effect within the access token's lifetime. For immediate effect, identity publishes revoked session IDs on the directory feed ([§5.2](#52-the-directory-feed)), and each cell keeps a deny list until the revoked tokens expire.

**Self-hosted uses the same scheme in one process.** `tanvo serve` holds both the identity service and the verifier, signs with its own key and stores refresh tokens in `sessions`. The console is unchanged: it keeps one HTTP-only cookie, and its server refreshes the access token. There is one code path, tested in both deployments.

### 4.2 Members' Profiles in Cells

Cells need a member's email and name for the members page, invitations and audit logs. Identity publishes profile changes on the feed, and each cell keeps a read-only copy keyed by user ID. Only users with a membership in one of the cell's organizations are copied. This is a cache: identity is the source of truth.

### 4.3 Invitations and SSO

* **Invitations.** An invitation is created in the cell, since it is a tenant resource. Accepting one is an identity action (sign up or sign in), followed by a membership created in the cell. The invitation token is routable ([§5.3](#53-routable-credentials)).
* **SSO.** Okta, Entra ID and generic OIDC connections are identity resources. In the Cloud, the router sends their RPCs to the control plane. In self-hosted Tanvo, the same service runs in-process. Each connection's client secret is sealed with the identity service's key. The session binding rules of [Architecture §4.4](architecture.md#44-authentication-and-authorization) are unchanged.

## 5. Routing

### 5.1 Hostnames

| Hostname | Serves | Routed by |
| :--- | :--- | :--- |
| `app.tanvo.cloud` | The console and documentation (`apps/web` on Cloudflare Workers, near the member) | — |
| `auth.tanvo.cloud` | Identity RPCs and the OIDC callbacks | Control plane |
| `api.<region>.tanvo.cloud` | API, ingestion, provider webhooks, x402 links, document links | Regional router → cell |
| `api.tanvo.cloud` | A convenience alias of the API | GeoDNS to the nearest region, then forwarded to the organization's region |

Traffic sent to the alias may cross regions before it reaches the organization's region. An organization with **strict residency** refuses the alias with `FailedPrecondition` / `regional_endpoint_required`, naming its regional URL, so its payloads never transit another region. SDKs and the console always use the regional hostname they get from the directory.

### 5.2 The Directory Feed

Each regional router holds the whole directory in memory: about 100 bytes per organization, so 10 million organizations fit in 1 GB. It loads a snapshot at start and then follows a change feed from the control plane, in which each entry carries a monotonically increasing version. The router routes from memory and never calls the control plane on a request. If the feed stalls, it keeps routing on the last state. Moves stay safe even on stale state, thanks to fencing ([§7.3](#73-fencing)). An organization the router does not know yet, such as one created a second ago, is resolved with a single lookup against the control plane's regional read replica.

The same feed carries revoked sessions and profile changes to the cells.

### 5.3 Routable Credentials

Every credential or URL that reaches the API must name its organization in clear, so the router can route it without reading a database or knowing a secret. The organization ID is not a secret. Each of these forms stays valid in self-hosted Tanvo, where the router does not exist:

| Credential or URL | Today | Routable form |
| :--- | :--- | :--- |
| API key | Random base64url | `tnv_<org id, base32>_<secret>`; the cell still verifies the hash. Old keys keep working in self-hosted Tanvo and in their original cell |
| Session request | `X-Tanvo-Organization` header | Unchanged; requests without the header go to identity |
| Customer portal token | HMAC, customer-scoped | The organization ID added to the signed payload and also in clear before it |
| Invitation and password-reset tokens | Random | The organization ID prefixed (invitation); password resets belong to identity |
| Provider webhooks | `/webhooks/{provider}/{connection_id}` | `/webhooks/{provider}/{org_id}/{connection_id}`; the old path is still served by a cell |
| x402 payment link | `/x402/invoice_payments/{token}` | The token prefixed with the organization ID |
| Document links | `/documents/{id}` | `/o/{org_id}/documents/{id}` |
| OAuth callbacks (GoCardless, Xero, HubSpot) | Callback with `state` | `state` carries the organization ID |

### 5.4 The Router

`ee/cloud/router` is a small stateless Go service. It runs as one Deployment per region and sits behind the regional load balancer. For each request, it:

1. Finds the organization from the credential or header ([§5.3](#53-routable-credentials)). Requests without one go to identity.
2. Looks up its cell and state in memory.
3. Applies per-organization rate limits and size limits: token buckets in the regional Valkey, so a noisy tenant is throttled before it reaches PostgreSQL.
4. Forwards the request to the cell's `api` Service, adding `X-Tanvo-Cell-Epoch` ([§7.3](#73-fencing)).

A moved organization is followed transparently; a migrating one gets the refusals of [§7.2](#72-organization-lifecycle). The router never terminates Connect streams itself. It proxies them like any other HTTP/2 request.

## 6. Placement and Capacity

The control plane places a new organization:

1. **Region**: the member's choice at creation, defaulting to the region nearest the sign-up. It never changes without an explicit request from the organization ([§7.5](#75-moving-between-regions)).
2. **Cell**: the least loaded **open** cell of the region. Load is a score over PostgreSQL size, write rate, events per day, job throughput and organization count, reported by each cell's metrics.
3. **Dedicated**: an organization on an enterprise plan may be placed in, or moved to, its own cell.

| Cell state | New organizations | Serves | Leaves when |
| :--- | :--- | :--- | :--- |
| `provisioning` | No | Nothing | Its smoke test passes |
| `open` | Yes | Yes | It reaches a size target (§2.2) |
| `closed` | No | Yes | Rebalancing empties it below the targets, or never |
| `draining` | No | Yes, while moves run | Every organization has moved out |
| `retired` | No | No | — |

The control plane provisions a new cell when a region's open headroom falls below one cell's worth. A new cell is a new entry in the cell registry: GitOps creates its database cluster, its secrets and its Helm release ([§10](#10-deployment-and-releases)).

## 7. Organization Lifecycle and Moves

### 7.1 Why Moves Are Feasible

Three properties already in the core make a logical per-organization copy exact:

* every table is keyed by `organization_id`;
* IDs are UUIDv7, never sequences, so rows keep their IDs in the target cell;
* per-organization counters, such as invoice numbers, are rows of `counters`, so they move with the organization.

### 7.2 Organization Lifecycle

Organizations gain a lifecycle state, in the directory and in the cell. It is useful to self-hosted operators, too, for incidents and imports:

| State | Reads | Writes and ingestion | Jobs and clock |
| :--- | :--- | :--- | :--- |
| `active` | Yes | Yes | Yes |
| `read_only` | Yes | Refused: `Unavailable` / `organization_read_only`, with `Retry-After` | Held (snoozed) |
| `moved` | Refused in the old cell: `moved`, naming the epoch | Refused in the old cell | Skipped in the old cell |

### 7.3 Fencing

Every placement has an **epoch**, which increases with each move. A cell stores the epoch of each organization it owns. The router sends the epoch it routed by. A cell refuses a request whose epoch differs from its own, so a router with a stale directory can never write to an organization's old cell. The clock and the job workers check ownership too. Periodic billing in the old cell skips an organization marked `moved`, so the 1st of the month can never bill it twice.

### 7.4 Moving Between Cells

`tanvo admin org export|import`, together with a `CellAdminService` in `libs/proto`, carries out the move. Both are AGPL and useful to self-hosted operators too, for example to move an organization from one installation to another. The control plane orchestrates the steps:

1. **Copy.** It creates a PostgreSQL publication with row filters (`WHERE organization_id = …`, PostgreSQL 15 or later) on the tenant tables, takes the initial snapshot into the target cell, and copies the organization's blob prefix and its ClickHouse rows (`INSERT … SELECT` per table, by organization).
2. **Catch up.** Logical replication streams PostgreSQL changes. ClickHouse catches up from the events stored after the snapshot's ingestion watermark.
3. **Cut over**, with the write pause:
   1. Set `read_only` in the directory, and wait for the routers to acknowledge it on the feed.
   2. Wait for the organization's Kafka topics to drain past their end offsets. This is the ingestion barrier of [Architecture §7.1](architecture.md#71-ingestion-paths), reused.
   3. Wait for the replication lag of its rows to reach zero.
   4. Move its pending River jobs, which carry the organization ID in their arguments.
   5. Raise the epoch in the target cell, then in the directory.
   6. Mark the organization `moved` in the old cell, then `active` in the new one.
4. **Clean up.** After a retention period of 7 days, its rows are deleted from the old cell.

The target is a write pause under one minute, while reads stay available throughout. A move that fails before step 3.5 is rolled back by deleting the copy, and the organization returns to `active` in the old cell. A move is a planned operation: it is rate-limited and never runs during an organization's billing window.

### 7.5 Moving Between Regions

The mechanism is the same, but a move between regions changes where the data lives. It runs only when an organization owner explicitly asks for it, and it is recorded in the security log. The old region's backups are deleted once their retention expires.

## 8. Data Plane per Region

* **Ingestion** follows the organization's mode, as today. Large organizations use Kafka mode on the regional cluster, through their cell's topics. Per-organization lanes for backfills and noisy tenants (roadmap item 8) become worth building at this point, since several cells share the regional cluster.
* **Outgoing webhooks and provider calls** leave through fixed egress IPs per region, which are published so customers can allowlist them.
* **Email** uses a provider per region. Links point to `app.tanvo.cloud`.
* **Enterprise services:**
  * `tanvo-analytics` and `tanvo-pipeline` run per cell, beside its replica (already planned in [Architecture §14](architecture.md#14-enterprise-edition-ee)).
  * `tanvo-assistant` runs per cell too, since conversations are customer data stored in the cell's PostgreSQL.
  * `tanvo-mcp` is stateless. It runs per region and calls cells through the router.
* **Telemetry** stays regional: each region has its own OTel backend. Only bounded metrics, which never carry an organization ([Architecture §15](architecture.md#15-security-and-observability)), are aggregated globally. Every resource carries `tanvo.cell.id` and `cloud.region`.
* **Backups:** continuous WAL archiving plus daily base backups per cell, kept in a second region within the same jurisdiction (`eu-central` to `eu-west`). Restores are drilled quarterly.

## 9. Failure Modes

| Failure | Effect | Recovery |
| :--- | :--- | :--- |
| A PostgreSQL primary of a cell | Writes in that cell pause for the failover (under 30 seconds); reads go on from its replica | Automatic failover to the synchronous standby in another zone; no data loss |
| A whole cell | Its organizations are down | Restore from backup into new nodes; other cells are unaffected |
| An availability zone | None beyond failovers | Cells span three zones |
| A region | Its organizations are down | Manual disaster recovery into the paired region of the same jurisdiction (data loss of minutes at most, from WAL archiving); never automatic, since a split brain could bill twice |
| The control plane | No sign-up, sign-in, organization creation or moves; everything else works until access tokens expire, and signed-in members refresh again once it returns | The control plane's own failover; routers and cells run on their last state |
| A router | That replica's requests fail over to others | Stateless replicas behind the load balancer |
| Regional Kafka or ClickHouse | Kafka-mode ingestion and usage queries in that region degrade; PostgreSQL-mode organizations are unaffected | The existing retries and dead letters ([Architecture §7.1](architecture.md#71-ingestion-paths)) |
| A bad release | The canary cell catches it ([§10](#10-deployment-and-releases)) | Roll back the cell; migrations are expand-only, so the previous release runs on the new schema |

Access tokens are signed for 10 minutes, but a signed-in member keeps working through a control plane outage of up to 1 hour. While the control plane is unreachable, the console keeps using the last access token, and cells accept access tokens up to 1 hour past their expiry. The grace applies only after the directory feed has stalled, its length is bounded, and each use of it is logged.

## 10. Deployment and Releases

* **One Helm chart, `tanvo`, deploys one cell.** It is also the self-hosted Kubernetes chart, so the chart that self-hosters use is the chart the Cloud runs. The chart includes the `api`, `worker` (per heavy queue), `consumer`, migration Job and optional `ee/*` Deployments.
* **The Cloud layer** is a GitOps repository: a cell registry (one file per cell, holding its region, size, dedicated owner and versions) from which an ApplicationSet generates each cell's release. Terraform modules provision a region (network, Kafka, ClickHouse, bucket, Valkey) and a cell (PostgreSQL cluster, secrets).
* **Release waves:** the internal cell that runs Tanvo's own billing ([§11](#11-tanvo-cloud-bills-itself)), then one cell per region, then the rest of the cells region by region. Each wave waits for its error budgets to stay healthy. Each cell runs `tanvo migrate` as a Job before rolling out. Migrations are already expand-only and lint-checked ([Architecture §5.2](architecture.md#52-schema-and-migrations)), so a cell can run release N−1 while its schema is at N.
* **Version skew:** the control plane and the router support cells one release behind them. The cell admin contract is a versioned proto (`buf breaking` applies).

## 11. Tanvo Cloud Bills Itself

Tanvo Cloud is billed by Tanvo ([Architecture §13.3](architecture.md#133-tanvo-cloud)), as an ordinary organization, **Tanvo Cloud Billing**, in the internal cell:

* Each Cloud organization is a customer there with a subscription to its plan.
* Each cell meters its organizations and sends the usage to that organization through the public ingestion API, with an API key: events ingested, invoices issued, active customers and so on. Tanvo meters itself with its own product.
* The plan's entitlements, such as the `ee/*` services, ingestion limits, dedicated cells and strict residency, are pushed by the control plane to the directory. The router enforces the limits, and the service tokens carry the services.
* The console's **Plan and billing** page shows the account's subscription, usage and invoices. It reads them through a customer portal token issued by the control plane.

## 12. The Console

The console stays one build (`apps/web`) for both deployments. It discovers the Cloud at runtime instead of through a build flag.

* **Capability discovery.** The server information RPC returns the deployment's capabilities: `regions` (with their API hostnames), `cloud_billing`, `strict_residency`. Self-hosted returns none, and those pages and fields do not appear.
* **One upstream.** `TANVO_API_URL` points at the router, which already splits identity requests (no organization header) from tenant requests. The console's proxy and server rendering are unchanged. The console runs on Cloudflare Workers near the member and calls the organization's region.
* **Organization switcher:** built from the directory's membership index, across cells and regions. Each organization shows its region.
* **Create organization:** adds a region picker, with residency explained, in the Cloud only.
* **Settings → General:** shows the region and the residency mode. **Developers** shows the organization's regional API and ingestion hostnames in every example and SDK snippet.
* **Plan and billing** ([§11](#11-tanvo-cloud-bills-itself)): Cloud only.
* **Maintenance banner:** while the organization is `read_only` during a move or an incident, a banner explains why writes are paused and when they resume, instead of scattered errors.
* **Not in the console:** cells, placement, moves and capacity are operations work, handled by the control plane's operator tooling and `tanvo admin`. Members never see the word "cell".

## 13. Delivery Plan

Each step is shippable alone and useful to self-hosted operators before the Cloud exists.

| Step | Work | Lands in | Useful to self-hosted |
| :--- | :--- | :--- | :--- |
| 1 | Routable credentials and URLs (§5.3), with the old forms still accepted | `libs/auth`, `libs/billing`, `apps/server`, `providers/*` | Neutral |
| 2 | Organization lifecycle states and epochs, with enforcement in the RPC layer, the clock and the job workers (§7.2, §7.3) | `libs/core`, `libs/store`, `apps/server`, `libs/jobs` | Maintenance mode, incident fencing |
| 3 | Identity split inside the core: refresh tokens plus signed access tokens, the profile cache, the `GlobalClaims` port (§3, §4) | `libs/auth`, `libs/core`, `apps/web` | Shorter-lived credentials |
| 4 | Row-level security hardening (already planned for phase 7) | `libs/store` | Defense in depth |
| 5 | Organization export and import, plus `CellAdminService` (§7.4) | `libs/store`, `libs/proto`, `apps/server` | Moving an organization between installations |
| 6 | The Helm chart for one cell (§10) | `deploy/helm` | Kubernetes installs |
| 7 | `ee/cloud`: control plane (identity host, directory, placement, claims, feed), router, sign-up | `ee/cloud/*` | — |
| 8 | Console capability discovery, region picker, plan page, banner (§12) | `apps/web`, `libs/ui`, `libs/design` | Banner only |
| 9 | First region and cells, the internal billing cell, release waves, backups and disaster-recovery drills | GitOps, Terraform | — |
| 10 | Moves orchestrated by the control plane, rebalancing, dedicated cells, a second region | `ee/cloud/*` | — |

Steps 1 to 6 change the AGPL core and are reviewed against this rule: **self-hosted Tanvo must not need any `ee/cloud` component, and must work with the default value of every new setting**.

## 14. Rejected Alternatives

* **One shared database sharded by organization (Citus, Vitess-style).** Cross-shard billing transactions, River and advisory locks would all become distributed problems, and self-hosted would diverge from the Cloud. Cells keep each organization's transactions local.
* **A schema or database per organization.** It explodes migrations and connections at thousands of tenants, and gains nothing over row-level tenancy with `organization_id`, which the core already enforces.
* **Global active-active billing data.** Multi-region writes to billing data invite double billing and conflicts, and break residency. Billing data has exactly one home.
* **Routing by a lookup on every request.** It makes the control plane a hard dependency of every API call. A directory in memory with fencing gives the same correctness without that dependency.
* **A Cloud fork of the core.** It would drift, and self-hosted users would get second-class releases. Every Cloud seam is a port in the core with a self-hosted default.
