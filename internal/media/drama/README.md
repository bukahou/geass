# drama — 电视剧资源服务

`media.drama.v1.DramaService` 的 Go 实现包。提供电视剧元数据的查询与统计能力。**只读**为主 (数据由 `process-drama.sh` 转码脚本写入)。

## 资源特性

- **国际电视剧**: drama_type = `TV` / `Web` / `Movie`, country = `CN` / `JP` / `KR` / `US` 等
- **多集型** (HLS 路径 `<folder>/<NN>/index.m3u8`, 跟 anime 一致, 即使 total_episodes=1 也按 NN 子目录)
- **主表**: `geass_v2.drama` (16 字段)
- **关联表**: `geass_v2.drama_tags` (drama × tag 多对多)
- **共享表**: `geass_v2.tags` (跨 anime/drama/av/uraanime 共用)
- **无子表**: drama 不像 anime 有 `anime_episodes` 子表, 集数 URL 按 `total_episodes` **动态生成**

## 跟 anime 的核心差异 (速查)

| 维度 | anime | drama |
|---|---|---|
| 标题 | title_cn + title_jp + title_en (3 语) | title_cn + title_original (2 语) |
| 类型 | anime_type (`TV/Movie/OVA/ONA/Special`) | drama_type (`TV/Web/Movie`) |
| 国家 | ❌ 无 | ✅ country (`CN/JP/KR/US/UK/TW/HK`) |
| 制作 | studio + director | ❌ 无 |
| 季度 | season (`2024冬`) | ❌ 无 (用 release_date 年份替代) |
| 评分 | rating (0.0-10.0) | ❌ 无 |
| 子表 | `anime_episodes` (含集标题) | ❌ 无 (动态生成 URL) |
| Episode 视图 | `EpisodeView` (含 Episode 子结构 + URL) | `EpisodeURL` (只 episode_num + URL) |
| 统计字段类型 | bigint | int |
| 排序枚举 | 4 (含 RATING) | 3 (无 RATING) |
| RPC 数量 | 18 | **16** (-Studio -Season +Country) |

## 三层架构

```
api.go        ← gRPC handler (实现 dramav1connect.DramaServiceHandler)
service.go    ← 业务层 (URL 拼接 / 分页计算 / DramaDetail 拼装)
repository.go ← 数据访问 (GORM, 跟 anime 比少 episode 查询)
model.go      ← GORM struct (Drama + OrderField, 无 Episode struct)
mapper.go     ← model ↔ proto message 转换
schema.sql    ← DDL 参考 (开发对照, 不执行)
```

依赖外部:

- `internal/media/shared.URLBuilder` — CDN URL 拼接 (复用 `BuildMultiEpisodeURL`)
- `gen/media/drama/v1/` — buf 生成的 proto 代码

## 调用约定

| 协议 | 格式 |
|---|---|
| **URL** | `POST /media.drama.v1.DramaService/<RPC>` |
| **Content-Type** | `application/json` / `application/grpc` / `application/connect+json` |
| **本地地址** | `http://localhost:9002` (跟 anime 共用 media 服务端口) |
| **集群地址** | `http://media.geass-v2.svc.cluster.local:9002` |

JSON 字段名是 **lowerCamelCase** (proto `snake_case` 自动转换)。

---

## API 清单 (16 RPCs)

### 单条查询 (2)

| RPC | Request | Response | 说明 |
|---|---|---|---|
| `GetByID` | `id: int64` | `detail: DramaDetail` | **按 ID 取详情** (含 episode_urls + tag_ids)。找不到返回 HTTP 404 |
| `ListByIDs` | `ids: int64[]` | `items: Drama[]` | **批量取主体** (不含 episodes/tags)。gateway/history/favorite 拼装列表项用 |

### 分页列表 (4)

所有 Response 统一为 `{page: Page}`。**默认排序 `release_date DESC`**。

