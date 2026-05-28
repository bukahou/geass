# history 服务 API

> **端口**: `9003`
> **业务**: 用户播放历史 + 进度
> **RPC 数**: **5**
> **协议**: Connect-RPC = **HTTP POST + JSON** (Postman / curl 直接测试)

## 通用约定

```
Method: POST  (所有 RPC)
Content-Type: application/json
路径格式: /<package>.<service>/<method>
```

## ⚠️ Header 必填

**所有 5 个 RPC 都需要 user_id**:

| 调用方式 | 额外 Header |
|---|---|
| **直接调下游** (9003) | `x-user-id: <int64>` ⚠️ 必填 |
| **经 gateway** (8080) | `Authorization: Bearer <accessToken>` (gateway 自动从 token 注入 `x-user-id` 到下游) |

缺 `x-user-id` (直接调) / 无效 token (经 gateway) → `401 unauthenticated`

## mediaType 白名单

| 取值 | 说明 |
|---|---|
| `anime` | 动漫 |
| `av` | AV |
| `ura_anime` | 里番 (注意带下划线) |
| `drama` | 电视剧 |

> 不在白名单 (如 `album` / 大小写错) → `400 invalid_argument`。  
> **业务约定**: 历史不含音乐 (album), 不支持 threed。

---

# 1. HistoryService — 5 RPC

> Base URL: `http://localhost:9003/history.v1.HistoryService/`

## 1.1 List — 分页历史 (含 enrich mediaInfo)

**URL**: `POST http://localhost:9003/history.v1.HistoryService/List`

**Header**: `x-user-id: <int>`

**说明**: 分页拿当前用户播放历史, 按 `played_at DESC`。**自动 enrich**: history 服务并发调 media 4 个 subservice 拼装 `mediaInfo` (title/coverUrl), 失败时降级 `mediaInfo: null`。

**Request**:
```json
{
  "mediaType": "anime",
  "page": 1,
  "pageSize": 20
}
```

| 字段 | 必填 | 说明 |
|---|---|---|
| `mediaType` | 否 | 留空 = 全部类型, 非空必须在白名单 |
| `page` | 否 | 默认 1 |
| `pageSize` | 否 | 默认 20 |

**Response 200**:
```json
{
  "page": {
    "items": [
      {
        "id": "330115",
        "userId": "1",
        "mediaType": "anime",
        "mediaId": "1",
        "episode": 5,
        "watchDuration": 600,
        "totalDuration": 1440,
        "progressPercent": 41.67,
        "isCompleted": false,
        "playedAt": "2026-05-18T06:00:29Z",
        "mediaInfo": {
          "id": "1",
          "title": "この素晴らしい世界に祝福を！３",
          "coverUrl": "https://s3-static.bukahou.com/img/animeimg/...",
          "mediaType": "anime"
        }
      }
    ],
    "total": "1",
    "page": 1,
    "pageSize": 20
  }
}
```

---

## 1.2 GetProgress — 取某 media 最新进度

**URL**: `POST http://localhost:9003/history.v1.HistoryService/GetProgress`

**Header**: `x-user-id: <int>`

**说明**: 取某 media 的最新一条历史 (按 `played_at DESC` LIMIT 1)。对 anime 多集场景, 返回最近播放那一集。

**Request**:
```json
{
  "mediaType": "anime",
  "mediaId": 1
}
```

**Response 200**:
```json
{
  "item": {
    "id": "330115",
    "userId": "1",
    "mediaType": "anime",
    "mediaId": "1",
    "episode": 5,
    "watchDuration": 600,
    "totalDuration": 1440,
    "progressPercent": 41.67,
    "isCompleted": false,
    "playedAt": "2026-05-18T06:00:29Z",
    "mediaInfo": {...}
  }
}
```

**错误**:
| 场景 | code |
|---|---|
| 找不到 | `not_found` (404) |
| mediaType 不在白名单 | `invalid_argument` (400) |

---

## 1.3 GetAnimeEpisodeProgress — anime 按集独立进度

**URL**: `POST http://localhost:9003/history.v1.HistoryService/GetAnimeEpisodeProgress`

**Header**: `x-user-id: <int>`

**说明**: anime 每集进度独立 (一部动画看到不同集)。其他资源 episode 恒为 1, 不用此 RPC。

**Request**:
```json
{
  "animeId": 1,
  "episode": 5
}
```

**Response 200**:
```json
{
  "item": {
    "id": "330115",
    "userId": "1",
    "mediaType": "anime",
    "mediaId": "1",
    "episode": 5,
    "watchDuration": 600,
    "totalDuration": 1440,
    "progressPercent": 41.67,
    "isCompleted": false,
    "playedAt": "2026-05-18T06:00:29Z",
    "mediaInfo": {...}
  }
}
```

