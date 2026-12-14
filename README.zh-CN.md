# geass

[English](README.md) · **简体中文** · [日本語](README.ja.md)

geass 是 [AtlHyper](https://github.com/bukahou/atlhyper) 的参照业务。AtlHyper 是我同时在做的、面向 Kubernetes 的 SRE 监控平台。geass 是一个真实在生产上运行的微服务系统，跑在同一个集群里：一个自建的媒体库，可以看动画、电影、电视剧，听音乐和音声，我每天都在用。它的任务是给 AtlHyper 提供真实的流量、真实的故障和真实的遥测数据。AtlHyper 说自己能发现或解释的问题，都要先在 geass 上做到。

两个项目一起演进。geass 在生产上遇到问题时（慢查询、错误被记到了错的地方、吵闹的告警），AtlHyper 学会把它呈现出来；geass 则改成按标准方式（OpenTelemetry 语义约定）发出这个信号，而不是专门迁就 AtlHyper 的格式。

geass 同时也是同一个业务的整体改写：在之前四五个版本之后，从 Java / Spring 改写为 Go。服务边界、契约先行、集中认证、遥测都是有意的选择，理由写在代码里。

<p align="center">
  <img src=".github/readme/home.png" width="200" alt="首页">
  <img src=".github/readme/library.png" width="200" alt="片库动漫页">
  <img src=".github/readme/anime-detail.png" width="200" alt="动画作品页">
  <img src=".github/readme/music-player.png" width="200" alt="音乐播放">
</p>
<p align="center"><sub>iOS App：首页、片库动漫页、动画作品页、音乐播放。<br/>截图用的是演示数据：画面里的片名、海报、专辑封面和歌词，全部是为本 README 原创的占位内容。</sub></p>

## 流量模拟与混沌测试

监控平台只能在能产生真实信号的系统上验证，而光靠真实用户，量太少也太不规律。所以 geass 会被有意地「驱动」和「弄坏」：

- **全天候模拟用户。** 一个 [k6](https://k6.io/) Job 24 小时对 dev 环境发起访问。虚拟用户按 Web 端同样的路径操作：打开首页、浏览、搜索、打开作品、播放（封面、HLS 播放列表和第一个分片）、评分。流量按一天的曲线起伏，作品热度有偏斜，动作之间有停顿。每个请求都带 W3C `traceparent`，链路从模拟客户端就开始。它刻意不是压测：总量有上限，目的是给 AtlHyper 一条稳定的基线。
- **混沌实验。** 集群里运行着 [Chaos Mesh](https://chaos-mesh.org/)，向 geass 注入故障，比如杀掉 Pod、OOM、停掉服务。每次实验都事先定好方案，按三点评判：AtlHyper 有没有发现、发现得多快、它的解释是否指向真正出问题的那一层。
- **压测。** 另外用 k6 对整条公网链路（从边缘到数据库）施压，找出容量上限和瓶颈，发现的问题回到 geass 和平台上修掉。

k6 脚本、实验方案和结果，和集群配置一起放在私有的运维仓库里。

## 架构

```mermaid
flowchart LR
    web["Web（Next.js SSR）"] --> gw
    ios["iOS App<br/>（独立仓库）"] --> gw
    admin_ui["管理后台（Next.js）"] --> gw
    gw["gateway<br/>REST / JSON（OpenAPI）"]
    gw --> auth["auth<br/>签发 / 验证 JWT"]
    gw --> user["user<br/>账号、会话"]
    gw --> media["media<br/>媒体目录"]
    gw --> history["history<br/>观看进度"]
    gw --> favorite["favorite<br/>收藏、评分"]
    gw --> library["library<br/>追更、片单、更新"]
    gw --> adm["admin<br/>只读聚合"]
    history --> media
    favorite --> media
    library --> media
    user --> auth
```

- **一个 Go module，八个服务。** 按能力分层：
  - `auth` 是无状态的令牌工厂；
  - `user` 和 `media` 是核心实体；
  - `history`、`favorite`、`library` 表达「用户 × 媒体」的关系；
  - `gateway` 是唯一的公网入口；
  - `admin` 是给管理后台用的读侧服务。
- **契约先行。** 服务之间用 protobuf（`api/proto`，用 Buf 管理），经 HTTP/2 上的 [Connect](https://connectrpc.com/) 调用。对外 API 是 OpenAPI 3（`api/openapi/gateway-v2.yaml`），Go 服务端代码（oapi-codegen）和 TypeScript 客户端（orval）都从这一份契约生成。
- **网关是 BFF，不放业务规则。** 网关只做路由、集中验签、请求体大小与超时限制、分发聚合和 DTO 映射。领域规则在各自的服务里，每个下游服务自己检查资源归属。
- **后端直接给可渲染的数据。** URL、计数、文案和业务参数都在服务端算好，Web 和 iOS 只绑定数据、渲染，不重复实现业务规则。
- **每个服务三层：** `api`（处理函数）→ `service`（业务逻辑）→ `repository` / `client`。中间件是三层之外的横切层。

## 可观测性：AtlHyper 看到的是什么

所有遥测都遵循 OpenTelemetry 语义约定，AtlHyper 或任何其他 OTLP 后端都能直接使用，不需要专为 geass 写的适配。SDK 直接跑在进程内，不用 sidecar，也不用 Operator。

- **链路。** 每个入站和出站 HTTP 调用都有 span。内部错误记成 span 上的异常事件，调用栈从出错的处理函数开始。客户端中途取消记为 `499`，不算错误；等上游超时返回 `504`。数据库和 Redis 的 span 按需开启（`GEASS_OTEL_INSTRUMENT=db,redis`），查询参数不会写进 span 和日志。
- **日志。** 用 `slog` 输出结构化日志，同时写到 stdout（JSON）和 OTLP，两路用同一个级别门槛。每行带 `trace_id` / `span_id`，WARN 及以上还带 `code.*` 源码位置。
- **指标。** Go 运行时指标和数据库连接池指标（`db.client.connection.*`）按需开启（`GEASS_OTEL_INSTRUMENT=metrics`）。
- **资源属性。** `service.version` 就是镜像标签，构建时写入。镜像带 OCI `source` / `revision` 标注。

有了 `service.version` 和 OCI 标注，AtlHyper 里的一个错误分组可以一路追到当时在跑的那个提交。

## 技术栈

| 领域 | 选择 |
|---|---|
| 语言 | Go 1.26 |
| RPC | Connect-RPC（兼容 gRPC），protobuf + Buf |
| 对外 API | OpenAPI 3，oapi-codegen（Go），orval（TypeScript） |
| 数据 | TiDB（兼容 MySQL），GORM，Redis |
| 认证 | JWT；refresh token 轮换与重放检测（[gokit/localauth](https://github.com/bukahou/gokit)）；OpenID Connect 登录 |
| Web | Next.js 16（SSR），React 19，TypeScript，Tailwind CSS 4，hls.js |
| 可观测性 | OpenTelemetry：链路、日志（`log/slog`）、指标；OTLP 导出 |
| 交付 | Docker（多架构），GitHub Actions，Kustomize，Argo CD |
| 运行环境 | Kubernetes（k0s）+ Cilium Gateway API，家庭实验室 |
| 测试 | k6（模拟流量、压测），Chaos Mesh（故障注入） |

## 交付流程

```
feature/* ──PR──▶ dev ──▶ 构建 dev-<sha> 镜像 ──▶ dev 环境（自动同步）
                   │
                   └──PR──▶ main ──▶ 构建 v1.0.0-<sha> 镜像 ──▶ 生产环境（自动同步）
```

- **CI**（`.github/workflows/test.yml`）检查：
  - 构建、vet 和测试，其中数据库测试连 TiDB 容器；
  - 生成代码与 protobuf、OpenAPI 源文件是否一致；
  - OpenAPI lint；
  - 前端的 lint、单测和 i18n。
- **发布**（`.github/workflows/release.yml`）决定要重建哪些服务：拿每个服务「当前已部署」的提交和新提交比，按各服务的路径规则判断。这些规则由测试保证与 `go list -deps` 一致（`.github/scripts/plan_release.py`）。然后构建多架构镜像，把新标签写进另一个 GitOps 仓库，由 Argo CD 同步到集群。
- Kubernetes 清单和机密放在那个私有的 GitOps 仓库里，不在本仓。

## 目录结构

```
api/            契约：proto/<svc>/v1、openapi/gateway-v2.yaml
gen/            生成代码（protobuf、Connect、OpenAPI）
cmd/<svc>/      各服务入口；cmd/devstack 在本地一次启动全部服务
internal/<svc>/ 各服务代码（Go 的 internal 包保证服务之间不能互相 import）
pkg/            横切的包：otel、server、gormdb、cache、rpcerror 等
migrations/     SQL 迁移
web/            公开站点（Next.js）
web-admin/      管理后台（Next.js）
deploy/docker/  所有 Go 服务共用的一个参数化 Dockerfile
```

## 本地运行

需要：Go 1.26、Node.js、兼容 MySQL 的数据库，以及 Redis（可选）。

```bash
# 1. 必需的环境变量见 .env.example（JWT 密钥和数据库 DSN），其余都有默认值。

# 2. 启动全部后端服务（日志带服务名前缀，支持优雅退出）。
go run ./cmd/devstack

# 3. 启动 Web。
cd web && npm ci && npm run dev
```

改了契约之后重新生成代码：

```bash
buf generate
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.7.0 -config api/openapi/oapi-codegen.yaml api/openapi/gateway.yaml
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.7.0 -config api/openapi/oapi-codegen-v2.yaml api/openapi/gateway-v2.yaml
cd web && npm run gen:api
```

`buf generate` 会先清空 `gen/`，所以两条 oapi-codegen 必须跟在它后面再跑。

## 说明

- 代码注释和日志消息用中文写，结构化日志的键用英文。
- 这是个人项目，没有按通用产品来设计。
- 媒体文件不在本仓库；服务只保存元数据，文件地址指向 CDN。

## 许可证

[Apache License 2.0](LICENSE)
