# anime — 动漫资源服务

`media.anime.v1.AnimeService` 的 Go 实现包。提供动漫元数据的查询与统计能力，**只读**为主（数据由 `process-anime.sh` 转码脚本写入）。

## 资源特性

- **多集动画**: TV / OVA / ONA / Movie / Special
- **HLS 转码**: 每集独立子文件夹 (`<folder>/<NN>/index.m3u8`)
- **主表**: `geass_v2.anime` (20 字段)
- **子表**: `geass_v2.anime_episodes`
- **标签关联**: `geass_v2.anime_tags` (anime × tag many-to-many)

## 三层架构

```
api.go        ← gRPC handler (实现 animev1connect.AnimeServiceHandler)
service.go    ← 业务层 (URL 拼接 / 分页计算 / Detail 拼装)
repository.go ← 数据访问 (GORM, 17 个查询方法)
model.go      ← GORM struct (Anime + Episode + OrderField enum)
mapper.go     ← model ↔ proto message 转换
```

依赖外部:

- `internal/media/shared.URLBuilder` — CDN URL 拼接 (cover + episode)
- `gen/media/anime/v1/` — buf 生成的 proto 代码

## 调用约定

| 协议 | 格式 |
|---|---|
| **URL** | `POST /media.anime.v1.AnimeService/<RPC>` |
| **Content-Type** | `application/json` / `application/grpc` / `application/connect+json` |
| **本地地址** | `http://localhost:9002` |
| **集群地址** | `http://media.geass-v2.svc.cluster.local:9002` |

JSON 中字段名是 **lowerCamelCase**(proto `snake_case` 自动转换)。

---

## API 清单 (17 RPCs)

### 单条查询 (2)

| RPC | Request | Response | 说明 |
|---|---|---|---|
| `GetByID` | `id: int64` | `detail: AnimeDetail` | **按 ID 取详情** (含 episodes + tag_ids)。业务直觉: 单条查询 = 详情页 = 完整数据。找不到返回 HTTP 404 |
| `ListByIDs` | `ids: int64[]` | `items: Anime[]` | **批量取主体** (不含 episodes/tags)。gateway/history/favorite 拼装列表项时用, 避免 N+1 |

### 分页列表 (5)

所有 Response 统一为 `{page: Page}`。**默认排序 `release_date DESC`**。

| RPC | Request 额外字段 | 说明 |
|---|---|---|
| `ListAll` | — | 全量分页 |
| `ListByType` | `animeType: string` | 精确匹配 ("TV" / "Movie" / "OVA" / "ONA" / "Special") |
| `ListByStudio` | `studio: string` | LIKE 模糊 (`%studio%`) |
| `ListBySeason` | `season: string` | 精确匹配 `season = "2024冬"` |
| `ListByYear` | `year: string` | 前缀匹配 `season LIKE "2024%"` (一年四季度) |

所有列表 RPC 都有 `page: int32` + `pageSize: int32`。

### 搜索 & 排序 (2)

| RPC | Request | 说明 |
|---|---|---|
| `SearchByKeyword` | `keyword, page, pageSize` | OR 跨 title_cn / title_jp / title_en 三列模糊 |
| `ListByOrder` | `orderBy: OrderField, page, pageSize` | 按指定字段 DESC |

### 标签筛选 (2)

| RPC | Request | 说明 |
|---|---|---|
| `ListByTags` | `tagIds: int64[], page, pageSize` | **AND 语义**: 必须同时拥有所有指定 tag。空数组 = ListAll |
| `ListByFilter` | `season, tagIds[], page, pageSize` | season + tagIds 组合 (4 种边界, service 内分发) |

### 子表查询 (3)

| RPC | Request | Response | 说明 |
|---|---|---|---|
| `ListEpisodes` | `animeId: int64` | `episodes: EpisodeView[]` | 所有集, 按 episode_num 升序, 含 URL |
| `GetEpisodeByNum` | `animeId, episodeNum: int32` | `episode: EpisodeView` | 指定集, 含 URL |
| `GetTagIDs` | `animeId: int64` | `tagIds: int64[]` | 仅 ID, 详情调 tag 服务 |

### 统计变更 (3)

所有 Response 为空 `{}`。

| RPC | Request | 说明 |
|---|---|---|
| `IncrementViewCount` | `id: int64` | 播放时 +1 view_count |
| `IncrementFavoriteCount` | `id: int64` | 收藏时 +1 favorite_count |
| `DecrementFavoriteCount` | `id: int64` | 取消收藏 -1, 保底 0 (`GREATEST(... - 1, 0)`) |

