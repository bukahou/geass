# tag — 标签字典服务

`media.tag.v1.TagService`. 5 大资源 (anime / drama / av / uraanime) 共享的标签字典 (album 不参与)。

## 跟其他资源的核心差异

| 维度 | 其他 5 资源 | **tag** |
|---|---|---|
| 主体 + 子表层级 | 主表 + 子表 (episodes/tracks) | **只有主表** (自己就是被引用实体) |
| URL 拼接 | 需要 urlBuilder | **不需要** (Register 签名不含 urlBuilder) |
| 统计字段 | view_count / play_count / favorite_count | **无** |
| 分页 | page + pageSize | **无** (全量返回, ~99 条) |
| 业务焦点 | CRUD + 筛选 + 详情 | **字典查询** |
| Increment / Decrement | 有 | **无** (字典不变更) |

## 数据特征

- **量小**: ~99 条 (anime=32 / drama=23 / av=24 / lifan=20)
- **几乎不变**: 运营手动维护, 一周内通常无变化
- **缓存友好**: 浏览器拉一次字典缓存 1 天

## 3 RPC

| RPC | 对应 Java | 说明 |
|---|---|---|
| `ListAll()` | `GET /tag/list` | 全量字典 (前端启动时拉) |
| `ListByType(tagType)` | `POST /tag/type` + 4 个快捷封装 | 按类型筛选 |
| `ListByIDs(ids)` ⭐ Go 新增 | ❌ | 跨服务批量翻译 (gateway 拼装 detail) |

## tag_type 取值约定

| tag_type | 关联资源 |
|---|---|
| `"anime"` | anime |
| `"drama"` | drama |
| `"av"` | av |
| `"lifan"` | uraanime (历史命名, 跟 Java 对齐保留) |

## 三层架构

```
api.go        ← 3 个 gRPC handler
service.go    ← 业务层 (透传 repo, 预留扩展位)
repository.go ← DB 访问 (GORM)
model.go      ← Tag struct + TableName()
mapper.go     ← model ↔ proto 转换
register.go   ← 装配 + 注册 mux (无 urlBuilder)
schema.sql    ← DDL 参考
```

## 跟其他资源的关系

- **关联表 (xxx_tags)** 在各资源 repository 里查 (`ListTagIDsByAnimeID` 等), tag service 不持有关联
- **album 不参与 tag 系统** (没有 album_tags 表)
- **前端调用流程**:
  1. 启动 → `ListAll` 拉字典缓存
  2. 进入 anime 详情 → `GetByID` 返回 `tagIds: [1, 3, 5]`
  3. 前端 lookup 字典 → `["异世界", "搞笑", "治愈"]`
  4. 渲染标签徽章

## 调用样例

```bash
# 全量字典
curl -X POST http://localhost:9002/media.tag.v1.TagService/ListAll \
  -H 'Content-Type: application/json' -d '{}'

# 按类型筛选
curl -X POST http://localhost:9002/media.tag.v1.TagService/ListByType \
  -H 'Content-Type: application/json' -d '{"tagType":"anime"}'

# 批量翻译
curl -X POST http://localhost:9002/media.tag.v1.TagService/ListByIDs \
  -H 'Content-Type: application/json' -d '{"ids":[1,3,5]}'
```
