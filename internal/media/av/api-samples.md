# av — RPC 响应实测数据

> Service: `media.av.v1.AVService`
> RPC 数: 17
> 数据源: 本地 MySQL `geass_v2`

---

## 1. `GetByID` ✅

**说明**: 按 ID 取详情 (含单集 URL + tag IDs)

**Request**:
```json
{"id": 16}
```

**Response**:
```json
{
  "detail": {
    "av": {
      "id": "16",
      "code": "SSIS-936",
      "title": "新人NO.1STYLE 山手梨愛 汗だく交尾",
      "actress": "山手梨愛",
      "maker": "エスワン ナンバーワンスタイル",
      "releaseDate": "2021-07-30T15:00:00Z",
      "duration": 126,
      "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-936.jpg",
      "viewCount": "8",
      "favoriteCount": "3",
      "createdAt": "2025-12-31T09:30:18Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    "url": "https://s3-static.bukahou.com/videos/video_hls/Yamate-Ria-SSIS-936-01/season01/index.m3u8",
    "tagIds": [
      "74"
    ]
  }
}
```

---

## 2. `GetByCode` ✅

**说明**: 按番号 UNIQUE 索引精确查询 (av 独有, 业务最高频入口)

**Request**:
```json
{"code": "SSIS-936"}
```

**Response**:
```json
{
  "detail": {
    "av": {
      "id": "16",
      "code": "SSIS-936",
      "title": "新人NO.1STYLE 山手梨愛 汗だく交尾",
      "actress": "山手梨愛",
      "maker": "エスワン ナンバーワンスタイル",
      "releaseDate": "2021-07-30T15:00:00Z",
      "duration": 126,
      "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-936.jpg",
      "viewCount": "8",
      "favoriteCount": "3",
      "createdAt": "2025-12-31T09:30:18Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    "url": "https://s3-static.bukahou.com/videos/video_hls/Yamate-Ria-SSIS-936-01/season01/index.m3u8",
    "tagIds": [
      "74"
    ]
  }
}
```

---

## 3. `ListByIDs` ✅

**说明**: 批量取主体

**Request**:
```json
{"ids": [16, 17, 18]}
```

**Response**:
```json
{
  "items": [
    {
      "id": "16",
      "code": "SSIS-936",
      "title": "新人NO.1STYLE 山手梨愛 汗だく交尾",
      "actress": "山手梨愛",
      "maker": "エスワン ナンバーワンスタイル",
      "releaseDate": "2021-07-30T15:00:00Z",
      "duration": 126,
      "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-936.jpg",
      "viewCount": "8",
      "favoriteCount": "3",
      "createdAt": "2025-12-31T09:30:18Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    {
      "id": "17",
      "code": "SSIS-256",
      "title": "新人NO.1STYLE 山手梨愛 汗だく交尾",
      "actress": "山手梨愛",
      "maker": "エスワン ナンバーワンスタイル",
      "releaseDate": "2019-10-11T15:00:00Z",
      "duration": 166,
      "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-256.jpg",
      "viewCount": "1",
      "createdAt": "2025-12-31T09:30:18Z",
      "updatedAt": "2025-12-31T10:05:04Z"
    },
    {
      "id": "18",
      "code": "SSIS-971",
      "title": "新人NO.1STYLE 山手梨愛 完全ガチンコ",
      "actress": "山手梨愛",
      "maker": "エスワン ナンバーワンスタイル",
      "releaseDate": "2021-09-02T15:00:00Z",
      "duration": 161,
      "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-971.jpg",
      "viewCount": "4",
      "favoriteCount": "1",
      "createdAt": "2025-12-31T09:30:18Z",
      "updatedAt": "2025-12-31T10:05:04Z"
    }
  ]
}
```

---

## 4. `ListAll` ✅

**说明**: 全量分页