---

## 实体 Message

### Anime (对外 18 字段, GORM model 20 列)

> 注: `mediaFolder` + `mediaFormat` 是后端 URL 拼接的实现细节, 不暴露给外部 (proto reserved 7, 8)。前端要播放地址走 `EpisodeView.url`。

| 字段 (JSON 名) | 类型 | 业务含义 |
|---|---|---|
| `id` | int64 | 主键 |
| `titleCn` / `titleJp` / `titleEn` | string | 多语言标题, 业务以 jp 为主标识 |
| `description` | string | 作品简介 |
| `coverUrl` | string | **enriched 完整 URL** (含 CDN 域名) |
| `animeType` | string | `"TV"` / `"Movie"` / `"OVA"` / `"ONA"` / `"Special"` |
| `totalEpisodes` | int32 | 总集数 |
| `isCompleted` | bool | 是否完结 |
| `studio` / `director` | string | 制作公司 / 导演 |
| `releaseDate` | Timestamp | 首播日期 |
| `season` | string | `"2024冬"` 等 |
| `viewCount` / `favoriteCount` | int64 | 统计字段 |
| `rating` | double | 评分 |
| `createdAt` / `updatedAt` | Timestamp | 时间戳 |

### Episode (5 字段)

| 字段 | 类型 |
|---|---|
| `id` / `animeId` | int64 |
| `episodeNum` | int32 |
| `title` | string |
| `createdAt` | Timestamp |

### EpisodeView

```json
{
  "episode": Episode,
  "url": "https://s3-static.bukahou.com/videos/anime_hls/<folder>/<NN>/index.m3u8"
}
```

### AnimeDetail

```json
{
  "anime": Anime,
  "episodes": [EpisodeView, ...],
  "tagIds": [int64, ...]
}
```

### Page

```json
{
  "items": [Anime, ...],
  "total": int64,
  "page": int32,
  "pageSize": int32
}
```

---

## OrderField Enum

| 值 | proto 常量 | DB 字段 |
|---|---|---|
| 0 | `ORDER_FIELD_UNSPECIFIED` | (默认 release_date) |
| 1 | `ORDER_FIELD_FAVORITE_COUNT` | favorite_count |
| 2 | `ORDER_FIELD_VIEW_COUNT` | view_count |
| 3 | `ORDER_FIELD_RELEASE_DATE` | release_date |
| 4 | `ORDER_FIELD_RATING` | rating |

JSON 调用时用字符串: `{"orderBy": "ORDER_FIELD_RATING"}`。

---

## 调用样例 (curl)

```bash
# 1. 按 ID 取详情 (返回 AnimeDetail, 含 episodes + tagIds)
curl -X POST http://localhost:9002/media.anime.v1.AnimeService/GetByID \
  -H 'Content-Type: application/json' -d '{"id":1}'

# 2. 批量取主体 (轻量, 列表场景用)
curl -X POST http://localhost:9002/media.anime.v1.AnimeService/ListByIDs \
  -H 'Content-Type: application/json' -d '{"ids":[1,2,3]}'

# 3. 分页列表
curl -X POST http://localhost:9002/media.anime.v1.AnimeService/ListAll \
  -H 'Content-Type: application/json' -d '{"page":1,"pageSize":20}'

# 4. 多 tag AND 筛选
curl -X POST http://localhost:9002/media.anime.v1.AnimeService/ListByTags \
  -H 'Content-Type: application/json' -d '{"tagIds":[1,3,5],"page":1,"pageSize":20}'

# 5. 评分榜 Top 10
curl -X POST http://localhost:9002/media.anime.v1.AnimeService/ListByOrder \
  -H 'Content-Type: application/json' \
  -d '{"orderBy":"ORDER_FIELD_RATING","page":1,"pageSize":10}'

# 6. 关键词搜索
curl -X POST http://localhost:9002/media.anime.v1.AnimeService/SearchByKeyword \
  -H 'Content-Type: application/json' \
  -d '{"keyword":"魔法","page":1,"pageSize":20}'

# 7. 季度 + 标签组合筛选
curl -X POST http://localhost:9002/media.anime.v1.AnimeService/ListByFilter \
  -H 'Content-Type: application/json' \
  -d '{"season":"2024冬","tagIds":[1,3],"page":1,"pageSize":20}'

# 8. 增加观看数
curl -X POST http://localhost:9002/media.anime.v1.AnimeService/IncrementViewCount \
  -H 'Content-Type: application/json' -d '{"id":1}'
```

---

