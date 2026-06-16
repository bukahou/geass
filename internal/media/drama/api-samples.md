# drama — RPC 响应实测数据

> Service: `media.drama.v1.DramaService`
> RPC 数: 18
> 数据源: 本地 MySQL `geass_v2`

---

## 1. `GetByID` ✅

**说明**: 按 ID 取详情 (含动态 episodeURLs + tag IDs)

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{
  "detail": {
    "drama": {
      "id": "1",
      "titleCn": "亮剑",
      "titleOriginal": "亮剑",
      "description": "讲述了革命军人李云龙历经抗日战争、解放战争、抗美援朝等历史时期，军人本色始终不改的故事。李云龙是一个叱咤风云、百战沙场的职业军人，是一个在战火中成长起来的传奇英雄。他率领的独立团英勇善战，嗷嗷叫，打遍了太行山区，荣立过无数战功。",
      "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/liangjian.png",
      "dramaType": "TV",
      "country": "CN",
      "totalEpisodes": 30,
      "isCompleted": true,
      "releaseDate": "2005-09-11T15:00:00Z",
      "viewCount": "29",
      "createdAt": "2026-01-01T09:35:41Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    "episodes": [
      {
        "episodeNum": 1,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/01/index.m3u8"
      },
      {
        "episodeNum": 2,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/02/index.m3u8"
      },
      {
        "episodeNum": 3,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/03/index.m3u8"
      },
      {
        "episodeNum": 4,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/04/index.m3u8"
      },
      {
        "episodeNum": 5,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/05/index.m3u8"
      },
      {
        "episodeNum": 6,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/06/index.m3u8"
      },
      {
        "episodeNum": 7,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/07/index.m3u8"
      },
      {
        "episodeNum": 8,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/08/index.m3u8"
      },
      {
        "episodeNum": 9,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/09/index.m3u8"
      },
      {
        "episodeNum": 10,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/10/index.m3u8"
      },
      {
        "episodeNum": 11,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/11/index.m3u8"
      },
      {
        "episodeNum": 12,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/12/index.m3u8"
      },
      {
        "episodeNum": 13,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/13/index.m3u8"
      },
      {
        "episodeNum": 14,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/14/index.m3u8"
      },
      {
        "episodeNum": 15,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/15/index.m3u8"
      },
      {
        "episodeNum": 16,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/16/index.m3u8"
      },
      {
        "episodeNum": 17,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/17/index.m3u8"
      },
      {
        "episodeNum": 18,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/18/index.m3u8"
      },
      {
        "episodeNum": 19,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/19/index.m3u8"
      },
      {
        "episodeNum": 20,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/20/index.m3u8"
      },
      {
        "episodeNum": 21,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/21/index.m3u8"
      },
      {
        "episodeNum": 22,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/22/index.m3u8"
      },
      {
        "episodeNum": 23,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/23/index.m3u8"
      },
      {
        "episodeNum": 24,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/24/index.m3u8"
      },
      {
        "episodeNum": 25,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/25/index.m3u8"
      },
      {
        "episodeNum": 26,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/26/index.m3u8"
      },
      {
        "episodeNum": 27,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/27/index.m3u8"
      },
      {
        "episodeNum": 28,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/28/index.m3u8"
      },
      {
        "episodeNum": 29,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/29/index.m3u8"
      },
      {
        "episodeNum": 30,
        "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/30/index.m3u8"
      }
    ],
    "tagIds": [
      "33",
      "34",
      "35"
    ]
  }
}
```

---

## 2. `ListByIDs` ✅

**说明**: 批量取主体

**Request**:
```json
{"ids": [1, 2, 3]}
```

**Response**:
```json
{
  "items": [
    {
      "id": "1",
      "titleCn": "亮剑",
      "titleOriginal": "亮剑",
      "description": "讲述了革命军人李云龙历经抗日战争、解放战争、抗美援朝等历史时期，军人本色始终不改的故事。李云龙是一个叱咤风云、百战沙场的职业军人，是一个在战火中成长起来的传奇英雄。他率领的独立团英勇善战，嗷嗷叫，打遍了太行山区，荣立过无数战功。",
      "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/liangjian.png",
      "dramaType": "TV",
      "country": "CN",
      "totalEpisodes": 30,
      "isCompleted": true,
      "releaseDate": "2005-09-11T15:00:00Z",
      "viewCount": "29",
      "createdAt": "2026-01-01T09:35:41Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    {
      "id": "2",
      "titleCn": "庆余年2",
      "titleOriginal": "庆余年 第二季",
      "description": "范闲在庆帝的授意下赴北齐执行秘密任务，他既要完成任务，又要寻找母亲叶轻眉的遗迹和真相。经历北齐之行后，范闲对庆国朝堂有了更深的认识，也开始了新的布局。",
      "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/qingyunian2_/season01/qingyunian2.png",
      "dramaType": "TV",
      "country": "CN",
      "totalEpisodes": 36,
      "isCompleted": true,
      "releaseDate": "2024-05-15T15:00:00Z",
      "viewCount": "15",
      "createdAt": "2026-01-01T12:22:48Z",
      "updatedAt": "2026-04-09T09:07:40Z"
    },
    {
      "id": "3",
      "titleCn": "庆余年",
      "titleOriginal": "庆余年",
      "description": "该剧讲述一个身世神秘的少年范闲，自海边小城初出茅庐，历经家族、市井、江湖、庙堂种种考验的传奇故事。在神秘费老和一位蒙眼守护者五竹的指导下，范闲精通药性药理，修炼道中真气并精进武艺。",
      "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/qingyunian_/season01/qingyunian.png",
      "dramaType": "TV",
      "country": "CN",
      "totalEpisodes": 46,
      "isCompleted": true,
      "releaseDate": "2019-11-25T15:00:00Z",
      "viewCount": "6",
      "createdAt": "2026-01-03T06:46:09Z",
      "updatedAt": "2026-04-09T11:23:00Z"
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
        "id": "2",
        "titleCn": "庆余年2",
        "titleOriginal": "庆余年 第二季",
        "description": "范闲在庆帝的授意下赴北齐执行秘密任务，他既要完成任务，又要寻找母亲叶轻眉的遗迹和真相。经历北齐之行后，范闲对庆国朝堂有了更深的认识，也开始了新的布局。",
        "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/qingyunian2_/season01/qingyunian2.png",
        "dramaType": "TV",
        "country": "CN",
        "totalEpisodes": 36,
        "isCompleted": true,
        "releaseDate": "2024-05-15T15:00:00Z",
        "viewCount": "15",
        "createdAt": "2026-01-01T12:22:48Z",
        "updatedAt": "2026-04-09T09:07:40Z"
      },
      {
        "id": "4",
        "titleCn": "大明风华",
        "titleOriginal": "大明风华",
        "description": "明朝建文四年，朱棣率兵攻下帝都应天，御史大夫景清夫妻罹难，长女若微被副将孙愚所救，次女蔓茵为太子朱高炽所救。骨肉同胞，一在宫中，一在江湖，同时长大。本剧讲述了明朝初年，孙若微历经五帝六朝的故事。",
        "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/damingfenghua_/season01/damingfenghua.png",
        "dramaType": "TV",
        "country": "CN",
        "totalEpisodes": 64,
        "isCompleted": true,
        "releaseDate": "2019-12-16T15:00:00Z",
        "viewCount": "7",
        "createdAt": "2026-01-03T06:46:09Z",
        "updatedAt": "2026-04-11T10:39:44Z"
      },
      {
        "id": "3",
        "titleCn": "庆余年",
        "titleOriginal": "庆余年",
        "description": "该剧讲述一个身世神秘的少年范闲，自海边小城初出茅庐，历经家族、市井、江湖、庙堂种种考验的传奇故事。在神秘费老和一位蒙眼守护者五竹的指导下，范闲精通药性药理，修炼道中真气并精进武艺。",
        "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/qingyunian_/season01/qingyunian.png",
        "dramaType": "TV",
        "country": "CN",
        "totalEpisodes": 46,
        "isCompleted": true,
        "releaseDate": "2019-11-25T15:00:00Z",
        "viewCount": "6",
        "createdAt": "2026-01-03T06:46:09Z",
        "updatedAt": "2026-04-09T11:23:00Z"
      }
    ],
    "total": "4",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 4. `ListByType` ✅

**说明**: 按类型筛选

**Request**:
```json
{"dramaType": "日剧", "page": 1, "pageSize": 3}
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

## 5. `ListByCountry` ✅

**说明**: 按国家筛选 (drama 独有)

**Request**:
```json
{"country": "日本", "page": 1, "pageSize": 3}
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

## 6. `ListByYear` ✅

**说明**: 按发行年筛选 (YEAR 函数)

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
        "id": "2",
        "titleCn": "庆余年2",
        "titleOriginal": "庆余年 第二季",
        "description": "范闲在庆帝的授意下赴北齐执行秘密任务，他既要完成任务，又要寻找母亲叶轻眉的遗迹和真相。经历北齐之行后，范闲对庆国朝堂有了更深的认识，也开始了新的布局。",
        "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/qingyunian2_/season01/qingyunian2.png",
        "dramaType": "TV",
        "country": "CN",
        "totalEpisodes": 36,
        "isCompleted": true,
        "releaseDate": "2024-05-15T15:00:00Z",
        "viewCount": "15",
        "createdAt": "2026-01-01T12:22:48Z",
        "updatedAt": "2026-04-09T09:07:40Z"
      }
    ],
    "total": "1",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 7. `SearchByKeyword` ✅

