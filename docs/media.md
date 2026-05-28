# media 服务 API

> **端口**: `9002`
> **业务**: 5 资源 (anime/drama/av/uraanime/album) + 1 字典 (tag)
> **RPC 数**: **83**
> **协议**: Connect-RPC = **HTTP POST + JSON** (跟 REST 完全兼容, Postman / curl 直接测试)

## 通用约定

```
Method: POST  (所有 RPC)
Content-Type: application/json
路径格式: /<package>.<service>/<method>
```

**全部 RPC 无需 `x-user-id` / `Authorization`** (media 是公开浏览数据)。

### 通用 enum

`orderBy` 字段取值:
| Service | 可选 enum |
|---|---|
| anime / drama / av / uraanime | `ORDER_FIELD_VIEW_COUNT` / `ORDER_FIELD_FAVORITE_COUNT` / `ORDER_FIELD_RELEASE_DATE` |
| album | `ORDER_FIELD_PLAY_COUNT` / `ORDER_FIELD_FAVORITE_COUNT` / `ORDER_FIELD_RELEASE_DATE` |

`tagType` 取值: `anime` / `drama` / `av` / `lifan` (lifan = uraanime 历史命名)

---

# 1. anime — 17 RPC

> Base URL: `http://localhost:9002/media.anime.v1.AnimeService/`

## 1.1 GetByID — 详情 (含 episodes + tagIds)

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/GetByID`

**Request**:
```json
{"id": 1}
```

**Response 200**:
```json
{
  "detail": {
    "anime": {
      "id": "1",
      "titleCn": "为美好的世界献上祝福！3",
      "titleJp": "この素晴らしい世界に祝福を！３",
      "titleEn": "KonoSuba: God's Blessing on This Wonderful World! 3",
      "description": "...",
      "coverUrl": "https://s3-static.bukahou.com/img/animeimg/...",
      "animeType": "TV",
      "totalEpisodes": 11,
      "isCompleted": true,
      "studio": "Drive",
      "director": "安部祐二郎",
      "releaseDate": "2025-04-24T15:00:00Z",
      "season": "2025春",
      "viewCount": "31",
      "favoriteCount": "10",
      "createdAt": "...",
      "updatedAt": "..."
    },
    "episodes": [
      {
        "episode": {"id": "1", "animeId": "1", "episodeNum": 1, "title": "..."},
        "url": "https://s3-static.bukahou.com/videos/anime_hls/.../season01/01/index.m3u8"
      }
    ],
    "tagIds": ["1", "3", "5"]
  }
}
```

## 1.2 ListByIDs — 批量取主体

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListByIDs`
**Request**: `{"ids": [1, 2, 3]}`
**Response 200**: `{"items": [{"id": "1", "titleCn": "...", ...}]}`

## 1.3 ListAll — 全量分页 (release_date DESC)

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListAll`
**Request**: `{"page": 1, "pageSize": 20}`
**Response 200**:
```json
{"page": {"items": [{...}], "total": "79", "page": 1, "pageSize": 20}}
```

## 1.4 ListByType — 按类型筛选 (精确)

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListByType`
**Request**: `{"animeType": "TV", "page": 1, "pageSize": 20}`
`animeType` 可选: `TV` / `Movie` / `OVA` / `ONA` / `Special`
**Response**: page

## 1.5 ListByStudio — 按制作公司 LIKE

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListByStudio`
**Request**: `{"studio": "京都", "page": 1, "pageSize": 20}`
**Response**: page

## 1.6 ListBySeason — 按季度精确

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListBySeason`
**Request**: `{"season": "2024冬", "page": 1, "pageSize": 20}`
`season` 格式: `<年><季>` (春/夏/秋/冬)
**Response**: page

## 1.7 ListByYear — 按年份前缀 (覆盖全年 4 季)

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListByYear`
**Request**: `{"year": "2024", "page": 1, "pageSize": 20}`
**Response**: page

## 1.8 SearchByKeyword — 跨 3 列模糊 (cn+jp+en)

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/SearchByKeyword`
**Request**: `{"keyword": "鬼", "page": 1, "pageSize": 20}`
**Response**: page