## 错误响应

Connect-RPC 标准格式 (HTTP status + JSON body):

| 场景 | HTTP | Connect Code | Body |
|---|---|---|---|
| 找不到记录 | 404 | `not_found` | `{"code":"not_found","message":"anime not found"}` |
| DB / 其他错误 | 500 | `internal` | `{"code":"internal","message":"<原始错误信息>"}` |

下游服务调用方建议匹配 `code` 而非 HTTP status (跨协议时 HTTP status 可能不一致)。

---

## 内部设计要点

### URL 拼接

- `coverUrl`: 已是 `http(s)://` 保留原样; 否则前缀 CDN base URL
- `episode URL`: anime 是"每集一个文件夹"型, 用 `shared.URLBuilder.BuildMultiEpisodeURL`
- 输出规则:
  - hls: `<cdn>/<folder>/<NN>/index.m3u8`
  - mkv: `<cdn>/<folder>/<NN>.mkv`
  - 默认 mp4: `<cdn>/<folder>/<NN>.mp4`

### 错误处理

- Repository: 找不到返回 `(nil, nil)` 不算错误 (Go 习惯)
- Service: 透传 repo 行为, `nil` 让 api 层映射 NotFound
- API: 找不到 → `connect.CodeNotFound`; 其他 → `connect.CodeInternal`

### 多 tag AND 语义实现

子查询: `SELECT anime_id FROM anime_tags WHERE tag_id IN (?) GROUP BY anime_id HAVING COUNT(DISTINCT tag_id) = ?`。

### 统计字段并发安全

不走"SELECT 后 UPDATE", 走 SQL 原子表达式:

```sql
UPDATE anime SET view_count = view_count + 1 WHERE id = ?
UPDATE anime SET favorite_count = GREATEST(favorite_count - 1, 0) WHERE id = ?
```

避免并发场景下的丢失更新问题。

### 默认值

- `page < 1` → 修正为 1
- `pageSize < 1` → 修正为 20

---

## 相关文件

| 文件 | 行数 | 内容 |
|---|---|---|
| [model.go](model.go) | 86 | GORM struct (Anime / Episode) + OrderField |
| [repository.go](repository.go) | 236 | 17 个查询方法 (DB 访问层) |
| [service.go](service.go) | 319 | 19 个业务方法 (含 URL enrich) |
| [mapper.go](mapper.go) | 139 | model ↔ proto 转换 |
| [api.go](api.go) | 207 | 18 个 gRPC handler (实现 AnimeServiceHandler) |
| [../shared/url.go](../shared/url.go) | 120 | URLBuilder (跨资源共享) |
| [../../../api/proto/media/anime/v1/anime.proto](../../../api/proto/media/anime/v1/anime.proto) | 200 | proto 契约源头 |

## 下游消费者

| 消费者 | 用途 |
|---|---|
| `gateway` | 透传给前端 Web (HTTP/JSON) |
| `history` | `ListByIDs` 拼装观看历史详情 |
| `favorite` | `ListByIDs` 拼装收藏详情 |

---


---


---

## 实际返回数据样例

基于本地 MySQL 真实数据 (79 条 anime) 的实际调用结果。长字段 (description / 列表) 已截断便于阅读, 实际返回不截断。

### 1. GetByID

**Request**: `{"id": 1}`

**业务说明**: **按 ID 取详情** (含 episodes + tagIds, 业务直觉: 单条查询 = 详情场景)。 此 anime id=1 有 11 集 + 9 个 tag, 全部 episode URL 已在 service 层拼好可播放地址。

**Response**:
```json
{
  "detail": {
    "anime": {
      "id": "1",
      "titleCn": "为美好的世界献上祝福！3",
      "titleJp": "この素晴らしい世界に祝福を！３",
      "titleEn": "KonoSuba: God's Blessing on This Wonderf...",
      "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲームを愛するひきこも...",
      "coverUrl": "https://s3-static.bukahou.com/img/animei...",
      "animeType": "TV",
      "totalEpisodes": 11,
      "isCompleted": true,
      "studio": "Drive",
      "director": "安部祐二郎",
      "releaseDate": "2025-04-24T15:00:00Z",
      "season": "2025春",
      "viewCount": "29",
      "favoriteCount": "10",
      "createdAt": "2025-12-31T06:37:43Z",
      "updatedAt": "2026-05-15T15:05:58Z"
    },
    "episodes": [
      {
        "episode": {
          "id": "1",
          "animeId": "1",
          "episodeNum": 1,
          "title": "この明るい未来に祝杯を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/ani..."
      },
      {
        "episode": {
          "id": "2",
          "animeId": "1",
          "episodeNum": 2,
          "title": "この笑わない少女に微笑みを！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/ani..."
      },
      "...省略 9 项"
    ],
    "tagIds": [
      "1",
      "3",
      "...省略 7 项"
    ]
  }
}
```

