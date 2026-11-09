# Geass V3 (Go) — 项目级配置

> 全局通用配置见 `~/.claude/CLAUDE.md`（中文回复、命名规则、设计原则、技术栈偏好、决策教练模式、AWS/CF/K8s 等）。
> 本文件**只写项目特有**信息，不重复全局。

## 项目目标

Geass V3 业务从 Java/Spring 迁移到 Go 的新仓。**不只是 Go 重写，更是肌肉记忆 + 架构能力的训练场。**

- **旧仓 (Java)**: `~/work/github/geass`（聚合仓 + submodules，7 个微服务）
- **新仓 (Go)**: `~/work/github/geass-v3`（本仓，单 monorepo）

### 动机（按重要性排序）

1. **训练 ⭐**：通过完整重构锻炼"业务复杂度建模 + 微服务架构设计"肌肉记忆。geass 业务已经成熟（1+ 年 4-5 次迭代），重点**不是"实现业务"而是"用 Go + 现代设计哲学重新表达"**。每个设计决策（三层架构 / gRPC 边界 / 集中验签等）都是有意识的训练选择，**不接受"简单照搬"作为理由**
2. **释放 K8s 资源**：Java 进程内存占用高 → Go 显著降低
3. **简化可观测性栈**：去 cert-manager + OTel Operator，OTel SDK 直接进程内
4. **技术栈对齐 atlhyper**：跨项目共享设计经验
5. **dogfooding**：geass 是 atlhyper 的最大业务消费者，重构后两侧 OTel/SLO 数据一致

## 仓库拓扑（已定型）

**单 go.mod monorepo + 6 个独立服务**，按 capability 分层（不是按资源切分）：

```
L0 横切 capability  ─  auth           (纯 JWT 工厂，无 DB，不知道"用户是谁")
                       │
L1 主体实体  ───────  user / media    (独立业务主体)
                       │
L2 关系数据  ───────  history / favorite  (user × media 的关系/行为)
                       │
L3 出口  ─────────  gateway          (BFF，唯一公网入口，流量编排，无领域业务)
```

服务清单：

| 服务 | 职责 | Java 对应 | gRPC 端口 |
|---|---|---|---|
| `auth` | JWT 签发 / 验证 (无状态, 无 DB) | geass-auth | 9000 |
| `user` | 用户主体 + 登录注册 | geass-user | 9001 |
| `media` | 视频资源元数据 (anime/uraanime/drama/av/album) | geass-media | 9002 |
| `history` | 观看历史 (含进度) | geass-history | 9003 |
| `favorite` | 收藏关系 (单数, 旧 Java 是 `favorites`) | geass-favorites | 9004 |
| `gateway` | 唯一公网入口 (HTTP 8080 / gRPC 9005) | geass-gateway | 8080+9005 |

前端 `web/`（Next.js 16 + axios + zustand + hls.js）**就在本仓**，路径 `~/work/github/geass-v3/web`。**部署形态：集群 SSR，两个环境各一个站点**（prod `geass.bukahou.com` / dev `geass-dev.bukahou.com`），见「设计原则 #12」。源码组织 `web/src/{api,app,components,store,styles,i18n}`，API 调用层在 `web/src/api/`（`core/{config,request}` + `v2/generated/` + 登录链路 `auth.ts`）。**前端 API 层从 `api/openapi/gateway-v2.yaml` 生成**（Spec-first 一份契约喂前后端两侧；2026-09-30 改版起 Web 只吃 v2，不留 v1 残留）。

### 服务间调用关系（v1 拓扑，DAG 无环）

```
前端 Web
   │ HTTPS / HTTP+JSON
   ▼
gateway  ─────────────── 唯一公网入口
   │ gRPC (集群内 Cilium 网络, 无 mTLS)
   ├──→ auth     (验 JWT, middleware)
   ├──→ user
   ├──→ media
   ├──→ history  ──→ media  (拼装 media 详情)
   └──→ favorite ──→ media  (拼装 media 详情)

         user    ──→ auth    (登录时签 token)
```

**热点服务**: `media` (入度 3: gateway + history + favorite)，未来加 cache / read replica 优先它。

## 目录约定（最终）

```
geass-v3/
├── go.mod                              ← module github.com/bukahou/geass (单 module)
├── buf.yaml / buf.gen.yaml             ← Buf 工具链 (proto lint + 生成)
│
├── api/                                ← 契约源头, Spec-first
│   ├── proto/
│   │   ├── auth/v1/auth.proto
│   │   ├── user/v1/user.proto
│   │   ├── media/v1/{anime,uraanime,drama,av,album,tag}.proto   ← 按资源切多份
│   │   ├── history/v1/history.proto
│   │   ├── favorite/v1/favorite.proto
│   │   └── common/v1/{pagination,error}.proto
│   └── openapi/gateway.yaml            ← 前端契约 (仅 gateway 对外 HTTP)
│
├── gen/                                ← 生成代码 (顶层共享, 所有服务可 import)
│   └── <svc>/v1/...                    ← .pb.go + connect 代码
│
├── cmd/                                ← 6 服务入口
│   └── <svc>/main.go
│
├── internal/                           ← 业务私有 (Go internal 强制)
│   ├── auth/                           ← Layer 派 (极简版, 无 DB)
│   ├── user/                           ← Layer 派 (双 service: User + Account)
│   ├── media/                          ← Feature 派 ⭐ (按资源切 anime/drama/...)
│   ├── history/                        ← Layer 派 (含 client/media_client.go)
│   ├── favorite/                       ← Layer 派 (含 client/media_client.go)
│   └── gateway/                        ← Feature 派 (api + service + client + middleware)
│
├── pkg/                                ← 横切关注点 (所有服务可 import, 不放业务)
│   ├── otel/        ← OTel 初始化 (tracing + logs) + slog 默认 logger 装配
│   ├── server/      ← HTTP server 启停 Facade + Registry (4 driver) + 追踪/访问日志注入
│   └── gormdb/      ← GORM MySQL/TiDB 连接池
│
└── deploy/                             ← Dockerfile (K8s 清单在 Config 仓)
    └── docker/<svc>.Dockerfile
```