## 1.9 ListByOrder — 排行榜

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListByOrder`
**Request**: `{"orderBy": "ORDER_FIELD_VIEW_COUNT", "page": 1, "pageSize": 20}`
**Response**: page

## 1.10 ListByTags — 多 tag AND (必须同时拥有)

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListByTags`
**Request**: `{"tagIds": [1, 3], "page": 1, "pageSize": 20}`
**Response**: page

## 1.11 ListByFilter — season + tags 组合筛选

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListByFilter`
**Request**: `{"season": "2024冬", "tagIds": [1], "page": 1, "pageSize": 20}`
**Response**: page

## 1.12 ListEpisodes — 取所有集 (含播放 URL)

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/ListEpisodes`
**Request**: `{"animeId": 1}`
**Response 200**:
```json
{
  "episodes": [
    {
      "episode": {"id": "1", "animeId": "1", "episodeNum": 1, "title": "..."},
      "url": "https://s3-static.bukahou.com/.../season01/01/index.m3u8"
    }
  ]
}
```

## 1.13 GetEpisodeByNum — 取指定集

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/GetEpisodeByNum`
**Request**: `{"animeId": 1, "episodeNum": 5}`
**Response 200**:
```json
{"episode": {"episode": {...}, "url": "..."}}
```
**错误**: 找不到 → `404 not_found`

## 1.14 GetTagIDs — 关联 tag ID 列表

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/GetTagIDs`
**Request**: `{"animeId": 1}`
**Response 200**: `{"tagIds": ["1", "3", "5", "6", "12"]}`

## 1.15 IncrementViewCount — 播放计数 +1

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/IncrementViewCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 1.16 IncrementFavoriteCount — 收藏 +1

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/IncrementFavoriteCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 1.17 DecrementFavoriteCount — 取消收藏 -1 (保底 0)

**URL**: `POST http://localhost:9002/media.anime.v1.AnimeService/DecrementFavoriteCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

---

# 2. drama — 16 RPC

> Base URL: `http://localhost:9002/media.drama.v1.DramaService/`

## 2.1 GetByID — 详情 (含动态 episodeUrls + tagIds)

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/GetByID`
**Request**: `{"id": 1}`
**Response 200**:
```json
{
  "detail": {
    "drama": {
      "id": "1",
      "titleCn": "亮剑",
      "titleOriginal": "...",
      "description": "...",
      "coverUrl": "https://s3-static.bukahou.com/...",
      "dramaType": "国剧",
      "country": "中国",
      "totalEpisodes": 30,
      "isCompleted": true,
      "viewCount": "0",
      "favoriteCount": "0"
    },
    "episodes": [{"episodeNum": 1, "url": "..."}],
    "tagIds": ["1", "5"]
  }
}
```

## 2.2 ListByIDs

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListByIDs`
**Request**: `{"ids": [1, 2, 3]}`
**Response**: `{"items": [{...}]}`

## 2.3 ListAll

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListAll`
**Request**: `{"page": 1, "pageSize": 20}`
**Response**: page

## 2.4 ListByType — 类型筛选 (日剧/美剧/韩剧/国剧 等)

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListByType`
**Request**: `{"dramaType": "日剧", "page": 1, "pageSize": 20}`
**Response**: page

## 2.5 ListByCountry — drama 独有, 按国家

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListByCountry`
**Request**: `{"country": "日本", "page": 1, "pageSize": 20}`
**Response**: page

## 2.6 ListByYear — YEAR(release_date) 函数 (跟 anime 不同)

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListByYear`
**Request**: `{"year": "2024", "page": 1, "pageSize": 20}`
**Response**: page

## 2.7 SearchByKeyword — 跨 title_cn + title_original

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/SearchByKeyword`
**Request**: `{"keyword": "爱", "page": 1, "pageSize": 20}`
**Response**: page

## 2.8 ListByOrder

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListByOrder`
**Request**: `{"orderBy": "ORDER_FIELD_VIEW_COUNT", "page": 1, "pageSize": 20}`
**Response**: page

