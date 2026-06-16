# uraanime — RPC 响应实测数据

> Service: `media.uraanime.v1.UraAnimeService`
> RPC 数: 15
> 数据源: 本地 MySQL `geass_v2`

---

## 1. `GetByID` ✅

**说明**: 按 ID 取详情 (含单集 URL + tag IDs)

**Request**:
```json
{"id": 2}
```

**Response**:
```json
{
  "detail": {
    "uraAnime": {
      "id": "2",
      "titleJp": "紫陽花の散ル頃に",
      "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
      "coverUrl": "https://s3-static.bukahou.com/img/lifan/Ajisainochirukoroni01.jpg",
      "series": "紫陽花の散ル頃に",
      "studio": "Queen Bee",
      "releaseDate": "2021-01-04T15:00:00Z",
      "episodes": 1,
      "duration": 17,
      "viewCount": "5",
      "createdAt": "2025-12-31T06:39:43Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    "url": "https://s3-static.bukahou.com/videos/lifan_hls/Ajisainochirukoroni01-01/season01/index.m3u8"
  }
}
```

---

## 2. `ListByIDs` ✅

**说明**: 批量取主体

**Request**:
```json
{"ids": [2, 3, 4]}
```

**Response**:
```json
{
  "items": [
    {
      "id": "2",
      "titleJp": "紫陽花の散ル頃に",
      "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
      "coverUrl": "https://s3-static.bukahou.com/img/lifan/Ajisainochirukoroni01.jpg",
      "series": "紫陽花の散ル頃に",
      "studio": "Queen Bee",
      "releaseDate": "2021-01-04T15:00:00Z",
      "episodes": 1,
      "duration": 17,
      "viewCount": "5",
      "createdAt": "2025-12-31T06:39:43Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    {
      "id": "3",
      "titleJp": "茜ハ摘マレ染メラレル-01",
      "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
      "coverUrl": "https://s3-static.bukahou.com/img/lifan/Akanehatumamaresomerareru01.jpg",
      "series": "茜ハ摘マレ染メラレル",
      "studio": "スタジオ エロマンガ",
      "releaseDate": "2022-05-26T15:00:00Z",
      "episodes": 1,
      "duration": 18,
      "viewCount": "4",
      "createdAt": "2025-12-31T06:39:43Z",
      "updatedAt": "2026-04-09T08:34:44Z"
    },
    {
      "id": "4",
      "titleJp": "茜ハ摘マレ染メラレル-02",
      "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
      "coverUrl": "https://s3-static.bukahou.com/img/lifan/Akanehatumamaresomerareru02.jpg",
      "series": "茜ハ摘マレ染メラレル",
      "studio": "メリー・ジェーン",
      "releaseDate": "2022-07-28T15:00:00Z",
      "episodes": 1,
      "duration": 19,
      "viewCount": "2",
      "createdAt": "2025-12-31T06:39:43Z",
      "updatedAt": "2026-04-09T08:34:44Z"
    }
  ]
}
```

---

## 3. `ListAll` ✅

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
        "id": "270149",
        "titleJp": "魔人剣鬼バルゴ 第1話 爆乳剣鬼バルゴの初体験",
        "description": "魔人剣鬼バルゴシリーズ第1話。",
        "coverUrl": "https://s3-static.bukahou.com/videos/lifan_hls/Majin_Kenki_Barugo_01/season01/cover.jpg",
        "series": "魔人剣鬼バルゴ",
        "releaseDate": "2026-04-09T15:00:00Z",
        "episodes": 1,
        "createdAt": "2026-04-09T19:54:46Z",
        "updatedAt": "2026-04-09T19:59:16Z"
      },
      {
        "id": "180147",
        "titleJp": "じゅうしぃまんご～OVAピュアピュア_ぺろぺろ_プリンセス_＃1",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/ova_pyuapyua_peropero_purinsesu_2.jpg",
        "series": "じゅうしぃまんご～OVAピュアピュア_ぺろぺろ_プリンセス_",
        "studio": "T-REX",
        "releaseDate": "2025-10-02T15:00:00Z",
        "episodes": 1,
        "duration": 22,
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      },
      {
        "id": "180146",
        "titleJp": "じゅうしぃまんご～OVAピュアピュア_ぺろぺろ_プリンセス_＃1",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/ova_pyuapyua_peropero_purinsesu_1.jpg",
        "series": "じゅうしぃまんご～OVAピュアピュア_ぺろぺろ_プリンセス_",
        "studio": "nur",
        "releaseDate": "2025-10-02T15:00:00Z",
        "episodes": 1,
        "duration": 21,
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      }
    ],
    "total": "184",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 4. `ListBySeries` ✅