### 目录红线

- ❌ `cmd/auth` 不可 import `internal/user`（Go `internal/` 编译期强制）
- ❌ `pkg/` 里写业务逻辑（只放横切关注点）
- ❌ `pkg/common` / `pkg/util` / `pkg/helpers` 等万能桶包名
- ❌ 跨服务通信走 Go import（即使能绕开 internal/）：必须经过 gRPC + proto 契约
- ❌ **gateway 含领域业务规则**（gateway 只做流量编排：路由 / JWT 验签 / 中间件 / 分发聚合 / DTO 映射；领域业务在底层模块）
- ❌ 下游 service 自己验 JWT（trust gateway 注入的 metadata，但必须做 resource ownership）

## 设计原则（项目特化，叠加全局）

1. **L1 独立**：业务模块互不 import，靠 Go `internal/` 在**语言层强制**保证
2. **Spec-first**：API 契约源头是 `api/proto/<svc>/v1/*.proto`（gRPC）+ `api/openapi/gateway.yaml`（前端契约）。Go 代码从 spec 生成到 `gen/`
3. **三层架构 (Three-Tier) ⭐**：全仓 6 个服务统一 `api / service / 底层` 三层 + middleware 横切
   - **api 层**: gRPC handler（gateway 是 HTTP handler）
   - **service 层**: 业务逻辑。无业务时也保留壳（预留扩展位）
   - **底层**: `repository` (访问 DB) 或 `client` (调下游 service gRPC)
   - **middleware**: 横切，不属三层，独立目录
4. **服务间通信走契约**：gRPC + proto，**禁止** import 别人 `internal/` 类型
5. **依赖统一**：单 go.mod，所有服务共享同一份依赖版本
6. **解耦组合 > 一站式整合**：grpc-go 散件 + 各 contrib，**拒** kratos / kitex / go-zero / Spring Cloud 全家桶
7. **复制 3 次必抽象**：横切关注点出现 ≥3 服务则上提 `pkg/`
8. **认证边界**：JWT 验签集中在 gateway middleware（Mode A: 调 `auth.Verify` RPC）。下游 service 默认 trust gateway 注入的 metadata（`x-user-id` / `x-user-roles`），但**必须在 service 层做资源级 ownership 检查**
9. **日志 & 错误统一中文**: slog 的 `msg` 字段中文 + `key` 字段英文 (JSON 习惯, 跟 OTel/Datadog 对齐)。业务错误文本 (`errors.New` / `fmt.Errorf` / `connect.NewError`) 全中文 (给前端/运维读)
10. **Facade + Interface 双层设计 ⭐**: 详见全局 CLAUDE.md「软件设计原则 #6/#7」。本项目应用:
    - `pkg/server/` 当前是**多入口** (`nethttp.New()` / `echo.New()` / ...) — 训练目的, 看各框架实现差异
    - 未来稳定后可升级为 **Facade 风格** (`server.Run(ctx, cfg, mux)` 默认 nethttp, 想换走 option pattern)
    - 用户说"接口"时优先理解为 **Facade**, Go interface 用"契约"明确