## 2.9 ListByTags

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListByTags`
**Request**: `{"tagIds": [1], "page": 1, "pageSize": 20}`
**Response**: page

## 2.10 ListByFilter — country + tags

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListByFilter`
**Request**: `{"country": "日本", "tagIds": [1], "page": 1, "pageSize": 20}`
**Response**: page

## 2.11 ListEpisodeURLs — 按 total_episodes 动态生成

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/ListEpisodeURLs`
**Request**: `{"dramaId": 1}`
**Response 200**:
```json
{
  "episodes": [
    {"episodeNum": 1, "url": "https://s3-static.bukahou.com/.../01/index.m3u8"},
    {"episodeNum": 2, "url": "..."}
  ]
}
```

## 2.12 GetEpisodeURL — 取指定集

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/GetEpisodeURL`
**Request**: `{"dramaId": 1, "episodeNum": 5}`
**Response 200**: `{"episode": {"episodeNum": 5, "url": "..."}}`

## 2.13 GetTagIDs

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/GetTagIDs`
**Request**: `{"dramaId": 1}`
**Response**: `{"tagIds": ["1", "5"]}`

## 2.14 IncrementViewCount

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/IncrementViewCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 2.15 IncrementFavoriteCount

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/IncrementFavoriteCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 2.16 DecrementFavoriteCount

**URL**: `POST http://localhost:9002/media.drama.v1.DramaService/DecrementFavoriteCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

---

# 3. av — 15 RPC

> Base URL: `http://localhost:9002/media.av.v1.AVService/`
> 数据特点: 番号 (code) UNIQUE 索引, 单视频文件

## 3.1 GetByID

**URL**: `POST http://localhost:9002/media.av.v1.AVService/GetByID`
**Request**: `{"id": 16}`
**Response 200**:
```json
{
  "detail": {
    "av": {
      "id": "16",
      "code": "SSIS-936",
      "title": "新人NO.1STYLE 山手梨愛 汗だく交尾",
      "actress": "山手梨愛",
      "maker": "S1 NO.1 STYLE",
      "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-936.jpg",
      "releaseDate": "...",
      "duration": 120,
      "viewCount": "0",
      "favoriteCount": "0"
    },
    "url": "https://s3-static.bukahou.com/.../SSIS-936/index.m3u8",
    "tagIds": ["1"]
  }
}
```

## 3.2 GetByCode — av 独有, 按番号 UNIQUE 精确查询 (业务最高频)

**URL**: `POST http://localhost:9002/media.av.v1.AVService/GetByCode`
**Request**: `{"code": "SSIS-936"}`
**Response**: 同 GetByID

## 3.3 ListByIDs

**URL**: `POST http://localhost:9002/media.av.v1.AVService/ListByIDs`
**Request**: `{"ids": [16, 17, 18]}`
**Response**: `{"items": [{...}]}`

## 3.4 ListAll

**URL**: `POST http://localhost:9002/media.av.v1.AVService/ListAll`
**Request**: `{"page": 1, "pageSize": 20}`
**Response**: page

## 3.5 ListByActress — 按演员 LIKE

**URL**: `POST http://localhost:9002/media.av.v1.AVService/ListByActress`
**Request**: `{"actress": "山手", "page": 1, "pageSize": 20}`
**Response**: page

## 3.6 ListByMaker — 按厂商 LIKE

**URL**: `POST http://localhost:9002/media.av.v1.AVService/ListByMaker`
**Request**: `{"maker": "S1", "page": 1, "pageSize": 20}`
**Response**: page

## 3.7 ListByYear

**URL**: `POST http://localhost:9002/media.av.v1.AVService/ListByYear`
**Request**: `{"year": "2024", "page": 1, "pageSize": 20}`
**Response**: page

## 3.8 SearchByKeyword — 跨 code + title + actress