**说明**: 跨 title_cn + title_original 搜索

**Request**:
```json
{"keyword": "a", "page": 1, "pageSize": 3}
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
        "id": "1",
        "titleCn": "亮剑",
        "titleOriginal": "亮剑",
        "description": "讲述了革命军人李云龙历经抗日战争、解放战争、抗美援朝等历史时期，军人本色始终不改的故事。李云龙是一个叱咤风云、百战沙场的职业军人，是一个在战火中成长起来的传奇英雄。他率领的独立团英勇善战，嗷嗷叫，打遍了太行山区，荣立过无数战功。",
        "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/liangjian.png",
        "dramaType": "TV",
        "country": "CN",
        "totalEpisodes": 30,
        "isCompleted": true,
        "releaseDate": "2005-09-11T15:00:00Z",
        "viewCount": "29",
        "createdAt": "2026-01-01T09:35:41Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      },
      {
        "id": "2",
        "titleCn": "庆余年2",
        "titleOriginal": "庆余年 第二季",
        "description": "范闲在庆帝的授意下赴北齐执行秘密任务，他既要完成任务，又要寻找母亲叶轻眉的遗迹和真相。经历北齐之行后，范闲对庆国朝堂有了更深的认识，也开始了新的布局。",
        "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/qingyunian2_/season01/qingyunian2.png",
        "dramaType": "TV",
        "country": "CN",
        "totalEpisodes": 36,
        "isCompleted": true,
        "releaseDate": "2024-05-15T15:00:00Z",
        "viewCount": "15",
        "createdAt": "2026-01-01T12:22:48Z",
        "updatedAt": "2026-04-09T09:07:40Z"
      },
      {
        "id": "4",
        "titleCn": "大明风华",
        "titleOriginal": "大明风华",
        "description": "明朝建文四年，朱棣率兵攻下帝都应天，御史大夫景清夫妻罹难，长女若微被副将孙愚所救，次女蔓茵为太子朱高炽所救。骨肉同胞，一在宫中，一在江湖，同时长大。本剧讲述了明朝初年，孙若微历经五帝六朝的故事。",
        "coverUrl": "https://s3-static.bukahou.com/videos/drama_hls/damingfenghua_/season01/damingfenghua.png",
        "dramaType": "TV",
        "country": "CN",
        "totalEpisodes": 64,
        "isCompleted": true,
        "releaseDate": "2019-12-16T15:00:00Z",
        "viewCount": "7",
        "createdAt": "2026-01-03T06:46:09Z",
        "updatedAt": "2026-04-11T10:39:44Z"
      }
    ],
    "total": "4",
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

## 10. `ListByFilter` ✅

**说明**: 组合筛选 (country + tags)

**Request**:
```json
{"country": "日本", "tagIds": [1], "page": 1, "pageSize": 3}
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