11. **架构分层与职责（小前端大后端）⭐**：全栈三层各司其职，逻辑尽量下沉后端，前端只渲染。
    - **前端 (`web/`)**: 只渲染 + 收集用户输入，**不含业务逻辑** —— 拿到什么显示什么，不在浏览器里算 / 拼 / 转。
    - **网关 (`gateway`, BFF)**: **流量编排** —— 把"对外一个 REST 端点"翻译成"对内一个或多个下游 gRPC"，做分发 / 聚合 / 拼装 / DTO 映射。**不含领域业务规则**（什么是合法 anime、怎么算热度），那些在底层。
    - **底层模块 (`auth`/`user`/`media`/...)**: 领域业务规则 + 数据访问。**只对网关负责**，不知道前端存在。
    - 判定边界:"分发 / 聚合 / 协议转换" = 网关的活;"领域规则 / 数据一致性" = 底层的活;两者都**不是**前端的活。
    - 例（标签筛选器需"名字显示 + id 筛选"）: 底层 anime 出 in-use `tag_id`、tag 出 `{id,name}` → **网关聚合成 `{id,name}` 喂前端** → 前端直接显示, 不自己解析 id→name。
    - **媒体 URL 一律后端拼接（#11 的具体落地，单一来源）⭐**：封面 / 播放 / 分集 URL 的拼接**唯一来源 = 后端 `internal/media/shared/url.go` 的 `URLBuilder`**（`BuildCoverURL` / `BuildMultiEpisodeURL` / `BuildSingleEpisodeURL`，`cmd/media/main.go` 注入一份给所有资源共用）。
      - 后端把成品完整 URL（`https://s3-static.bukahou.com/...`）拼好放进 API 响应；**前端只消费，禁止自己拼 CDN 路径 / 集号 / m3u8 后缀**。
      - 单/多集自适应在后端兜：`total_episodes` NULL 或 1 → `BuildSingleEpisodeURL`、>1 → `BuildMultiEpisodeURL`；前端永远拿「一个 url 列表」，不判断单多集。
      - 新媒体资源（threed / clip…）一律遵守：后端 `detail` 返回拼好的分集 URL 列表，前端直接渲染。
      - ✅ 前端**已无第二套 URL 拼接**：`web/src/utils/mediaUrlBuilder.ts` 于 2026-08-24 删除（它 base 用相对路径 `/media`，CF Pages 静态部署下会解析到站点自身而非 CDN）。播放 URL 取不到时前端**显式报错**，不再回退到本地拼接——给一个 404 地址比直接失败更难排查。剩下的 `utils/media-url.ts` 只保留 `buildCoverUrl` / `buildAudioUrl` 两个函数。
      - 理由：拼 URL 是业务规则（路径格式 / 补零 / 单多集 / 未来防盗链签名）。前后端各写一套 = 必然漂移（已发生）。集中后端一处，改 CDN / 路径 / 加签名前端零感知。
12. **前端一律集群 SSR，两个环境各一个站点 ⭐**（用户 2026-09-06 裁定）
    - **唯一主力形态 = 集群 SSR**（`npm run build` → `output: "standalone"` → Docker 镜像 → K8s）。
      | 环境 | 站点 | ns |
      |---|---|---|
      | prod | `geass.bukahou.com` / `cc.bukahou.com` | `geass-v3` |
      | dev | `geass-dev.bukahou.com` / `cc-dev.bukahou.com` | `geass-dev` |
    - **CF Pages 的静态副本（`geassv3.bukahou.com`）已于 2026-09-30 下线**（用户裁定）：
      DNS 记录删除、Pages 项目删除、`build:static` 脚本与 `next.config.ts` 的静态导出分支删除。
      ⭐ 下线理由：作品页等动态路由不支持静态导出，它每个 PR 都构建失败；而它的"容灾"价值很小 ——
      数据全来自集群里的 API，集群挂了它也只剩一个请求全部失败的空壳。
      ⚠️ `geassv3` 现在落在通配符 `*.bukahou.com` → Tunnel → 集群不认 → 404，与任何不存在的子域一样。
    - ⛔ **后端的前端地址一律指集群站点**（`GEASS_FRONTEND_URL` / `GEASS_FRONTEND_BASE_URL`、
      akasha 的 `post_logout_redirect_uris`）。
      ⚠️⚠️ 2026-09-06 实测到的缺陷：这两个值原本指向 `geassv3`，而主站是 `geass` —— **两者是不同的源**。
      OIDC 回调后 gateway 重定向到 `FrontendBaseURL + /auth/callback`，token 经 URL fragment 传给前端
      存进 **localStorage**，而 localStorage 按源隔离。于是在 `geass.bukahou.com` 上第三方登录 →
      被送到 `geassv3` → token 存进那边 → 回到主站仍是未登录。
      ⭐ **凡"把浏览器送回前端"的配置，必须与用户实际访问的那个源一致**，差一个子域就是全丢。
    - **NEXT_PUBLIC_\* 是 build-time 烙进 bundle 的**，所以 dev 与 prod 必须是**两个镜像**，
      由 `release.yml` 的 `plan` job 按分支注入不同的 `NEXT_PUBLIC_API_URL`。
      ⚠️ Dockerfile 里**必须显式 `ARG` 声明**才收得到 `--build-arg`：Docker 对未声明的 build-arg
      只给一句 warning 就忽略。`web/Dockerfile` 曾漏了这行整整一段时间，靠代码里
      `|| "https://geass-api.bukahou.com"` 的默认值兜底 —— 默认值恰好是 prod 地址，
      于是"传参失败"与"传参成功"症状完全一样，直到 dev 环境上线才暴露。

## 设计决策清单

### ✅ 已决策（v1 实施基线）

**架构**
- **服务拆分**: 6 服务按 capability 分层（沿用 Java 旧版边界）
- **服务间通信**: gRPC（集群内） + Connect-RPC（gateway 对前端 HTTP/JSON 出口）
- **允许 service → service gRPC**（不再走 "shared DB" 过渡方案）
- **代码组织**: media + gateway = Feature 派；auth + user + history + favorite = Layer 派
- **三层统一**: `api / service / repository|client` + middleware 横切

