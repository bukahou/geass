# uraanime — 里番 (lifan) 资源服务

`media.uraanime.v1.UraAnimeService` 的 Go 实现包。Go 包名 `uraanime` (无下划线习惯), DB 表名 `ura_anime`。

## 资源特性

- **单集型** (HLS 路径 `<folder>/index.m3u8`, 跟 av 同模式)
- 主表 `ura_anime` (14 字段) + 关联表 `ura_anime_tags` + 共享 `tags` 表
- 转码脚本: `process-lifan.sh` (用 `encode_single`)
- 业务名: lifan (脚本/目录), uraanime (Go 包), ura_anime (DB 表)

## 跟 av 的差异

| 维度 | av | **uraanime** |
|---|---|---|
| 业务唯一键 | code (番号) | 无 (只 id) |
| 独有字段 | actress / maker / duration | **series / studio / episodes** |
| 搜索 | 跨 code/title/actress 三列 | **仅 title_jp 单列** |
| RPC 数 | 15 | **13** (无 GetByCode/ListByActress/ListByMaker, 加 ListBySeries/ListByStudio) |

## 三层架构

```
api.go        ← 13 个 gRPC handler
service.go    ← 业务层 (BuildSingleEpisodeURL)
repository.go ← 10 个查询方法
model.go      ← UraAnime struct + OrderField
mapper.go     ← model ↔ proto
schema.sql    ← DDL 参考
```

## API 清单 (13 RPCs)

| 类别 | RPC | 说明 |
|---|---|---|
| 单条 | `GetByID(id)` → UraAnimeDetail | 含 url + tag_ids |
| 单条 | `ListByIDs(ids[])` | 批量取主体 |
| 分页 | `ListAll` | 全量 |
| 分页 | `ListBySeries(series)` ⭐ | LIKE 模糊 (lifan 独有, 同系列聚合) |
| 分页 | `ListByStudio(studio)` | LIKE 模糊 |
| 分页 | `ListByYear(year)` | YEAR(release_date) |
| 搜索 | `SearchByKeyword(keyword)` | 仅 title_jp 单列 |
| 排序 | `ListByOrder(orderBy)` | 3 枚举 |
| 标签 | `ListByTags(tagIds[])` | AND 语义 |
| URL | `GetURL(id)` → string | 单集 URL |
| Tag | `GetTagIDs(uraAnimeId)` | tag ID 列表 |
| 统计 | Increment/Decrement × 3 | |

## 调用样例

```bash
# 按系列查询
curl -X POST http://localhost:9002/media.uraanime.v1.UraAnimeService/ListBySeries \
  -H 'Content-Type: application/json' -d '{"series":"茜","page":1,"pageSize":10}'

# 详情 (含单 URL)
curl -X POST http://localhost:9002/media.uraanime.v1.UraAnimeService/GetByID \
  -H 'Content-Type: application/json' -d '{"id":2}'
```