**URL**: `POST http://localhost:9002/media.av.v1.AVService/SearchByKeyword`
**Request**: `{"keyword": "SSIS", "page": 1, "pageSize": 20}`
**Response**: page

## 3.9 ListByOrder

**URL**: `POST http://localhost:9002/media.av.v1.AVService/ListByOrder`
**Request**: `{"orderBy": "ORDER_FIELD_VIEW_COUNT", "page": 1, "pageSize": 20}`
**Response**: page

## 3.10 ListByTags

**URL**: `POST http://localhost:9002/media.av.v1.AVService/ListByTags`
**Request**: `{"tagIds": [1], "page": 1, "pageSize": 20}`
**Response**: page

## 3.11 GetURL — 单集播放 URL (单集型, 无 episode_num)

**URL**: `POST http://localhost:9002/media.av.v1.AVService/GetURL`
**Request**: `{"id": 16}`
**Response 200**: `{"url": "https://s3-static.bukahou.com/.../SSIS-936/index.m3u8"}`

## 3.12 GetTagIDs

**URL**: `POST http://localhost:9002/media.av.v1.AVService/GetTagIDs`
**Request**: `{"avId": 16}`
**Response**: `{"tagIds": ["1"]}`

## 3.13 IncrementViewCount

**URL**: `POST http://localhost:9002/media.av.v1.AVService/IncrementViewCount`
**Request**: `{"id": 16}`
**Response 200**: `{}`

## 3.14 IncrementFavoriteCount

**URL**: `POST http://localhost:9002/media.av.v1.AVService/IncrementFavoriteCount`
**Request**: `{"id": 16}`
**Response 200**: `{}`

## 3.15 DecrementFavoriteCount

**URL**: `POST http://localhost:9002/media.av.v1.AVService/DecrementFavoriteCount`
**Request**: `{"id": 16}`
**Response 200**: `{}`

---

# 4. uraanime — 14 RPC

> Base URL: `http://localhost:9002/media.uraanime.v1.UraAnimeService/`

## 4.1 GetByID

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/GetByID`
**Request**: `{"id": 2}`
**Response 200**:
```json
{
  "detail": {
    "uraAnime": {
      "id": "2",
      "titleJp": "紫陽花の散ル頃に",
      "series": "...",
      "studio": "...",
      "coverUrl": "https://s3-static.bukahou.com/img/lifan/...",
      "releaseDate": "...",
      "viewCount": "0",
      "favoriteCount": "0"
    },
    "url": "https://s3-static.bukahou.com/.../index.m3u8",
    "tagIds": ["1"]
  }
}
```

## 4.2 ListByIDs

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/ListByIDs`
**Request**: `{"ids": [2, 3, 4]}`
**Response**: `{"items": [{...}]}`

## 4.3 ListAll

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/ListAll`
**Request**: `{"page": 1, "pageSize": 20}`
**Response**: page

## 4.4 ListBySeries — uraanime 独有, 按系列 LIKE

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/ListBySeries`
**Request**: `{"series": "BOMB", "page": 1, "pageSize": 20}`
**Response**: page

## 4.5 ListByStudio — 按工作室 LIKE

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/ListByStudio`
**Request**: `{"studio": "...", "page": 1, "pageSize": 20}`
**Response**: page

## 4.6 ListByYear

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/ListByYear`
**Request**: `{"year": "2024", "page": 1, "pageSize": 20}`
**Response**: page

## 4.7 SearchByKeyword — 跨 title_jp 单字段

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/SearchByKeyword`
**Request**: `{"keyword": "...", "page": 1, "pageSize": 20}`
**Response**: page

## 4.8 ListByOrder

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/ListByOrder`
**Request**: `{"orderBy": "ORDER_FIELD_VIEW_COUNT", "page": 1, "pageSize": 20}`
**Response**: page

## 4.9 ListByTags

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/ListByTags`
**Request**: `{"tagIds": [1], "page": 1, "pageSize": 20}`
**Response**: page

## 4.10 GetURL — 单集 URL

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/GetURL`
**Request**: `{"id": 2}`
**Response 200**: `{"url": "https://s3-static.bukahou.com/.../index.m3u8"}`