**契约 & 代码生成**
- **proto 切分**: media 按资源切多份（anime/uraanime/drama/av/album/tag）；其他服务各 1 份
- **proto 位置**: `api/proto/<svc>/v1/`
- **生成代码位置**: 顶层 `gen/<svc>/v1/`（所有服务共享 import）
- **proto 工具链**: Buf (`buf generate` + lint)
- **openapi 工具链**: `oapi-codegen v2`（配置 `api/openapi/oapi-codegen.yaml`）→ `gen/openapi/gateway.gen.go`（gateway 对前端契约的 Go 代码）
- **⚠️ codegen 两步连跑（顺序固定）**: `buf.gen.yaml` 的 `clean: true` 清空整个 `gen/`，会**连坐删掉 oapi-codegen 产的 `gen/openapi/`**。所以改 proto 后两步都要跑：`buf generate && oapi-codegen -config api/openapi/oapi-codegen.yaml api/openapi/gateway.yaml`。只跑 `buf generate` 会让 gateway 编译炸（缺 `gen/openapi` import）
- **Connect-RPC**: gateway 同时支持 HTTP/JSON + gRPC-Web + gRPC 三协议

**数据**
- **ORM**: media 用 GORM（资源多 CRUD 重复多）；其他服务到时再选
- **Schema 管理**: 不用 Atlas / migration 工具。TiDB 已有 schema（Java 旧版定型），GORM struct 手动对齐（`gorm:"column:..."` 显式标注）。改 schema：TiDB 手动 SQL → 同步 struct → commit
- **AutoMigrate 永远不调用**

**认证 & 授权**
- **认证 (Mode A 集中验签)**: gateway middleware 调 `auth.Verify` RPC，验签后注入 `x-user-id` / `x-user-roles` metadata 给下游
- **endpoint 级 ACL**: gateway middleware（配置驱动）
- **资源级 ownership**: 下游 service 业务层（如 `UpdateUser(req.user_id)` 必须 `metadata.user_id == req.user_id` 或 admin）
- **auth 服务 v1 范围**: 仅 `Sign` + `Verify` 两个 RPC（refresh / JWKS / 黑名单 / RBAC 等延后）
- **JWT 共享工具**: `pkg/jwt/` 给 auth 服务签发 + 给 user 服务调 auth 签发 token

**business interface**
- **media batch**: 每资源各暴露 `ListByIds(ids[])`（按 type 切，符合 Feature 派）。history/favorite 并发调多个（goroutine + WaitGroup）

**日志 & 可观测性**
- **logger 库**: 标准库 `log/slog` + `JSONHandler` (跟 atlhyper OTel 对齐)
- **日志装配唯一入口 = `pkg/otel.Init()`**: 它内部 `slog.SetDefault(fanout)`, 一条日志同时写 stdout (kubectl logs) 与 OTLP (→ Collector → ClickHouse)。
  **各 `cmd/*/main.go` 不得自己 `slog.SetDefault`** —— 默认 logger 是否 fan-out 取决于 Init 内部才知道的 LoggerProvider 是否装配成功, 两处各设一次必然漂移。
  未配 `OTEL_EXPORTER_OTLP_ENDPOINT` 时自动降级为纯 stdout, 本地开发无需 Collector。
- **日志级别**: 由 `GEASS_LOG_LEVEL` 控制 (debug/info/warn/error), 默认 info。stdout 与 OTLP **共用同一门槛** —— 两侧不一致会让 DEBUG "只进 ClickHouse 不进 kubectl logs"
- **msg 中文 / key 英文**: `slog.Info("服务监听中", "addr", ":9002")` — msg 给人读, key 给机器解析 (JSON field)
- **错误文本中文**: `errors.New("anime 未找到")` / `fmt.Errorf("解析配置失败: %w", err)` (前端/运维场景都要读)
- **GORM Logger 配置**: `IgnoreRecordNotFoundError: true` (业务正常场景不该 warn) + `Colorful: false` (JSON 日志环境无 ANSI 色码) + 保留 `Warn` 级别 (slow query / 真实 DB error 仍打)
- **error 是 sentinel + 透出**: repository 返回 `gorm.ErrRecordNotFound` → service 透传 → api 层映射 `connect.CodeNotFound`

**什么时候该打日志 (有 trace 之后, 日志要瘦身)** ⭐

链路/耗时/调用关系由 span 承担, 日志**只记 span 装不下的信息**。四类场景:

| 类别 | 例子 | 级别 |
|---|---|---|
| ① 访问日志 | 每请求一条 (已由 `pkg/server` 自动记, **业务代码不必重复**) | INFO |
| ② 决策分支 | "命中缓存" / "降级到备用源" / "并发首登复用账号" / "因 X 拒绝" | INFO / WARN |
| ③ 异常 | 外部依赖失败、数据不一致、预期外状态 | WARN / ERROR |
| ④ span 装不下的细节 | 上游返回的原始错误报文、大对象摘要 | DEBUG |

**不该打**: 正常的层间流转、方法进入/退出、"查询成功" —— span 已经记了。
BFF 层 (`internal/gateway/<资源>/`) 只做转发编排, 无决策可记, 因此**不注入 logger**。

**级别语义 (统一, 否则告警无法配置)**:

| 级别 | 语义 | 告警 |
|---|---|---|
| ERROR | 需要人介入, 业务受损 | 是 |
| WARN | 可自愈或已降级, 但值得关注 | 聚合超阈值 |
| INFO | 正常业务事件, 用于审计回溯 | 否 |
| DEBUG | 排障用, 生产默认关闭 | 否 |

最常见的错误是把"用户输入错误"打成 ERROR —— 那是业务正常流程 (400)。
ERROR 的数量应该少到**每一条都值得看**。
注: Connect 的 `not_found` 会映射成 HTTP 404, 在媒体站属高频正常事件, 访问日志刻意记 INFO 而非 WARN。