**说明**: 按系列模糊筛选 (uraanime 独有)

**Request**:
```json
{"series": "BOMB", "page": 1, "pageSize": 3}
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

## 5. `ListByStudio` ✅

**说明**: 按工作室模糊筛选

**Request**:
```json
{"studio": "a", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "180148",
        "titleJp": "ショーテンエルフに淫紋を付ける本_2",
        "description": "異世界転生・転移をテーマにしたファンタジーエロ作品。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/shooten_erufu_ni_inmon_o_tsukeru_hon_2.jpg",
        "series": "ショーテンエルフに淫紋を付ける本_",
        "studio": "collaboration works",
        "releaseDate": "2025-06-02T15:00:00Z",
        "episodes": 1,
        "duration": 23,
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      },
      {
        "id": "98",
        "titleJp": "イクイク サキュバス再教育 ＃1",
        "description": "サキュバスや魔法使いなど、ファンタジー世界を舞台にした作品。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/ikuiku_sakyubasu_saikyouiku_1.jpg",
        "series": "イクイク サキュバス再教育",
        "studio": "collaboration works",
        "releaseDate": "2025-01-30T15:00:00Z",
        "episodes": 1,
        "duration": 33,
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      },
      {
        "id": "88",
        "titleJp": "ママ喝っ ～姉ママの言い訳～",
        "description": "兄妹・姉弟など近親者との禁断の恋愛を描いた作品。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/mamahatsu_anemama_no_iiwake.jpg",
        "series": "ママ喝っ ～姉ママの言い訳～",
        "studio": "collaboration works",
        "releaseDate": "2025-01-30T15:00:00Z",
        "episodes": 1,
        "duration": 23,
        "viewCount": "2",
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      }
    ],
    "total": "20",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 6. `ListByYear` ✅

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
        "id": "76",
        "titleJp": "フルール THE ANIMATION 第2巻",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/Fleur_THE_ANIMATION2.jpg",
        "series": "フルール THE ANIMATION",
        "studio": "nur",
        "releaseDate": "2024-12-30T15:00:00Z",
        "episodes": 1,
        "duration": 31,
        "viewCount": "1",
        "favoriteCount": "2",
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      },
      {
        "id": "73",
        "titleJp": "いまりあ ＃3",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/Imaria3.jpg",
        "series": "いまりあ",
        "studio": "スタジオ エロマンガ",
        "releaseDate": "2024-12-29T15:00:00Z",
        "episodes": 1,
        "duration": 28,
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:30Z"
      },
      {
        "id": "74",
        "titleJp": "いまりあ ＃4",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/Imaria4.jpg",
        "series": "いまりあ",
        "studio": "メリー・ジェーン",
        "releaseDate": "2024-12-29T15:00:00Z",
        "episodes": 1,
        "duration": 29,
        "viewCount": "1",
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:30Z"
      }
    ],
    "total": "37",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 7. `SearchByKeyword` ✅

