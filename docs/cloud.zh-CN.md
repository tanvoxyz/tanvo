# Tanvo Cloud：单元、地域与自托管

> [English](cloud.md) | 简体中文

本文把 Tanvo Cloud 作为一个整体来设计：控制面、地域、单元（cell）、路由、身份、放置、组织迁移、发布和控制台；同时保证自托管 Tanvo 仍是一等公民。本文是 [架构 §13](architecture.zh-CN.md#13-部署) 的扩展。在 Cloud 相关内容上，本文与架构蓝图冲突时以本文为准，并须修正蓝图。

状态：**实施中**，修订于 2026-12-01。[实施计划](#13-实施计划)的阶段 0 至 2、3.1 至 3.5 以及 4.1 已经实现；第一批地域的部署尚未进行。

Tanvo 尚未对外发布，因此本设计不考虑任何向后兼容：格式、URL、schema 和契约都直接修改；[§13.1](#131-阶段-0发布前清理) 会删除代码中为 Tanvo 自身早期版本保留的内容。

## 1. 目标与原则

### 1.1 目标

* **通过增加单元横向扩展**，绝不无限放大单个数据库。
* **故障有界。** 一个坏掉的单元、地域或版本只影响一组已知的、少量的组织。
* **数据本地化。** 组织的计费数据、事件、文档、备份和日志都留在它所选的地域。
* **静态稳定性。** 控制面宕机时，计费、摄取、API key 和已登录的成员照常工作；只有注册、登录和创建组织会停止。
* **在线把组织迁到另一个单元**，写入暂停在几秒到一分钟之间。
* **自托管保持干净。** 一个二进制加一个 PostgreSQL 仍是完整的 Tanvo；AGPL 核心中没有任何只在 Cloud 存在的功能。

### 1.2 原则

1. **一个单元就是一套自托管安装。** 单元运行的 `tanvo serve` 二进制、迁移和 Helm chart，都与自托管 Kubernetes 安装完全相同。单元从 Cloud 获得的一切都经由端口（port）传入，自托管为这些端口装配本地实现。核心的业务逻辑从不涉及单元、地域或控制面，它们只作为遥测属性和配置出现。
2. **Cloud 是开放部件的组合，而不是分叉。** 只有 Cloud 需要的东西（控制面、路由器、单元注册表）放在 `ee/cloud/*`，采用 ELv2；它们只通过 `libs/proto` 中的 proto 契约与单元通信，和所有 `ee/*` 服务一样（[架构 §14](architecture.zh-CN.md#14-企业版ee)）。
3. **一条代码路径。** 当 Cloud 需要核心提供一个接缝（签名访问令牌、可路由凭证、组织生命周期状态）时，自托管在进程内使用同一个接缝。没有任何东西只在 Cloud 中测试。
4. **组织是一切的单位。** 每一行业务数据都已带有 `organization_id`（[架构 §5.4](architecture.zh-CN.md#54-租户隔离)）。放置、路由、迁移、限流以及 Cloud 自身的计费都以它为键。
5. **全局数据少、小，且不在热路径上。** 只有身份和组织目录是全局的；计费、摄取和 API 从不等待对其他地域的调用。
6. **地域彼此独立。** 除非运维者显式连接（例如备份副本），地域之间不共享任何东西。一个组织在任一时刻只属于一个地域中的一个单元，由纪元（epoch）隔离（[§7.3](#73-隔离fencing)），所以计费绝不会执行两次。

## 2. 拓扑

### 2.1 地域

地域是一个**数据中心位置**，以城市和三字母代码命名，做法类似 [Appwrite 的地域](https://appwrite.io/docs/products/network/regions)。它不是司法辖区。组织选择离用户最近的地域，或其数据规则要求的地域。地域决定延迟和数据所在地；Tanvo 不把地域归并为司法辖区。

| 地域 | 代码 | API 端点 |
| :--- | :--- | :--- |
| 法兰克福 | `fra` | `https://fra.tanvo.cloud` |
| 纽约 | `nyc` | `https://nyc.tanvo.cloud` |
| 新加坡 | `sgp` | `https://sgp.tanvo.cloud` |
| … | | |

地域列表是地域注册表中的数据（[§10](#10-部署与发布)），不是代码。新增地域就是新增一条记录，控制台和 SDK 从目录读取列表。

每个地域是一套独立的、跨三个可用区的高可用安装，包含：

* 一个地域路由器（无状态，目录在内存中）；
* 共享的 Kafka 和 ClickHouse 集群、缓存服务器、blob 存储桶和遥测后端；
* 固定的出口 IP 地址，公布给客户加入白名单；
* 一个或多个单元。

全局层很小：边缘（DNS、TLS、部署在 Cloudflare Workers 上的控制台）和控制面。控制面运行在一个主地域，并在每个地域有只读副本。

```text
                ┌──────────────────────── 全局 ────────────────────────────┐
                │ 边缘：DNS、TLS、控制台（Workers，app.tanvo.cloud）           │
                │ 控制面（主地域，各地域有只读副本）                           │
                │   身份 · 目录 · 放置 · Cloud 计费                           │
                └──────────────┬───────────────────────────┬───────────────┘
                               │      目录快照 + 变更流      │
     ┌──────────── 地域 fra（fra.tanvo.cloud）──────────────┐  ┌── 地域 nyc ──┐
     │ 路由器 · Kafka · ClickHouse · Valkey · 存储桶 · OTel   │  │      …       │
     │  ┌ 单元 fra-1 ┐ ┌ 单元 fra-2 ┐ ┌ 单元 fra-acme（专属）┐   └──────────────┘
     │  │ PG 高可用  │ │ PG 高可用  │ │ PG · 独立 Kafka · CH │
     │  │ api·worker │ │ …          │ │ …                    │
     │  │ consumer   │ │            │ │                      │
     │  └────────────┘ └────────────┘ └──────────────────────┘
     └──────────────────────────────────────────────────────┘
```

| 层级 | 存放什么 | 故障域 |
| :--- | :--- | :--- |
| **全局** | 用户、会话、SSO 连接、组织目录、放置信息、Tanvo 自身的计费 | 宕机只停止注册、登录和创建组织（[§9](#9-故障模式)） |
| **地域** | 路由器和共享集群；各单元 | 宕机会停止放在该地域的组织；不会自动故障切换出该地域 |
| **单元** | 一个 PostgreSQL 高可用集群及其 River 队列；自己的 ClickHouse 数据库、Kafka topic 前缀、缓存前缀和 blob 前缀；`api`、`worker`、`consumer` 角色；每单元的 `ee/*` 服务 | 宕机只影响它自己的组织 |

### 2.2 单元拥有什么

PostgreSQL 集群是单元的硬边界：它存放业务数据、River 的任务、计费锁和原始事件日志，也是限制单元规模的因素。单元独占它。

能够独立扩展的重型基础设施在地域内共享，并用现有的配置按单元划分：

| 资源 | 共享布局 | 用于划分的配置 |
| :--- | :--- | :--- |
| Kafka | 每地域一个集群，每单元一组 topic | `TANVO_KAFKA_TOPIC_PREFIX=cell-fra-1.`、`TANVO_KAFKA_CONSUMER_GROUP_PREFIX` |
| ClickHouse | 每地域一个集群（`Replicated` 数据库），每单元一个数据库 | `TANVO_CLICKHOUSE_URL` 中的数据库 |
| 缓存 | 每地域一个 Valkey，每单元一个前缀 | `TANVO_CACHE_PREFIX` |
| Blob 存储 | 每地域一个存储桶，每单元一个前缀 | `TANVO_BLOB_PREFIX` |

单元在注册表中的记录写明它使用哪些集群。**专属单元**指向自己的 Kafka 和 ClickHouse 集群，或者规格不同的 PostgreSQL 部署；chart 相同，只是取值不同。

### 2.3 单元容量是每个单元自己的配置

单元的部署方式各不相同：实例规格、存储、托管或自建的 PostgreSQL、共享或专属的集群。所以设计和代码中都不写死任何容量上限。每个单元在注册表中声明自己的**容量**，控制面把它与单元实测的负载对比（[§6](#6-放置与容量)）。

```yaml
# cells/fra-2.yaml，位于单元注册表
cell: fra-2
region: fra
state: open
postgres: { cluster: fra-2-pg, instance: db.r7g.4xlarge, storage: 4TiB }
kafka: regional
clickhouse: regional
capacity:                       # 每项上限都可省略；省略的不检查
  postgres_data_bytes: 3TiB     # 超过即关闭该单元
  write_load_ratio: 0.5         # 计费高峰时占主库实测写入能力的比例
  organizations: 3000
  events_per_day: 2e9
  restore_time_objective: 1h    # 实测恢复时间超过它时停止放置
placement:
  weight: 1.0                   # 相对于该地域其他开放单元分到的新组织比例
  headroom: 0.2                 # 负载超过任一上限的 80% 时关闭
```

每项上限都是可选的。默认值放在地域的记录中，单元的记录可以覆盖。修改上限就是修改注册表：在下一次放置决策时生效，不需要部署。

## 3. 限界上下文：哪些是全局的

核心的表分成三个上下文。这个划分是对核心的主要改动，因为目前所有表都在同一个数据库里。

| 上下文 | 在 Cloud 中的位置 | 表与概念 | 原因 |
| :--- | :--- | :--- | :--- |
| **身份** | 控制面（全局） | `users`、`sessions`、`user_devices`、`password_resets`、`oidc_states`、Google 登录、SSO 连接及其邮箱域名声明 | 一个人登录一次，可能属于多个单元和地域中的组织；邮箱和 SSO 域名在所有组织间唯一 |
| **目录** | 控制面（全局） | 组织 ID、名称、slug、地域、单元、生命周期状态、纪元；成员关系索引（用户 → 组织，用于组织切换器）；地域列表 | 路由、全局 slug 唯一性、放置 |
| **租户** | 组织所在的单元 | 其余全部，包括 `memberships`、`roles`、`api_keys`、`invites` | 授权留在组织本地，不离开单元即可检查 |

单个单元无法独自检查的跨组织约束，交给控制面作为**全局声明（global claim）**：在单元提交自己的行之前，对一个唯一键做一次幂等插入。

* 组织 slug；
* 用户邮箱；
* SSO 邮箱域名；
* x402 结算：支付摘要与 `(network, transaction_hash)` 在所有组织间唯一（[架构 §5.4](architecture.zh-CN.md#54-租户隔离)），以免一笔转账被入账两次。在 Cloud 中，这两个组织可能位于不同单元。

自托管 Tanvo 保留现在的唯一索引。全局声明是一个端口（`port.GlobalClaims`），自托管实现什么也不做，因为单元自己的唯一索引已能判定。

实现：每个事务的仓储都以 `port.Repos.Claims` 携带该端口，默认是 `port.NoGlobalClaims`，由 `store.WithGlobalClaims` 设置。声明在事务内、行提交前做出；修改或删除所释放的键，在同一事务中于写入行之后释放；回滚的事务留下的声明仍归其所有者，所有者可以再次声明。`auth.CreateUser` 声明邮箱（注册、邀请、单点登录和 `tanvo admin bootstrap`）；创建组织时声明其 slug，slug 已被占用时注册会尝试下一个后缀；修改 slug 时声明新 slug 并释放旧 slug；SSO 连接为它的每个域名声明 `<provider>:<domain>`，归该连接所有。x402 结算由 `X402Settlements` 的装饰器（`port.WithClaims`）覆盖：待结算或已结算的结算声明其支付摘要，带交易哈希的结算声明 `<network>:<hash>`；冲突就是唯一索引给出的同一个 `x402.ConflictError`。冲突的失败方式与已存储的行相同：`user_already_exists`、slug 上的 `already_exists` 或 `domain_not_unique`。

### 3.1 哪些数据会离开地域

只有身份和目录数据会离开地域：成员的邮箱、姓名、密码哈希、设备、会话和 SSO 配置，以及组织的名称、slug、地域和状态。客户、事件、发票、文档、备份、日志和追踪都不会离开。Tanvo 对 Cloud 账户的计费（[§11](#11-tanvo-cloud-用自己计费)）位于主地域，只包含 Tanvo 向该账户收费的内容。

## 4. 身份与会话

### 4.1 签名访问令牌

目前会话是一个不透明令牌，在 `sessions` 中查找（[架构 §4.4](architecture.zh-CN.md#44-认证与授权)）。如果单元每个请求都要查存在控制面中的会话，就会失去静态稳定性。因此身份服务签发两种凭证：

* **刷新令牌**：不透明，由身份服务以哈希形式保存，可撤销，寿命与会话相同；只有身份服务能看到它。
* **访问令牌**：Ed25519 签名，有效期 10 分钟。它携带用户 ID、会话 ID、登录方式、SSO 签发方绑定和过期时间，不包含任何组织信息。单元用身份服务的公钥离线验证它，公钥的分发方式与 `TANVO_SERVICE_TOKEN_KEYS` 相同（[架构 §14.1](architecture.zh-CN.md#141-分析服务的部署)）。随后单元在本地检查成员关系和组织允许的登录方式，与现在一样。

撤销（登出、修改密码、移除成员）在访问令牌有效期内生效。若要立即生效，身份服务在目录变更流（[§5.2](#52-目录变更流)）上发布被撤销的会话 ID，每个单元保留一份拒绝列表，直到这些令牌过期。

**自托管在一个进程内使用同一套方案。** `tanvo serve` 同时包含身份服务和验证方，用自己的密钥签名，把刷新令牌存在 `sessions` 中。控制台仍是一个 HTTP-only cookie，里面放刷新令牌，由控制台服务端获取并续期访问令牌。按请求查询不透明会话的旧方式直接删除，不与新方案并存。

实现：`auth.Sessions` 在登录时签发两种令牌。`Refresh`（`AuthService.RefreshSession`，`POST /v1/auth:refresh_session`，匿名）是唯一读取 `sessions` 的地方；`Authenticate` 离线验证访问令牌（`auth.AccessTokens`），只再查一次拒绝列表。访问令牌的格式是 `base64url(claims).base64url(signature)`：claims 是 `tanvo.access.v1.AccessTokenClaims` 的确定性编码，在上下文前缀 `tanvo.access_token.v1.` 之后用 Ed25519 签名，过期时间不会晚于会话的过期时间。签名密钥来自 `TANVO_ACCESS_TOKEN_KEYS`，未设置时从 `TANVO_SECRET_KEY` 派生；`TANVO_ACCESS_TOKEN_PUBLIC_KEYS` 追加只用于验证的公钥，例如身份服务的公钥。两者都没有时，进程用自己生成的密钥签名，只适合单进程。登出和 `RevokeUser`（密码重置）吊销数据库行，并把会话 ID 放进拒绝列表（`port.RevokedSessions`），直到它们的访问令牌过期；列表保存在进程内，配置了 `TANVO_CACHE_URL` 时也写入共享缓存，因此每个进程都能立即看到登出。移除成员不需要拒绝列表：单元每个请求都会检查成员关系。自托管的成员资料副本就是单元自己的 `users` 表。控制台把刷新令牌放在 `tanvo_session` cookie 中，把访问令牌放在 `tanvo_access` cookie 中，后者比令牌早 30 秒过期；该 cookie 不存在时，控制台服务端会刷新令牌，刷新被拒绝时清除两个 cookie。

### 4.2 单元中的成员资料

单元需要成员的邮箱和姓名，用于成员页面、邀请和审计日志。身份服务在变更流上发布资料变更，每个单元按用户 ID 保存一份只读副本，只复制在本单元某个组织中有成员关系的用户。身份服务才是事实来源。

### 4.3 邀请与 SSO

* **邀请。** 邀请是在单元中创建的租户资源。接受邀请是身份操作（注册或登录），随后在单元中创建成员关系。邀请令牌是可路由的（[§5.3](#53-可路由凭证)）。
* **SSO。** Okta、Entra ID 和通用 OIDC 连接是身份资源。在 Cloud 中，路由器把它们的 RPC 发往控制面；在自托管中，同一服务在进程内运行。它们的客户端密钥用身份服务的密钥封存。[架构 §4.4](architecture.zh-CN.md#44-认证与授权) 中的会话绑定规则不变。

## 5. 路由

### 5.1 主机名

| 主机名 | 提供 | 路由依据 |
| :--- | :--- | :--- |
| `app.tanvo.cloud` | 控制台和文档（`apps/web` 部署在 Cloudflare Workers，靠近成员） | — |
| `auth.tanvo.cloud` | 身份 RPC 与 OIDC 回调 | 控制面 |
| `<code>.tanvo.cloud` | 该地域各组织的 API、摄取、支付渠道 webhook、x402 链接和文档链接 | 地域路由器 → 单元 |

没有全局的 API 主机名。每个组织的凭证和控制台都使用其地域的端点，该端点由目录提供。发往错误地域的请求会被拒绝，返回 `FailedPrecondition` / `wrong_region` 并给出正确的端点，绝不转发。这让地域保持独立，请求内容也不会经过其他地域。

### 5.2 目录变更流

每个地域路由器在内存中保存本地域的目录，控制台服务端保存每个组织所在的地域。每条记录约 100 字节，1000 万个组织约 1 GB。路由器启动时加载快照，然后跟随控制面的变更流，其中每条变更带有单调递增的版本号。它从内存中路由，从不在请求时调用控制面。如果变更流停滞，它继续按最后的状态路由；隔离机制（[§7.3](#73-隔离fencing)）保证即使状态过期，迁移也是安全的。路由器还不认识的组织（比如一秒前刚创建的），会对控制面在本地域的只读副本做一次查询来解析。

同一变更流也把被撤销的会话和资料变更传给各单元。

### 5.3 可路由凭证

每个到达 API 的凭证或 URL 都以明文写出它的组织，这样路由器无需读数据库、无需知道任何密钥就能路由。组织 ID 不是机密。以下格式在所有部署中取代此前的格式；自托管 Tanvo 只是没有路由器去读这个前缀。`core.OrganizationOf` 解析 API key 或限定令牌（`<组织 ID>.<其余部分>`）的组织，路由器使用同一个函数。

| 凭证或 URL | 此前 | 格式 |
| :--- | :--- | :--- |
| API key | 随机 base64url | `tnv_<组织 ID 的 base32>_<密钥>`；单元校验整个 key 的哈希。交给 `tanvo admin bootstrap` 的 key 原样保存，只有符合此格式时才可路由 |
| 会话请求 | `X-Tanvo-Organization` 请求头 | 不变；不带请求头的请求发往身份服务 |
| 客户门户令牌 | HMAC，限定到客户 | `<组织 ID>.<内容>.<mac>`，组织也在签名内容中 |
| 邀请令牌 | 随机 | `<组织 ID>.<密钥>` |
| 密码重置令牌 | 随机 | 不变；属于身份凭证 |
| 支付渠道 webhook | `/webhooks/{provider}/{connection_id}` | `/webhooks/{provider}/{org_id}/{connection_id}` |
| x402 支付链接 | `/x402/invoice_payments/{token}` | `/x402/invoice_payments/{org_id}.{token}` |
| 文档链接 | `/documents/{org_id}/{ref}` | 不变；已经可路由 |
| OAuth 回调（GoCardless、Xero、HubSpot） | 带 `state` 的回调 | `state` 携带组织 ID |

### 5.4 路由器

`ee/cloud/router` 是一个小型无状态 Go 服务，每地域一个 Deployment，位于地域负载均衡器之后。对每个请求，它：

1. 从凭证或请求头中找出组织（[§5.3](#53-可路由凭证)）；没有组织的请求发往身份服务；
2. 在内存中查出该组织的单元、状态和纪元，并拒绝属于其他地域的组织（[§5.1](#51-主机名)）；
3. 按组织套餐执行限流和大小限制，令牌桶放在地域 Valkey 中，在吵闹的租户到达 PostgreSQL 之前就限制它；
4. 把请求转发到该单元的 `api` Service，并附上 `X-Tanvo-Cell-Epoch`（[§7.3](#73-隔离fencing)）。

已迁走的组织会被透明地跟随；迁移中的组织会收到 [§7.2](#72-组织生命周期) 所述的拒绝。Connect 流像其他 HTTP/2 请求一样被代理。

## 6. 放置与容量

控制面为新组织选择位置：

1. **地域**：成员在创建时选择，默认预选离成员最近的地域。只有组织要求迁移时才会改变（[§7.5](#75-跨地域迁移)）。
2. **单元**：在该地域的**开放**单元中，选择相对于其自身声明容量（[§2.3](#23-单元容量是每个单元自己的配置)）余量最大的单元，并按放置权重加权。负载来自各单元的指标：PostgreSQL 大小、写负载、每日事件数、组织数、实测恢复时间。
3. **专属**：企业套餐的组织可以放在或迁到自己的单元。

| 单元状态 | 接收新组织 | 提供服务 | 何时离开该状态 |
| :--- | :--- | :--- | :--- |
| `provisioning` | 否 | 否 | 冒烟测试通过 |
| `open` | 是 | 是 | 负载超过任一声明上限的 `1 − headroom`，或运维者关闭它 |
| `closed` | 否 | 是 | 再平衡使其回到上限以内，或运维者重新开放 |
| `draining` | 否 | 是，迁移进行期间 | 所有组织都已迁出 |
| `retired` | 否 | 否 | — |

当某地域的开放余量低于该地域默认规格的一个单元的容量时，控制面发出告警。新单元就是注册表中的一条新记录，由 GitOps 据此创建它的数据库集群、密钥和 Helm release（[§10](#10-部署与发布)）。

## 7. 组织生命周期与迁移

### 7.1 为什么迁移可行

核心的三个特性让按组织的逻辑复制能做到精确：每张表都以 `organization_id` 为键；ID 都是 UUIDv7，从不使用序列，所以行保留原 ID；按组织的计数器（如发票编号）是 `counters` 表中的行，会随组织一起迁移。

### 7.2 组织生命周期

组织获得一个生命周期状态，保存在单元中，并镜像到目录。自托管运维者也会用它做维护和事故处理：

| 状态 | 读取 | 写入与摄取 | 任务与时钟 |
| :--- | :--- | :--- | :--- |
| `active` | 是 | 是 | 是 |
| `read_only` | 是 | 拒绝：`Unavailable` / `organization_read_only`，带 `Retry-After` | 暂缓（snooze）；无时钟工作 |
| `moved` | 在旧单元中拒绝：`FailedPrecondition` / `organization_moved`，并给出纪元 | 在旧单元中拒绝 | 在旧单元中取消并跳过 |

状态是 `organizations.lifecycle_state`，与放置纪元 `epoch`（§7.3）并列，由 `tanvo admin org set-state <org> <state> [--epoch n]` 同时设置。每个服务进程通过两秒的缓存（`auth.Placements`）读取组织的放置，因此变更会在这段时间内到达每个进程，切换（§7.4）会等待它。RPC 拦截器 `rpc.Lifecycle` 在认证之后运行；`read_only` 的组织仍提供标记为 `NO_SIDE_EFFECTS` 的 RPC，其拒绝带 `Retry-After` 和 ErrorInfo 元数据 `retry_after`。支付服务商 webhook 和 x402 支付链接不是 RPC，对 `moved` 的组织、以及对 `read_only` 组织的写入，回答 `503` 并带 `Retry-After`，让服务商经路由器重新投递。`read_only` 组织的任务暂缓一分钟，不消耗尝试次数；`moved` 组织的任务被取消，其副本已随组织迁走；时钟不给 `moved` 或 `read_only` 的组织、也不给迁移仍在复制进来的组织分派工作（`organization.Repository.WithWork` 会把它们排除），因此迁移期间只有拥有该组织的一侧为它计费。没有组织的请求（如登录）不受影响。

### 7.3 隔离（fencing）

每次放置都有一个**纪元**，每迁移一次加一，且绝不减小（更低的纪元以 `conflict` 拒绝）。单元保存它所拥有的每个组织的纪元（`organizations.epoch`，创建时为 1）；路由器在 `X-Tanvo-Cell-Epoch` 中发送它路由时依据的纪元；纪元不一致的请求会被单元以 `FailedPrecondition` / `stale_epoch` 拒绝，并在同一请求头和 ErrorInfo 元数据 `epoch` 中回答自己的纪元。没有该请求头的请求（如自托管安装中的请求）不做隔离。目录过期的路由器永远无法写入组织的旧单元。时钟和任务 worker 也会检查归属：旧单元的周期计费会跳过 `moved` 的组织，所以每月 1 日绝不会对它计费两次。

### 7.4 在单元间迁移

迁移由 `tanvo admin org move|purge` 和 `libs/proto` 中的 `CellAdminService` 完成。两者都是 AGPL，也能在两套自托管安装之间搬迁组织。控制面按以下步骤编排：

1. **复制。** 在租户表上创建带行过滤器的 PostgreSQL 发布（`WHERE organization_id = …`，需要 PostgreSQL 15 及以上），把初始快照导入目标单元，并复制该组织的 blob 前缀和 ClickHouse 行（逐表 `INSERT … SELECT`）。
2. **追赶。** 逻辑复制持续同步 PostgreSQL 的变更；ClickHouse 从快照的摄取水位之后存储的事件开始追赶。
3. **切换**（写入暂停）：
   1. 设为 `read_only`，等待各路由器在变更流上确认；
   2. 等待该组织的 Kafka 记录全部写入存储，复用 [架构 §7.1](architecture.zh-CN.md#71-摄取路径) 中的摄取屏障；
   3. 等待其行的复制延迟降为零；
   4. 迁移它未执行的 River 任务，这些任务的参数中带有组织 ID；
   5. 先在目标单元、再在目录中提升纪元；
   6. 在旧单元中标为 `moved`，然后在新单元中设为 `active`。
4. **清理。** 保留一段时间后（注册表中的设置，默认 7 天），从旧单元删除它的行。

`CellAdminService`（`tanvo.celladmin.v1`）仅在 `TANVO_CELL_ADMIN_PUBLIC_KEYS` 列出控制面的 Ed25519 公钥时由 `apps/server` 提供。每个 RPC 都需要一个短期的单元管理令牌（默认五分钟）：`CellAdminTokenClaims` 的确定性编码，在上下文 `tanvo.cell_admin_token.v1.` 下签名，指明本单元的 `TANVO_CELL_ID` 或不指明单元。单元离线验证令牌，不接受 API 密钥或会话。该服务按控制面给定的 ID、slug 和纪元创建组织（幂等，并创建其默认计费主体），读取和设置组织的状态与纪元（低于已存纪元时以 `stale_epoch` 失败），并报告单元负载：未处于 `moved` 状态的组织数和数据库大小。`tanvo admin cell-admin-token` 用 `TANVO_CELL_ADMIN_KEY` 签发令牌，供运维人员在自托管安装之间搬迁组织。该服务属于内部接口：文档站点和 MCP 服务器都不包含它。

`tanvo admin org move <id> --target-config <file>` 在它能同时连到的两套安装之间执行上述步骤，经由各自的 `TANVO_DATABASE_DIRECT_URL`（否则 `TANVO_DATABASE_URL`），以拥有这些表并可复制的角色连接；源端以 `wal_level=logical` 运行。在做任何改动之前，若目标端已持有该组织跨组织唯一的键（例如 slug），它会拒绝迁移——控制面的全局声明在单元之间排除了这种情况；初始复制的时长受 `--copy-timeout` 限制。发布涵盖 `public` 和 PostgreSQL 事件存储 schema 中所有带 `organization_id` 列的表（发件箱除外），分区表经由其根表发布；主键不含该列的表设为 `REPLICA IDENTITY FULL`。该组织的用户随之复制，目标端的序列推进到源端之后。切换在设为 `read_only` 后先等待放置缓存 TTL 的两倍，再等待 Kafka 屏障（仅 Kafka 摄取）、其运行中的任务，以及写入源端 WAL 的屏障消息被目标端确认；然后再次复制期间写入的文件与 ClickHouse 行（替换型表会合并重复的行），逐表核对两侧的行数一致，并迁移其待执行的任务。组织最终在目标端以下一个纪元处于 `active`，在源端以同一纪元处于 `moved`；没有控制面时无需更新目录。`tanvo admin org purge <id>` 删除处于 `moved` 状态的组织的行、ClickHouse 行和文件；用户保留。迁移在整个运行期间于源端持有一把会话级 advisory lock，进程退出时服务器会释放它。`--recover` 收尾进程中断的迁移：若目标端已在更高的 epoch 上持有处于 `active` 的组织，就把源端在该 epoch 上标为 `moved`；否则回滚副本。它是幂等的，另一次迁移持有锁时会拒绝执行。

目标是写入暂停不超过一分钟，期间读取始终可用。在第 3.5 步之前失败的迁移，通过删除副本回滚，组织在旧单元中恢复为 `active`。迁移有速率限制，并且从不在组织的计费窗口内进行。

### 7.5 跨地域迁移

机制相同，在为本次迁移显式连接的两个地域之间进行。它会改变数据所在地，所以只在组织所有者明确要求时执行，并记入安全日志。旧地域的备份在保留期满后删除。

## 8. 每个地域的数据面

* **摄取**按组织的模式进行，与现在相同。大型组织使用 Kafka 模式，经由其单元在地域集群上的 topic。为回填和吵闹租户提供按组织的独立通道（路线图第 8 项）此时变得值得做，因为多个单元共享地域集群。
* **对外的 webhook 和支付渠道调用**从该地域公布的出口 IP 发出。
* **邮件**每个地域使用一个服务商，链接指向 `app.tanvo.cloud`。
* **企业服务：**
  * `tanvo-analytics`、`tanvo-pipeline` 和 `tanvo-assistant` 在每个单元中运行，紧挨其只读副本。对话是存放在单元 PostgreSQL 中的客户数据。
  * `tanvo-mcp` 是无状态的，每个地域运行一个，通过路由器调用单元。
* **遥测**留在地域内。只有有界的指标（从不带组织，见[架构 §15](architecture.zh-CN.md#15-安全与可观测性)）会在全局汇总。每个资源都带有 `tanvo.cell.id` 和 `cloud.region`。
* **备份：**每个单元持续归档 WAL，每天做基础备份，存放在地域存储桶中并在各可用区间复制。只有地域注册表显式连接了另一个地域时，才会有跨地域的备份副本。每季度演练一次恢复，实测的恢复时间用于放置决策（[§2.3](#23-单元容量是每个单元自己的配置)）。

## 9. 故障模式

| 故障 | 影响 | 恢复 |
| :--- | :--- | :--- |
| 单元的 PostgreSQL 主库 | 故障切换期间（30 秒以内）该单元的写入暂停；读取由副本继续提供 | 自动切换到另一可用区的同步备库；不丢数据 |
| 整个单元 | 它的组织停止服务 | 从备份恢复到新节点；其他单元不受影响 |
| 一个可用区 | 只有故障切换 | 单元和地域集群都跨三个可用区 |
| 一个地域 | 它的组织停止服务 | 在原地恢复。若已连接另一地域的备份副本，运维者可以在那里恢复并更改这些组织的放置；从不自动执行，因为脑裂可能导致重复计费 |
| 控制面 | 无法注册、登录、创建组织或迁移；已登录的成员、API key、摄取和计费照常工作 | 控制面自身的故障切换；路由器和单元按最后的状态运行 |
| 一个路由器副本 | 它的请求转到其他副本 | 负载均衡器后的无状态副本 |
| 地域的 Kafka 或 ClickHouse | 该地域的 Kafka 模式摄取和用量查询降级；PostgreSQL 模式的组织不受影响 | 现有的重试与死信机制（[架构 §7.1](architecture.zh-CN.md#71-摄取路径)） |
| 有问题的版本 | 由第一波发布发现（[§10](#10-部署与发布)） | 回滚该单元；同一版本内的迁移只做扩展，所以旧版本能在新 schema 上运行 |

访问令牌的签名有效期是 10 分钟。控制面不可达时，控制台继续使用最后一个访问令牌，单元接受过期至多 1 小时的访问令牌。这个宽限只在目录变更流停滞后才生效，时长有上限，每次使用都会记录日志。

## 10. 部署与发布

* **一个 Helm chart `tanvo` 部署一个单元。** 它也是自托管 Kubernetes 的 chart，包含 `api`、`worker`（每个重型队列一个）、`consumer`、`web`（控制台）、迁移 Job，以及可选的 `ee/*` Deployment。单元不运行 `web`：一个控制台服务所有单元。
* **第二个 chart `tanvo-cloud`**（`deploy/helm/tanvo-cloud`，Elastic License 2.0）部署单元之上的一层，镜像由 `ee/Dockerfile` 以 `SERVICE=cloud` 构建。每个地域一个 release，运行该地域的路由器（`router.region`），即地域的公开端点，在目录加载完成后就绪。主地域的 release 还运行控制面：它在启动时于咨询锁下执行目录的迁移，并从 ConfigMap 挂载地域和单元注册表。控制台运行在 Cloudflare Workers 上，或者开启 `console.enabled` 后运行在主地域的 release 中，调用该 release 的路由器和控制面。`tanvo-cloud move` 和 `tanvo-cloud bill` 仍是运维命令：迁移还需要 `tanvo` 可执行文件和各单元的配置。
* **Cloud 层**是一个 GitOps 仓库，存放**地域注册表**（代码、城市、端点、是否为控制面主地域、默认单元容量、连接的备份地域）和**单元注册表**（每个单元一个文件，见 [§2.3](#23-单元容量是每个单元自己的配置)）。ApplicationSet 根据每个单元的记录生成它的 release。Terraform 模块负责开通地域（网络、Kafka、ClickHouse、存储桶、Valkey）和单元（PostgreSQL 集群、密钥）。
* **发布波次：**先是运行 Tanvo 自身计费的内部单元（[§11](#11-tanvo-cloud-用自己计费)），然后每个地域一个单元，再按地域逐个发布其余单元，每一波都以错误预算为门槛。每个单元在滚动发布前以 Job 运行 `tanvo migrate`。同一版本内的迁移只做扩展（[架构 §5.2](architecture.zh-CN.md#52-schema-与迁移)），所以滚动期间单元可以在 N 版本的 schema 上运行 N−1 版本。
* **版本偏差：**控制面和路由器支持比它们落后一个版本的单元。单元管理契约是有版本的 proto。

## 11. Tanvo Cloud 用自己计费

Tanvo Cloud 由 Tanvo 自己计费（[架构 §13.3](architecture.zh-CN.md#133-tanvo-cloud)），方式是在内部单元中开一个普通组织 **Tanvo Cloud Billing**：

* 每个 Cloud 组织都是这里的一个客户，订阅了它的套餐。
* 控制面对单元计量：它按窗口通过 `CellAdminService.ListUsage` 拉取每个单元的用量（摄取的事件、定稿的发票、客户数），并通过公开摄取 API 发送给计费组织。单元仍是一个普通的 Tanvo 安装，对计费组织一无所知。
* 套餐的权益（`ee/*` 服务、摄取上限、专属单元）由控制面推送到目录：限额由路由器执行，服务由服务令牌携带。
* 控制台的**套餐与账单**页面显示组织的套餐（`AccountService.GetOrganizationBilling`），并链接到它在计费组织中的客户门户，用量和发票都在那里；门户 URL 由控制面签发。

## 12. 控制台

两种部署共用同一个控制台构建（`apps/web`），在运行时发现 Cloud。

* **能力发现。** 设置了 `TANVO_CLOUD_URL`（控制面）时，控制台处于 Cloud 中。此时它的服务端为已登录成员读取 `AccountService.GetCapabilities`：`regions`（代码、城市、端点，主地域在前）和 `billing`。自托管没有这些能力，相关页面和字段不会出现。
* **按组织选择上游。** 控制台服务端把 `AccountService` 调用发往控制面，把指明组织的调用发往该组织的地域端点；端点从 `AccountService.ListOrganizations` 读取并缓存一分钟。其余调用（包括身份）发往 `TANVO_API_URL`，即主地域的路由器，由它转发给身份服务。Data API 和助手默认也使用组织的端点。在自托管中，这些都是 `TANVO_API_URL`。
* **组织切换器：**由目录的成员关系索引（`ListOrganizations`）构建，跨地域；每个组织显示它的地域代码。成员在组织中的记录来自其单元，因为身份服务不保存成员关系。注册只创建用户，没有组织的成员会被带到“创建组织”。
* **创建组织：**仅在 Cloud 中提供地域选择（城市和代码，浏览器对各地域的 `/healthz` 计时，预选最近的地域）。页面的请求 ID 使重试返回同一个组织。
* **设置 → 通用：**显示地域。**开发者**页面在所有示例和 SDK 片段中使用该地域的 API 和摄取端点。
* **套餐与账单**（[§11](#11-tanvo-cloud-用自己计费)）：仅 Cloud。
* **维护横幅：**组织处于 `read_only` 时，用一条横幅说明写入已暂停以及何时恢复。
* **跟随拒绝。** 控制台无法定位的调用（例如客户门户的调用：其令牌指明了组织，但访问者不是成员）发往 `TANVO_API_URL`。其他地域的路由器以 `wrong_region` 拒绝它并给出端点；控制台服务端把调用重发到那里一次，并缓存该端点一分钟。组织在端点缓存期间跨地域迁移时同样适用。
* **不在控制台中：**单元、放置、容量和迁移属于运维工作，由控制面的工具和 `tanvo admin` 处理。成员永远看不到单元。

## 13. 实施计划

计划分五个阶段。阶段 0 至 2 修改 AGPL 核心，审查时须遵守一条规则：**自托管 Tanvo 不依赖任何 `ee/cloud` 组件，且每个配置取默认值时都能正常工作**。每一步都要以 `pnpm nx run-many -t build test lint tidy-check buf-lint migrate-check migrate-lint sqlc-check` 全部通过收尾，同时更新中英文文档，每个逻辑改动一个提交。

### 13.1 阶段 0：发布前清理

Tanvo 尚未发布，所以在 Cloud 工作开始之前，代码先删掉为 Tanvo 自身早期版本保留的内容。从 lago 移植的行为（例如非相邻的累进阶梯、没有税基的税务服务商行）是 lago 自己的规则，不是 Tanvo 的历史，保留不动。

| # | 工作 | 文件 | 完成标准 |
| :--- | :--- | :--- | :--- |
| 0.1 | 把 `libs/store/migrations` 的 42 个 Atlas 迁移合并成一个由 `libs/store/schema/` 生成的基线，并重新计算 `atlas.sum`。被合并文件中的 `NOT VALID` 检查、并发建索引文件和 `nolint` 豁免随之消失，因为基线是在空表上建表 | `libs/store/migrations/`、`libs/store/schema/` | `migrate-check` 通过；新数据库只需一个文件即可完成迁移；store 测试通过 |
| 0.2 | 把两个事件存储 schema 中的 `ALTER TABLE … ADD COLUMN IF NOT EXISTS` 合并进各自的 `CREATE TABLE`；删除“libs/store 将以版本化迁移接管 PostgreSQL 事件存储”的注释，或者直接实现它 | `libs/eventstore/postgres/schema.sql`、`libs/eventstore/clickhouse/schema.sql` | 事件存储的一致性测试在 PostgreSQL、ClickHouse 和复制版 ClickHouse 上都通过 |
| 0.3 | 删除 ClickHouse 用量桶定义的 generation 0（即“在引入 generation 之前写入”、以裸定义 ID 为键的行）：每个定义都有 generation，`instanceKey` 始终追加它 | `libs/eventstore/clickhouse/buckets.go`、`maintain.go`、`schema.sql` | 用量桶和维护测试通过，且不再有 generation 0 的用例 |
| 0.4 | 删除 proto 中 `reserved` 的字段号和名称，在不值得保留空号的地方重新编号，并重新生成 `gen/` 和描述符集 | `libs/proto/tanvo/**` | `buf lint` 通过；首次发布前不运行 `buf breaking` |
| 0.5 | 用本次审查用过的检索模式（`legacy`、`written before`、`stored before`、`previous release`、`still accepted`、schema 文件中的 `IF NOT EXISTS`）再扫一遍其他兼容代码，删除每一处服务于 Tanvo 自身历史的代码 | 所有模块 | 不再有服务于 Tanvo 早期版本的命中 |
| 0.6 | 在文档中写明发布前规则：首次公开发布之前，格式和契约直接修改，迁移可以再次合并；从首次发布起，已合并的迁移不再修改，并对照发布版本运行 `buf breaking` | `AGENTS.md`、`docs/development.md`、`docs/architecture.md` §5.2（及译文） | 每份文档都写明该规则 |

### 13.2 阶段 1：核心接缝

这些步骤彼此独立，可以按任意顺序落地。

| # | 工作 | 文件 | 完成标准 |
| :--- | :--- | :--- | :--- |
| 1.1 | **可路由凭证**（§5.3）：新的 API key、门户、邀请和 x402 令牌格式；带组织 ID 的 webhook、文档和 OAuth 回调 URL；共享解析函数 `core.OrganizationOf(credential)` | `libs/auth`、`libs/billing`、`libs/core`、`apps/server`、`providers/*`、`apps/web` | 每种凭证和 URL 都能经解析函数往返；RPC 和支付渠道 webhook 测试用新格式通过 |
| 1.2 | **组织生命周期与纪元**（§7.2、§7.3）：新增 `organizations.lifecycle_state` 和 `epoch`；在 RPC 拦截器、摄取、时钟和任务 worker 中执行；`tanvo admin org set-state` | `libs/core`、`libs/store`、`libs/jobs`、`libs/ingest`、`apps/server` | 覆盖 RPC、摄取、时钟和任务的按状态表驱动测试；`moved` 的组织绝不会被周期计费 |
| 1.3 | **身份拆分**（§4）：刷新令牌加 Ed25519 访问令牌；验证方是单元中会话的唯一认证方式；资料缓存和撤销拒绝列表放在端口之后，带进程内实现；控制台服务端负责刷新访问令牌 | `libs/auth`、`libs/core/port`、`apps/server`、`apps/web` | 登录、SSO、登出、撤销和移除成员的测试通过；除刷新外没有任何请求查询 `sessions` |
| 1.4 | **全局声明端口**（§3）：`port.GlobalClaims` 包住 slug、邮箱、SSO 域名和 x402 结算的插入；自托管实现什么也不做 | `libs/core/port`、`libs/auth`、`libs/billing`、`apps/server` | 用一个会拒绝的假实现测试，证明每次插入都在提交前停止 |
| 1.5 | **行级安全加固**（路线图阶段 7）：所有租户表都有策略；CI 中开启 `TANVO_DATABASE_ROW_LEVEL_SECURITY`；测试未设置租户的事务什么也看不到 | `libs/store` | 开启行级安全后整套测试通过 |
| 1.6 | **遥测属性**：可选的 `TANVO_CELL_ID` 和 `TANVO_REGION` 成为资源属性 `tanvo.cell.id` 和 `cloud.region` | `apps/server`、各 `ee/*` 二进制 | 设置后资源带有这两个属性 |

### 13.3 阶段 2：组织迁移与打包

| # | 工作 | 文件 | 完成标准 |
| :--- | :--- | :--- | :--- |
| 2.1 | **`CellAdminService`**（内部，mTLS 或服务令牌）：以给定 ID 和纪元创建组织、设置其状态和纪元、报告单元负载指标、导出与导入 | `libs/proto/tanvo/celladmin/v1`、`apps/server` | 针对真实服务器的 RPC 测试 |
| 2.2 | **组织导出与导入**（§7.4）：PostgreSQL 带行过滤的发布与订阅、按组织复制 ClickHouse、复制 blob 前缀、转移 River 任务、切换步骤；`tanvo admin org export|import|move` | `libs/store`、`libs/eventstore`、`libs/jobs`、`apps/server` | 集成测试在持续写入的情况下，把一个组织在两组 PostgreSQL 和 ClickHouse 容器之间迁移，之后在目标单元只计费一次 |
| 2.3 | 单个单元的 **Helm chart**（§10），同时用于自托管 Kubernetes 安装，取值支持共享或专属集群 | `deploy/helm/tanvo` | `helm lint`、CI 中基于 kind 的冒烟测试通过，并更新自托管指南 |

### 13.4 阶段 3：Cloud 层（`ee/cloud`）

| # | 工作 | 完成标准 |
| :--- | :--- | :--- |
| 3.1 | **控制面**：以 `libs/auth` 承载身份，使用自己的 PostgreSQL；目录（组织、地域、纪元、成员关系索引）；全局声明；注册和创建组织；变更流和快照 | 针对一个控制面和两个单元容器的测试 |
| 3.2 | **地域和单元注册表**（§2.3、§10）：它们的 schema 和校验，以及基于声明容量和实测负载的放置引擎 | 对不同容量的注册表做表驱动的放置测试 |
| 3.3 | **路由器**（§5.4）：从变更流在内存中维护目录、解析凭证、地域检查、限流、纪元请求头、流代理 | 覆盖变更流过期时的隔离、错误地域、未知组织和限流的测试 |
| 3.4 | 基于 `CellAdminService` 的**迁移编排**（§7.4），带回滚 | 混沌测试：在每一步杀掉每个参与方，检查组织只被计费一次 |
| 3.5 | **Cloud 计费**（§11）：单元向 Tanvo Cloud Billing 组织发送计量，权益推送到目录 | 端到端测试：单元的用量出现在账户的发票上 |

Cloud 层是模块 `ee/cloud`。与所有 `ee/*` 模块一样，它只导入 `libs/proto` 与其他 `ee/*` 模块，只通过单元的 proto 契约与单元交互。

**控制面（3.1）。** Tanvo Cloud 的身份服务是一个设置了 `TANVO_IDENTITY_ONLY` 的 `tanvo` 安装：注册只创建用户，登录不要求成员关系。它用 `TANVO_ACCESS_TOKEN_KEYS` 签发访问令牌，单元（`TANVO_ACCESS_TOKEN_PUBLIC_KEYS`）与控制面负责验证。控制面是 `tanvo-cloud serve`，由 `TANVO_CLOUD_*` 变量配置。它把目录保存在自己 PostgreSQL 的 `cloud` schema 中：每个组织的名称、slug、地域、单元、状态、纪元与限额。每次变更都在事务锁下取同一序列的下一个值，因此变更流的版本按序提交，读者不会跳过任何一个版本。`tanvo.cloud.v1` 向路由器提供 `DirectoryService`（地域快照、带长轮询等待的 `ListChanges`、`LookupOrganization`），向单元与身份服务提供 `ClaimsService`，向成员提供 `AccountService`。设置了 `TANVO_CLOUD_URL` 与 `TANVO_CLOUD_TOKEN` 的安装在那里提交全局声明（[§3](#3-限界上下文哪些是全局的)）。成员关系也是声明：种类 `membership`，键为 `<用户 ID>:<组织 ID>`，归属于该组织。`ListOrganizations` 读取的成员关系索引就是这些声明。`CreateOrganization` 分两个阶段执行。控制面先声明 slug，并把组织以 `creating` 状态记录在放置所选的单元中。随后它通过 `CellAdminService` 在该单元创建组织，以该成员为管理员，并从身份服务复制其资料，最后把组织标为 `active`。使用同一请求 ID 重试会从上次停下的地方继续；变更流和查询都不会显示仍处于 `creating` 的组织。内部调用方出示 `<角色>:<名称>:<令牌>` 形式的静态令牌，角色为 router、cell 或 operator。单元管理令牌在每次调用时用 `TANVO_CLOUD_CELL_ADMIN_KEY` 签发。尚未实现：在变更流上发布资料变更与已撤销的会话（§4.1、§4.2）。单元的资料副本只在创建组织时写入，已撤销的会话在其 10 分钟的访问令牌过期前仍可在单元中使用。端到端测试以 `tanvo` 进程运行身份服务和两个单元，并连到控制面。

**注册表与放置（3.2）。** `ee/cloud/registry` 从 GitOps 仓库读取 `regions/<code>.yaml` 与 `cells/<id>.yaml`，拒绝未知的键，并一次报告所有问题。地域记录其城市、端点、是否为主地域、所连接的备份地域、已迁出组织的保留期（默认 7 天），以及其单元的默认容量与放置设置。单元记录其地域、状态、是否为专属单元、其 `api` Service 与 `CellAdminService` 的内部 URL、覆盖地域默认值的容量与放置设置，以及它使用的集群（只有 GitOps 读取）。大小可用二进制或十进制单位（`3TiB`），时长可用天为单位（`7d`）。`ee/cloud/placement` 把单元的利用率计为实测负载与已声明上限之比的最大值，未声明的上限不检查。新组织被放入其地域中 `weight × (1 − headroom − utilization)` 最高的开放、非专属单元，或其套餐指定的专属单元。它报告超过某个上限 `1 − headroom` 的开放单元（由控制面关闭），并在地域的开放单元剩余空间不足一个单元时告警。

**路由器（3.3）。** `ee/cloud/router` 以 `tanvo-cloud router` 运行，由 `TANVO_ROUTER_*` 变量配置。它的目录先加载本地域的快照，再跟随 `ListChanges`。变更流出错时，它退避重试，并继续按最后的状态路由。内存中缺少的组织只需一次 `LookupOrganization`，等待同一组织的请求共用这次调用。路由器把未知组织记住 5 秒，把其他地域的组织记住一分钟。它按 §5.3 的顺序确定组织：

1. webhook、x402 与文件链接的路径；
2. bearer 凭证（API key 或带作用域的令牌）；
3. `X-Tanvo-Organization` 请求头；
4. OAuth 回调的 `state`。

不指明组织的请求转发给身份服务。路由器可能返回以下错误：

* `NotFound` / `unknown_organization`。
* `FailedPrecondition` / `wrong_region`，元数据中带有所属地域及其端点。
* `ResourceExhausted` / `body_too_large`。
* `ResourceExhausted` / `rate_limited`，带 `Retry-After`。
* `Unavailable` / `organization_moving`，带 `Retry-After`：迁移已切换单元而目录尚未反映时（3.4）。

每个错误都按请求所用的协议写出：Connect、gRPC 或 gRPC-Web。限流使用地域 Valkey 中的令牌桶，由一段读取服务器时钟的脚本执行。没有 Valkey 时每个副本各自限流；Valkey 故障时路由器放行请求。套餐的限额来自目录条目，为零的项取路由器的默认值。请求经 h2c 带着 `X-Tanvo-Cell-Epoch` 到达单元；客户端发来的纪元会被丢弃。跟随迁移：单元的拒绝如果带有纪元，路由器会重新查询该组织。如果放置有更新的纪元，路由器保存它，并把请求重发到新位置，只重发一次。这要求请求体不超过 1 MiB 且已被保留；流式请求体会收到拒绝，下一个请求则发往新单元。邀请令牌位于请求体中，因此控制台会随它发送组织请求头。

**迁移（3.4）。** `ee/cloud/moves` 编排同一地域内开放单元之间的迁移。运维者运行 `tanvo-cloud move <org> <cell>`；`tanvo-cloud move resume` 收尾上一次运行留下的、仍在进行中的迁移。目录在任何改动之前把每次迁移记入 `cloud.moves`，每个组织同时只允许一次进行中的迁移。数据迁移由 `tanvo admin org move` 完成：它作为子进程运行，使用 `TANVO_CLOUD_MOVE_CONFIGS` 中各单元的 TOML 文件，并可附带一个可选的 `<cell id>.args` 文件提供额外参数，例如 `--source-conninfo`。迁移在整个运行期间于源数据库持有一把锁，这把锁随进程一同消亡。控制面依据单元经 `GetPlacement` 报告的状态收尾迁移：

* 如果目标端在更高的纪元上持有处于 `active` 的组织，而源端在该纪元上持有处于 `moved` 的组织，目录就在把迁移标为完成的同一事务中，把组织放置到目标单元。
* 否则，`tanvo admin org move --recover` 完成或回滚中断的迁移留下的状态，然后再次收尾：结果为完成；或为回滚，此时组织在源端以原纪元处于 `active`，且目标端没有它。
* 单元之间仍不一致、或恢复被锁拒绝的迁移，保持进行中，留待下一次 resume。

目录只在单元完成切换之后变更一次。在此之前，路由器若收到旧单元的拒绝、且其纪元高于目录中的纪元，就回答 `Unavailable` / `organization_moving` 并带 `Retry-After`。时钟不为 `read_only` 的组织工作，也不为仍在导入的副本工作，因此无论迁移何时进行，都只有拥有组织的一侧为它计费。混沌测试在每一步注入各种故障：编排器崩溃、迁移进程被杀死或失败、单元无响应；并在第一次 resume 的每一步再注入第二个故障。最后一次 resume 之后，恰好一个单元拥有该组织，目录在其纪元上指向这个单元，并且任何时刻都没有两个单元同时处于能为它计费的状态。端到端测试经控制面在两个 `tanvo` 单元之间迁移一个组织，并经路由器跟随它。尚未完成：迁移的限速与自动再平衡（4.3）。

**Cloud 计费（3.5）。** `ee/cloud/billing` 在设置了 `TANVO_CLOUD_BILLING_URL` 时随 `tanvo-cloud serve` 运行，每隔 `TANVO_CLOUD_BILLING_INTERVAL`（一分钟）一次；`tanvo-cloud bill` 运行一次。它用 API 密钥 `TANVO_CLOUD_BILLING_API_KEY` 经公开 API 访问计费组织。每次运行先同步：目录中的每个组织都有一个客户和一个订阅，其外部 ID 均为组织 ID，没有订阅的组织订阅 `TANVO_CLOUD_BILLING_PLAN`；目录中每个组织的限额设为其套餐在注册表 `plans/<code>.yaml` 中的限额。然后计量：对每个正在服务的单元，从 `cloud.metering` 中该单元的水位开始，读取已结束 `TANVO_CLOUD_METER_LAG`（十分钟）的 `TANVO_CLOUD_METER_WINDOW` 窗口（一小时，按 Unix 纪元对齐），把每个组织的用量作为 `tanvo_cloud_events`、`tanvo_cloud_invoices` 和 `tanvo_cloud_customers` 事件发送，时间戳在窗口结束前一刻。事件的 transaction ID 由组织、指标和窗口组成，因此崩溃后重发的窗口、或迁移两侧都报告的窗口只计一次；窗口发送成功后水位才前移。端到端测试运行一个计费单元，经路由器为一个组织计量事件，并在其发票上找到它们。

### 13.5 阶段 4：控制台与上线

| # | 工作 | 完成标准 |
| :--- | :--- | :--- |
| 4.1 | 控制台（§12）：能力发现、按组织选择上游、地域选择、设置和开发者页面中的地域、套餐与账单页面、维护横幅；三种语言的字符串 | 页面在两种主题和手机宽度下检查通过；自托管控制台不显示任何 Cloud 页面 |
| 4.2 | 用 Terraform 和 GitOps 开通第一批地域和单元；内部计费单元；发布波次；备份和恢复演练，实测恢复时间用于放置 | 端到端测试套件在 Cloud 上运行通过，这正是[路线图](roadmap.zh-CN.md)中阶段 7 的完成标准 |
| 4.3 | 再平衡、专属单元、第二个地域、按要求跨地域迁移 | 在类生产的预发布环境中完成一次单元间迁移和一次跨地域迁移，且都在暂停目标之内 |

## 14. 被否决的方案

* **一个按组织分片的共享数据库（Citus 或 Vitess 式）。** 跨分片的计费事务、River 和 advisory lock 都会变成分布式问题，自托管也会与 Cloud 分道扬镳。单元让每个组织的事务保持本地。
* **每个组织一个 schema 或数据库。** 在数千租户时，迁移和连接数会爆炸，而按 `organization_id` 的行级租户隔离已经提供了同样的东西。
* **全局多活的计费数据。** 多地域写入会招致重复计费和冲突，并破坏数据本地化。计费数据只有一个归属。
* **在地域之间转发的全局 API 主机名。** 它会把地域耦合在一起，并让请求内容跨地域传输。每个地域有自己的端点，与 Appwrite 相同。
* **在代码中写死容量上限。** 单元的硬件和拓扑各不相同，所以上限属于每个单元在注册表中的记录。
* **每个请求都查一次来路由。** 这会让控制面成为每次 API 调用的硬依赖。内存中的目录加隔离机制同样正确，而没有这个依赖。
* **Cloud 专用的核心分叉。** 它会逐渐偏离，自托管用户只能得到二等版本。Cloud 需要的每个接缝都是核心中的端口，并带有自托管默认实现。
