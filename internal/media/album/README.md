# album — 音乐专辑 + 曲目资源服务

`media.album.v1.AlbumService`. 跟视频资源 (anime/drama/av/uraanime) 是**完全不同的领域**:

| 维度 | 视频 | **album** |
|---|---|---|
| 协议 | HLS m3u8 | **mp3 直接文件** |
| URL 拼接 | BuildMulti/Single + season01 | **`<cdn>/<file_path>` 直接** (复用 BuildCoverURL) |
| 子表 | 辅助 (anime 有) | **核心 (tracks)** |
| 业务焦点 | 整部观看 | **单曲播放** |
| 标签 | xxx_tags 关联表 | **❌ 无 album_tags** |
| 统计 | view_count | **play_count** |
| folder 字段 | media_folder | **folder_path** |

## 资源结构

- **albums** 主表 (Go 包名 `album` 单数, DB 表名 `albums` 复数, TableName() 显式指定)
- **tracks** 子表 (1 album → N tracks)
- Go 包 `album` 同时管 Album + Track 业务 (强绑定, 不拆分)

## 三层架构

```
api.go        ← 17 个 gRPC handler (Album 11 + Track 6)
service.go    ← 业务层 (含 random / play_count enrich URL)
repository.go ← Album CRUD + Track CRUD 混合
model.go      ← Album struct + Track struct + OrderField
mapper.go     ← model ↔ proto (Album/Track 两套)
schema.sql    ← DDL 参考
```

## API 清单 (17 RPCs)

### Album 查询 (8)

| RPC | 说明 |
|---|---|
| `GetByID(id)` → AlbumDetail | **含 tracks 列表** (业务核心) |
| `ListByIDs(ids[])` → Album[] | 批量取主体 |
| `ListAll(page, pageSize)` | 全量分页 |
| `ListByCategory(category)` | 流行 / 古风 / 动漫 |
| `SearchByArtist(artist)` | LIKE 模糊 |
| `SearchByTitle(title)` | LIKE 模糊 (专辑名) |
| `ListByOrder(orderBy)` | 3 枚举: PLAY_COUNT / FAVORITE_COUNT / RELEASE_DATE |
| `RandomAlbums(limit)` ⭐ | 随机推荐 (ORDER BY RAND()) |

### Album 统计 (3)

| RPC | 说明 |
|---|---|
| `IncrementPlayCount(id)` | 整专辑播放 +1 |
| `IncrementFavoriteCount(id)` | 收藏 +1 |
| `DecrementFavoriteCount(id)` | 取消收藏 -1, 保底 0 |

### Track 查询 (4)

| RPC | 说明 |
|---|---|
| `GetTrackByID(id)` → TrackDetail | **含 album 信息** |
| `ListTracksByAlbumID(albumId)` → Track[] | 某专辑全部曲目 |
| `SearchTracksByTitle(title)` | LIKE 模糊 (曲目名) |
| `RandomTracks(limit)` ⭐ | 随机推荐曲目 |

### Track 统计 (3)

| RPC | 说明 |
|---|---|
| `IncrementTrackPlayCount(id)` | 单曲播放 +1 |
| `IncrementTrackFavoriteCount(id)` | 收藏 +1 |
| `DecrementTrackFavoriteCount(id)` | 取消收藏 -1, 保底 0 |

## 实体 Message

### Album

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | int64 | 主键 |
| `title` | string | 专辑名 |
| `artist` | string | 艺术家 |
| `category` | string | 流行/古风/动漫 |
| `coverUrl` | string | enriched CDN URL |
| `releaseDate` | Timestamp | 发行日 |
| `totalTracks` | int32 | 总曲目数 |
| `description` | string | 简介 |
| `playCount` / `favoriteCount` | int64 | 统计 |
| `createdAt` / `updatedAt` | Timestamp | 时间戳 |

`folderPath` reserved (内部 URL 拼接细节, 不暴露)。

### Track

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` / `albumId` | int64 | |
| `title` | string | 曲目名 |
| **`url`** | string | enriched 完整 URL (从 file_path 拼) |
| `duration` | int32 | 秒 |
| `trackNum` | int32 | 序号 |
| `lyrics` | string | 歌词 |
| `playCount` / `favoriteCount` | int64 | 统计 |
| `createdAt` | Timestamp | **注: 无 updatedAt** |

### AlbumDetail

```json
{ "album": Album, "tracks": [Track, Track, ...] }
```

### TrackDetail

```json
{ "track": Track, "album": Album }
```

## 调用样例

```bash
# 专辑详情 (含 tracks)
curl -X POST http://localhost:9002/media.album.v1.AlbumService/GetByID \
  -H 'Content-Type: application/json' -d '{"id":1}'

# 按艺术家搜
curl -X POST http://localhost:9002/media.album.v1.AlbumService/SearchByArtist \
  -H 'Content-Type: application/json' -d '{"artist":"本兮","page":1,"pageSize":10}'

# 随机推荐
curl -X POST http://localhost:9002/media.album.v1.AlbumService/RandomAlbums \
  -H 'Content-Type: application/json' -d '{"limit":5}'

# 单曲详情 (含 album)
curl -X POST http://localhost:9002/media.album.v1.AlbumService/GetTrackByID \
  -H 'Content-Type: application/json' -d '{"id":1}'
```
