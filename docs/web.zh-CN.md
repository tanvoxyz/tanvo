# Tanvo Web 控制台

> [English](web.md) | 简体中文

本文描述管理控制台 `apps/web`（[路线图](roadmap.zh-CN.md)第 6 阶段）的设计，以及构成它的各个库：`libs/design`（令牌、图标、品牌、文案）、`libs/ui`（React 组件）和 `libs/proto` 的 TypeScript 包。

## 1. 范围

控制台覆盖 lago 前端 v1.57.0 版本的全部页面，员工管理页面与旧版分析除外，并基于 Tanvo 自己的 API 与设计实现。它只通过公开客户端使用的 Connect API 与服务器通信（[架构 §4](architecture.zh-CN.md#4-契约与-apilibsproto-appsserver)），没有私有的控制台 API。各页面及其状态列于[对等性](parity.zh-CN.md)。

## 2. 技术

| 方面 | 选择 |
| :--- | :--- |
| 框架 | TanStack Start（服务端渲染、服务端路由）与 TanStack Router（类型化文件路由、搜索参数） |
| 数据 | 经由 `@connectrpc/connect-query` 的 TanStack Query，基于 `@connectrpc/connect-web` 与 protobuf-es（`@tanvo/proto`） |
| 表单与表格 | TanStack Form；TanStack Table 与 Virtual |
| 组件 | 以 Tailwind CSS v4 定制样式的 Base UI 原语，位于 `libs/ui` |
| 图表 | `libs/ui` 的 SVG 图表（不使用图表库） |
| 文档 | `/docs` 下的 Fumadocs |
| 服务器 | Node 上的 srvx（`server.mjs`），或 Cloudflare Workers |
| 质量 | Biome（格式化与检查）、TypeScript、Vitest、Playwright |

## 3. 结构

```text
libs/design/      tokens/（DTCG JSON）、icons/、brand/、strings/<locale>/<area>.json，
                  build/ → gen/ts（tokens.css、theme.css、icons.ts、strings.ts）
libs/ui/          src/ 组件、gallery/（组件库页面）、测试
libs/proto/       gen/ts：protobuf-es 消息与服务描述符
apps/web/src/
  routes/         文件路由：_auth/（登录、注册、邀请、密码）、
                  o/$org/（某个组织的控制台）、api/connect.$（代理）
  components/     外壳、导航、表单套件、页面布局、搜索、链接
  lib/            传输、加载器、列表、查询客户端、偏好、server/（会话、代理、配置）
```

`libs/ui` 对 API 一无所知：它只接收值与回调。所有调用 API 的代码都在 `apps/web` 中。

## 4. 设计系统

* **令牌**（`libs/design/tokens`）是 DTCG JSON：蓝灰、玉色（强调色）以及状态色与图表色的调色板；亮色与暗色主题的语义颜色与分层阴影；字体、间距、圆角、布局与动效。中文语言环境在 Geist 之后使用系统的汉字字体。构建产出 CSS 变量（`--tanvo-*`）以及把它们映射为工具类（`bg-surface`、`text-fg-muted`、`text-title-2`）的 Tailwind 主题。
* **主题**跟随系统，除非成员选择亮色或暗色（`<html>` 上的 `data-theme`）；暗色是调色板中各自独立的色阶，而非反色。两种密度改变行与控件的高度。
* **组件**的规范在 [libs/design/components.zh-CN.md](../libs/design/components.zh-CN.md) 中，实现在 `libs/ui` 中；组件库页面展示每个组件在各状态、语言与主题下的样子。
* **图标**是按名称在 `libs/design/icons/icons.json` 中选取的 Phosphor 图标，产出为一个类型化的集合。
* **图表**使用经过校验的类别色顺序，在两种主题下对色觉缺陷者均可区分；付款状态使用状态色。

## 5. 数据

* **会话代理。** 浏览器从不持有会话的令牌。它调用控制台同源的 `/api/connect/<service>/<method>`；控制台服务器把调用转发给 API 服务器（`TANVO_API_URL`），并带上 `tanvo_access` Cookie 中的访问令牌（httpOnly，HTTPS 下为 Secure，SameSite Lax）。该 Cookie 比令牌早 30 秒过期；Cookie 不存在时，服务器用 `tanvo_session` Cookie 中的刷新令牌换取新的访问令牌（`AuthService.RefreshSession`，[Cloud §4.1](cloud.zh-CN.md#41-签名访问令牌)），刷新被拒绝时清除两个 Cookie。打开会话的 RPC（注册、密码登录、OIDC 登录、接受邀请、重置密码）的令牌会从响应移入 Cookie；SignOut 会清除它们。
* **组织。** `/o/$org` 下的每个页面都在 `X-Tanvo-Organization` 中发送组织。组织布局一次性加载成员及其权限；页面隐藏成员角色未授予的操作，而服务器无论如何都会强制校验。
* **服务端渲染。** 每个请求有自己的查询客户端；路由加载器以从控制台服务器直接调用 API 的传输获取页面所需数据（`ensure`），浏览器对同一缓存（按组织分键）进行水合，因此首次绘制即有数据，且不会重复请求。页面通过 `useSuspenseQuery` 读取缓存。列表页以同样方式预取首页（`prefetchList`），用页面自身使用的函数从 URL 的查询参数构造列表输入，并去掉输入中的空字段，使加载器与页面的查询共用同一个缓存条目。链接在悬停或获得焦点时预加载其路由，因此从控制台打开的页面通常在渲染前就已有数据。
* **列表**使用 AIP 字段 `page_size`、`page_token` 与 `next_page_token` 分页；搜索与筛选保存在 URL 中，以便列表可以分享与恢复。
* **写入**是变更后接失效刷新。更新只发送已更改字段的 `update_mask`。服务器校验错误（字段违规）显示在对应字段上，并按原因翻译；其他错误变为提示消息。
* **客户门户。** 门户页面在 `X-Tanvo-Portal-Token` 中发送其链接的令牌；代理只把它作为 `CustomerPortalService` 调用的凭据转发。链接过期时显示专门的页面，而不是登录页。
* **存在性。** Proto 字段具有显式存在性：控制台把空的可选值保持为未设置，而不是发送空字符串。

## 6. 路由与 URL

| 路径 | 内容 |
| :--- | :--- |
| `/sign-in`、`/sign-up`、`/forgot-password`、`/reset-password/$token`、`/invitation/$token`、`/auth/$provider/callback` | 身份验证 |
| `/` | 重定向到成员的第一个组织 |
| `/o/$org/…` | 某个组织的控制台：仪表盘、客户、订阅、发票、付款、贷记单、报价、合同、产品目录、分析、设置；开发者区域在任意页面下方的面板中打开（`?devtools=<部分>` 可重新打开，`/o/$org/developers/…` 会重定向到那里） |
| `/customer-portal/$token/…` | 客户门户，由 `CustomerService.GeneratePortalUrl` 生成的链接打开（12 小时内有效） |
| `/api/connect/*` | Connect 代理 |
| `/docs/$locale/…` | 文档 |

控制台 URL 不带语言：语言是成员的偏好，因此同一链接对每位成员都有效。文档 URL 带语言，以便每种语言都被索引。

## 7. 语言

控制台支持英语、简体中文与繁体中文。文案位于 `libs/design/strings/<locale>/<area>.json`，控制台每个区域一个文件；英文条目带有给译者的说明。消息使用 `{name}` 参数以及采用 CLDR 类别的 ICU 复数；构建会检查每种语言都具有每个键且参数相同。成员的语言、主题与密度保存在 Cookie 中，因此服务器以它们渲染页面；语言默认取浏览器的语言。金额、日期与数字以成员的语言区域通过 `Intl` 格式化；客户的单据使用客户的单据语言，控制台只负责选择它。

## 8. 部署

同一构建既可作为 Node 服务器运行，也可作为 Cloudflare Worker 运行（`TANVO_WEB_TARGET=cloudflare`）。

| 变量 | 默认值 | 含义 |
| :--- | :--- | :--- |
| `TANVO_API_URL` | `http://localhost:8080` | 控制台调用的 API 服务器的源；在 Tanvo Cloud 中是主地域的路由器 |
| `TANVO_CLOUD_URL` | | Tanvo Cloud 控制面的源；设置后启用 Cloud 页面，并把每个组织的调用发往其地域（[Cloud §12](cloud.zh-CN.md#12-控制台)） |
| `TANVO_ANALYTICS_URL` | 组织的 API 源 | 提供 Data API 的分析服务的源，控制台以短期服务令牌调用它 |
| `TANVO_ASSISTANT_URL` | 组织的 API 源 | 助手服务的源（[架构 §14.3](architecture.zh-CN.md#143-助手服务的部署)），控制台以成员的短期 MCP 令牌调用它 |
| `PORT`、`HOST` | `3000`、所有网络接口 | 监听地址（Node） |
| `TANVO_WEB_TRUST_PROXY` | | `true`、`loopback` 或一组代理地址，信任其转发头（Node） |
| `TANVO_WEB_INSECURE_COOKIES` | | `1` 表示即使在 HTTPS 下也去掉 Secure 标志，用于位于终止 TLS 的代理之后的本地环境 |

容器镜像在仓库根目录以 `docker build -f apps/web/Dockerfile .` 构建（构建参数 `NODE` 选择 Node 基础镜像），以非特权用户在 3000 端口运行 `server.mjs`；`GET /healthz` 返回 200，供探针使用。在 Kubernetes 上，Helm chart `deploy/helm/tanvo` 把它作为 `web` 组件运行在 API 旁边；Cloud 的控制台不在 Workers 上时，由 `tanvo-cloud` chart 在主地域的 release 中运行（`console`）。在 Node 上，`server.mjs` 以一年期的 immutable 缓存提供带哈希的静态资源，其余请求交给 TanStack Start 处理器。在 Workers 上，`cloudflare.config.ts` 为 Cloudflare 的 `cf` CLI 和 Cloudflare Vite 插件描述 Worker：`pnpm build:cloudflare` 运行 `cf build`，`pnpm deploy` 运行 `cf deploy`；上表中的变量取自构建时的环境，可选变量未设置时不加入。

## 9. 质量

`pnpm nx run-many -t lint test` 对 `apps/web` 与 `libs/ui` 运行 Biome 与 TypeScript，以及 Vitest 测试集（`libs/ui` 的消息格式化、图表刻度与 jsdom 中的组件；`apps/web` 的控制台服务器库）。`pnpm nx e2e web` 先构建，再以 Playwright 对构建出的 Node 服务器发起请求，无需 API 服务器：无 API 时提供的页面、各语言的文档、API 不可达时的代理（Connect `unavailable`，HTTP 503）、跨站调用的拒绝以及静态资源的缓存。页面在本地服务器上于浏览器中检查，覆盖两种主题与手机宽度。
