# av — 成人向影片资源服务

`media.av.v1.AVService` 的 Go 实现包。

## 资源特性

- **单集型** (HLS 路径 `<folder>/index.m3u8`, 无 NN 子目录)
- **业务唯一键 = code (番号)**, UNIQUE 索引, 高频查询入口
- 主表 `av` (**20 字段**; 2026-08-23 加 dmm_cid / title_en / label / series / director / stills_count) + 关联表 `av_tags` + 共享 `tags` 表 (av 词表 29 个)
- 转码脚本: `process-video.sh` (用 `encode_single`)

## 跟其他资源差异

| 维度 | anime | drama | **av** | uraanime |
|---|---|---|---|---|
| 类型 | 多集 | 多集 | **单集** | 单集 |
| URL 方法 | Multi | Multi | **Single** | Single |
| 业务唯一键 | id | id | **code (番号)** | id |
| 独有字段 | studio/director/season/rating | country | **code/dmm_cid/actress/maker/label/series/director/duration/stills_count** | series/episodes |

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

### AV (对外 16 字段, GORM model 20 列)

`mediaFolder` + `mediaFormat` reserved (proto 9, 10)。`dmm_cid` / `stills_count` 是内部实现细节 (图片 URL 构造参数), 不出契约。

**2026-08-23 DB 扩列后的对齐 (已完成)**:

| 层 | 改动 |
|---|---|
| `model.go` | 加 `DmmCID` / `TitleEN` / `Label` / `Series` / `Director` / `StillsCount` |
| `service.go` | `toDetail` 按 `StillsCount` 调 `stillURLs()` 拼 `<media_folder>stills/jp-{1..N}.jpg` → `StillURLs` (有单测钉死格式) |
| `shared/url.go` | 新增 `BuildFolderFileURL(folder, file)` (封面以外的附属资源通用) |
| `mapper.go` + `av.proto` | `AV` + title_en/label/series/director (15-18); `AVDetail` + `still_urls` (4) |
| `api/openapi/gateway.yaml` | `Av` + 4 字段; `AvDetail` + `stillUrls` (required, 无剧照为 `[]`) |
| 前端 | av 卡片切 `wide` 3:2; 详情弹窗封面作顶部 hero + 番号行 + 厂牌/系列/导演/出演 + 剧照画廊 |
| ~~`process-video.sh`~~ | ✅ 2026-08-23 已改 (用户侧脚本): 读 5 个扩展字段 (空→NULL) + cp `stills/` + `stills_count` + INSERT 15 列 + ffprobe 实测 duration |

剧照路径约定只存在于 **脚本 (写) 与 service.stillURLs (读)** 两处, 前端永远拿完整 URL。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | int64 | 主键 |
| `code` | string | **番号** (SSIS-936) |
| `title` | string | 作品名 |
| `actress` | string | 出演者 (逗号分隔) |
| `maker` | string | 制造商 |
| `releaseDate` | Timestamp | 発売日 |
| `duration` | int32 | 时长 (分钟) |
| `coverUrl` | string | enriched CDN URL (2026-08-23 起为 DMM 封套横版 800×538) |
| `titleEn` | string | 英文标题 (r18.dev), 可空 |
| `label` | string | レーベル (与 maker 两个维度), 可空 |
| `series` | string | シリーズ, 可空 |
| `director` | string | 監督, 可空 |
| `viewCount/favoriteCount` | int64 | 统计 |
| `createdAt/updatedAt` | Timestamp | 时间戳 |

### AVDetail

```json
{
  "av": AV,
  "url": "https://s3-static.bukahou.com/videos/video_hls/X/season01/index.m3u8",
  "tagIds": [int64],
  "stillUrls": ["https://s3-static.bukahou.com/videos/video_hls/X/season01/stills/jp-1.jpg", "..."]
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