**工具链 & 框架**
- **配置加载**: `caarlos0/env/v11` (struct tag 驱动, 替代手写 getenv)
- **HTTP framework**: Connect-RPC 自带 (`net/http` + `h2c`, Go 1.24+ 标准库, **不引入** chi/echo/gin)
- **HTTP/2 cleartext**: 标准库 `http.Protocols.SetUnencryptedHTTP2(true)` (替代 deprecated 的 `golang.org/x/net/http2/h2c`)
- **server lifecycle**: `pkg/server.Run(ctx, cfg, mux)` (跨 6 服务通用启停 helper)
- **装配模式**: 各 domain 自治 `register.go` (高内聚) + `internal/<svc>/server.go` 协调器, `cmd/<svc>/main.go` 仅装配蓝图

**部署**
- **容器化**: 6 个独立镜像
- **集群目标**: `requiem`（家庭集群，kubectl context 名仍为 `zgmf`；k0s 7 节点 + Cilium Gateway API；集群内无 mTLS）

### 🟡 待决策

- [x] **CI 设计**: GitHub Actions path filter + matrix（已落地 `test.yml` + `release.yml`）
- [ ] **CD 自动化程度 / 引擎取舍**: 当前 = Argo CD manual sync（半自动基线，见「部署 / 数据库」段）。后续取舍 = 升 Argo CD `automated`（全自动 selfHeal/prune）vs 接 atlhyper Deployer（轮询式），按 atlhyper 开发进度单独议

## 旧 Java geass 迁移策略

逐服务迁移、流量逐步切换。**不接受**「Java/Go 双跑同 endpoint」长期共存。

**迁移顺序**（按依赖图，从叶子节点开始）：
1. `auth` (无依赖)
2. `media` (无依赖, 业务最大块)
3. `user` (调 auth)
4. `history` (调 media)
5. `favorite` (调 media)
6. `gateway` (调 all)

每服务迁移完成 = ① Go 版本通过本地集成测试 ② proto 与 Java 行为对齐 ③ K8s 替换 Deployment ④ 1 周观察期无回归后删 Java submodule

## 部署 / 数据库

- **Config 仓**：`bukahou/config`，K8s 清单路径 `clusters/requiem/apps/geass/prod/`（dev 环境在同级 `dev/`）（`release.yml` CD job 实际操作此路径）
- **CD 链路（GitOps 半自动，两层）**：
  - **① 真理源更新（自动）**：CI（`release.yml`）build → push DockerHub → 自动 `kustomize edit` 改 Config 仓 image tag → push `config` 仓 main。GitOps 真理源即刻更新。
  - **② apply 到集群（两个环境，两种模式）**：
    - **dev**（Application `geass-dev`，path `apps/geass/dev`，ns `geass-dev`）：**自动同步** + selfHeal，合进 dev 就能立刻在 dev 环境看到效果。
    - **prod**（Application `geass`，path `apps/geass/prod`，ns `geass`）：**手动 SYNC**，需在 `argocd.bukahou.com`（GitHub SSO）人工点。
      ⚠️ 2026-08-30 至 09-06 期间它其实开着 `automated.selfHeal`，而文件头注释一直写着「无 automated 块」——
      **靠注释描述状态不可靠，以 spec 为准**。09-06 随 dev 环境落地改回手动。
      代价：`selfHeal` 是 `automated` 的子选项不能单独保留，手改生产不再自动拉回（只显示 OutOfSync）。
    - ⭐ **prod 主站点（2026-10-25 起）在 Azure VM 上跑 docker compose**（config 仓 `clusters/azure-prod/`）：
      CI 写完 config 仓的 image tag 后，config 仓 workflow `vm-deploy` 的 prepare job 自动生成 compose 产物；
      **deploy job 要人点 Run workflow** 才会真正部署（流程见 `clusters/azure-prod/README.md`）。
      家里集群的 prod（上面那条，Argo 手动 SYNC）同时在跑，作回退；两边看同一次 config 提交。
  - **可插拔自动化**：Argo CD 升阶段 2/3（`automated.selfHeal` / `prune`）→ 全自动；或接 atlhyper Deployer（轮询式）。两套引擎取舍按 atlhyper 开发进度后续单独议（见 memory `project_atlhyper_cd_paused.md`）。
  - **⚠️ GitOps 纪律**：业务清单（含 HTTPRoute 等 CRD）必须**显式声明 CRD 默认字段**（`group`/`kind`/`weight` 等），否则 API server 回填默认值 → Argo CD 永久 `OutOfSync`。
- **前端部署（见「设计原则 #12」）**：`release.yml` 的 `web` / `web-admin` job → 镜像 → Config 仓 → Argo CD → K8s，**两个环境各一套镜像**（`NEXT_PUBLIC_*` 是 build-time 烙进 bundle 的）。
  （CF Pages 的静态副本已于 2026-09-30 下线，前端只有集群 SSR 这一种部署形态。）
- **目标集群**：`requiem`（家庭集群，kubectl context 名仍为 `zgmf`；k0s 7 节点，VIP `192.168.0.250`；Cilium Gateway API 入口，集群内无 mTLS）
- **数据库**：本地 MySQL / 生产 TiDB Cloud，连接信息见全局 CLAUDE.md「数据库」段
- **Schema 同步**: TiDB schema 是真理。本地从 TiDB dump 一次即可