**Request**:
```json
{"page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "90134",
        "code": "SONE-180",
        "title": "SONE-180 最高にエッチで綺麗な凪ひかるの美Body 4本番",
        "actress": "凪ひかる",
        "maker": "エスワン ナンバーワンスタイル",
        "releaseDate": "2024-05-01T15:00:00Z",
        "duration": 150,
        "coverUrl": "https://s3-static.bukahou.com/videos/video_hls/Nagi-Hikaru-SONE-180-01/season01/cover.webp",
        "createdAt": "2026-04-09T20:09:24Z",
        "updatedAt": "2026-04-09T20:09:24Z"
      },
      {
        "id": "30134",
        "code": "SONE-081",
        "title": "専属NO.1STYLE 凪ひかる 生まれて初めてのエロ体験 初イキSPECIAL",
        "actress": "凪ひかる",
        "maker": "エスワン ナンバーワンスタイル",
        "releaseDate": "2024-04-01T15:00:00Z",
        "duration": 150,
        "coverUrl": "https://s3-static.bukahou.com/videos/video_hls/Nagi-Hikaru-SONE-081-01/season01/cover.jpg",
        "createdAt": "2026-04-08T20:21:05Z",
        "updatedAt": "2026-04-09T09:21:17Z"
      },
      {
        "id": "68",
        "code": "WANZ-990",
        "title": "むっちり巨乳人妻 佐山愛 絶頂セックス",
        "actress": "佐山愛",
        "maker": "ワンズファクトリー",
        "releaseDate": "2021-10-01T15:00:00Z",
        "duration": 90,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/WANZ-990.jpg",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      }
    ],
    "total": "120",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 5. `ListByActress` ✅

**说明**: 按演员模糊筛选

**Request**:
```json
{"actress": "a", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "53",
        "code": "HND-947",
        "title": "神乳Jカップ JULIA 絶倫セックス",
        "actress": "JULIA",
        "maker": "本中",
        "releaseDate": "2021-08-05T15:00:00Z",
        "duration": 137,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/JULIAHND-947.jpg",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      },
      {
        "id": "54",
        "code": "PPPD-765",
        "title": "神乳Jカップ JULIA ハメまくり",
        "actress": "JULIA",
        "maker": "OPPAI",
        "releaseDate": "2021-02-10T15:00:00Z",
        "duration": 135,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/JULIAPPPD-765.jpg",
        "viewCount": "1",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      },
      {
        "id": "49",
        "code": "HMN-474",
        "title": "神乳Jカップ JULIA 超密着",
        "actress": "JULIA",
        "maker": "本中",
        "releaseDate": "2020-05-06T15:00:00Z",
        "duration": 114,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/JULIAHMN-474.jpg",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      }
    ],
    "total": "9",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 6. `ListByMaker` ✅

**说明**: 按厂商模糊筛选

**Request**:
```json
{"maker": "a", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "54",
        "code": "PPPD-765",
        "title": "神乳Jカップ JULIA ハメまくり",
        "actress": "JULIA",
        "maker": "OPPAI",
        "releaseDate": "2021-02-10T15:00:00Z",
        "duration": 135,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/JULIAPPPD-765.jpg",
        "viewCount": "1",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      },
      {
        "id": "109",
        "code": "PPPD-571",
        "title": "むっちり巨乳人妻 佐山愛 完全ガチンコ",
        "actress": "佐山愛",
        "maker": "OPPAI",
        "releaseDate": "2020-07-26T15:00:00Z",
        "duration": 121,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/PPPD-571.jpg",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      },
      {
        "id": "128",
        "code": "PPPD-528",
        "title": "むっちり巨乳人妻 佐山愛 限界突破",
        "actress": "佐山愛",
        "maker": "OPPAI",
        "releaseDate": "2020-06-21T15:00:00Z",
        "duration": 168,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/PPPD-528.jpg",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      }
    ],
    "total": "8",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 7. `ListByYear` ✅

**说明**: 按年份筛选

**Request**:
```json
{"year": "2024", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "90134",
        "code": "SONE-180",
        "title": "SONE-180 最高にエッチで綺麗な凪ひかるの美Body 4本番",
        "actress": "凪ひかる",
        "maker": "エスワン ナンバーワンスタイル",
        "releaseDate": "2024-05-01T15:00:00Z",
        "duration": 150,
        "coverUrl": "https://s3-static.bukahou.com/videos/video_hls/Nagi-Hikaru-SONE-180-01/season01/cover.webp",
        "createdAt": "2026-04-09T20:09:24Z",
        "updatedAt": "2026-04-09T20:09:24Z"
      },
      {
        "id": "30134",
        "code": "SONE-081",
        "title": "専属NO.1STYLE 凪ひかる 生まれて初めてのエロ体験 初イキSPECIAL",
        "actress": "凪ひかる",
        "maker": "エスワン ナンバーワンスタイル",
        "releaseDate": "2024-04-01T15:00:00Z",
        "duration": 150,
        "coverUrl": "https://s3-static.bukahou.com/videos/video_hls/Nagi-Hikaru-SONE-081-01/season01/cover.jpg",
        "createdAt": "2026-04-08T20:21:05Z",
        "updatedAt": "2026-04-09T09:21:17Z"
      }
    ],
    "total": "2",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 8. `SearchByKeyword` ✅

**说明**: 跨 code/title/actress 搜索