| RPC | Request 额外字段 | 说明 |
|---|---|---|
| `ListAll` | — | 全量分页 |
| `ListByType` | `dramaType: string` | 精确匹配 (`"TV"` / `"Web"` / `"Movie"`) |
| `ListByCountry` | `country: string` | 精确匹配 (`"CN"` / `"JP"` / `"KR"` / `"US"` 等), drama 独有 |
| `ListByYear` | `year: string` | 按 `release_date` 年份 (drama 用 `YEAR(release_date)`, anime 用 `season LIKE`) |

所有列表 RPC 都有 `page: int32` + `pageSize: int32`。

### 搜索 & 排序 (2)

| RPC | Request | 说明 |
|---|---|---|
| `SearchByKeyword` | `keyword, page, pageSize` | OR 跨 `title_cn` / `title_original` **两列**模糊 (anime 是三列) |
| `ListByOrder` | `orderBy: OrderField, page, pageSize` | 按指定字段 DESC (无 RATING) |

### 标签筛选 (2)

| RPC | Request | 说明 |
|---|---|---|
| `ListByTags` | `tagIds: int64[], page, pageSize` | **AND 语义**: 必须同时拥有所有指定 tag。空数组 = ListAll |
| `ListByFilter` | `country, tagIds[], page, pageSize` | **country + tagIds** 组合 (anime 是 season + tagIds) |

### 集数 URL (2) ⭐ 跟 anime 模式不同

drama 无 `drama_episodes` 子表, 集数 URL 按 `total_episodes` **动态生成**。

| RPC | Request | Response | 说明 |
|---|---|---|---|
| `ListEpisodeURLs` | `dramaId: int64` | `episodes: EpisodeURL[]` | 按 total_episodes **动态生成**所有集 URL |
| `GetEpisodeURL` | `dramaId, episodeNum: int32` | `episode: EpisodeURL` | 指定集 URL (单条) |

### 标签 ID (1)

| RPC | Request | Response | 说明 |
|---|---|---|---|
| `GetTagIDs` | `dramaId: int64` | `tagIds: int64[]` | 仅 tag ID, 详情调 tag 服务 |

### 统计变更 (3)

所有 Response 为空 `{}`。

| RPC | Request | 说明 |
|---|---|---|
| `IncrementViewCount` | `id: int64` | 播放时 +1 view_count |
| `IncrementFavoriteCount` | `id: int64` | 收藏时 +1 favorite_count |
| `DecrementFavoriteCount` | `id: int64` | 取消收藏 -1, 保底 0 (`GREATEST(... - 1, 0)`) |

---

## 实体 Message

### Drama (对外 14 字段, GORM model 16 列)

> 注: `mediaFolder` + `mediaFormat` 是后端 URL 拼接的实现细节, 不暴露给外部 (proto reserved 6, 7)。前端要播放地址走 `episode_urls`。

| 字段 (JSON 名) | 类型 | 业务含义 |
|---|---|---|
| `id` | int64 | 主键 |
| `titleCn` | string | 中文名 (必填) |
| `titleOriginal` | string | 原名 (跨语言, 可空) |
| `description` | string | 简介 |
| `coverUrl` | string | **enriched 完整 URL** (含 CDN 域名) |
| `dramaType` | string | `"TV"` / `"Web"` / `"Movie"` |
| `country` | string | `"CN"` / `"JP"` / `"KR"` / `"US"` / `"UK"` / `"TW"` / `"HK"` / 等 |
| `totalEpisodes` | int32 | 总集数 |
| `isCompleted` | bool | 是否完结 (drama 默认完结) |
| `releaseDate` | Timestamp | 首播日期 |
| `viewCount` / `favoriteCount` | int64 | 统计字段 (DB 里 INT, proto 提升为 int64 兼容性更好) |
| `createdAt` / `updatedAt` | Timestamp | 时间戳 |

### EpisodeURL (drama 专用, 2 字段)

跟 anime.EpisodeView 区别: drama 无集标题, 只有集数 + URL。