**错误**: 找不到 → `not_found` (404)

---

## 1.4 RecordPlay — 记录"点开播放"

**URL**: `POST http://localhost:9003/history.v1.HistoryService/RecordPlay`

**Header**: `x-user-id: <int>`

**说明**: 标记用户开始播放某 media。已存在该 (user, mediaType, mediaId) 记录 → 仅更新 `played_at`, **不动进度**; 不存在 → insert 一条空进度记录 (watchDuration=0, totalDuration=0)。

**Request**:
```json
{
  "mediaType": "anime",
  "mediaId": 1,
  "episode": 1
}
```

| 字段 | 必填 | 说明 |
|---|---|---|
| `mediaType` | 是 | 白名单内 |
| `mediaId` | 是 | |
| `episode` | 否 | 默认 1 (anime 多集时传实际集) |

**Response 200**: `{}`

**错误**: mediaType 不在白名单 → `invalid_argument`

---

## 1.5 UpdateProgress — 上报观看进度

**URL**: `POST http://localhost:9003/history.v1.HistoryService/UpdateProgress`

**Header**: `x-user-id: <int>`

**说明**: 每隔 N 秒由播放器上报进度。service 自动算 `progressPercent = watchDuration/totalDuration*100`, ≥90% 标记 `isCompleted=true`。已存在 → update, 不存在 → insert。

**Request**:
```json
{
  "mediaType": "anime",
  "mediaId": 1,
  "episode": 5,
  "watchDuration": 800,
  "totalDuration": 1000
}
```

| 字段 | 单位 | 说明 |
|---|---|---|
| `watchDuration` | 秒 | 已观看 |
| `totalDuration` | 秒 | 视频总长 |

**Response 200**:
```json
{
  "progressPercent": 80.0,
  "isCompleted": false
}
```

**错误**: mediaType 不在白名单 → `invalid_argument`

---

## 完整使用流程

```bash
USER=1
hdr='Content-Type: application/json'

# 1. 用户点开视频
curl -X POST http://localhost:9003/history.v1.HistoryService/RecordPlay \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"mediaType":"anime","mediaId":1,"episode":1}'

# 2. 每隔几秒上报进度
curl -X POST http://localhost:9003/history.v1.HistoryService/UpdateProgress \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"mediaType":"anime","mediaId":1,"episode":1,"watchDuration":300,"totalDuration":1440}'

# 3. 进入"继续观看"页, 查全部历史 (含 mediaInfo)
curl -X POST http://localhost:9003/history.v1.HistoryService/List \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"page":1,"pageSize":20}'

# 4. 进入某 anime 详情, 查当前集进度
curl -X POST http://localhost:9003/history.v1.HistoryService/GetAnimeEpisodeProgress \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"animeId":1,"episode":1}'

# 5. 取某 media 最新进度 (不指定 episode)
curl -X POST http://localhost:9003/history.v1.HistoryService/GetProgress \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"mediaType":"anime","mediaId":1}'
```

## 经 gateway 测试

把 `http://localhost:9003` 替换为 `http://localhost:8080`, **去掉 `x-user-id` header**, 改用 `Authorization: Bearer <accessToken>`:

```bash
curl -X POST http://localhost:8080/history.v1.HistoryService/List \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <accessToken>" \
  -d '{"page":1,"pageSize":20}'
```

gateway 自动验签并把 `x-user-id` 注入下游。

详见 [gateway.md](./gateway.md)。

## Postman 配置

| Variable | Value |
|---|---|
| `historyBase` | `http://localhost:9003` (直接调) 或 `http://localhost:8080` (经 gateway) |
| `userId` | `1` (或登录后实际 user_id) |

Headers (直接调下游):
```
Content-Type: application/json
x-user-id: {{userId}}
```

## 跨服务依赖

```
前端 → gateway(8080) ──→ history(9003)
                                │
                                ├──→ media.anime/drama/av/uraanime.ListByIDs
                                │     (4 subservice 并发 enrich mediaInfo)
                                │
                                └──→ DB history 表
```

**不调** user / favorite / auth 服务 (user_id 来自 metadata, 不查 user 表)。

> ⚠️ 直接调 9003 时, `media:9002` 必须同时运行, 否则 enrich 失败但请求仍返回 (mediaInfo 为 null)。

## v1 未开放 (后续视需求恢复)

- ⏸ `Delete` (删单条历史)
- ⏸ `Clear` (清空当前用户全部历史)

## 未来可加的"扩展" RPC (主流应有, Java + 当前 Go 都没)

- `BatchGetProgress(items[])` — 列表页一次拿 N 个 media 进度
- `GetContinueWatching(limit)` — Netflix "继续观看" 横向栏
- `MarkAsFinished` / `MarkAsUnplayed` — 手动标记完成/重置