## 开发规范（CI/CD 边界，强制）

### 分支策略（2026-09-06 起，dev 环境落地后）

```
feature/xxx ──push──▶ test.yml (build+vet+test)                    ⛔ 不建镜像
     │
     └─ PR + squash ─▶ dev ──▶ release.yml[dev] ── dev-<sha7> ──▶ config 仓 dev/
                                                                      ↓
                                                          Argo geass-dev【自动同步】
                                                                      ↓
                                                    ⭐ 在 dev 环境验收 (geass-dev.bukahou.com)
                                                                      ↓
     dev ── PR + squash ─▶ main ──▶ release.yml[prod] ── v1.0.0-<sha7> + latest ──▶ config 仓 prod/
                                                                      ↓
                                                    Argo geass-v3【手动 SYNC，人工点】
```

| 分支 | 用途 | push 后发生什么 |
|---|---|---|
| **`feature/**`** | ⭐ 日常开发都在这里 | 只跑 test，**不建镜像** |
| **`dev`** | 一批改动完成后的集成分支 | 建 `dev-<sha7>` 镜像 → 写 config 仓 `dev/` → Argo 自动同步到 `geass-dev` ns |
| **`main`** | 已在 dev 环境验收通过的状态 | 建 `v1.0.0-<sha7>` + `latest` → 写 config 仓 `prod/` → **要人工点 SYNC 才上生产** |

- ⛔ **禁止直接 commit 到 `dev`**：开发在 `feature/**`，完成后开 PR 合进 dev（squash）
- ⛔ **禁止直接 push `main`**：只接受 dev → main 的 PR（squash）
- ⭐ **两道人工门**：① 开 dev→main 的 PR（你确认 dev 环境验收通过）② 点 Argo 的 SYNC（你确认要上生产）
- ⚠️ **workflow 文件按【被推送分支】的版本执行**：改了 `release.yml` 只要落在 dev 分支，就对 dev 的 push 生效，不必先合进 main
- 需要在没有代码改动的前提下补一次构建（新环境缺镜像、基础镜像安全更新、调 CI）：
  用 `workflow_dispatch` 填 `services` 输入（逗号分隔，如 `web,web-admin`），
  ⛔ 不要改一行注释骗触发

### 🔴 常设规则：合并到 main 永远由用户拍板（2026-09-08 用户裁定）

> 用户原话：「合并到 main 依旧是需要我的判断。**任何时候你都不可以自动执行**。」

- ⛔ **Claude 在任何情况下都不得自行发起或完成 dev → main 的合并**
- ⛔ 「上一次批准过」「CI 全绿」「用户说过要发布」**都不构成本次的授权**
- ✅ 正确做法：把 PR 建好、等 CI 绿、**停下来告诉用户**，由用户明确说合，才执行 `gh pr merge <PR> --squash`
- ✅ dev 分支照常开发、照常自动部署到 dev 环境，这条链路不受此限

⚠️ **这条比它取代的那条更强。** 2026-09-06 的「开发未结束，禁止上 prod」是**临时冻结**，
已于 2026-09-08 解除；而本条是**常设**的 —— 冻结会过期，这条不会。
⛔ 不要因为看到「冻结已解除」就以为可以自行合并。

⭐ 与之配套：**点 prod 的部署同样是用户的动作** —— Azure VM 的 `vm-deploy`（Run workflow）
与家里集群的 Argo SYNC 都算。真理源更新（CI 自动写 config 仓）与 apply 到环境是两件事，
后者的人工门是刻意保留的。Claude 可以在用户要求时执行，但⛔ 不得在用户没说的情况下主动点。

### main 分支保护（纪律 + Claude 约束）

⚠️ **GitHub Free 私人仓库不支持 branch protection rules + auto-merge**（升级 Pro 或仓库变 public 才能开）。本仓维持 Free + private，沿用 V2 的成熟模式：**靠纪律保护 main，不靠服务端兜底**。

仓库级已配置（这部分 Free 也能用）：
- ✅ `allow_squash_merge: true`
- ❌ `allow_merge_commit: false`
- ❌ `allow_rebase_merge: false`
- → main 上每个 commit = 一次发布

强制约束（写在 CLAUDE.md，Claude / 用户共同遵守）：
- ❌ 不直接 `git push origin main`（任何时候）
- ❌ 不在 main 上 commit / amend / rebase
- ❌ 不删除 main 分支
- ✅ 只通过 `dev → main` PR 合并，且必须 squash
- ✅ Merge 前**人眼确认** PR 上的 "build & vet" check 是绿的（没有服务端 required check 强制，靠操作者）

未来升级 Pro 或仓库变 public 时，可一键启用服务端规则（命令已写好）：

```bash
gh api -X PUT /repos/bukahou/geass/branches/main/protection --input - <<'EOF'
{
  "required_status_checks": {"strict": false, "checks": [{"context": "build & vet"}]},
  "enforce_admins": false,
  "required_pull_request_reviews": {"required_approving_review_count": 0},
  "restrictions": null,
  "allow_force_pushes": false,
  "allow_deletions": false
}
EOF
```

### Claude 行为约束

