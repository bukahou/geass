# favorite 服务 API

> **端口**: `9004`
> **业务**: 用户收藏关系
> **RPC 数**: **6**
> **协议**: Connect-RPC = **HTTP POST + JSON** (Postman / curl 直接测试)

## 通用约定

```
Method: POST  (所有 RPC)
Content-Type: application/json
路径格式: /<package>.<service>/<method>
```

## ⚠️ Header 必填

**所有 6 个 RPC 都需要 user_id**:

| 调用方式 | 额外 Header |
|---|---|
| **直接调下游** (9004) | `x-user-id: <int64>` ⚠️ 必填 |
| **经 gateway** (8080) | `Authorization: Bearer <accessToken>` (gateway 自动注入) |

## mediaType 白名单

| 取值 | 说明 |
|---|---|
| `anime` | 动漫 |
| `av` | AV |
| `ura_anime` | 里番 (注意带下划线) |
| `drama` | 电视剧 |

不在白名单 → `400 invalid_argument`。**业务约定**: 收藏不含音乐 (album)。

---

# 1. FavoriteService — 6 RPC

> Base URL: `http://localhost:9004/favorite.v1.FavoriteService/`

## 1.1 List — 分页收藏列表 (含 enrich mediaInfo)

**URL**: `POST http://localhost:9004/favorite.v1.FavoriteService/List`

**Header**: `x-user-id: <int>`

**说明**: 分页拿当前用户收藏列表, 按 `created_at DESC`。**自动 enrich**: favorite 服务并发调 media 4 个 subservice 拼装 `mediaInfo` (title/coverUrl)。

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
| `mediaType` | 否 | 留空 = 全部类型 |
| `page` | 否 | 默认 1 |
| `pageSize` | 否 | 默认 20 |

**Response 200**:
```json
{
  "page": {
    "items": [
      {
        "id": "300115",
        "userId": "1",
        "mediaType": "anime",
        "mediaId": "1",
        "createdAt": "2026-05-18T13:00:00Z",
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

## 1.2 Add — 添加收藏

**URL**: `POST http://localhost:9004/favorite.v1.FavoriteService/Add`

**Header**: `x-user-id: <int>`

**说明**: 添加收藏。service 先 isFavorited 查重, DB UNIQUE 兜底防重。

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
  "status": {
    "status": "added",
    "isFavorited": true
  }
}
```

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| 重复添加 | 409 | `already_exists` |
| mediaType 不在白名单 | 400 | `invalid_argument` |

---

## 1.3 Remove — 移除收藏

**URL**: `POST http://localhost:9004/favorite.v1.FavoriteService/Remove`

**Header**: `x-user-id: <int>`

**说明**: 取消收藏 (DELETE)。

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
  "status": {
    "status": "removed",
    "isFavorited": false
  }
}
```

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| 未收藏 (找不到) | 404 | `not_found` |
| mediaType 不在白名单 | 400 | `invalid_argument` |

---

## 1.4 Toggle — 切换收藏状态 ⭐ (心形按钮高频)

**URL**: `POST http://localhost:9004/favorite.v1.FavoriteService/Toggle`

**Header**: `x-user-id: <int>`

**说明**: 一次 RPC 决定方向, 无需前端先 Check。已存在 → DELETE, 不存在 → INSERT。

**Request**:
```json
{
  "mediaType": "anime",
  "mediaId": 1
}
```

**Response 200** (已收藏 → 取消):
```json
{
  "status": {
    "status": "removed",
    "isFavorited": false
  }
}
```

**Response 200** (未收藏 → 添加):
```json
{
  "status": {
    "status": "added",
    "isFavorited": true
  }
}
```

---

## 1.5 Check — 单条检查

**URL**: `POST http://localhost:9004/favorite.v1.FavoriteService/Check`

**Header**: `x-user-id: <int>`