**说明**: 跨 title_jp 搜索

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
        "id": "180146",
        "titleJp": "じゅうしぃまんご～OVAピュアピュア_ぺろぺろ_プリンセス_＃1",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/ova_pyuapyua_peropero_purinsesu_1.jpg",
        "series": "じゅうしぃまんご～OVAピュアピュア_ぺろぺろ_プリンセス_",
        "studio": "nur",
        "releaseDate": "2025-10-02T15:00:00Z",
        "episodes": 1,
        "duration": 21,
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      },
      {
        "id": "180147",
        "titleJp": "じゅうしぃまんご～OVAピュアピュア_ぺろぺろ_プリンセス_＃1",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/ova_pyuapyua_peropero_purinsesu_2.jpg",
        "series": "じゅうしぃまんご～OVAピュアピュア_ぺろぺろ_プリンセス_",
        "studio": "T-REX",
        "releaseDate": "2025-10-02T15:00:00Z",
        "episodes": 1,
        "duration": 22,
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      },
      {
        "id": "180142",
        "titleJp": "ばにぃうぉ～か～OVA_シスターブリーダー_＃1",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/banii_wookaa_ova_shisutaa_buriidaa_2.jpg",
        "series": "ばにぃうぉ～か～OVA_シスターブリーダー_",
        "studio": "Queen Bee",
        "releaseDate": "2025-09-02T15:00:00Z",
        "episodes": 1,
        "duration": 17,
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      }
    ],
    "total": "14",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 8. `ListByOrder` ✅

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
        "id": "99",
        "titleJp": "いまりあ ＃6",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/imaria_6.jpg",
        "series": "いまりあ",
        "studio": "ショーテン",
        "releaseDate": "2025-05-29T15:00:00Z",
        "episodes": 1,
        "duration": 34,
        "viewCount": "6",
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:30Z"
      },
      {
        "id": "2",
        "titleJp": "紫陽花の散ル頃に",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/Ajisainochirukoroni01.jpg",
        "series": "紫陽花の散ル頃に",
        "studio": "Queen Bee",
        "releaseDate": "2021-01-04T15:00:00Z",
        "episodes": 1,
        "duration": 17,
        "viewCount": "5",
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      },
      {
        "id": "62",
        "titleJp": "妻に黙って即売会に行くんじゃなかった-01",
        "description": "エロティックなアニメーション作品。魅力的なヒロインたちが登場する。",
        "coverUrl": "https://s3-static.bukahou.com/img/lifan/Tsumanidamatteikusaikainikukunjanakatta01.jpg",
        "series": "妻に黙って即売会に行くんじゃなかった",
        "studio": "Queen Bee",
        "releaseDate": "2020-05-31T15:00:00Z",
        "episodes": 1,
        "duration": 17,
        "viewCount": "4",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:39:43Z",
        "updatedAt": "2026-04-09T08:34:44Z"
      }
    ],
    "total": "184",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 9. `ListByTags` ✅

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

## 10. `GetURL` ✅

**说明**: 取单集播放 URL

**Request**:
```json
{"id": 2}
```

**Response**:
```json
{
  "url": "https://s3-static.bukahou.com/videos/lifan_hls/Ajisainochirukoroni01-01/season01/index.m3u8"
}
```

---

## 11. `GetTagIDs` ✅

**说明**: 取关联 tag ID 列表

**Request**:
```json
{"uraAnimeId": 2}
```

**Response**:
```json
{}
```

---

## 12. `IncrementViewCount` ✅

**说明**: 播放 +1

**Request**:
```json
{"id": 2}
```

**Response**:
```json
{}
```

---

## 13. `IncrementFavoriteCount` ✅

**说明**: 收藏 +1

**Request**:
```json
{"id": 2}
```

**Response**:
```json
{}
```

---

## 14. `DecrementFavoriteCount` ✅

**说明**: 取消收藏 -1 (保底 0)

**Request**:
```json
{"id": 2}
```

**Response**:
```json
{}
```

---

## 15. `ListUsedTagIDs` ✅

**说明**: 取所有被【至少一部 uraanime 关联】过的 tag_id (去重)。题材筛选器用, 区别于按 tag_type 取的全量字典 (含死标签)。无入参 — `ura_anime_tags` 全表聚合。

**Request**:
```json
{}
```

**Response**:
```json
{
  "tagIds": [
    "78",
    "79",
    "92",
    "83",
    "96",
    "93",
    "77",
    "95",
    "94",
    "90",
    "89",
    "80",
    "88",
    "91",
    "84"
  ]
}
```

---