- ✅ commit / push 前先 `git branch` 确认分支：日常开发应在 `feature/**`，⛔ 不是 dev
- 🔴 **合并 dev → main 永远要用户当场拍板**（见「分支策略」下的常设规则节）：⛔ 不得自行合并，也不得主动点 prod 的 Argo SYNC
- ✅ 用户说"发布 / 上线 / 推一版"时，创建 PR：`gh pr create --base main --head dev`，**建好后停下来等用户点头**
- ✅ **等 `build & vet` 变绿后**再手动合并：`gh pr merge <PR> --squash`
- ❌ **不要用 `gh pr merge --auto`** —— 本仓 `allow_auto_merge: false`（Free 私仓，
  实测 `gh api repos/bukahou/geass` 确认），`--auto` 打不上时 **gh 不报错而是立即执行普通合并**。
  又因为没有 required status checks（branch protection 返回 403 "Upgrade to GitHub Pro"），
  服务端也不会拦。2026-08-29 的 PR #32 就是这样在 CI 跑完前被合进 main 的
  （合并于 01:44:16Z，两个 check 分别在 26s / 2m43s 后才报 fail）
- ❌ **任何情况不直接 push main**，即使用户没显式说分支
- ❌ **不在 main 直接 commit**

### 发布流程必须守到底（强制）⭐

**「走流程」不等于「合并 PR」。合并只是中间态——必须一路守到外部联动全部无错为止。**

一次完整发布的收尾条件（缺一不可）：

| 环节 | 守什么 | 怎么算过 |
|---|---|---|
| 1. CI | `test.yml` | `build & vet` + `Test all` 全绿 |
| 2. 合并 | squash → main | 拿到 main 的新 commit |
| 3. release | `release.yml` | 每个触发的 job 都 success；**核对触发的服务清单是否符合预期**（多建/漏建都说明 path filter 有问题） |
| 4. GitOps | Config 仓 | CI 自动改的 image tag 已 push，`source-<svc>.json` 已更新 |
| 5. **Argo CD** | Application | **`Synced` + `Healthy`**（阶段 2 起自动同步，但仍要盯着它真的完成） |
| 6. **集群** | Pod | 目标 Deployment 已滚到新 tag，**Pod Ready 且 restarts=0** |
| 7. **生产实测** | 真实端点 | 打改动涉及的端点，**验证行为而非只看 200**；门禁类改动要连 401/403 一起验 |
| 8. dev 回同步 | `main → dev` | 保持两条分支不漂 |

**判据是「行为正确」而非「状态是绿的」**：
- Pod Running ≠ 功能正常。2026-08-28 的 `auth_type` bug 就是 Pod 全绿、健康检查全过，
  但每一次密码注册都 500 —— 只有真去打注册接口才看得见。
- 若本次改的是数据字段，要**打真实 API 看字段值**，不是看 HTTP 状态码。

**中途失败时不要停在半路**：镜像推了但 Argo 没同步、或同步了但 Pod CrashLoop，
都属于"发布未完成"。要么修到过，要么明确回滚，并把当前处于哪一环告诉用户。

**Argo CD 已是自动同步（阶段 2）**，所以第 5 步不再需要人工点 SYNC，
但**仍要主动确认它同步成功** —— 自动化只是去掉了点击，没有去掉盯梢的责任。

### DockerHub 镜像命名（强制）

每模块一个独立仓库，名字带 `v3` 标识（与 V2 共存）：

| 服务 | DockerHub 仓库 |
|---|---|
| auth | `bukahou/geass-v3-auth` |
| user | `bukahou/geass-v3-user` |
| media | `bukahou/geass-v3-media` |
| history | `bukahou/geass-v3-history` |
| favorite | `bukahou/geass-v3-favorite` |
| gateway | `bukahou/geass-v3-gateway` |

Tag 规则：`v1.0.0-<sha7>`（不可变，可追溯到 commit） + `latest`（滚动指针）
Multi-arch：`linux/amd64,linux/arm64`（X10A amd64 + raspi arm64 兼容）

### CI/CD workflow 文件清单

```
.github/workflows/
├── test.yml      ← push 到 dev / feature/**, 或 PR 到 dev / main; go build + vet + test
└── release.yml   ← push 到 dev / main; 由 plan job 按分支分流到两个环境
                     job: plan → build (Go 7 服务 matrix) + web + web-admin (各自独立 job)
deploy/docker/
├── Dockerfile        ← 参数化 (ARG SERVICE), 7 个 Go 服务共用; builder 钉 $BUILDPLATFORM + 交叉编译
└── .dockerignore
web/ 与 web-admin/
└── Dockerfile        ← 前端 SSR 专用 (node + .next/standalone), 不走 deploy/docker
```

前端为何独立成 job 而非并进 matrix：Go 服务共用一个参数化 Dockerfile，前端是完全不同的
构建链（node + next build standalone），塞进同一 matrix 要加一堆条件分支。
`plan` job 的 `services` 数组因此**显式排除 `web` 与 `web-admin`**，否则会被当成 Go 服务构建。

⛔ **不拆 amd64/arm64 两个 job**（atlhyper 是拆的，这里刻意不同）：拆的目的是逃离 QEMU，
而本仓三个 Dockerfile 的 builder 阶段全部 `--platform=$BUILDPLATFORM` 加交叉编译，
**没有一行代码在 QEMU 里执行过**（实测 `Setup QEMU` 只花 9.5 秒装 binfmt，装完从不使用，已删）。
拆的代价是一整套 digest 传递机制加 job 数翻倍，而本仓是私有仓、arm64 runner 按分钟计费。