```json
{
  "episodeNum": 1,
  "url": "https://s3-static.bukahou.com/videos/drama_hls/<folder>/season01/01/index.m3u8"
}
```

### DramaDetail

```json
{
  "drama": Drama,
  "episodes": [EpisodeURL, EpisodeURL, ...],
  "tagIds": [int64, ...]
}
```

### Page

```json
{
  "items": [Drama, ...],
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

JSON 调用时用字符串: `{"orderBy": "ORDER_FIELD_FAVORITE_COUNT"}`。

> 注: drama 无 RATING 字段, 所以**不像 anime 有 ORDER_FIELD_RATING**。

---

## 调用样例 (curl)

```bash
# 1. 按 ID 取详情 (返回 DramaDetail, 含 episode_urls + tagIds)
curl -X POST http://localhost:9002/media.drama.v1.DramaService/GetByID \
  -H 'Content-Type: application/json' -d '{"id":1}'

# 2. 批量取主体 (轻量, 列表场景用)
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListByIDs \
  -H 'Content-Type: application/json' -d '{"ids":[1,2,3]}'

# 3. 分页列表
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListAll \
  -H 'Content-Type: application/json' -d '{"page":1,"pageSize":20}'

# 4. 按类型筛选 (TV / Web / Movie)
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListByType \
  -H 'Content-Type: application/json' -d '{"dramaType":"TV","page":1,"pageSize":20}'

# 5. 按国家筛选 (drama 独有)
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListByCountry \
  -H 'Content-Type: application/json' -d '{"country":"CN","page":1,"pageSize":20}'

# 6. 按年份筛选
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListByYear \
  -H 'Content-Type: application/json' -d '{"year":"2024","page":1,"pageSize":20}'

# 7. 关键词搜索 (跨 title_cn / title_original)
curl -X POST http://localhost:9002/media.drama.v1.DramaService/SearchByKeyword \
  -H 'Content-Type: application/json' -d '{"keyword":"庆余年","page":1,"pageSize":20}'

# 8. 排序 (无 RATING)
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListByOrder \
  -H 'Content-Type: application/json' \
  -d '{"orderBy":"ORDER_FIELD_VIEW_COUNT","page":1,"pageSize":10}'

# 9. 多 tag AND 筛选
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListByTags \
  -H 'Content-Type: application/json' -d '{"tagIds":[1,3],"page":1,"pageSize":20}'

# 10. 国家 + 标签组合筛选
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListByFilter \
  -H 'Content-Type: application/json' \
  -d '{"country":"JP","tagIds":[5,8],"page":1,"pageSize":20}'

# 11. 列出所有集 URL (按 total_episodes 动态生成)
curl -X POST http://localhost:9002/media.drama.v1.DramaService/ListEpisodeURLs \
  -H 'Content-Type: application/json' -d '{"dramaId":1}'

# 12. 指定集 URL
curl -X POST http://localhost:9002/media.drama.v1.DramaService/GetEpisodeURL \
  -H 'Content-Type: application/json' -d '{"dramaId":1,"episodeNum":5}'

# 13. 增加观看数
curl -X POST http://localhost:9002/media.drama.v1.DramaService/IncrementViewCount \
  -H 'Content-Type: application/json' -d '{"id":1}'
```

---

## 错误响应

Connect-RPC 标准格式 (HTTP status + JSON body):

| 场景 | HTTP | Connect Code | Body |
|---|---|---|---|
| 找不到记录 | 404 | `not_found` | `{"code":"not_found","message":"drama 未找到"}` |
| DB / 其他错误 | 500 | `internal` | `{"code":"internal","message":"<原始错误信息>"}` |

下游服务调用方建议匹配 `code` 而非 HTTP status (跨协议时 HTTP status 可能不一致)。

---

## 内部设计要点

### URL 拼接 (跟 anime 一致, 多集型)

- `coverUrl`: 已是 `http(s)://` 保留原样; 否则前缀 CDN base URL (用 `URLBuilder.BuildCoverURL`)
- `episode URL`: drama 是"每集一个文件夹"型, 用 `shared.URLBuilder.BuildMultiEpisodeURL` (**跟 anime 同方法**)
- 输出规则:
  - hls: `<cdn>/<folder>/<NN>/index.m3u8`
  - mkv: `<cdn>/<folder>/<NN>.mkv`
  - 默认 mp4: `<cdn>/<folder>/<NN>.mp4`

