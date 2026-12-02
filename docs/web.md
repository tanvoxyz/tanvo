# Tanvo Web Console

> English | [简体中文](web.zh-CN.md)

The design of `apps/web`, the administration console (phase 6 of the [Roadmap](roadmap.md)), and of the libraries it is built from: `libs/design` (tokens, icons, brand, strings), `libs/ui` (React components) and the TypeScript package of `libs/proto`.

## 1. Scope

The console covers every page of lago's front end at release v1.57.0 except the staff administration pages and the legacy analytics, on Tanvo's own API and design. It talks to the server only through the Connect API that public clients use ([Architecture §4](architecture.md#4-contracts-and-api-libsproto-appsserver)); there is no private console API. The pages and their status are listed in [Parity](parity.md).

## 2. Technology

| Concern | Choice |
| :--- | :--- |
| Framework | TanStack Start (server rendering, server routes) with TanStack Router (typed file routes, search params) |
| Data | TanStack Query through `@connectrpc/connect-query`, on `@connectrpc/connect-web` and protobuf-es (`@tanvo/proto`) |
| Forms and tables | TanStack Form; TanStack Table and Virtual |
| Components | Base UI primitives styled with Tailwind CSS v4, in `libs/ui` |
| Charts | SVG charts of `libs/ui` (no chart library) |
| Documentation | Fumadocs under `/docs` |
| Server | srvx on Node (`server.mjs`), or Cloudflare Workers |
| Quality | Biome (format and lint), TypeScript, Vitest, Playwright |

## 3. Structure

```text
libs/design/      tokens/ (DTCG JSON), icons/, brand/, strings/<locale>/<area>.json,
                  build/ → gen/ts (tokens.css, theme.css, icons.ts, strings.ts)
libs/ui/          src/ components, gallery/ (the component gallery), tests
libs/proto/       gen/ts: protobuf-es messages and service descriptors
apps/web/src/
  routes/         file routes: _auth/ (sign-in, sign-up, invitations, password),
                  o/$org/ (the console of an organization), api/connect.$ (the proxy)
  components/     shell, navigation, form kit, page layouts, search, links
  lib/            transport, loaders, lists, query client, preferences, server/ (session, proxy, config)
```

`libs/ui` knows nothing of the API: it takes values and callbacks. Everything that calls the API lives in `apps/web`.

## 4. Design System

* **Tokens** (`libs/design/tokens`) are DTCG JSON: a palette of slate grays, jade (the accent) and the status and chart hues; semantic colors and layered shadows for the light and dark themes; typography, spacing, radius, layout and motion. The Chinese locales put the system's Han faces after Geist. The build emits CSS variables (`--tanvo-*`) and a Tailwind theme that maps them to utilities (`bg-surface`, `text-fg-muted`, `text-title-2`).
* **Themes** follow the system unless the member picks light or dark (`data-theme` on `<html>`); dark colors are their own steps of the palette, not inversions. Two densities change row and control heights.
* **Components** are specified in [libs/design/components.md](../libs/design/components.md) and implemented in `libs/ui`; the gallery shows each in every state, locale and theme.
* **Icons** are Phosphor icons chosen by name in `libs/design/icons/icons.json`, emitted as one typed set.
* **Charts** use a categorical order validated for color-vision deficiencies in both themes; payment states use the status colors.

## 5. Data

* **Session proxy.** The browser never holds the session's tokens. It calls `/api/connect/<service>/<method>` on the console's origin; the console server forwards the call to the API server (`TANVO_API_URL`) with the access token from the `tanvo_access` cookie (httpOnly, Secure over HTTPS, SameSite Lax). That cookie expires 30 seconds before its token; when it is gone, the server gets a new one with the refresh token of the `tanvo_session` cookie (`AuthService.RefreshSession`, [Cloud §4.1](cloud.md#41-signed-access-tokens)), and a refused refresh clears both cookies. The RPCs that open a session (sign-up, password sign-in, OIDC sign-in, accepting an invitation, resetting a password) have its tokens moved from the response into the cookies; SignOut clears them.
* **Organization.** Every page under `/o/$org` sends the organization in `X-Tanvo-Organization`. The organization layout loads the member and their permissions once; pages hide actions the member's role does not grant, and the server enforces them regardless.
* **Server rendering.** Each request has its own query client; route loaders fetch what the page needs (`ensure`) with a transport that calls the API directly from the console server, and the browser hydrates the same cache, keyed by organization, so the first paint has data and no request repeats. Pages read the cache with `useSuspenseQuery`. List pages prefetch their first page the same way (`prefetchList`), building the list's input from the URL's search with the function the page uses, and empty fields are dropped from a list's input, so that the loader's query and the page's share one cache entry. Links preload their route on hover or focus, so a page opened from the console usually has its data before it renders.
* **Lists** page with the AIP fields `page_size`, `page_token` and `next_page_token`; search and filters live in the URL so that a list can be shared and restored.
* **Writes** are mutations followed by invalidation. Updates send an `update_mask` of the changed fields only. Server validation errors (field violations) are shown on their fields, translated by reason; other errors become toasts.
* **Customer portal.** The portal's pages send the token of their link in `X-Tanvo-Portal-Token`; the proxy forwards it as the credential of `CustomerPortalService` calls only. An expired link shows its own page rather than the sign-in page.
* **Presence.** Proto fields have explicit presence: the console leaves empty optional values unset rather than sending empty strings.

## 6. Routes and URLs

| Path | Content |
| :--- | :--- |
| `/sign-in`, `/sign-up`, `/forgot-password`, `/reset-password/$token`, `/invitation/$token`, `/auth/$provider/callback` | Authentication |
| `/` | Redirects to the member's first organization |
| `/o/$org/…` | The console of an organization: dashboard, customers, subscriptions, invoices, payments, credit notes, quotes, contracts, catalog, analytics, settings; the developers area opens in a panel under any page (`?devtools=<section>` reopens it, and `/o/$org/developers/…` redirects there) |
| `/customer-portal/$token/…` | The customer portal, opened by a link from `CustomerService.GeneratePortalUrl` (valid 12 hours) |
| `/api/connect/*` | The Connect proxy |
| `/docs/$locale/…` | The documentation |

Console URLs carry no locale: the language is the member's preference, so a link works for every member. Documentation URLs do carry one, so that each language is indexed.

## 7. Languages

The console speaks English, Simplified Chinese and Traditional Chinese. Strings live in `libs/design/strings/<locale>/<area>.json`, one file per area of the console; English entries carry a description for translators. Messages use `{name}` arguments and ICU plurals with the CLDR categories; the build checks that every locale has every key with the same arguments. The member's locale, theme and density are cookies, so the server renders the page in them; the locale defaults to the browser's languages. Amounts, dates and numbers are formatted with `Intl` in the member's locale; a customer's documents use the customer's document locale, which the console only chooses.

## 8. Deployment

The same build runs as a Node server or a Cloudflare Worker (`TANVO_WEB_TARGET=cloudflare`).

| Variable | Default | Meaning |
| :--- | :--- | :--- |
| `TANVO_API_URL` | `http://localhost:8080` | Origin of the API server the console calls; in Tanvo Cloud, the home region's router |
| `TANVO_CLOUD_URL` | | Origin of the Tanvo Cloud control plane; set, it turns on the Cloud pages and sends each organization's calls to its region ([Cloud §12](cloud.md#12-the-console)) |
| `TANVO_ANALYTICS_URL` | the organization's API origin | Origin of the analytics service serving the Data API, which the console calls with short-lived service tokens |
| `TANVO_ASSISTANT_URL` | the organization's API origin | Origin of the assistant service ([architecture §14.3](architecture.md#143-assistant-deployment)), which the console calls with the member's short-lived MCP token |
| `PORT`, `HOST` | `3000`, all interfaces | Listening address (Node) |
| `TANVO_WEB_TRUST_PROXY` | | `true`, `loopback` or a list of proxy addresses whose forwarded headers are trusted (Node) |
| `TANVO_WEB_INSECURE_COOKIES` | | `1` drops the Secure flag even over HTTPS, for local setups behind a TLS-terminating proxy |

The container image is built from the repository root with `docker build -f apps/web/Dockerfile .` (the `NODE` build argument picks the Node base image) and runs `server.mjs` as an unprivileged user on port 3000; `GET /healthz` answers 200 for probes. On Kubernetes the Helm chart `deploy/helm/tanvo` runs it as its `web` component beside the API, and the `tanvo-cloud` chart runs the Cloud's console in the home region's release (`console`) when it is not on Workers. On Node, `server.mjs` serves the hashed assets with a year-long immutable cache and everything else through the TanStack Start handler. On Workers, `cloudflare.config.ts` describes the Worker for Cloudflare's `cf` CLI and the Cloudflare Vite plugin: `pnpm build:cloudflare` runs `cf build` and `pnpm deploy` runs `cf deploy`, and the variables above are taken from the environment of the build, the optional ones left out when unset.

## 9. Quality

`pnpm nx run-many -t lint test` runs Biome and TypeScript over `apps/web` and `libs/ui`, and the Vitest suites (message formatting, chart scales and components in jsdom in `libs/ui`; the console server's libraries in `apps/web`). `pnpm nx e2e web` builds the console, then runs Playwright requests against the built Node server, with no API server: the pages served without the API, the documentation in each language, the proxy when the API is unreachable (Connect `unavailable`, HTTP 503), the refusal of cross-site calls and the caching of assets. Pages are checked in a browser against a local server, in both themes and at phone width.