### 2. ListByIDs

**Request**: `{"ids": [1, 2, 3]}`

**业务说明**: **批量取主体** (不含 episodes/tags), gateway / history / favorite 拼装列表项时调用, 避免 N 次 RPC 的 N+1 问题。

**Response**:
```json
{
  "items": [
    {
      "id": "1",
      "titleCn": "为美好的世界献上祝福！3",
      "titleJp": "この素晴らしい世界に祝福を！３",
      "titleEn": "KonoSuba: God's Blessing on Th...",
      "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲ...",
      "coverUrl": "https://s3-static.bukahou.com/...",
      "animeType": "TV",
      "totalEpisodes": 11,
      "isCompleted": true,
      "studio": "Drive",
      "director": "安部祐二郎",
      "releaseDate": "2025-04-24T15:00:00Z",
      "season": "2025春",
      "viewCount": "29",
      "favoriteCount": "10",
      "createdAt": "2025-12-31T06:37:43Z",
      "updatedAt": "2026-05-15T15:05:58Z"
    },
    {
      "id": "2",
      "titleCn": "魔法科高校的劣等生 第3季",
      "titleJp": "魔法科高校の劣等生 第3シーズン",
      "titleEn": "The Irregular at Magic High Sc...",
      "description": "魔法。\r\nそれが現実の技術として確立されてから約一世紀が過ぎ...",
      "coverUrl": "https://s3-static.bukahou.com/...",
      "animeType": "TV",
      "totalEpisodes": 13,
      "isCompleted": true,
      "studio": "8bit",
      "director": "Jimmy Stone",
      "releaseDate": "2024-04-04T15:00:00Z",
      "season": "2024春",
      "viewCount": "18",
      "favoriteCount": "1",
      "createdAt": "2025-12-31T06:38:35Z",
      "updatedAt": "2026-04-09T06:36:49Z"
    },
    {
      "id": "3",
      "titleCn": "无职转生～到了异世界就拿出真本事～II",
      "titleJp": "無職転生Ⅱ ～異世界行ったら本気だす～",
      "titleEn": "Mushoku Tensei: Jobless Reinca...",
      "description": "无职转生第二季",
      "coverUrl": "https://s3-static.bukahou.com/...",
      "animeType": "TV",
      "totalEpisodes": 24,
      "isCompleted": true,
      "studio": "Studio Bind",
      "director": "平野宏樹",
      "releaseDate": "2023-07-01T15:00:00Z",
      "season": "2023夏",
      "viewCount": "8",
      "favoriteCount": "3",
      "createdAt": "2025-12-31T06:38:54Z",
      "updatedAt": "2026-04-09T06:49:29Z"
    }
  ]
}
```

### 3. ListAll

**Request**: `{"page": 1, "pageSize": 2}`