**说明**: 查询某 media 是否已收藏。仅返 `isFavorited`, 不返 `status` (字符串字段)。

**Request**:
```json
{
  "mediaType": "anime",
  "mediaId": 1
}
```

**Response 200** (已收藏):
```json
{
  "status": {
    "isFavorited": true
  }
}
```

**Response 200** (未收藏):
```json
{
  "status": {}
}
```

> 注: 未收藏时 `isFavorited: false` 因为 proto3 omitempty 不返字段, 客户端按 falsy 处理即可。

---

## 1.6 BatchCheck — 批量检查 ⭐ (列表卡片心形 N+1 优化)

**URL**: `POST http://localhost:9004/favorite.v1.FavoriteService/BatchCheck`

**Header**: `x-user-id: <int>`

**说明**: 列表页一次拉 N 个卡片的"是否收藏" 状态, 避免 N+1。返**已收藏的 ID 子集**, 客户端 diff 后渲染心形高亮。

**Request**:
```json
{
  "mediaType": "anime",
  "mediaIds": [1, 2, 3, 5, 99]
}
```

**Response 200**:
```json
{
  "favoritedIds": ["1", "2"]
}
```

> 输入 5 个 ID, 返回已收藏的 2 个。客户端: `id in favoritedIds ? "💖" : "🤍"`。

---

## 完整使用流程

```bash
USER=1
hdr='Content-Type: application/json'

# 1. 进 anime 列表页, 批量检查心形状态
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/BatchCheck \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"mediaType":"anime","mediaIds":[1,2,3,5,99]}'

# 2. 点心形按钮 (Toggle)
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/Toggle \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"mediaType":"anime","mediaId":1}'

# 3. 单条检查 (浏览详情页时)
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/Check \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"mediaType":"anime","mediaId":1}'

# 4. 进入"我的收藏" 页 (含 mediaInfo)
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/List \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"page":1,"pageSize":20}'

# 5. 明确取消收藏 (不用 Toggle)
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/Remove \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"mediaType":"anime","mediaId":1}'

# 6. 明确添加收藏 (不用 Toggle)
curl -X POST http://localhost:9004/favorite.v1.FavoriteService/Add \
  -H "$hdr" -H "x-user-id: $USER" \
  -d '{"mediaType":"anime","mediaId":1}'
```

## 经 gateway 测试

```bash
# 把 9004 替换为 8080, x-user-id 改为 Bearer
curl -X POST http://localhost:8080/favorite.v1.FavoriteService/Toggle \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <accessToken>" \
  -d '{"mediaType":"anime","mediaId":1}'
```

详见 [gateway.md](./gateway.md)。

## Postman 配置

| Variable | Value |
|---|---|
| `favoriteBase` | `http://localhost:9004` (直接调) 或 `http://localhost:8080` (经 gateway) |
| `userId` | `1` |

Headers (直接调下游):
```
Content-Type: application/json
x-user-id: {{userId}}
```

## DB 约束

| 层 | 约束 |
|---|---|
| DB | `UNIQUE KEY (user_id, media_type, media_id)` 兜底防重复 |
| Service | `Add` 时先查重再 insert (业务层 + DB 双保险) |
| 业务 | 不含 album (跟 history 一致) |

## 跨服务依赖

```
前端 → gateway(8080) ──→ favorite(9004)
                                │
                                ├──→ media.* ListByIDs (并发 enrich mediaInfo)
                                └──→ DB favorites 表
```

**不调** user / auth 服务 (user_id 来自 metadata)。

> ⚠️ 直接调 9004 时, `media:9002` 必须运行, 否则 enrich 失败但请求仍返回 (mediaInfo 为 null)。

## 未来可加的"扩展" RPC

- `ListByDate(period)` — "本周收藏" 时段筛选
- `Count` — 用户总收藏数 (给 user.GetStats 用)
- `MoveToCollection` — 收藏夹分组
- `GetMostFavorited` — 全站收藏榜单