## 4.11 GetTagIDs

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/GetTagIDs`
**Request**: `{"uraAnimeId": 2}`
**Response**: `{"tagIds": ["1"]}`

## 4.12 IncrementViewCount

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/IncrementViewCount`
**Request**: `{"id": 2}`
**Response 200**: `{}`

## 4.13 IncrementFavoriteCount

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/IncrementFavoriteCount`
**Request**: `{"id": 2}`
**Response 200**: `{}`

## 4.14 DecrementFavoriteCount

**URL**: `POST http://localhost:9002/media.uraanime.v1.UraAnimeService/DecrementFavoriteCount`
**Request**: `{"id": 2}`
**Response 200**: `{}`

---

# 5. album — 18 RPC

> Base URL: `http://localhost:9002/media.album.v1.AlbumService/`
> 数据特点: 音乐, mp3 直链, 含 tracks 核心子表, **无 album_tags 关联**

## 5.1 GetByID — 专辑详情 (含完整 tracks 列表)

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/GetByID`
**Request**: `{"id": 1}`
**Response 200**:
```json
{
  "detail": {
    "album": {
      "id": "1",
      "title": "溺爱",
      "artist": "本兮",
      "category": "流行",
      "coverUrl": "https://s3-static.bukahou.com/Music/benxi/niai/ni_ai.jpg",
      "totalTracks": 11,
      "description": "...",
      "playCount": "0",
      "favoriteCount": "0",
      "createdAt": "...",
      "updatedAt": "..."
    },
    "tracks": [
      {
        "id": "1",
        "albumId": "1",
        "title": "20分钟",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/20_fen_zhong.mp3",
        "trackNum": 1,
        "createdAt": "..."
      }
    ]
  }
}
```

## 5.2 ListByIDs — 批量取专辑主体

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/ListByIDs`
**Request**: `{"ids": [1, 2, 3]}`
**Response**: `{"items": [{...album...}]}`

## 5.3 ListAll

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/ListAll`
**Request**: `{"page": 1, "pageSize": 20}`
**Response**: page

## 5.4 ListByCategory

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/ListByCategory`
**Request**: `{"category": "流行", "page": 1, "pageSize": 20}`
`category` 常见: `流行` / `古风` / `动漫`
**Response**: page

## 5.5 SearchByArtist — 按艺术家 LIKE

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/SearchByArtist`
**Request**: `{"artist": "本兮", "page": 1, "pageSize": 20}`
**Response**: page

## 5.6 SearchByTitle — 按专辑名 LIKE

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/SearchByTitle`
**Request**: `{"title": "溺爱", "page": 1, "pageSize": 20}`
**Response**: page

## 5.7 ListByOrder

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/ListByOrder`
**Request**: `{"orderBy": "ORDER_FIELD_PLAY_COUNT", "page": 1, "pageSize": 20}`

`orderBy` 取值 (album 独有 play_count): `ORDER_FIELD_PLAY_COUNT` / `ORDER_FIELD_FAVORITE_COUNT` / `ORDER_FIELD_RELEASE_DATE`
**Response**: page

## 5.8 RandomAlbums ⭐ — 随机推荐专辑

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/RandomAlbums`
**Request**: `{"limit": 3}`
**Response 200**: `{"items": [{...album...}]}`

## 5.9 IncrementPlayCount — 专辑整体播放 +1 (注: 用 play_count 不是 view_count)

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/IncrementPlayCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 5.10 IncrementFavoriteCount

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/IncrementFavoriteCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 5.11 DecrementFavoriteCount

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/DecrementFavoriteCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 5.12 GetTrackByID — 单曲详情 (含所属 album)

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/GetTrackByID`
**Request**: `{"id": 1}`
**Response 200**:
```json
{
  "detail": {
    "track": {
      "id": "1",
      "albumId": "1",
      "title": "20分钟",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/20_fen_zhong.mp3",
      "trackNum": 1
    },
    "album": {"id": "1", "title": "溺爱", "artist": "本兮", "coverUrl": "..."}
  }
}
```

## 5.13 ListTracksByAlbumID — 某专辑全部曲目 (按 track_num 升序)

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/ListTracksByAlbumID`
**Request**: `{"albumId": 1}`
**Response 200**:
```json
{
  "tracks": [
    {"id": "1", "albumId": "1", "title": "20分钟", "url": "...", "trackNum": 1}
  ]
}
```