→ drama 跟 anime 用**同一个 BuildMultiEpisodeURL**, 不需要单独抽象。

### Episode URL **动态生成** (跟 anime 不同)

anime 有 `anime_episodes` 子表, 每集有独立标题, 走表查询。drama **无子表**, 集数 URL 按 `total_episodes` 数值在 service 层循环生成:

```go
// drama/service.go (示例, 待实现)
func (s *service) ListEpisodeURLs(ctx context.Context, dramaID int64) ([]*EpisodeURL, error) {
    d, _ := s.repo.GetByID(ctx, dramaID)
    if d == nil { return nil, nil }

    urls := make([]*EpisodeURL, d.TotalEpisodes)
    for i := int32(1); i <= d.TotalEpisodes; i++ {
        urls[i-1] = &EpisodeURL{
            EpisodeNum: i,
            URL:        s.urlBuilder.BuildMultiEpisodeURL(d.MediaFolder, d.MediaFormat, i),
        }
    }
    return urls, nil
}
```

→ **零 DB 调用**, 纯 CPU 计算, 性能比 anime 的 episode 查表更优。

### 错误处理 (跟 anime 一致)

- Repository: 找不到返回 `(nil, nil)` 不算错误 (Go 习惯)
- Service: 透传 repo 行为, `nil` 让 api 层映射 NotFound
- API: 找不到 → `connect.CodeNotFound`; 其他 → `connect.CodeInternal`

### 多 tag AND 语义实现 (跟 anime 一致)

子查询: `SELECT drama_id FROM drama_tags WHERE tag_id IN (?) GROUP BY drama_id HAVING COUNT(DISTINCT tag_id) = ?`。

### 统计字段并发安全 (跟 anime 一致)

```sql
UPDATE drama SET view_count = view_count + 1 WHERE id = ?
UPDATE drama SET favorite_count = GREATEST(favorite_count - 1, 0) WHERE id = ?
```

### 默认值 (跟 anime 一致)

- `page < 1` → 修正为 1
- `pageSize < 1` → 修正为 20

---

## 相关文件

| 文件 | 状态 | 内容 |
|---|---|---|
| [schema.sql](schema.sql) | ✅ | DDL + 跟 anime 差异说明 |
| [model.go](model.go) | ⏳ 待写 | GORM struct (Drama, OrderField), 无 Episode |
| [repository.go](repository.go) | ⏳ 待写 | 13 个查询方法 (anime 17 个减 episode/studio/season 相关) |
| [service.go](service.go) | ⏳ 待写 | 16 个业务方法 (含动态生成 episode URL) |
| [mapper.go](mapper.go) | ⏳ 待写 | model ↔ proto 转换 |
| [api.go](api.go) | ⏳ 待写 | 16 个 gRPC handler |
| [register.go](register.go) | ⏳ 待写 | Drama 装配 + 注册 |
| [../../../api/proto/media/drama/v1/drama.proto](../../../api/proto/media/drama/v1/drama.proto) | ✅ | proto 契约源头 |

## 下游消费者

| 消费者 | 用途 |
|---|---|
| `gateway` | 透传给前端 Web (HTTP/JSON) |
| `history` | `ListByIDs` 拼装观看历史详情 |
| `favorite` | `ListByIDs` 拼装收藏详情 |

---

## 实际返回数据样例

⏳ **待实现 service / api 层后, 启动 server 跑真实 curl 填充** (参照 anime/README.md 第 9 节做法)。

完成后此节将含 16 个 RPC 的真实响应 + 中文业务说明, 跟 anime/README.md 同密度。