**业务说明**: 全量分页。total=79 是当前 anime 表总记录数。默认按 release_date DESC 排序 (最新发布优先)。 字段 page/pageSize 在 JSON 中是数字, total 是字符串 (proto int64 在 JSON 序列化时转 string 避免精度丢失)。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "180064",
        "titleCn": "间谍过家家 第三季",
        "titleJp": "SPY×FAMILY Season 3",
        "titleEn": "SPY×FAMILY Season 3",
        "description": "凄腕スパイの〈黄昏〉は、精神科医ロイド・フォージャーに扮し、...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 13,
        "studio": "WIT STUDIO × CloverWorks",
        "director": "原田孝宏",
        "releaseDate": "2025-10-03T15:00:00Z",
        "season": "2025秋",
        "rating": 8,
        "createdAt": "2026-04-09T17:24:47Z",
        "updatedAt": "2026-04-09T17:24:47Z"
      },
      {
        "id": "270064",
        "titleCn": "蜡笔小新：超华丽！灼热的春日部舞者们",
        "titleJp": "映画クレヨンしんちゃん 超カッコー！灼熱のカスカベダンサーズ",
        "titleEn": "Crayon Shin-chan: Super Cool! ...",
        "description": "しんのすけたちが灼熱のダンスバトルに挑む！おなじみのキャラク...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "Movie",
        "totalEpisodes": 1,
        "isCompleted": true,
        "studio": "シンエイ動画",
        "director": "ムトウユージ",
        "releaseDate": "2025-08-07T15:00:00Z",
        "season": "2025夏",
        "rating": 7,
        "createdAt": "2026-04-11T21:44:48Z",
        "updatedAt": "2026-04-11T21:44:48Z"
      }
    ],
    "total": "79",
    "page": 1,
    "pageSize": 2
  }
}
```

### 4. ListByType

**Request**: `{"animeType": "TV", "page": 1, "pageSize": 2}`

**业务说明**: 按动漫类型精确匹配。候选值: `TV` / `Movie` / `OVA` / `ONA` / `Special`。 注意是 enum 字符串值, 不是 enum 数值。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "180064",
        "titleCn": "间谍过家家 第三季",
        "titleJp": "SPY×FAMILY Season 3",
        "titleEn": "SPY×FAMILY Season 3",
        "description": "凄腕スパイの〈黄昏〉は、精神科医ロイド・フォージャーに扮し、...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 13,
        "studio": "WIT STUDIO × CloverWorks",
        "director": "原田孝宏",
        "releaseDate": "2025-10-03T15:00:00Z",
        "season": "2025秋",
        "rating": 8,
        "createdAt": "2026-04-09T17:24:47Z",
        "updatedAt": "2026-04-09T17:24:47Z"
      },
      {
        "id": "1",
        "titleCn": "为美好的世界献上祝福！3",
        "titleJp": "この素晴らしい世界に祝福を！３",
        "titleEn": "KonoSuba: God's Blessing on Th...",
        "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲ...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 11,
        "isCompleted": true,
        "studio": "Drive",
        "director": "安部祐二郎",
        "releaseDate": "2025-04-24T15:00:00Z",
        "season": "2025春",
        "viewCount": "29",
        "favoriteCount": "10",
        "createdAt": "2025-12-31T06:37:43Z",
        "updatedAt": "2026-05-15T15:05:58Z"
      }
    ],
    "total": "56",
    "page": 1,
    "pageSize": 2
  }
}
```

### 5. ListByStudio

**Request**: `{"studio": "Drive", "page": 1, "pageSize": 3}`

**业务说明**: studio 字段走 **LIKE %studio%** 模糊匹配, 可命中 'Drive' / 'A-1 Pictures + Drive' 等组合制作公司。 业务上 studio 字段经常有多家公司联合制作的复合名称。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "1",
        "titleCn": "为美好的世界献上祝福！3",
        "titleJp": "この素晴らしい世界に祝福を！３",
        "titleEn": "KonoSuba: God's Blessing on Th...",
        "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲ...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 11,
        "isCompleted": true,
        "studio": "Drive",
        "director": "安部祐二郎",
        "releaseDate": "2025-04-24T15:00:00Z",
        "season": "2025春",
        "viewCount": "29",
        "favoriteCount": "10",
        "createdAt": "2025-12-31T06:37:43Z",
        "updatedAt": "2026-05-15T15:05:58Z"
      }
    ],
    "total": "1",
    "page": 1,
    "pageSize": 3
  }
}
```

### 6. ListBySeason

**Request**: `{"season": "2024冬", "page": 1, "pageSize": 3}`

**业务说明**: season 字段**精确匹配** '2024冬' 字符串。 '冬'是日本动漫业界标准季度命名 (冬/春/夏/秋, 各 3 个月)。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "36",
        "titleCn": "机动战士高达 SEED FREEDOM",
        "titleJp": "機動戦士ガンダムSEED FREEDOM",
        "titleEn": "Mobile Suit Gundam SEED FREEDO...",
        "description": "C.E.（コズミック・イラ）――\r\n遺伝子を調整し、生まれな...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "Movie",
        "totalEpisodes": 1,
        "isCompleted": true,
        "studio": "Sunrise",
        "director": "福田己津央",
        "releaseDate": "2024-01-25T15:00:00Z",
        "season": "2024冬",
        "viewCount": "1",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:28Z"
      },
      {
        "id": "63",
        "titleCn": "北海道辣妹超可爱",
        "titleJp": "道産子ギャルはなまらめんこい",
        "titleEn": "Hokkaido Gals Are Super Adorab...",
        "description": "四季翼从东京转校至北海道北见市的高中，他在迷路的时候被身处严...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "SILVER LINK.×BLADE",
        "director": "湊未来",
        "releaseDate": "2024-01-07T15:00:00Z",
        "season": "2024冬",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:58Z"
      }
    ],
    "total": "2",
    "page": 1,
    "pageSize": 3
  }
}
```