⚠️ **`dorny/paths-filter` 必须显式写 `base: ${{ github.ref_name }}`**：它默认拿仓库默认分支
当基准，在 dev 上会算成「dev 与 main 的全部差异」，dev 领先多少就全量命中多少。

### `cmd/devstack/` 例外

`cmd/devstack/` 是本地多进程启动器（`go run cmd/devstack`），**不是部署服务**，CI matrix 必须排除。可部署服务清单：`auth / user / media / history / favorite / gateway` 共 6 个。

## 命名规则（项目特化，叠加全局）

- **服务名一律单数**：`favorite` 不是 `favorites`（Java 旧仓教训）
- **`internal/<svc>/` 子包名 = 业务概念**：`internal/auth/jwt`、`internal/media/anime`，不是 `internal/auth/util`
- **`pkg/` 包名 = 单一横切职责**：`pkg/otel`、`pkg/server`、`pkg/gormdb`，不是 `pkg/infra` / `pkg/shared`
- **生成代码统一**: `gen/<svc>/v1/`（顶层共享，跨服务可 import）
- **三层目录命名**: `api/` (handler) / `service/` (业务) / `repository/` (DB) 或 `client/` (调下游)
- **gateway 例外**: `api/ service/ client/ middleware/`（多一个 middleware 子目录）

## 禁止操作

- ❌ 业务模块互相 import（语言强制，仍写明）
- ❌ `pkg/` 出现业务逻辑
- ❌ 引入 kratos / kitex / go-zero / Spring Cloud 风格 SDK 全家桶
- ❌ 复制粘贴超过 3 次相似代码不抽 `pkg/`
- ❌ 在没有 proto 契约的情况下先写 handler 代码（违反 Spec-first）
- ❌ gateway 中含领域业务规则（gateway 仅流量编排：路由 / 验签 / 中间件 / 分发聚合 / DTO 映射）
- ❌ 下游 service 自己验 JWT（trust gateway metadata）
- ❌ 调用 GORM `AutoMigrate()`
- ❌ 任何 `pkg/common` / `pkg/util` / `pkg/helpers` 万能桶包名
- ❌ **请求路径上用不带 Context 的 slog** (`slog.Info` / `logger.Warn` …) —— 必须 `XxxContext(ctx, …)`。
  otelslog 只从 ctx 取当前 span, 不带 ctx 的日志 TraceId 为空, APM 里无法跳转到对应调用链。
  判据是「**手边有没有 ctx**」而非目录: handler / service / middleware 的方法签名都带 ctx 或 `*http.Request`, 一律要带;
  构造函数 (如 `NewOIDCHandler`) 与 `cmd/*/main.go` 的启动日志本就没有请求上下文, 豁免
- ❌ **各服务自己 `slog.SetDefault`** (统一由 `pkg/otel.Init()` 装配, 见「日志 & 可观测性」)
- ❌ 日志 / 错误文本写英文 (slog msg / errors.New / fmt.Errorf 必须中文, 仅 key 字段英文)
- ❌ 用 `fmt.Println` / `log.Println` 等非结构化打印 (统一 slog)
  - **例外**: `cmd/devstack/` 是本地多进程启动器 (CLI), 彩色终端输出用结构化日志反而是错的
- ❌ 引入 `zap` / `logrus` / `zerolog` (slog 已够用, "标准 > 私有")
- ❌ **业务代码**直接依赖 web 框架 (chi / echo / gin) —— 业务侧 Connect-RPC + net/http 已够用
  - **例外**: `pkg/server/{nethttp,chi,echo,gin}/` 是 types.Server 接口的多份实现, 属训练资产
    (见「设计原则 #10」), 由 `cmd/*/main.go` 的 `_` import 择一启用, 默认 nethttp。
    这三个框架因此出现在 go.mod, 是有意为之而非疏漏
- ❌ **直接 push main**（必须经 dev → main PR + squash）
- ❌ **直接 commit / push 到 dev**（日常开发在 `feature/**`，经 PR 合进 dev）
- 🔴 **自行合并 dev → main，或在用户没说的情况下主动点 prod 的 Argo SYNC**（常设规则，用户 2026-09-08 裁定：「任何时候你都不可以自动执行」）
- ❌ **在 main 上直接 commit**（包括 amend、rebase 修改 main 历史）
- ❌ 删除 main 分支（GitHub branch protection 已禁止，但本地也别 `git branch -D main`）
- ❌ **给前端重新加第二个构建目标（静态导出 / CF Pages 等）**：2026-09-30 已下线，理由见「设计原则 #12」
- ❌ **把"送浏览器回前端"的配置指向非主站的源**（`GEASS_FRONTEND_BASE_URL` / akasha 的 `post_logout_redirect_uris`）——
  差一个子域，token 就存进了另一个 localStorage，用户回到主站是未登录（2026-09-06 实测过的缺陷）
- ❌ **Dockerfile 里不声明 `ARG` 就指望 `--build-arg` 生效**——Docker 静默忽略未声明的 build-arg，
  而代码里的默认值会让失败与成功症状完全一样
- ❌ CI matrix 包含 `cmd/devstack/`（仅本地开发用，不上 DockerHub）
