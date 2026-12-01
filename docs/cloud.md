# Tanvo Cloud: Cells, Regions and Self-hosting

> English | [简体中文](cloud.zh-CN.md)

This document designs Tanvo Cloud as one system: the control plane, regions, cells, routing, identity, placement, organization moves, releases and the console. It also keeps self-hosted Tanvo first-class. It extends [Architecture §13](architecture.md#13-deployment). Where this document and the architecture blueprint disagree about the Cloud, this document wins and the blueprint must be corrected.

Status: **in progress**, revised 2026-12-01. Phases 0 to 2, items 3.1 to 3.5 and item 4.1 of the [implementation plan](#13-implementation-plan) are built; the deployment of the first regions is not.

Tanvo has not been released, so this design carries no backward compatibility. Formats, URLs, schemas and contracts change in place, and [§13.1](#131-phase-0-pre-release-cleanup) removes what the code kept for its own earlier versions.

## 1. Goals and Principles

### 1.1 Goals

* **Scale out by adding cells**, never by growing one database without bound.
* **Bounded failures.** A broken cell, region or release harms a known, small set of organizations.
* **Data locality.** An organization's billing data, events, documents, backups and logs stay in the region it chose.
* **Static stability.** If the control plane is down, billing, ingestion, API keys and signed-in members keep working. Only sign-up, sign-in and organization creation stop.
* **Move organizations between cells online**, with a write pause of seconds to a minute.
* **Self-hosted stays clean.** One binary and one PostgreSQL still make a complete Tanvo. No feature of the AGPL core exists only in the Cloud.

### 1.2 Principles

1. **A cell is a self-hosted installation.** A cell runs the same `tanvo serve` binary, the same migrations and the same Helm chart as a self-hosted Kubernetes install. Everything a cell needs from the Cloud arrives through ports that self-hosted wires to local implementations. The core's business logic never mentions cells, regions or the control plane. They appear only as telemetry attributes and configuration.
2. **The Cloud is a composition of open parts, not a fork.** What only the Cloud needs (the control plane, the router, the cell registry) lives in `ee/cloud/*` under ELv2. It talks to cells only through proto contracts in `libs/proto`, as every `ee/*` service does ([Architecture §14](architecture.md#14-enterprise-edition-ee)).
3. **One code path.** When the Cloud needs a seam in the core (signed access tokens, routable credentials, an organization lifecycle state), self-hosted uses the same seam in-process. Nothing is tested only in the Cloud.
4. **The organization is the unit of everything.** Every business row already carries `organization_id` ([Architecture §5.4](architecture.md#54-tenancy)). Placement, routing, moves, rate limits and the Cloud's own billing are all keyed by it.
5. **Globals are few, small and off the hot path.** Only identity and the organization directory are global. Billing, ingestion and the API never wait on a call to another region.
6. **Regions are independent.** A region shares nothing with another unless an operator connects them explicitly, such as a backup copy. An organization lives in exactly one cell of one region at a time, fenced by an epoch ([§7.3](#73-fencing)), so billing never runs twice.

## 2. Topology

### 2.1 Regions

A region is a **data-center location**, named by a city and a three-letter code, in the manner of [Appwrite's regions](https://appwrite.io/docs/products/network/regions). It is not a legal jurisdiction. An organization picks the region nearest its users or the one its data rules require. The region decides latency and where the data lives; Tanvo does not group regions into jurisdictions.

| Region | Code | API endpoint |
| :--- | :--- | :--- |
| Frankfurt | `fra` | `https://fra.tanvo.cloud` |
| New York | `nyc` | `https://nyc.tanvo.cloud` |
| Singapore | `sgp` | `https://sgp.tanvo.cloud` |
| … | | |

The list is data in the region registry ([§10](#10-deployment-and-releases)), not code. Adding a region adds an entry, and the console and SDKs read the list from the directory.

Each region is an independent, highly available installation across three availability zones. It contains:

* a regional router (stateless, with the directory in memory);
* shared Kafka and ClickHouse clusters, a cache server, a blob bucket and a telemetry backend;
* fixed egress IP addresses, published for customers' allowlists;
* one or more cells.

The global layer is small: the edge (DNS, TLS, the console on Cloudflare Workers) and the control plane. The control plane runs in one home region, with a read replica in every region.

```text
                ┌──────────────────────── Global ──────────────────────────┐
                │ Edge: DNS, TLS, the console (Workers, app.tanvo.cloud)   │
                │ Control plane (home region, read replicas in each region)│
                │   identity · directory · placement · Cloud billing       │
                └──────────────┬───────────────────────────┬───────────────┘
                               │ directory snapshot + feed │
     ┌──────────── Region fra (fra.tanvo.cloud) ───────────┐  ┌── Region nyc ──┐
     │ Router · Kafka · ClickHouse · Valkey · bucket · OTel │  │      …         │
     │  ┌ Cell fra-1 ┐ ┌ Cell fra-2 ┐ ┌ Cell fra-acme (dedicated) ┐   └────────────────┘
     │  │ PG HA      │ │ PG HA      │ │ PG · own Kafka · own CH   │
     │  │ api·worker │ │ …          │ │ …                         │
     │  │ consumer   │ │            │ │                           │
     │  └────────────┘ └────────────┘ └───────────────────────────┘
     └──────────────────────────────────────────────────────┘
```

| Level | Holds | Failure domain |
| :--- | :--- | :--- |
| **Global** | Users, sessions, SSO connections, the organization directory, placement, Tanvo's own billing | Its outage stops sign-up, sign-in and organization creation only ([§9](#9-failure-modes)) |
| **Region** | The router and the shared clusters; the cells | Its outage stops the organizations placed in it; nothing fails over out of it automatically |
| **Cell** | One PostgreSQL HA cluster with its River queue; its own ClickHouse database, Kafka topic prefix, cache prefix and blob prefix; the `api`, `worker` and `consumer` roles; the per-cell `ee/*` services | Its outage stops only its organizations |

### 2.2 What a Cell Owns

The PostgreSQL cluster is the cell's hard boundary. It holds the business data, River's jobs, billing locks and the raw event log, and it is what limits a cell's size. The cell owns it exclusively.

The heavy infrastructure that scales on its own is shared regionally and partitioned per cell with settings that already exist:

| Resource | Shared layout | Setting that partitions it |
| :--- | :--- | :--- |
| Kafka | One regional cluster, topics per cell | `TANVO_KAFKA_TOPIC_PREFIX=cell-fra-1.`, `TANVO_KAFKA_CONSUMER_GROUP_PREFIX` |
| ClickHouse | One regional cluster (`Replicated` databases), one database per cell | The database of `TANVO_CLICKHOUSE_URL` |
| Cache | One regional Valkey, a prefix per cell | `TANVO_CACHE_PREFIX` |
| Blob store | One regional bucket, a prefix per cell | `TANVO_BLOB_PREFIX` |

A cell's entry in the registry says which clusters it uses. A **dedicated cell** points at its own Kafka and ClickHouse clusters, or at a differently sized PostgreSQL deployment. It uses the same chart, with different values.

### 2.3 Cell Capacity Is Per-cell Configuration

Cells are deployed differently: instance sizes, storage, a managed or self-run PostgreSQL, shared or dedicated clusters. So no capacity limit is fixed in the design or the code. Each cell's registry entry declares its own **capacity**. The control plane compares it with the cell's measured load ([§6](#6-placement-and-capacity)).

```yaml
# cells/fra-2.yaml, in the cell registry
cell: fra-2
region: fra
state: open
postgres: { cluster: fra-2-pg, instance: db.r7g.4xlarge, storage: 4TiB }
kafka: regional
clickhouse: regional
capacity:                       # every limit is optional; a missing one is not checked
  postgres_data_bytes: 3TiB     # close the cell beyond it
  write_load_ratio: 0.5         # share of the primary's measured write capacity at the billing peak
  organizations: 3000
  events_per_day: 2e9
  restore_time_objective: 1h    # placement stops when the measured restore time exceeds it
placement:
  weight: 1.0                   # share of new organizations relative to the region's other open cells
  headroom: 0.2                 # close when the load exceeds 80% of any limit
```

Each limit is optional. The defaults live in the region's entry, and a cell's entry overrides them. Changing a limit is a registry change: it takes effect at the next placement decision, with no deployment.

## 3. Bounded Contexts: What Is Global

The core's tables split into three contexts. This split is the main change to the core, since today every table lives in one database.

| Context | Where it lives in the Cloud | Tables and concepts | Why |
| :--- | :--- | :--- | :--- |
| **Identity** | Control plane (global) | `users`, `sessions`, `user_devices`, `password_resets`, `oidc_states`, Google sign-in, SSO connections and their email-domain claims | A person signs in once and may belong to organizations in several cells and regions. Email and SSO domains are unique across all organizations |
| **Directory** | Control plane (global) | Organization ID, name, slug, region, cell, lifecycle state, epoch; an index of memberships (user → organizations, for the switcher); the region list | Routing, global slug uniqueness, placement |
| **Tenant** | The organization's cell | Everything else, including `memberships`, `roles`, `api_keys` and `invites` | Authorization stays local to the organization and is checked without leaving the cell |

Cross-organization invariants that one cell cannot check alone go to the control plane as **global claims**. A claim is an idempotent insert into a unique key, made before the cell commits its own row:

* organization slugs;
* user emails;
* SSO email domains;
* x402 settlements: the payment digest and `(network, transaction_hash)` are unique across all organizations ([Architecture §5.4](architecture.md#54-tenancy)), so that one transfer is never credited twice. In the Cloud the two organizations may sit in different cells.

Self-hosted Tanvo keeps these as the unique indexes they are today. The claim is a port (`port.GlobalClaims`) whose self-hosted implementation does nothing, because the cell's own unique index already decides.

The implementation: every transaction's repositories carry the port as `port.Repos.Claims`, `port.NoGlobalClaims` by default, set with `store.WithGlobalClaims`. Claims are made inside the transaction, before the row commits, and the key a change or deletion frees is released in the same transaction after the row is written; a claim left by a transaction that rolled back stays with its owner, who may claim it again. `auth.CreateUser` claims the email (sign-up, invitations, single sign-on and `tanvo admin bootstrap`); creating an organization claims its slug, and a held slug makes sign-up try the next suffix; a slug change claims the new slug and releases the old; an SSO connection claims `<provider>:<domain>` for each of its domains, owned by the connection. x402 settlements are covered by a decorator of `X402Settlements` (`port.WithClaims`): a pending or settled settlement claims its payment digest, and a settlement with a transaction hash claims `<network>:<hash>`; a conflict is the same `x402.ConflictError` the unique indexes give. A conflict fails as a stored row would: `user_already_exists`, `already_exists` on the slug, or `domain_not_unique`.

### 3.1 What Leaves the Region

Only identity and directory data leave the region: a member's email, name, password hash, devices, sessions and SSO configuration, and an organization's name, slug, region and state. Customers, events, invoices, documents, backups, logs and traces never do. Tanvo's billing of a Cloud account ([§11](#11-tanvo-cloud-bills-itself)) lives in the home region and holds only what Tanvo invoices the account for.

## 4. Identity and Sessions

### 4.1 Signed Access Tokens

Today a session is an opaque token looked up in `sessions` ([Architecture §4.4](architecture.md#44-authentication-and-authorization)). A cell that looked up a session stored in the control plane on every request would lose static stability. So identity issues two credentials:

* **Refresh token**: opaque, stored hashed by identity, revocable. Its lifetime is the session's. Only identity sees it.
* **Access token**: Ed25519-signed, valid for 10 minutes. It carries the user ID, session ID, sign-in method, SSO issuer binding and expiry, and nothing about organizations. A cell verifies it offline with identity's public keys, which are distributed like `TANVO_SERVICE_TOKEN_KEYS` ([Architecture §14.1](architecture.md#141-analytics-deployment)). The cell then checks the membership and the organization's allowed sign-in methods locally, as today.

Revocation (sign-out, a password change, a removed member) takes effect within the access token's lifetime. For immediate effect, identity publishes revoked session IDs on the directory feed ([§5.2](#52-the-directory-feed)), and each cell keeps a deny list until those tokens expire.

**Self-hosted uses the same scheme in one process.** `tanvo serve` holds both identity and the verifier, signs with its own key and keeps refresh tokens in `sessions`. The console keeps one HTTP-only cookie holding the refresh token, and its server obtains and renews the access token. Opaque per-request session lookups are removed, not kept beside the new scheme.

The implementation: `auth.Sessions` issues both tokens at sign-in. `Refresh` (`AuthService.RefreshSession`, `POST /v1/auth:refresh_session`, anonymous) is the only read of `sessions`, and `Authenticate` verifies an access token offline (`auth.AccessTokens`) and checks only the deny list. An access token is `base64url(claims).base64url(signature)`: the claims are the deterministic encoding of `tanvo.access.v1.AccessTokenClaims`, signed with Ed25519 after the context `tanvo.access_token.v1.`, and its expiry never passes the session's. The signing keys are `TANVO_ACCESS_TOKEN_KEYS`, or a key derived from `TANVO_SECRET_KEY`; `TANVO_ACCESS_TOKEN_PUBLIC_KEYS` adds keys that only verify, such as identity's. Without either the process signs with a key of its own, which suits one process only. Sign-out and `RevokeUser` (a password reset) revoke the rows and put the session IDs on the deny list (`port.RevokedSessions`) until their access tokens expire; the list lives in the process and, with `TANVO_CACHE_URL`, in the shared cache, so every process sees a sign-out at once. A removed membership needs no deny list: the cell checks memberships on every request. Self-hosted's profile copy is the cell's `users` table itself. The console keeps the refresh token in `tanvo_session` and the access token in `tanvo_access`, which expires 30 seconds before the token; its server refreshes when that cookie is gone, and clears both when the refresh is refused.

### 4.2 Members' Profiles in Cells

Cells need a member's email and name for the members page, invitations and audit logs. Identity publishes profile changes on the feed, and each cell keeps a read-only copy keyed by user ID, for the users with a membership in one of its organizations. Identity is the source of truth.

### 4.3 Invitations and SSO

* **Invitations.** An invitation is a tenant resource created in the cell. Accepting it is an identity action (sign up or sign in) followed by a membership created in the cell. The invitation token is routable ([§5.3](#53-routable-credentials)).
* **SSO.** Okta, Entra ID and generic OIDC connections are identity resources. In the Cloud the router sends their RPCs to the control plane; in self-hosted Tanvo the same service runs in-process. Their client secrets are sealed with identity's key. The session binding rules of [Architecture §4.4](architecture.md#44-authentication-and-authorization) are unchanged.

## 5. Routing

### 5.1 Hostnames

| Hostname | Serves | Routed by |
| :--- | :--- | :--- |
| `app.tanvo.cloud` | The console and documentation (`apps/web` on Cloudflare Workers, near the member) | — |
| `auth.tanvo.cloud` | Identity RPCs and the OIDC callbacks | Control plane |
| `<code>.tanvo.cloud` | API, ingestion, provider webhooks, x402 links and document links of the region's organizations | Regional router → cell |

There is no global API hostname. Each organization's credentials and the console use its region's endpoint, which the directory provides. A request sent to the wrong region is refused with `FailedPrecondition` / `wrong_region`, naming the right endpoint, and is never forwarded. That keeps regions independent, and a payload never transits another region.

### 5.2 The Directory Feed

Each regional router holds the directory of its own region in memory, and the console's server holds the region of every organization. An entry is about 100 bytes, so 10 million organizations fit in 1 GB. The router loads a snapshot at start, then follows the control plane's change feed, whose entries carry a monotonically increasing version. It routes from memory and never calls the control plane on a request. If the feed stalls, it keeps routing on its last state; fencing ([§7.3](#73-fencing)) keeps moves safe on stale state. An organization the router does not know yet, such as one created a second ago, is resolved with one lookup against the control plane's read replica in the region.

The same feed carries revoked sessions and profile changes to the cells.

### 5.3 Routable Credentials

Every credential or URL that reaches the API names its organization in clear, so that the router can route it without reading a database or knowing a secret. The organization ID is not a secret. These formats replace the earlier ones in every deployment; self-hosted Tanvo simply has no router reading the prefix. `core.OrganizationOf` parses the organization of an API key or a scoped token (`<org id>.<rest>`), and the router uses the same function.

| Credential or URL | Before | Format |
| :--- | :--- | :--- |
| API key | Random base64url | `tnv_<org id, base32>_<secret>`; the cell verifies the hash of the whole key. A key given to `tanvo admin bootstrap` is kept as is, and routes only when it has this form |
| Session request | `X-Tanvo-Organization` header | Unchanged; requests without the header go to identity |
| Customer portal token | HMAC, customer-scoped | `<org id>.<payload>.<mac>`, with the organization also inside the signed payload |
| Invitation token | Random | `<org id>.<secret>` |
| Password-reset token | Random | Unchanged; an identity credential |
| Provider webhooks | `/webhooks/{provider}/{connection_id}` | `/webhooks/{provider}/{org_id}/{connection_id}` |
| x402 payment link | `/x402/invoice_payments/{token}` | `/x402/invoice_payments/{org_id}.{token}` |
| Document links | `/documents/{org_id}/{ref}` | Unchanged; already routable |
| OAuth callbacks (GoCardless, Xero, HubSpot) | Callback with `state` | `state` carries the organization ID |

### 5.4 The Router

`ee/cloud/router` is a small stateless Go service, one Deployment per region behind the regional load balancer. For each request it:

1. finds the organization from the credential or header ([§5.3](#53-routable-credentials)); requests without one go to identity;
2. looks up its cell, state and epoch in memory, and refuses an organization of another region ([§5.1](#51-hostnames));
3. applies per-organization rate and size limits from the organization's plan, with token buckets in the regional Valkey, so that a noisy tenant is throttled before it reaches PostgreSQL;
4. forwards the request to the cell's `api` Service with `X-Tanvo-Cell-Epoch` ([§7.3](#73-fencing)).

A moved organization is followed transparently; a migrating one gets the refusals of [§7.2](#72-organization-lifecycle). Connect streams are proxied like any other HTTP/2 request.

## 6. Placement and Capacity

The control plane places a new organization:

1. **Region**: the member's choice at creation, preselected as the region nearest them. It changes only when the organization asks for a move ([§7.5](#75-moving-between-regions)).
2. **Cell**: among the region's **open** cells, the one with the most headroom relative to its own declared capacity ([§2.3](#23-cell-capacity-is-per-cell-configuration)), weighted by its placement weight. Load comes from each cell's metrics: PostgreSQL size, write load, events per day, organizations, measured restore time.
3. **Dedicated**: an organization on an enterprise plan may be placed in, or moved to, its own cell.

| Cell state | New organizations | Serves | Leaves when |
| :--- | :--- | :--- | :--- |
| `provisioning` | No | Nothing | Its smoke test passes |
| `open` | Yes | Yes | Its load passes `1 − headroom` of any declared limit, or an operator closes it |
| `closed` | No | Yes | Rebalancing brings it back under its limits, or an operator reopens it |
| `draining` | No | Yes, while moves run | Every organization has moved out |
| `retired` | No | No | — |

The control plane raises an alert when a region's open headroom falls below the capacity of one cell of the region's default size. A new cell is a new registry entry, from which GitOps creates its database cluster, secrets and Helm release ([§10](#10-deployment-and-releases)).

## 7. Organization Lifecycle and Moves

### 7.1 Why Moves Are Feasible

Three properties of the core make a per-organization logical copy exact: every table is keyed by `organization_id`; IDs are UUIDv7, never sequences, so rows keep their IDs; and per-organization counters, such as invoice numbers, are rows of `counters`, so they move with the organization.

### 7.2 Organization Lifecycle

Organizations gain a lifecycle state, kept in the cell and mirrored in the directory. Self-hosted operators use it too, for maintenance and incidents:

| State | Reads | Writes and ingestion | Jobs and clock |
| :--- | :--- | :--- | :--- |
| `active` | Yes | Yes | Yes |
| `read_only` | Yes | Refused: `Unavailable` / `organization_read_only`, with `Retry-After` | Held (snoozed); no clock work |
| `moved` | Refused in the old cell: `FailedPrecondition` / `organization_moved`, with the epoch | Refused in the old cell | Cancelled and skipped in the old cell |

The state is `organizations.lifecycle_state`, beside the placement `epoch` (§7.3), and `tanvo admin org set-state <org> <state> [--epoch n]` sets both. Each server process reads an organization's placement through a cache of two seconds (`auth.Placements`), so a change reaches every process within that time, which the cut-over waits for (§7.4). The RPC interceptor `rpc.Lifecycle` runs after authentication; a `read_only` organization still serves the RPCs marked `NO_SIDE_EFFECTS`, and its refusals carry `Retry-After` and the ErrorInfo metadata `retry_after`. Provider webhooks and x402 payment links, which are not RPCs, answer `503` with `Retry-After` for a `moved` organization and, for writes, a `read_only` one, so that the provider delivers again through the router. A job of a `read_only` organization is snoozed for a minute without spending an attempt; a job of a `moved` one is cancelled, its copy having moved with the organization; and the clock dispatches no work to a `moved` or `read_only` organization, nor to one a move is still copying in (`organization.Repository.WithWork` leaves them out), so that during a move only the side that owns the organization bills it. Requests without an organization, such as sign-in, are not affected.

### 7.3 Fencing

Every placement has an **epoch**, which increases with each move and never decreases (a lower epoch is refused with `conflict`). A cell stores the epoch of each organization it owns (`organizations.epoch`, 1 at creation); the router sends the epoch it routed by in `X-Tanvo-Cell-Epoch`; a cell refuses a request whose epoch differs with `FailedPrecondition` / `stale_epoch`, answering its own epoch in the same header and in the ErrorInfo metadata `epoch`. A request without the header, as on a self-hosted installation, is not fenced. A router with a stale directory can never write to an organization's old cell. The clock and the job workers check ownership too: the old cell's periodic billing skips a `moved` organization, so the 1st of the month never bills it twice.

### 7.4 Moving Between Cells

`tanvo admin org move|purge` and a `CellAdminService` in `libs/proto` carry out the move. Both are AGPL and also move an organization between two self-hosted installations. The control plane orchestrates the steps:

1. **Copy.** Create a PostgreSQL publication with row filters (`WHERE organization_id = …`, PostgreSQL 15 or later) on the tenant tables, take the initial snapshot into the target cell, and copy the organization's blob prefix and ClickHouse rows (`INSERT … SELECT` per table).
2. **Catch up.** Logical replication streams the PostgreSQL changes. ClickHouse catches up from the events stored after the snapshot's ingestion watermark.
3. **Cut over**, the write pause:
   1. set `read_only` and wait for the routers to acknowledge it on the feed;
   2. wait for the organization's Kafka records to be stored, reusing the ingestion barrier of [Architecture §7.1](architecture.md#71-ingestion-paths);
   3. wait for the replication lag of its rows to reach zero;
   4. move its pending River jobs, whose arguments carry the organization ID;
   5. raise the epoch in the target cell, then in the directory;
   6. mark it `moved` in the old cell, then `active` in the new one.
4. **Clean up.** Delete its rows from the old cell after a retention period (a registry setting, 7 days by default).

`CellAdminService` (`tanvo.celladmin.v1`) is served by `apps/server` only when `TANVO_CELL_ADMIN_PUBLIC_KEYS` lists the control plane's Ed25519 public keys. Each RPC takes a short-lived cell admin token (five minutes by default): the deterministic encoding of `CellAdminTokenClaims`, signed over the context `tanvo.cell_admin_token.v1.`, naming this cell's `TANVO_CELL_ID` or no cell. The cell verifies it offline, and no API key or session is accepted. The service creates an organization with the control plane's ID, slug and epoch (idempotently, with its default billing entity), reads and sets an organization's state and epoch (an epoch below the stored one fails with `stale_epoch`), and reports the cell's load: organizations not `moved` and the database size. `tanvo admin cell-admin-token` signs a token with `TANVO_CELL_ADMIN_KEY`, for an operator moving an organization between self-hosted installations. The service is internal: the documentation site and the MCP server leave it out.

`tanvo admin org move <id> --target-config <file>` runs the steps above between two installations it reaches both of, through each side's `TANVO_DATABASE_DIRECT_URL` (else `TANVO_DATABASE_URL`) as a role that owns the tables and may replicate; the source runs with `wal_level=logical`. Before changing anything, it refuses an organization whose keys unique across organizations (a slug, for instance) the target already holds, which the control plane's global claims rule out between cells; the initial copy is bounded by `--copy-timeout`. The publication covers every table of `public` and of the PostgreSQL event store's schema with an `organization_id` column (the outbox excepted), through the partitioned tables' roots; a table whose primary key lacks the column gets `REPLICA IDENTITY FULL`. The organization's users are copied beside it, and the target's sequences are advanced past the source's. The cut-over waits twice the placement cache's TTL after `read_only`, then for the Kafka barrier (Kafka ingestion only), for its running jobs, and for a barrier message written into the source's WAL to be confirmed by the target; it copies the files and ClickHouse rows written meanwhile again (the replacing tables collapse the repeated rows), checks that both sides hold as many of its rows per table, and moves its pending jobs. The organization ends `active` at the next epoch in the target and `moved` at that epoch in the source; without a control plane there is no directory to update. `tanvo admin org purge <id>` deletes a `moved` organization's rows, ClickHouse rows and files; the users stay. A move holds a session advisory lock on the source for its whole run, which the server releases if the process dies. `--recover` finishes a move whose process stopped. If the target holds the organization `active` at a later epoch, the source is marked `moved` at that epoch; otherwise the copy is rolled back. It is idempotent and refuses while another move holds the lock.

The target is a write pause under one minute, with reads available throughout. A move that fails before step 3.5 is rolled back by deleting the copy, and the organization is `active` again in the old cell. Moves are rate-limited and never run during an organization's billing window.

### 7.5 Moving Between Regions

The mechanism is the same, across two regions explicitly connected for the move. It changes where the data lives, so it runs only when an organization owner asks for it, and it is written to the security log. The old region's backups are deleted when their retention expires.

## 8. Data Plane per Region

* **Ingestion** follows the organization's mode, as today. Large organizations use Kafka mode on the regional cluster, through their cell's topics. Per-organization lanes for backfills and noisy tenants (roadmap item 8) become worth building here, since cells share the regional cluster.
* **Outgoing webhooks and provider calls** leave through the region's published egress IPs.
* **Email** uses a provider per region; links point to `app.tanvo.cloud`.
* **Enterprise services:**
  * `tanvo-analytics`, `tanvo-pipeline` and `tanvo-assistant` run per cell, beside its replica. Conversations are customer data in the cell's PostgreSQL.
  * `tanvo-mcp` is stateless and runs per region, calling cells through the router.
* **Telemetry** stays in the region. Only bounded metrics, which never carry an organization ([Architecture §15](architecture.md#15-security-and-observability)), are aggregated globally. Every resource carries `tanvo.cell.id` and `cloud.region`.
* **Backups:** continuous WAL archiving plus daily base backups per cell, in the region's bucket, replicated across its zones. A copy to another region exists only where the region's registry entry connects one. Restores are drilled quarterly, and the measured restore time feeds placement ([§2.3](#23-cell-capacity-is-per-cell-configuration)).

## 9. Failure Modes

| Failure | Effect | Recovery |
| :--- | :--- | :--- |
| A cell's PostgreSQL primary | That cell's writes pause for the failover (under 30 seconds); reads go on from the replica | Automatic failover to the synchronous standby in another zone; no data loss |
| A whole cell | Its organizations are down | Restore from backup onto new nodes; other cells are unaffected |
| An availability zone | Failovers only | Cells and regional clusters span three zones |
| A region | Its organizations are down | Restored in place. Where a backup copy is connected to another region, an operator may restore there and move the organizations' placements; this is never automatic, since a split brain could bill twice |
| The control plane | No sign-up, sign-in, organization creation or moves; signed-in members, API keys, ingestion and billing keep working | Its own failover; routers and cells run on their last state |
| A router replica | Its requests go to the other replicas | Stateless replicas behind the load balancer |
| Regional Kafka or ClickHouse | Kafka-mode ingestion and usage queries in that region degrade; PostgreSQL-mode organizations are unaffected | The existing retries and dead letters ([Architecture §7.1](architecture.md#71-ingestion-paths)) |
| A bad release | The first wave catches it ([§10](#10-deployment-and-releases)) | Roll the cell back; migrations are expand-only within a release, so the previous release runs on the new schema |

Access tokens are signed for 10 minutes. While the control plane is unreachable, the console keeps the last access token, and cells accept access tokens up to 1 hour past their expiry. This grace applies only after the directory feed has stalled; it is bounded and every use is logged.

## 10. Deployment and Releases

* **One Helm chart, `tanvo`, deploys one cell.** It is also the self-hosted Kubernetes chart. It holds the `api`, `worker` (per heavy queue), `consumer`, `web` (the console), migration Job and optional `ee/*` Deployments. A cell runs no `web`: one console serves every cell.
* **A second chart, `tanvo-cloud`** (`deploy/helm/tanvo-cloud`, Elastic License 2.0), deploys the layer above the cells from the `ee/Dockerfile` image built with `SERVICE=cloud`. Each region has one release running its router (`router.region`), the region's public endpoint, ready once its directory is loaded. The home region's release also runs the control plane, which applies the directory's migrations at start under an advisory lock and mounts the region and cell registries from ConfigMaps. The console runs on Cloudflare Workers or, with `console.enabled`, in the home region's release, calling its router and its control plane. `tanvo-cloud move` and `tanvo-cloud bill` stay operator commands: a move also needs the `tanvo` executable and the cells' configurations.
* **The Cloud layer** is a GitOps repository holding the **region registry** (code, city, endpoint, home of the control plane or not, default cell capacity, connected backup region) and the **cell registry** (one file per cell, [§2.3](#23-cell-capacity-is-per-cell-configuration)). An ApplicationSet generates each cell's release from its entry. Terraform modules provision a region (network, Kafka, ClickHouse, bucket, Valkey) and a cell (PostgreSQL cluster, secrets).
* **Release waves:** the internal cell that runs Tanvo's own billing ([§11](#11-tanvo-cloud-bills-itself)), then one cell per region, then the remaining cells region by region, each wave gated on error budgets. Each cell runs `tanvo migrate` as a Job before rolling out. Migrations are expand-only within a release ([Architecture §5.2](architecture.md#52-schema-and-migrations)), so a cell runs release N−1 on schema N during the rollout.
* **Version skew:** the control plane and the router support cells one release behind them. The cell admin contract is a versioned proto.

## 11. Tanvo Cloud Bills Itself

Tanvo Cloud is billed by Tanvo ([Architecture §13.3](architecture.md#133-tanvo-cloud)) through an ordinary organization, **Tanvo Cloud Billing**, in the internal cell:

* Each Cloud organization is a customer there, subscribed to its plan.
* The control plane meters the cells: it pulls each cell's usage through `CellAdminService.ListUsage` (events ingested, invoices finalized, customers) window by window, and sends it to the billing organization through the public ingestion API. A cell stays a plain Tanvo installation that knows nothing of the billing organization.
* The plan's entitlements (`ee/*` services, ingestion limits, dedicated cells) are pushed by the control plane into the directory. The router enforces the limits, and the service tokens carry the services.
* The console's **Plan and billing** page shows the organization's plan (`AccountService.GetOrganizationBilling`) and links to its customer portal in the billing organization, where its usage and invoices are; the control plane issues the portal URL.

## 12. The Console

The console stays one build (`apps/web`) for both deployments and discovers the Cloud at run time.

* **Capability discovery.** The console is in the Cloud when `TANVO_CLOUD_URL` (the control plane) is set. Its server then reads `AccountService.GetCapabilities` for a signed-in member: `regions` (code, city, endpoint, the home region first) and `billing`. Self-hosted has none, and those pages and fields do not appear.
* **Upstream per organization.** The console's server sends `AccountService` calls to the control plane, and a call naming an organization to that organization's regional endpoint, read from `AccountService.ListOrganizations` and kept for a minute. Every other call, identity included, goes to `TANVO_API_URL`, the home region's router, which forwards it to identity. The Data API and the assistant default to the organization's endpoint too. In self-hosted Tanvo, all of them are `TANVO_API_URL`.
* **Organization switcher:** built from the directory's membership index (`ListOrganizations`), across regions; each organization shows its region code. The member's own record in an organization comes from its cell, since identity holds no memberships. Sign-up creates the user alone, and a member with no organization is taken to Create organization.
* **Create organization:** a region picker (city and code, the nearest preselected by timing each region's `/healthz` from the browser), in the Cloud only. The page's request ID makes a retry return the same organization.
* **Settings → General:** shows the region. **Developers** shows the region's API and ingestion endpoint in every example and SDK snippet.
* **Plan and billing** ([§11](#11-tanvo-cloud-bills-itself)): Cloud only.
* **Maintenance banner:** while the organization is `read_only`, a banner explains that writes are paused and when they resume.
* **Following a refusal.** A call the console cannot place, such as the customer portal's (its token names the organization, but the visitor is no member), goes to `TANVO_API_URL`. A router of another region refuses it with `wrong_region`, naming the endpoint; the console's server sends the call there once and keeps the endpoint for a minute. The same covers an organization moved between regions while its endpoint is cached.
* **Not in the console:** cells, placement, capacity and moves are operations work, handled by the control plane's tooling and `tanvo admin`. Members never see cells.

## 13. Implementation Plan

The plan runs in five phases. Phases 0 to 2 change the AGPL core and are reviewed against one rule: **self-hosted Tanvo needs no `ee/cloud` component, and works with the default value of every setting**. Each step ends with `pnpm nx run-many -t build test lint tidy-check buf-lint migrate-check migrate-lint sqlc-check` green, its documents updated in English and Simplified Chinese, and one commit per logical change.

### 13.1 Phase 0: Pre-release Cleanup

Tanvo has not been released, so the code drops what it kept for its own earlier versions before the Cloud work builds on it. Behaviours ported from lago (such as graduated tiers that are not adjacent, or provider tax rows without a base) are lago's own rules, not Tanvo's history, and stay.

| # | Work | Files | Done when |
| :--- | :--- | :--- | :--- |
| 0.1 | Squash the 42 Atlas migrations of `libs/store/migrations` into one baseline generated from `libs/store/schema/`, and rehash `atlas.sum`. The `NOT VALID` checks, concurrent index files and `nolint` opt-outs of the squashed files disappear, since a baseline creates every table empty. | `libs/store/migrations/`, `libs/store/schema/` | `migrate-check` passes; a fresh database migrates in one file; the store suites pass |
| 0.2 | Fold the `ALTER TABLE … ADD COLUMN IF NOT EXISTS` statements of both event store schemas into their `CREATE TABLE` statements, and drop the comment saying `libs/store` will own the PostgreSQL event store as versioned migrations, or carry it out. | `libs/eventstore/postgres/schema.sql`, `libs/eventstore/clickhouse/schema.sql` | The event store conformance suites pass on PostgreSQL, ClickHouse and replicated ClickHouse |
| 0.3 | Remove generation 0 of the ClickHouse usage bucket definitions (rows keyed by the bare definition ID, "written before generations"): every definition gets a generation, and `instanceKey` always appends it. | `libs/eventstore/clickhouse/buckets.go`, `maintain.go`, `schema.sql` | Bucket and maintenance tests pass, without a generation-0 case |
| 0.4 | Remove the `reserved` field numbers and names of the protos, renumbering where that leaves no gap worth keeping, and regenerate `gen/` and the descriptor set. | `libs/proto/tanvo/**` | `buf lint` passes; `buf breaking` is not run until the first release |
| 0.5 | Sweep for other compatibility code with the search patterns of this review (`legacy`, `written before`, `stored before`, `previous release`, `still accepted`, `IF NOT EXISTS` in schema files), and remove each hit that serves Tanvo's own history. | All modules | No hit remains that serves an earlier Tanvo version |
| 0.6 | State the pre-release rule in the documents: until the first public release, formats and contracts change in place, and the migrations may be squashed again; from the first release on, merged migrations are never modified and `buf breaking` runs against the release. | `AGENTS.md`, `docs/development.md`, `docs/architecture.md` §5.2 (with translations) | The rule appears in each document |

### 13.2 Phase 1: Core Seams

These steps are independent of each other and can land in any order.

| # | Work | Files | Done when |
| :--- | :--- | :--- | :--- |
| 1.1 | **Routable credentials** (§5.3): the new API key, portal, invitation and x402 token formats; webhook, document and OAuth callback URLs with the organization ID; a shared parser `core.OrganizationOf(credential)` | `libs/auth`, `libs/billing`, `libs/core`, `apps/server`, `providers/*`, `apps/web` | Each credential and URL round-trips through the parser; RPC and provider webhook tests pass with the new formats |
| 1.2 | **Organization lifecycle and epochs** (§7.2, §7.3): an `organizations.lifecycle_state` and `epoch`; enforcement in the RPC interceptors, ingestion, the clock and the job workers; `tanvo admin org set-state` | `libs/core`, `libs/store`, `libs/jobs`, `libs/ingest`, `apps/server` | Table-driven tests per state over RPCs, ingestion, the clock and jobs; a `moved` organization is never billed by the periodic run |
| 1.3 | **Identity split** (§4): refresh tokens plus Ed25519 access tokens; the verifier as the only authentication of sessions in cells; the profile cache and the revocation deny list behind ports with in-process implementations; the console's server refreshing access tokens | `libs/auth`, `libs/core/port`, `apps/server`, `apps/web` | Sign-in, SSO, sign-out, revocation and member removal tests pass; no request looks up `sessions` except a refresh |
| 1.4 | **Global claims port** (§3): `port.GlobalClaims` around slug, email, SSO domain and x402 settlement inserts; the self-hosted implementation does nothing | `libs/core/port`, `libs/auth`, `libs/billing`, `apps/server` | Tests with a fake that refuses prove each insert stops before commit |
| 1.5 | **Row-level security hardening** (phase 7 of the roadmap): policies on every tenant table, `TANVO_DATABASE_ROW_LEVEL_SECURITY` on in CI, and a test that a transaction without the tenant sees nothing | `libs/store` | The full suite passes with row-level security on |
| 1.6 | **Telemetry attributes**: `TANVO_CELL_ID` and `TANVO_REGION` (optional) become the `tanvo.cell.id` and `cloud.region` resource attributes | `apps/server`, `ee/*` binaries | The resource carries them when set |

### 13.3 Phase 2: Organization Moves and Packaging

| # | Work | Files | Done when |
| :--- | :--- | :--- | :--- |
| 2.1 | **`CellAdminService`** (internal, mTLS or service token): create an organization with a given ID and epoch, set its state and epoch, report the cell's load metrics, export and import | `libs/proto/tanvo/celladmin/v1`, `apps/server` | RPC tests over a real server |
| 2.2 | **Organization export and import** (§7.4): row-filtered publication and subscription for PostgreSQL, ClickHouse copy by organization, blob prefix copy, River job transfer, cut-over steps; `tanvo admin org export|import|move` | `libs/store`, `libs/eventstore`, `libs/jobs`, `apps/server` | An integration test moves an organization with live writes between two PostgreSQL and ClickHouse containers, then bills it once in the target |
| 2.3 | **Helm chart** for one cell (§10), also the self-hosted Kubernetes install, with values for shared or dedicated clusters | `deploy/helm/tanvo` | `helm lint`, a kind-based smoke test in CI, and the self-hosted guide updated |

### 13.4 Phase 3: The Cloud Layer (`ee/cloud`)

| # | Work | Done when |
| :--- | :--- | :--- |
| 3.1 | **Control plane**: identity hosted with `libs/auth` over its own PostgreSQL; the directory (organizations, regions, epochs, membership index); global claims; sign-up and organization creation; the change feed and snapshots | Tests over a control plane and two cells in containers |
| 3.2 | **Region and cell registries** (§2.3, §10): their schema, validation, and the placement engine over declared capacity and measured load | Table-driven placement tests over registries with different capacities |
| 3.3 | **Router** (§5.4): directory in memory from the feed, credential parsing, region check, rate limits, epoch header, stream proxying | Tests for stale-feed fencing, wrong region, unknown organization and throttling |
| 3.4 | **Move orchestration** (§7.4) on `CellAdminService`, with rollback | A chaos test that kills each participant at each step and checks that the organization is billed once |
| 3.5 | **Cloud billing** (§11): metering from cells to the Tanvo Cloud Billing organization, and entitlements pushed to the directory | An end-to-end test that a cell's usage appears on the account's invoice |

The Cloud layer is the module `ee/cloud`. Like every `ee/*` module it imports only `libs/proto` and other `ee/*` modules, and reaches cells only through their proto contracts.

**Control plane (3.1).** Tanvo Cloud's identity is a `tanvo` installation with `TANVO_IDENTITY_ONLY`: a sign-up creates the user alone, and a sign-in asks for no membership. It signs access tokens with `TANVO_ACCESS_TOKEN_KEYS`, which the cells (`TANVO_ACCESS_TOKEN_PUBLIC_KEYS`) and the control plane verify. The control plane is `tanvo-cloud serve`, configured by `TANVO_CLOUD_*` variables. It keeps the directory in the schema `cloud` of its own PostgreSQL: each organization's name, slug, region, cell, state, epoch and limits. Every change takes the next value of one sequence under a transaction lock, so the feed's versions commit in order and a reader never skips one. `tanvo.cloud.v1` serves `DirectoryService` to routers (a region's snapshot, `ListChanges` with a long-poll wait, and `LookupOrganization`), `ClaimsService` to cells and identity, and `AccountService` to members. An installation with `TANVO_CLOUD_URL` and `TANVO_CLOUD_TOKEN` makes its global claims there ([§3](#3-bounded-contexts-what-is-global)). Memberships are claims too: kind `membership`, key `<user id>:<organization id>`, owned by the organization. They are the membership index `ListOrganizations` reads. `CreateOrganization` runs in two phases. The control plane first claims the slug and records the organization as `creating` in the cell placement chooses. It then creates the organization there through `CellAdminService`, with the member as admin and their profile copied from identity, and marks it `active`. A retry with the same request ID resumes where the first attempt stopped, and the feed and lookups never show an organization still `creating`. Internal callers present static tokens `<role>:<name>:<token>`, with the roles router, cell and operator. Cell admin tokens are signed for each call with `TANVO_CLOUD_CELL_ADMIN_KEY`. Still missing: profile changes and revoked sessions on the feed (§4.1, §4.2). A cell's profile copy is written only when the organization is created, and a revoked session keeps working in the cells until its 10-minute access token expires. An end-to-end test runs identity and two cells as `tanvo` processes against the control plane.

**Registries and placement (3.2).** `ee/cloud/registry` reads `regions/<code>.yaml` and `cells/<id>.yaml` from the GitOps repository and refuses unknown keys, reporting every problem at once. A region holds its city, endpoint, whether it is the home region, its connected backup region, its retention period for moved organizations (7 days by default), and the default capacity and placement of its cells. A cell holds its region, state, whether it is dedicated, the internal URLs of its `api` Service and of its `CellAdminService`, its capacity and placement over the region's defaults, and the clusters it uses, which only GitOps reads. Sizes take binary or decimal units (`3TiB`) and durations take a day unit (`7d`). `ee/cloud/placement` computes a cell's utilization as its highest ratio of measured load to a declared limit, skipping undeclared limits. It places a new organization in the open, non-dedicated cell of its region with the highest `weight × (1 − headroom − utilization)`, or in the dedicated cell its plan names. It reports the open cells past `1 − headroom` of a limit, which the control plane closes, and alerts when the region's open cells have less than one cell of room left.

**Router (3.3).** `ee/cloud/router` runs as `tanvo-cloud router`, configured by `TANVO_ROUTER_*` variables. Its directory loads the region's snapshot and follows `ListChanges`. When the feed fails it backs off and keeps routing on its last state. An organization missing from memory costs one `LookupOrganization`, shared by the requests waiting for it. The router remembers an unknown organization for 5 seconds and another region's for a minute. Organizations are found in the order of §5.3:

1. the webhook, x402 and file-link paths;
2. the bearer credential (an API key or a scoped token);
3. the `X-Tanvo-Organization` header;
4. an OAuth callback's `state`.

A request naming none goes to identity. The router can answer the following errors:

* `NotFound` / `unknown_organization`.
* `FailedPrecondition` / `wrong_region`, with the region and its endpoint in the metadata.
* `ResourceExhausted` / `body_too_large`.
* `ResourceExhausted` / `rate_limited`, with `Retry-After`.
* `Unavailable` / `organization_moving`, with `Retry-After`, while a move has switched cells and the directory does not show it yet (3.4).

Each error is written in the request's protocol: Connect, gRPC or gRPC-Web. Rate limits are token buckets in the region's Valkey, run by a script that reads the server's clock. Without Valkey each replica limits alone, and when Valkey fails the router lets requests through. The plan's limits come from the directory entry, and the router's defaults fill in the zeros. Requests reach the cell over h2c with `X-Tanvo-Cell-Epoch`; the router discards an epoch the client sent. Following a move: a cell refusal carrying an epoch makes the router look the organization up again. If the placement has a later epoch, the router keeps it and resends the request there, once. It does this when the body was at most 1 MiB and kept; a streamed body gets the refusal, and the next request goes to the new cell. An invitation token travels in a request body, so the console sends the organization header with it.

**Moves (3.4).** `ee/cloud/moves` orchestrates moves between the open cells of a region. An operator runs `tanvo-cloud move <org> <cell>`, and `tanvo-cloud move resume` settles the moves an earlier run left running. The directory records each move in `cloud.moves` before anything changes, and allows one running move per organization. The data move is `tanvo admin org move`, run as a child process with the cells' TOML files from `TANVO_CLOUD_MOVE_CONFIGS`, and with an optional `<cell id>.args` file of extra arguments, such as `--source-conninfo`. The move holds a lock in the source database for its whole run, and the lock dies with its process. The control plane settles a move from what the cells report through `GetPlacement`:

* If the target holds the organization `active` at a later epoch and the source holds it `moved` at that epoch, the directory places it in the target, in the transaction that marks the move completed.
* Otherwise `tanvo admin org move --recover` completes or rolls back what the stopped move left, and the move is settled again: completed, or rolled back with the organization `active` at its epoch in the source and absent from the target.
* A move the cells still disagree on, or whose recovery the lock refuses, stays running for the next resume.

The directory changes only once, after the cells switched. Until then a router that meets the old cell's refusal at an epoch past the directory's answers `Unavailable` / `organization_moving` with `Retry-After`. The clock does no work for a `read_only` organization, nor for a copy still being imported, so only the side that owns the organization bills it, whenever the move runs. A chaos test injects each fault at each step: the orchestrator crashing, the mover killed or failing, and a cell not answering. It injects a second fault at each step of the first resume. After a last resume, exactly one cell owns the organization, the directory names that cell at its epoch, and no two cells were ever in a state to bill it. An end-to-end test moves an organization between two `tanvo` cells through the control plane and follows it through the router. Not done: the moves' rate limit and automatic rebalancing (4.3).

**Cloud billing (3.5).** `ee/cloud/billing` runs in `tanvo-cloud serve` when `TANVO_CLOUD_BILLING_URL` is set, every `TANVO_CLOUD_BILLING_INTERVAL` (one minute), and once with `tanvo-cloud bill`. It reaches the billing organization through its public API with the API key `TANVO_CLOUD_BILLING_API_KEY`. Each run first syncs: every organization of the directory gets a customer and a subscription whose external IDs are the organization's ID, on `TANVO_CLOUD_BILLING_PLAN` when it has none, and the directory's limits of each organization become those its plan has in `plans/<code>.yaml` of the registry. Then it meters: for each serving cell it reads the windows of `TANVO_CLOUD_METER_WINDOW` (one hour, aligned on the Unix epoch) that ended `TANVO_CLOUD_METER_LAG` (ten minutes) ago, from a watermark per cell in `cloud.metering`, and sends each organization's usage as the events `tanvo_cloud_events`, `tanvo_cloud_invoices` and `tanvo_cloud_customers`, timestamped just before the window's end. Their transaction IDs name the organization, the metric and the window, so a window sent again after a crash, or reported by both sides of a move, is counted once; the watermark moves only after the window is sent. An end-to-end test runs a billing cell, meters an organization's events through the router, and finds them on its invoice.

### 13.5 Phase 4: Console and Launch

| # | Work | Done when |
| :--- | :--- | :--- |
| 4.1 | Console (§12): capability discovery, the per-organization upstream, region picker, region in settings and developer pages, Plan and billing page, maintenance banner; strings in three languages | Pages checked in both themes and at phone width; the self-hosted console shows none of the Cloud pages |
| 4.2 | First regions and cells with Terraform and GitOps; the internal billing cell; release waves; backups and a restore drill whose time feeds placement | The end-to-end suite runs against the Cloud, which is phase 7's completion criterion in the [roadmap](roadmap.md) |
| 4.3 | Rebalancing, dedicated cells, a second region, moves between regions on request | A move between cells and one between regions in production-like staging, within the pause target |

## 14. Rejected Alternatives

* **One shared database sharded by organization (Citus- or Vitess-style).** Cross-shard billing transactions, River and advisory locks would all become distributed problems, and self-hosted would diverge from the Cloud. Cells keep each organization's transactions local.
* **A schema or database per organization.** Migrations and connections explode at thousands of tenants, for nothing that row-level tenancy by `organization_id` does not already give.
* **Global active-active billing data.** Writes in several regions invite double billing and conflicts, and defeat data locality. Billing data has exactly one home.
* **A global API hostname forwarding between regions.** It couples regions and moves payloads across them. Each region has its own endpoint, as Appwrite's do.
* **Capacity limits in code.** Cells differ in hardware and topology, so limits belong to each cell's registry entry.
* **Routing by a lookup on every request.** It makes the control plane a hard dependency of every API call. A directory in memory with fencing is as correct without that dependency.
* **A Cloud fork of the core.** It would drift, and self-hosted users would get second-class releases. Every Cloud seam is a port in the core with a self-hosted default.
