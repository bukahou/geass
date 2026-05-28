# favorite — 用户收藏服务

`favorite.v1.FavoriteService`. 用户对 media 资源的收藏关系管理。

## 跟 history 的关系

两个服务**几乎对称**, 但有几个核心差异:

| 维度 | favorite | history |
|---|---|---|
| 业务定位 | 收藏状态 (有/无) | 播放进度 (按 watch/total 算 percent) |
| DB UNIQUE 约束 | ✅ `(user_id, media_type, media_id)` | ❌ 无 |
| 进度字段 | ❌ | ✅ watch_duration / progress_percent / is_completed |
| Toggle 语义 | 切换收藏状态 (核心) | 不存在 |
| BatchCheck | ✅ 列表卡片心形批量查 | ❌ |
| 排序 | created_at DESC | played_at DESC |

## 6 RPC

| RPC | 入参 | 业务 |
|---|---|---|
| `List` | mediaType?, page, pageSize | 分页列表 (含 enrich mediaInfo) |
| `Add` | mediaType, mediaId | 添加 (已存在 → 409 CodeAlreadyExists) |
| `Remove` | mediaType, mediaId | 移除 (不存在 → 404 CodeNotFound) |
| `Toggle` | mediaType, mediaId | 切换 (已存在 → 删; 不存在 → 加) |
| `Check` | mediaType, mediaId | 单条检查 |
| `BatchCheck` | mediaType, mediaIds[] | 批量返已收藏的子集 |

## 跟 history 共享的设计

- user_id 走 metadata `x-user-id`
- mediaType 白名单 (anime / av / ura_anime / drama, 剔除 album / threed)
- Service-side enrich (并发调 4 个 media subservice)
- Layer 派目录布局

## 调用样例

```bash
# 添加收藏
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/Add \
  -H 'Content-Type: application/json' \
  -H 'x-user-id: 1' \
  -d '{"mediaType":"anime","mediaId":1}'

# 切换收藏
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/Toggle \
  -H 'Content-Type: application/json' \
  -H 'x-user-id: 1' \
  -d '{"mediaType":"anime","mediaId":1}'

# 批量检查 (前端列表卡片心形, N+1 优化)
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/BatchCheck \
  -H 'Content-Type: application/json' \
  -H 'x-user-id: 1' \
  -d '{"mediaType":"anime","mediaIds":[1,2,3,5,8]}'
```
