# history 服务设计决策记录

> 起草日期: 2026-05-18
> 状态: 待实施 (第 1 优先, 在 user 之前)

## 范围

跟 Java 旧版对齐 (7 endpoint, 复刻为 7 RPC), Go 版做几个明确改进:
- 跨 media 走 gRPC + Service-side enrich (按 CLAUDE.md 拓扑)
- 废弃老字段 (progress / duration)
- user_id 走 gRPC metadata, 不入请求体
- mediaType 限定 4 种 (剔除 album / threed)

## 关键决策

| 决策点 | 选择 | 理由 |
|---|---|---|
| 服务拆分 | Layer 派 (`internal/history/` 直接放文件, 不嵌套子包) | 业务单一, 不需 Feature 派 |
| Enrich 策略 | **Service-side**: history 自己调 media gRPC 拼装 mediaInfo | 跟 CLAUDE.md 拓扑一致, 避免 gateway 含业务 |
| user_id 来源 | **gRPC metadata** (`x-user-id`), 不入请求体 | 现代 gRPC 标准, 跟 CLAUDE.md "下游 trust gateway 注入 metadata" 一致 |
| mediaType 类型 | **string** | 跟 Java + DB enum 字符串值一致, 灵活演进 |
| mediaType 白名单 | `anime / av / ura_anime / drama` (4 种) | **剔除 album**: 收藏/历史不含音乐 (业务约定); **剔除 threed**: Java 历史值, 无业务 |
| 老字段 | **不暴露到 proto**: `progress` / `duration` | DB 列保留但 GORM struct 不映射, INSERT 走 DB default 0 |
| 服务端口 | 9003 | 跟全局 CLAUDE.md 拓扑对齐 |

## proto 服务设计

`history.v1.HistoryService` (单一 service)

### 5 RPC (v1, Delete/Clear 暂不开放)

| Java endpoint | Go RPC | 状态 |
|---|---|---|
| POST `/history/v2/list` | `List(mediaType, page, pageSize)` → `Page<HistoryItem>` | ✅ enrich mediaInfo, mediaType 空 = 全部类型 |
| POST `/history/v2/play` | `RecordPlay(mediaType, mediaId, episode)` → Empty | ✅ 已存在 → 更新 played_at; 不存在 → insert |
| POST `/history/v2/progress` | `UpdateProgress(...)` → `{ progressPercent, isCompleted }` | ✅ 计算 percent, >=90 标记完成 |
| POST `/history/v2/get-progress` | `GetProgress(mediaType, mediaId)` → `HistoryItem` | ✅ 最新一条 |
| POST `/history/v2/anime-progress` | `GetAnimeEpisodeProgress(animeId, episode)` → `HistoryItem` | ✅ anime 按集查 |
| POST `/history/v2/delete` | ~`Delete(mediaType, mediaId)`~ | ⏸ **暂不开放** (业务先不暴露, 后续视需求恢复) |
| POST `/history/v2/clear` | ~`Clear()`~ | ⏸ **暂不开放** |

注意: 所有 RPC 都从 metadata 读 `x-user-id`, 不在请求体。

### 当前未做但主流通常应有的 "扩展" RPC

(Java 旧版没有, Go 也没加, 后续视需求可加)

- `BatchGetProgress(items[])` — 列表页一次拿 N 个 media 进度, 避免 N+1
- `GetContinueWatching(limit)` — Netflix "继续观看" 横向栏
- `MarkAsFinished(mediaType, mediaId)` — 手动标记完成 (不靠上报进度)
- `MarkAsUnplayed(mediaType, mediaId)` — 重置进度到 0
- `GetStats(period)` — 个人观影统计 ("这周 4 小时 anime")
- `GetRecentlyWatched(mediaType, limit)` — "最近播放的 anime" 入口

## DB 表 `history` (33 万行, 复用旧表)

```
id PK
user_id (INDEX)
media_type ENUM('anime','av','ura_anime','threed','album','drama')   ← Go 只用前 4 种
media_id BIGINT
episode INT DEFAULT 1
watch_duration INT DEFAULT 0
total_duration INT DEFAULT 0
progress_percent DECIMAL(5,2) DEFAULT 0.00
is_completed TINYINT DEFAULT 0
progress INT DEFAULT 0     ← 老字段 (废弃, 不映射到 GORM)
duration INT DEFAULT 0     ← 老字段 (废弃, 不映射到 GORM)
played_at DATETIME (INDEX)
```

## 跨服务调用 (Service-side enrich)

### media client 接口

```go
// internal/history/client/media_client.go
type MediaClient interface {
    // 按 mediaType 路由到 4 个 media subservice, 批量取 MediaInfo
    BatchGetByType(ctx context.Context, mediaType string, ids []int64) (map[int64]*MediaInfo, error)
}

type MediaInfo struct {
    ID        int64
    Title     string   // anime 用 title_jp / drama 用 title_cn / av 用 code+title
    CoverURL  string
    MediaType string
}
```

### 调用拓扑

```
history.service.List:
  1. repo.SelectByUserId → []*History (含 user_id / media_type / media_id ...)
  2. 按 media_type 分组 ids
  3. 并发调 client.BatchGetByType (4 种 type 并行 goroutine + WaitGroup)
  4. 拼装 HistoryView { History, MediaInfo }
  5. 返回 Page<HistoryView>
```

### media RPC 端口配置

history 服务通过环境变量配置 media 服务地址:
```
GEASS_MEDIA_GRPC_URL=http://localhost:9002          (本地)
GEASS_MEDIA_GRPC_URL=http://media:9002              (K8s 集群内, 通过 Service DNS)
```

## 错误处理约定

| 场景 | 返回 |
|---|---|
| 找不到 (delete 不存在的) | `connect.CodeNotFound` |
| metadata 缺少 x-user-id | `connect.CodeUnauthenticated` |
| mediaType 不在白名单 | `connect.CodeInvalidArgument` |
| DB 错误 | `connect.CodeInternal` |
| media 服务调用失败 (enrich 部分失败) | **降级**: HistoryView.MediaInfo = nil, 不阻塞整个列表 |

## 目录布局 (Layer 派)

```
internal/history/
├── api.go               ← Connect handler (7 RPC handler)
├── service.go           ← 业务层 (含 enrich 调 media)
├── repository.go        ← DB CRUD (GORM)
├── model.go             ← GORM struct + MediaType 白名单常量
├── client/
│   └── media_client.go  ← 跨服务调 media 4 subservice
├── mapper.go            ← model ↔ proto
├── register.go          ← 装配 + 注册 mux
├── config.go            ← Config struct (GRPCPort, DBDSN, MediaGRPCURL)
├── schema.sql           ← DDL 参考
└── README.md
```

## cmd/history/main.go 装配链

1. 加载 config
2. 初始化 DB (复用 GORM, 同 media)
3. 初始化 media client (4 个 Connect client, 指向 9002)
4. 调 register.Register(mux, db, mediaClient)
5. 启动 HTTP/2 server (端口 9003)

## 待办前置项 (实施前确认)

- [ ] gateway middleware 设计 — 验签后注入 `x-user-id` metadata, 但 gateway 现在还没做, 本地测试用 `curl -H 'x-user-id: 1'` 替代
- [ ] media 4 subservice 的 ListByIDs 返回字段是否够 — 需要 title + cover_url, 当前 5 资源都有
- [ ] media gRPC 调用方式 — 走 Connect client, 是否需要连接池