### 7. ListByYear

**Request**: `{"year": "2024", "page": 1, "pageSize": 3}`

**业务说明**: season 字段**前缀匹配** ('2024%')。命中 2024 年全 4 个季度 (冬/春/夏/秋) 的所有 anime。 total=23 是 2024 年全年合计。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "43",
        "titleCn": "在地下城寻求邂逅是否搞错了什么第五季",
        "titleJp": "ダンジョンに出会いを求めるのは間違っているだろうかV 豊穣の...",
        "titleEn": "Is It Wrong to Try to Pick Up ...",
        "description": "女神祭——那是让迷宫都市欧拉丽笼罩在热闹非凡、庆祝丰收的祭典...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 13,
        "isCompleted": true,
        "studio": "J.C.Staff",
        "director": "橘秀樹",
        "releaseDate": "2024-10-03T15:00:00Z",
        "season": "2024秋",
        "viewCount": "5",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:35Z"
      },
      {
        "id": "44",
        "titleCn": "刀剑神域外传：Gun Gale Online II",
        "titleJp": "ソードアート・オンライン オルタナティブ ガンゲイル・オンラ...",
        "titleEn": "Sword Art Online Alternative: ...",
        "description": "故事舞台设定在充满弹药与烟硝味的VRMMO（虚拟实境大型多人...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "A-1 Pictures",
        "director": "迫井政行",
        "releaseDate": "2024-10-03T15:00:00Z",
        "season": "2024秋",
        "viewCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:36Z"
      },
      {
        "id": "2",
        "titleCn": "魔法科高校的劣等生 第3季",
        "titleJp": "魔法科高校の劣等生 第3シーズン",
        "titleEn": "The Irregular at Magic High Sc...",
        "description": "魔法。\r\nそれが現実の技術として確立されてから約一世紀が過ぎ...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 13,
        "isCompleted": true,
        "studio": "8bit",
        "director": "Jimmy Stone",
        "releaseDate": "2024-04-04T15:00:00Z",
        "season": "2024春",
        "viewCount": "18",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:35Z",
        "updatedAt": "2026-04-09T06:36:49Z"
      }
    ],
    "total": "6",
    "page": 1,
    "pageSize": 3
  }
}
```

### 8. SearchByKeyword

**Request**: `{"keyword": "魔法", "page": 1, "pageSize": 3}`

**业务说明**: 跨 title_cn / title_jp / title_en **三列 OR 模糊匹配**, 任一标题含关键词即命中。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "2",
        "titleCn": "魔法科高校的劣等生 第3季",
        "titleJp": "魔法科高校の劣等生 第3シーズン",
        "titleEn": "The Irregular at Magic High Sc...",
        "description": "魔法。\r\nそれが現実の技術として確立されてから約一世紀が過ぎ...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 13,
        "isCompleted": true,
        "studio": "8bit",
        "director": "Jimmy Stone",
        "releaseDate": "2024-04-04T15:00:00Z",
        "season": "2024春",
        "viewCount": "18",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:35Z",
        "updatedAt": "2026-04-09T06:36:49Z"
      },
      {
        "id": "62",
        "titleCn": "魔法科高校的劣等生 呼唤星星的少女",
        "titleJp": "魔法科高校の劣等生 星を呼ぶ少女",
        "titleEn": "The Irregular at Magic High Sc...",
        "description": "季节经过，马上到了第二年的春天——。劣等生哥哥和优等生妹妹。...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "Movie",
        "totalEpisodes": 1,
        "isCompleted": true,
        "studio": "8bit",
        "director": "吉田里纱子",
        "releaseDate": "2017-06-16T15:00:00Z",
        "season": "2017春",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:57Z"
      },
      {
        "id": "52",
        "titleCn": "魔法科高校的劣等生",
        "titleJp": "魔法科高校の劣等生",
        "titleEn": "The Irregular at Magic High Sc...",
        "description": "故事发生在二十一世纪末的日本。魔法，这不是一个传说，而是现代...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 26,
        "isCompleted": true,
        "studio": "Madhouse",
        "director": "小野学",
        "releaseDate": "2014-04-04T15:00:00Z",
        "season": "2014春",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:45Z"
      }
    ],
    "total": "3",
    "page": 1,
    "pageSize": 3
  }
}
```

### 9. ListByOrder

**Request**: `{"orderBy": "ORDER_FIELD_RATING", "page": 1, "pageSize": 3}`