## 11. `ListEpisodeURLs` ✅

**说明**: 按 total_episodes 动态生成集 URL 列表

**Request**:
```json
{"dramaId": 1}
```

**Response**:
```json
{
  "episodes": [
    {
      "episodeNum": 1,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/01/index.m3u8"
    },
    {
      "episodeNum": 2,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/02/index.m3u8"
    },
    {
      "episodeNum": 3,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/03/index.m3u8"
    },
    {
      "episodeNum": 4,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/04/index.m3u8"
    },
    {
      "episodeNum": 5,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/05/index.m3u8"
    },
    {
      "episodeNum": 6,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/06/index.m3u8"
    },
    {
      "episodeNum": 7,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/07/index.m3u8"
    },
    {
      "episodeNum": 8,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/08/index.m3u8"
    },
    {
      "episodeNum": 9,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/09/index.m3u8"
    },
    {
      "episodeNum": 10,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/10/index.m3u8"
    },
    {
      "episodeNum": 11,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/11/index.m3u8"
    },
    {
      "episodeNum": 12,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/12/index.m3u8"
    },
    {
      "episodeNum": 13,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/13/index.m3u8"
    },
    {
      "episodeNum": 14,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/14/index.m3u8"
    },
    {
      "episodeNum": 15,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/15/index.m3u8"
    },
    {
      "episodeNum": 16,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/16/index.m3u8"
    },
    {
      "episodeNum": 17,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/17/index.m3u8"
    },
    {
      "episodeNum": 18,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/18/index.m3u8"
    },
    {
      "episodeNum": 19,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/19/index.m3u8"
    },
    {
      "episodeNum": 20,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/20/index.m3u8"
    },
    {
      "episodeNum": 21,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/21/index.m3u8"
    },
    {
      "episodeNum": 22,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/22/index.m3u8"
    },
    {
      "episodeNum": 23,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/23/index.m3u8"
    },
    {
      "episodeNum": 24,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/24/index.m3u8"
    },
    {
      "episodeNum": 25,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/25/index.m3u8"
    },
    {
      "episodeNum": 26,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/26/index.m3u8"
    },
    {
      "episodeNum": 27,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/27/index.m3u8"
    },
    {
      "episodeNum": 28,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/28/index.m3u8"
    },
    {
      "episodeNum": 29,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/29/index.m3u8"
    },
    {
      "episodeNum": 30,
      "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/30/index.m3u8"
    }
  ]
}
```