## 5.14 SearchTracksByTitle — 按单曲名 LIKE (分页)

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/SearchTracksByTitle`
**Request**: `{"title": "我", "page": 1, "pageSize": 20}`
**Response 200**: `{"page": {"items": [{...track...}], "total": "...", "page": 1, "pageSize": 20}}`

## 5.15 RandomTracks ⭐ — 随机推荐单曲

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/RandomTracks`
**Request**: `{"limit": 3}`
**Response 200**: `{"tracks": [{...track...}]}`

## 5.16 IncrementTrackPlayCount — 单曲播放 +1

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/IncrementTrackPlayCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 5.17 IncrementTrackFavoriteCount

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/IncrementTrackFavoriteCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

## 5.18 DecrementTrackFavoriteCount

**URL**: `POST http://localhost:9002/media.album.v1.AlbumService/DecrementTrackFavoriteCount`
**Request**: `{"id": 1}`
**Response 200**: `{}`

---

# 6. tag — 3 RPC

> Base URL: `http://localhost:9002/media.tag.v1.TagService/`
> 数据特点: 99 条字典 (anime=32 / drama=23 / av=24 / lifan=20)

## 6.1 ListAll — 全量标签字典

**URL**: `POST http://localhost:9002/media.tag.v1.TagService/ListAll`
**Request**: `{}`
**Response 200**:
```json
{
  "items": [
    {"id": "1", "name": "战斗", "tagType": "anime", "createdAt": "..."},
    {"id": "2", "name": "恋爱", "tagType": "anime", "createdAt": "..."},
    {"id": "3", "name": "后宫", "tagType": "anime", "createdAt": "..."}
  ]
}
```

## 6.2 ListByType — 按 tag_type 筛选

**URL**: `POST http://localhost:9002/media.tag.v1.TagService/ListByType`
**Request**: `{"tagType": "anime"}`

`tagType` 取值: `anime` / `drama` / `av` / `lifan` (lifan = uraanime 历史命名)

**Response**: `{"items": [{...}]}`

## 6.3 ListByIDs — 批量翻译 tagIds → 名称 (跨服务用)

**URL**: `POST http://localhost:9002/media.tag.v1.TagService/ListByIDs`
**Request**: `{"ids": [1, 3, 5]}`
**Response 200**:
```json
{
  "items": [
    {"id": "1", "name": "战斗", "tagType": "anime"},
    {"id": "3", "name": "后宫", "tagType": "anime"},
    {"id": "5", "name": "异世界", "tagType": "anime"}
  ]
}
```

---

## 经 gateway 测试

所有上述 URL 把 `http://localhost:9002` 改成 `http://localhost:8080` 即可经 gateway 调用, path 完全不变, **无需 token** (media 全部公开)。

详见 [gateway.md](./gateway.md)。

## Postman 推荐配置

| Variable | Value |
|---|---|
| `mediaBase` | `http://localhost:9002` (直接调) 或 `http://localhost:8080` (经 gateway) |

所有 Request URL 模板: `{{mediaBase}}/<full-path>`

## 完整响应数据参考 (含真实样本)

```
internal/media/anime/api-samples.md      ← 17 RPC 真实 JSON
internal/media/drama/api-samples.md      ← 16 RPC
internal/media/av/api-samples.md         ← 15 RPC
internal/media/uraanime/api-samples.md   ← 14 RPC
internal/media/album/api-samples.md      ← 18 RPC
internal/media/tag/api-samples.md        ← 3 RPC
```
