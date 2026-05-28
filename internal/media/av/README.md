# av — 成人向影片资源服务

`media.av.v1.AVService` 的 Go 实现包。

## 资源特性

- **单集型** (HLS 路径 `<folder>/index.m3u8`, 无 NN 子目录)
- **业务唯一键 = code (番号)**, UNIQUE 索引, 高频查询入口
- 主表 `av` (14 字段) + 关联表 `av_tags` + 共享 `tags` 表
- 转码脚本: `process-video.sh` (用 `encode_single`)

## 跟其他资源差异

| 维度 | anime | drama | **av** | uraanime |
|---|---|---|---|---|
| 类型 | 多集 | 多集 | **单集** | 单集 |
| URL 方法 | Multi | Multi | **Single** | Single |
| 业务唯一键 | id | id | **code (番号)** | id |
| 独有字段 | studio/director/season/rating | country | **code/actress/maker/duration** | series/episodes |

## 三层架构

```
api.go        ← 15 个 gRPC handler
service.go    ← 业务层 (BuildSingleEpisodeURL)
repository.go ← 11 个查询方法 (含 GetByCode)
model.go      ← AV struct + OrderField
mapper.go     ← model ↔ proto
schema.sql    ← DDL 参考
```

## API 清单 (15 RPCs)

### 单条查询 (3)

| RPC | 说明 |
|---|---|
| `GetByID(id)` → AVDetail | 详情 (含 url + tag_ids) |
| `GetByCode(code)` → AVDetail ⭐ | **av 独有, 按番号查询** |
| `ListByIDs(ids[])` → AV[] | 批量取主体 |

### 分页列表 (4)

| RPC | 说明 |
|---|---|
| `ListAll` | 全量分页 |
| `ListByActress(actress)` ⭐ | LIKE 模糊 (av 独有) |
| `ListByMaker(maker)` ⭐ | LIKE 模糊 (av 独有) |
| `ListByYear(year)` | YEAR(release_date) |

### 搜索 / 排序 (2)

| RPC | 说明 |
|---|---|
| `SearchByKeyword(keyword)` | 跨 code / title / actress **三列** OR 模糊 |
| `ListByOrder(orderBy)` | 3 枚举 (无 RATING) |

### 标签筛选 (1)

| RPC | 说明 |
|---|---|
| `ListByTags(tagIds[])` | AND 语义 |

### URL / Tag / 统计 (5)

| RPC | 说明 |
|---|---|
| `GetURL(id)` → string | 单集 URL (单字段, 非数组) |
| `GetTagIDs(avId)` | tag ID 列表 |
| `IncrementViewCount/FavoriteCount/DecrementFavoriteCount` | 统计变更 |

## 实体 Message

### AV (对外 12 字段, GORM model 14 列)

`mediaFolder` + `mediaFormat` reserved (proto 9, 10)。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | int64 | 主键 |
| `code` | string | **番号** (SSIS-936) |
| `title` | string | 作品名 |
| `actress` | string | 出演者 (逗号分隔) |
| `maker` | string | 制造商 |
| `releaseDate` | Timestamp | 発売日 |
| `duration` | int32 | 时长 (分钟) |
| `coverUrl` | string | enriched CDN URL |
| `viewCount/favoriteCount` | int64 | 统计 |
| `createdAt/updatedAt` | Timestamp | 时间戳 |

### AVDetail

```json
{
  "av": AV,
  "url": "https://s3-static.bukahou.com/videos/video_hls/X/season01/index.m3u8",
  "tagIds": [int64]
}
```

**关键**: `url` 是**单字段 string**, 不是数组 (单集型)。

## 调用样例

```bash
# 按番号查 (高频)
curl -X POST http://localhost:9002/media.av.v1.AVService/GetByCode \
  -H 'Content-Type: application/json' -d '{"code":"SSIS-936"}'

# 按演员
curl -X POST http://localhost:9002/media.av.v1.AVService/ListByActress \
  -H 'Content-Type: application/json' -d '{"actress":"山手","page":1,"pageSize":10}'

# 搜索 (跨 3 列)
curl -X POST http://localhost:9002/media.av.v1.AVService/SearchByKeyword \
  -H 'Content-Type: application/json' -d '{"keyword":"SSIS","page":1,"pageSize":10}'
```
