# favorite 服务设计决策记录

> 起草日期: 2026-05-18
> 状态: 已实施
> 端口: 9004

## 跟 Java 对齐 (6 endpoint → 6 RPC)

| Java endpoint | Go RPC | 备注 |
|---|---|---|
| POST `/favorites/v2/list` | `List` | + enrich mediaInfo |
| POST `/favorites/v2/add` | `Add` | 重复 → CodeAlreadyExists (Java 是 BizException 400) |
| POST `/favorites/v2/remove` | `Remove` | 不存在 → CodeNotFound (Java 是 BizException 400) |
| POST `/favorites/v2/toggle` | `Toggle` | |
| POST `/favorites/v2/check` | `Check` | |
| POST `/favorites/v2/batch-check` | `BatchCheck` | |

## 决策汇总

| 决策点 | 选择 | 理由 |
|---|---|---|
| media client 抽不抽 | 复制到 `internal/favorite/client/` | 第 2 次复制, 还在容忍范围, 等第 3 次再上提 |
| Add 重复错误码 | `CodeAlreadyExists` (HTTP 409) | gRPC 规范明确, 比 400 InvalidArgument 更准确 |
| Remove 找不到错误码 | `CodeNotFound` (HTTP 404) | 跟 history (砍掉前的) Delete 一致 |
| Remove 是否保留 | **保留** | 业务核心 (用户取消收藏是高频), 不同于 history.Delete 的边缘场景 |
| user_id 来源 | gRPC metadata `x-user-id` | 跟 history 一致 |
| mediaType 类型 | string + 白名单 | 跟 history 一致 |
| mediaType 白名单 | anime / av / ura_anime / drama | 剔除 album (业务约定) + threed (Java 历史值) |

## DB UNIQUE 兜底设计

DB 有 `UNIQUE KEY (user_id, media_type, media_id)`, Java 业务层先 `isFavorited` 查重再 insert (双保险)。

Go 沿用业务层查重模式 (`s.repo.GetByUserAndMedia → ErrAlreadyFavorited`), 当业务层判断失败 (例如并发 race), DB UNIQUE 兜底返回 MySQL Duplicate Entry 错误 (走 `internalErr` 路径 → HTTP 500)。

未来如要优化为"直接 insert + ON DUPLICATE KEY 解析", 可以改 Add 实现, 减少 1 次 SELECT。当前保留 Java 风格。

## 跟 history 共享的设计

- gateway middleware 注入 metadata, service trust 该值
- enrich 并发调 media (goroutine + WaitGroup, 失败降级 mediaInfo=nil)
- Layer 派目录 + 6 个文件 + client 子包

## 未做的扩展 (后续可加)

- `ListByDate(period)` — "本周收藏的" 时段筛选
- `Count` 单查询返用户总收藏数 (不分页, 给 user_stats 用)
- `MoveToCollection` — 收藏夹分组 (主流 Spotify Playlist / Apple Music Library)
- `GetMostFavorited(period)` — 全站收藏榜单 (公开数据)