---

## 12. `GetEpisodeURL` ✅

**说明**: 取指定集 URL

**Request**:
```json
{"dramaId": 1, "episodeNum": 1}
```

**Response**:
```json
{
  "episode": {
    "episodeNum": 1,
    "url": "https://s3-static.bukahou.com/videos/drama_hls/liangjian_/season01/01/index.m3u8"
  }
}
```

---

## 13. `GetTagIDs` ✅

**说明**: 取关联 tag ID 列表

**Request**:
```json
{"dramaId": 1}
```

**Response**:
```json
{
  "tagIds": [
    "33",
    "34",
    "35"
  ]
}
```

---

## 14. `IncrementViewCount` ✅

**说明**: 播放 +1

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---

## 15. `IncrementFavoriteCount` ✅

**说明**: 收藏 +1

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---

## 16. `DecrementFavoriteCount` ✅

**说明**: 取消收藏 -1 (保底 0)

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---

## 17. `ListUsedTagIDs` ✅

**说明**: 取所有被【至少一部 drama 关联】过的 tag_id (去重)。题材筛选器用, 区别于按 tag_type 取的全量字典 (含未被任何 drama 使用的预留标签)。无入参 — `drama_tags` 全表聚合。

**Request**:
```json
{}
```

**Response**:
```json
{
  "tagIds": [
    "33",
    "34",
    "35",
    "43",
    "97",
    "98",
    "48",
    "99"
  ]
}
```

---

## 18. `ListUsedCountries` ✅

**说明**: 取所有【至少有一部 drama】的 country code (去重)。地区筛选器用, 替代前端硬编码国家列表。无入参 — `drama` 主表 country 列 (idx_country 松散索引扫描)。

**Request**:
```json
{}
```

**Response**:
```json
{
  "countries": [
    "CN"
  ]
}
```

---