**业务说明**: 按指定字段 DESC 排序。可选枚举: `ORDER_FIELD_FAVORITE_COUNT` (收藏榜) / `ORDER_FIELD_VIEW_COUNT` (观看榜) / `ORDER_FIELD_RELEASE_DATE` (最新发布) / `ORDER_FIELD_RATING` (评分榜)。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "120065",
        "titleCn": "物语系列 第二季",
        "titleJp": "〈物語〉シリーズ セカンドシーズン",
        "titleEn": "Monogatari Series Second Seaso...",
        "description": "<物語>シリーズ セカンドシーズン　2013年　開幕\r\n　　...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 26,
        "studio": "Shaft",
        "director": "板村智幸",
        "releaseDate": "2013-07-05T15:00:00Z",
        "season": "2013夏",
        "rating": 8.8,
        "createdAt": "2026-04-08T04:05:46Z",
        "updatedAt": "2026-04-09T06:50:33Z"
      },
      {
        "id": "120066",
        "titleCn": "虫师 续章",
        "titleJp": "蟲師 続章",
        "titleEn": "MUSHI-SHI The Next Passage",
        "description": "另一个世界，住着一群与常见动植物截然不同的生物。远古以来，人...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 20,
        "studio": "Artland",
        "director": "長濱博史",
        "releaseDate": "2014-04-03T15:00:00Z",
        "season": "2014春",
        "rating": 8.6,
        "createdAt": "2026-04-08T04:34:21Z",
        "updatedAt": "2026-04-09T06:50:33Z"
      },
      {
        "id": "180064",
        "titleCn": "间谍过家家 第三季",
        "titleJp": "SPY×FAMILY Season 3",
        "titleEn": "SPY×FAMILY Season 3",
        "description": "凄腕スパイの〈黄昏〉は、精神科医ロイド・フォージャーに扮し、...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 13,
        "studio": "WIT STUDIO × CloverWorks",
        "director": "原田孝宏",
        "releaseDate": "2025-10-03T15:00:00Z",
        "season": "2025秋",
        "rating": 8,
        "createdAt": "2026-04-09T17:24:47Z",
        "updatedAt": "2026-04-09T17:24:47Z"
      }
    ],
    "total": "79",
    "page": 1,
    "pageSize": 3
  }
}
```

### 10. ListByTags

**Request**: `{"tagIds": [1, 3], "page": 1, "pageSize": 3}`

**业务说明**: **AND 语义**: 必须**同时**拥有 tag_id=1 和 tag_id=3 的 anime 才命中 (不是 OR 任一)。 子查询 `GROUP BY anime_id HAVING COUNT(DISTINCT tag_id) = ?` 实现 AND 约束。 tagIds 传空数组 = 降级为 ListAll。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "1",
        "titleCn": "为美好的世界献上祝福！3",
        "titleJp": "この素晴らしい世界に祝福を！３",
        "titleEn": "KonoSuba: God's Blessing on Th...",
        "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲ...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 11,
        "isCompleted": true,
        "studio": "Drive",
        "director": "安部祐二郎",
        "releaseDate": "2025-04-24T15:00:00Z",
        "season": "2025春",
        "viewCount": "29",
        "favoriteCount": "10",
        "createdAt": "2025-12-31T06:37:43Z",
        "updatedAt": "2026-05-15T15:05:58Z"
      },
      {
        "id": "43",
        "titleCn": "在地下城寻求邂逅是否搞错了什么第五季",
        "titleJp": "ダンジョンに出会いを求めるのは間違っているだろうかV 豊穣の...",
        "titleEn": "Is It Wrong to Try to Pick Up ...",
        "description": "女神祭——那是让迷宫都市欧拉丽笼罩在热闹非凡、庆祝丰收的祭典...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 13,
        "isCompleted": true,
        "studio": "J.C.Staff",
        "director": "橘秀樹",
        "releaseDate": "2024-10-03T15:00:00Z",
        "season": "2024秋",
        "viewCount": "5",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:35Z"
      },
      {
        "id": "2",
        "titleCn": "魔法科高校的劣等生 第3季",
        "titleJp": "魔法科高校の劣等生 第3シーズン",
        "titleEn": "The Irregular at Magic High Sc...",
        "description": "魔法。\r\nそれが現実の技術として確立されてから約一世紀が過ぎ...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "TV",
        "totalEpisodes": 13,
        "isCompleted": true,
        "studio": "8bit",
        "director": "Jimmy Stone",
        "releaseDate": "2024-04-04T15:00:00Z",
        "season": "2024春",
        "viewCount": "18",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:35Z",
        "updatedAt": "2026-04-09T06:36:49Z"
      }
    ],
    "total": "23",
    "page": 1,
    "pageSize": 3
  }
}
```