**Request**:
```json
{"keyword": "a", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "30134",
        "code": "SONE-081",
        "title": "専属NO.1STYLE 凪ひかる 生まれて初めてのエロ体験 初イキSPECIAL",
        "actress": "凪ひかる",
        "maker": "エスワン ナンバーワンスタイル",
        "releaseDate": "2024-04-01T15:00:00Z",
        "duration": 150,
        "coverUrl": "https://s3-static.bukahou.com/videos/video_hls/Nagi-Hikaru-SONE-081-01/season01/cover.jpg",
        "createdAt": "2026-04-08T20:21:05Z",
        "updatedAt": "2026-04-09T09:21:17Z"
      },
      {
        "id": "68",
        "code": "WANZ-990",
        "title": "むっちり巨乳人妻 佐山愛 絶頂セックス",
        "actress": "佐山愛",
        "maker": "ワンズファクトリー",
        "releaseDate": "2021-10-01T15:00:00Z",
        "duration": 90,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/WANZ-990.jpg",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      },
      {
        "id": "53",
        "code": "HND-947",
        "title": "神乳Jカップ JULIA 絶倫セックス",
        "actress": "JULIA",
        "maker": "本中",
        "releaseDate": "2021-08-05T15:00:00Z",
        "duration": 137,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/JULIAHND-947.jpg",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      }
    ],
    "total": "36",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 9. `ListByOrder` ✅

**说明**: 按字段排序

**Request**:
```json
{"orderBy": "ORDER_FIELD_VIEW_COUNT", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "16",
        "code": "SSIS-936",
        "title": "新人NO.1STYLE 山手梨愛 汗だく交尾",
        "actress": "山手梨愛",
        "maker": "エスワン ナンバーワンスタイル",
        "releaseDate": "2021-07-30T15:00:00Z",
        "duration": 126,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-936.jpg",
        "viewCount": "8",
        "favoriteCount": "3",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      },
      {
        "id": "19",
        "code": "SSIS-375",
        "title": "新人NO.1STYLE 山手梨愛 ハメまくり",
        "actress": "山手梨愛",
        "maker": "エスワン ナンバーワンスタイル",
        "releaseDate": "2020-01-12T15:00:00Z",
        "duration": 105,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-375.jpg",
        "viewCount": "5",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      },
      {
        "id": "18",
        "code": "SSIS-971",
        "title": "新人NO.1STYLE 山手梨愛 完全ガチンコ",
        "actress": "山手梨愛",
        "maker": "エスワン ナンバーワンスタイル",
        "releaseDate": "2021-09-02T15:00:00Z",
        "duration": 161,
        "coverUrl": "https://s3-static.bukahou.com/img/videosimg/SSIS-971.jpg",
        "viewCount": "4",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T09:30:18Z",
        "updatedAt": "2025-12-31T10:05:04Z"
      }
    ],
    "total": "120",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 10. `ListByTags` ✅

**说明**: 多 tag AND 筛选

**Request**:
```json
{"tagIds": [1], "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 11. `GetURL` ✅

**说明**: 取单集播放 URL (单集型, 无 episode_num)

**Request**:
```json
{"id": 16}
```

**Response**:
```json
{
  "url": "https://s3-static.bukahou.com/videos/video_hls/Yamate-Ria-SSIS-936-01/season01/index.m3u8"
}
```

---

## 12. `GetTagIDs` ✅

**说明**: 取关联 tag ID 列表

**Request**:
```json
{"avId": 16}
```

**Response**:
```json
{
  "tagIds": [
    "74"
  ]
}
```

---

## 13. `IncrementViewCount` ✅

**说明**: 播放 +1

**Request**:
```json
{"id": 16}
```

**Response**:
```json
{}
```

---

## 14. `IncrementFavoriteCount` ✅

**说明**: 收藏 +1

**Request**:
```json
{"id": 16}
```

**Response**:
```json
{}
```

---

## 15. `DecrementFavoriteCount` ✅

**说明**: 取消收藏 -1 (保底 0)

**Request**:
```json
{"id": 16}
```

**Response**:
```json
{}
```

---

## 16. `ListUsedTagIDs` ✅

**说明**: 取所有被【至少一部 av 关联】过的 tag_id (去重)。题材筛选器用, 区别于按 tag_type 取的全量字典 (含死标签)。无入参 — `av_tags` 全表聚合。

**Request**:
```json
{}
```

**Response**:
```json
{
  "tagIds": [
    "74",
    "57",
    "55",
    "53",
    "56",
    "75",
    "58",
    "54"
  ]
}
```

---

## 17. `ListActresses` ✅

**说明**: 取所有 av 的演员名 (去重)。av 独有, 演员筛选下拉用 — `av` 主表 actress 列聚合 (走索引)。无入参。

**Request**:
```json
{}
```

**Response**:
```json
{
  "actresses": [
    "JULIA",
    "RION",
    "佐山愛",
    "佐山爱",
    "凪ひかる",
    "叶愛",
    "山手梨愛",
    "新村あかり",
    "森沢かな",
    "篠田ゆう",
    "若月みいな"
  ]
}
```

---