### 11. ListByFilter

**Request**: `{"season": "2024冬", "tagIds": [1], "page": 1, "pageSize": 3}`

**业务说明**: season + tagIds **组合 AND** 筛选。4 种边界: 任一空则降级为对应单条件查询, 都空降级 ListAll。 本例 2024冬 + tag_id=1 命中 1 部作品。

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "36",
        "titleCn": "机动战士高达 SEED FREEDOM",
        "titleJp": "機動戦士ガンダムSEED FREEDOM",
        "titleEn": "Mobile Suit Gundam SEED FREEDO...",
        "description": "C.E.（コズミック・イラ）――\r\n遺伝子を調整し、生まれな...",
        "coverUrl": "https://s3-static.bukahou.com/...",
        "animeType": "Movie",
        "totalEpisodes": 1,
        "isCompleted": true,
        "studio": "Sunrise",
        "director": "福田己津央",
        "releaseDate": "2024-01-25T15:00:00Z",
        "season": "2024冬",
        "viewCount": "1",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:28Z"
      }
    ],
    "total": "1",
    "page": 1,
    "pageSize": 3
  }
}
```

### 12. ListEpisodes

**Request**: `{"animeId": 1}`

**业务说明**: **返回 anime 的所有集**, 按 episode_num 升序。每集 URL 已拼好完整 m3u8 地址, 前端可直接 hls.js 播放。 内部实现先查 anime 拿 MediaFolder, 才能为每集拼 URL。

**Response**:
```json
{
  "episodes": [
    {
      "episode": {
        "id": "1",
        "animeId": "1",
        "episodeNum": 1,
        "title": "この明るい未来に祝杯を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/ani..."
    },
    {
      "episode": {
        "id": "2",
        "animeId": "1",
        "episodeNum": 2,
        "title": "この笑わない少女に微笑みを！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/ani..."
    },
    {
      "episode": {
        "id": "3",
        "animeId": "1",
        "episodeNum": 3,
        "title": "この賢しい少女に再教育を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/ani..."
    },
    "...省略 8 项"
  ]
}
```

### 13. GetEpisodeByNum

**Request**: `{"animeId": 1, "episodeNum": 1}`

**业务说明**: 取指定集详情。**注意嵌套结构**: `episode.episode.title` 是集标题, `episode.url` 是播放 URL (`EpisodeView` 包了一层)。

**Response**:
```json
{
  "episode": {
    "episode": {
      "id": "1",
      "animeId": "1",
      "episodeNum": 1,
      "title": "この明るい未来に祝杯を！",
      "createdAt": "2025-12-31T06:37:43Z"
    },
    "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season0..."
  }
}
```

### 14. GetTagIDs

**Request**: `{"animeId": 1}`

**业务说明**: **仅返回 tag_id 列表**, 不含 tag 名称。前端要展示 tag 名得调 tag 服务的 ListByIDs。 设计意图: anime 包不持有 tag 详情, 跨子包通过 ID 解耦。

**Response**:
```json
{
  "tagIds": [
    "1",
    "3",
    "5",
    "6",
    "12",
    "14",
    "20",
    "28",
    "32"
  ]
}
```

### 15-17. 统计变更 (IncrementViewCount / IncrementFavoriteCount / DecrementFavoriteCount)

**Request**: `{"id": 1}` (3 个 RPC 形式相同)

**业务说明**: 写操作 RPC, 走 SQL 原子表达式 (`UPDATE ... SET col = col +/- 1 WHERE id = ?`) 避免并发竞争。
DecrementFavoriteCount 用 `GREATEST(col - 1, 0)` 保底 0 (业务约束: 收藏数不能为负)。

**Response**: 统一为**空对象** `{}`, HTTP 200 表示成功。业务结果体现在 DB 字段变化, 调 `GetByID` 查 viewCount/favoriteCount 字段验证。

```json
{}
```

### 错误响应示例 — GetByID(id=999)

**Request**: `{"id":999}` (不存在)

**业务说明**: Connect-RPC 标准错误格式 = HTTP status + JSON body 包 `code` + `message`。`code` 字段是跨协议稳定的字符串 (gRPC native 也是 `not_found`), 客户端匹配 `code` 比匹配 HTTP status 更可靠 (HTTP/JSON 出口时 status 是 404, gRPC 出口时是 gRPC code 5)。

**HTTP Status**: 404 Not Found

**Response**:
```json
{
  "code": "not_found",
  "message": "anime not found"
}
```
