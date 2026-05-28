# album — RPC 响应实测数据

> Service: `media.album.v1.AlbumService`
> RPC 数: 18
> 数据源: 本地 MySQL `geass_v2`

---

## 1. `GetByID` ✅

**说明**: 按 ID 取专辑详情 (含 tracks 完整列表)

**Request**:
```json
{"id": 1}
```

**Response**:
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
      "description": "本兮专辑《溺爱》",
      "playCount": "3",
      "createdAt": "2025-10-23T07:35:47Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    "tracks": [
      {
        "id": "1",
        "albumId": "1",
        "title": "20分钟",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/20_fen_zhong.mp3",
        "trackNum": 1,
        "playCount": "3",
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "2",
        "albumId": "1",
        "title": "会不会",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/hui_bu_hui.mp3",
        "trackNum": 2,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "3",
        "albumId": "1",
        "title": "I Miss U",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/imissu.mp3",
        "trackNum": 3,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "4",
        "albumId": "1",
        "title": "某个心跳",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/mou_ge_xin_tiao.mp3",
        "trackNum": 4,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "5",
        "albumId": "1",
        "title": "溺爱",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/ni_ai.mp3",
        "trackNum": 5,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "6",
        "albumId": "1",
        "title": "让寂寞别走",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/rang_ji_mo_bie_zou.mp3",
        "trackNum": 6,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "7",
        "albumId": "1",
        "title": "天都黑了",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/tian_dou_hei_le.mp3",
        "trackNum": 7,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "8",
        "albumId": "1",
        "title": "我不说",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/wo_bu_shuo.mp3",
        "trackNum": 8,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "9",
        "albumId": "1",
        "title": "我想要的音乐到底该是什么风格",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/wo_xiang_yao_de_yin_yue.mp3",
        "trackNum": 9,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "10",
        "albumId": "1",
        "title": "一个人也不错",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/yi_ge_ren_ye_bu_cuo.mp3",
        "trackNum": 10,
        "createdAt": "2025-10-23T07:36:28Z"
      },
      {
        "id": "11",
        "albumId": "1",
        "title": "一厘米之外",
        "url": "https://s3-static.bukahou.com/Music/benxi/niai/yi_li_mi_zhi_wai.mp3",
        "trackNum": 11,
        "createdAt": "2025-10-23T07:36:28Z"
      }
    ]
  }
}
```

---

## 2. `ListByIDs` ✅

**说明**: 批量取专辑主体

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
      "title": "溺爱",
      "artist": "本兮",
      "category": "流行",
      "coverUrl": "https://s3-static.bukahou.com/Music/benxi/niai/ni_ai.jpg",
      "totalTracks": 11,
      "description": "本兮专辑《溺爱》",
      "playCount": "3",
      "createdAt": "2025-10-23T07:35:47Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    {
      "id": "2",
      "title": "Run Away",
      "artist": "本兮",
      "category": "流行",
      "coverUrl": "https://s3-static.bukahou.com/Music/benxi/run away/run-away.jpg",
      "totalTracks": 10,
      "description": "本兮专辑《Run Away》",
      "createdAt": "2025-10-23T07:39:03Z",
      "updatedAt": "2025-10-23T07:39:03Z"
    },
    {
      "id": "3",
      "title": "本兮单曲",
      "artist": "本兮",
      "category": "流行",
      "coverUrl": "https://s3-static.bukahou.com/Music/benxi/danqu/benxidanqu.jpg",
      "totalTracks": 9,
      "description": "本兮未收录专辑的单曲合集",
      "createdAt": "2025-10-23T07:41:07Z",
      "updatedAt": "2025-10-23T07:41:07Z"
    }
  ]
}
```

---

## 3. `ListAll` ✅

**说明**: 全量分页 (按 created_at DESC)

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
        "id": "82",
        "title": "将心比心",
        "artist": "许嵩",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/jiang_xin_bi_xin.jpg",
        "totalTracks": 1,
        "description": "许嵩感性作品《将心比心》。",
        "createdAt": "2025-10-23T08:34:33Z",
        "updatedAt": "2025-10-23T08:34:33Z"
      },
      {
        "id": "83",
        "title": "今念咏",
        "artist": "许嵩",
        "category": "古风",
        "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/jin_nian_yong.jpg",
        "totalTracks": 1,
        "description": "古典诗意之作《今念咏》。",
        "createdAt": "2025-10-23T08:34:33Z",
        "updatedAt": "2025-10-23T08:34:33Z"
      },
      {
        "id": "84",
        "title": "绝代风华",
        "artist": "许嵩",
        "category": "古风",
        "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/jue_dai_feng_hua.jpg",
        "totalTracks": 1,
        "description": "倾城倾国主题曲《绝代风华》。",
        "createdAt": "2025-10-23T08:34:33Z",
        "updatedAt": "2025-10-23T08:34:33Z"
      }
    ],
    "total": "74",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 4. `ListByCategory` ✅

**说明**: 按类别筛选 (流行/古风/动漫)

**Request**:
```json
{"category": "流行", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "87",
        "title": "没想到",
        "artist": "许嵩",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/mei_xiang_dao.jpg",
        "totalTracks": 1,
        "description": "旋律轻快的情歌《没想到》。",
        "createdAt": "2025-10-23T08:34:33Z",
        "updatedAt": "2025-10-23T08:34:33Z"
      },
      {
        "id": "82",
        "title": "将心比心",
        "artist": "许嵩",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/jiang_xin_bi_xin.jpg",
        "totalTracks": 1,
        "description": "许嵩感性作品《将心比心》。",
        "createdAt": "2025-10-23T08:34:33Z",
        "updatedAt": "2025-10-23T08:34:33Z"
      },
      {
        "id": "80",
        "title": "蝴蝶的时间",
        "artist": "许嵩",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/hu_die_de_shi_jian.jpg",
        "totalTracks": 1,
        "description": "浪漫单曲《蝴蝶的时间》。",
        "createdAt": "2025-10-23T08:34:33Z",
        "updatedAt": "2025-10-23T08:34:33Z"
      }
    ],
    "total": "58",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 5. `SearchByArtist` ✅

**说明**: 按艺术家模糊搜索

**Request**:
```json
{"artist": "本兮", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "1",
        "title": "溺爱",
        "artist": "本兮",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/benxi/niai/ni_ai.jpg",
        "totalTracks": 11,
        "description": "本兮专辑《溺爱》",
        "playCount": "3",
        "createdAt": "2025-10-23T07:35:47Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      },
      {
        "id": "16",
        "title": "未成年",
        "artist": "本兮",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/benxi/danzhuanji/wei_cheng_nian.jpg",
        "totalTracks": 1,
        "description": "本兮单曲《未成年》",
        "createdAt": "2025-10-23T07:46:47Z",
        "updatedAt": "2025-10-23T07:46:47Z"
      },
      {
        "id": "17",
        "title": "我梦见我梦见我",
        "artist": "本兮",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/benxi/danzhuanji/wo_meng_jian_wo_meng_jian_wo.jpg",
        "totalTracks": 1,
        "description": "本兮单曲《我梦见我梦见我》",
        "createdAt": "2025-10-23T07:46:47Z",
        "updatedAt": "2025-10-23T07:46:47Z"
      }
    ],
    "total": "23",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 6. `SearchByTitle` ✅

**说明**: 按专辑名模糊搜索

**Request**:
```json
{"title": "我", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "17",
        "title": "我梦见我梦见我",
        "artist": "本兮",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/benxi/danzhuanji/wo_meng_jian_wo_meng_jian_wo.jpg",
        "totalTracks": 1,
        "description": "本兮单曲《我梦见我梦见我》",
        "createdAt": "2025-10-23T07:46:47Z",
        "updatedAt": "2025-10-23T07:46:47Z"
      }
    ],
    "total": "1",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 7. `ListByOrder` ✅

**说明**: 按播放量排序

**Request**:
```json
{"orderBy": "ORDER_FIELD_PLAY_COUNT", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "1",
        "title": "溺爱",
        "artist": "本兮",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/benxi/niai/ni_ai.jpg",
        "totalTracks": 11,
        "description": "本兮专辑《溺爱》",
        "playCount": "3",
        "createdAt": "2025-10-23T07:35:47Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      },
      {
        "id": "75",
        "title": "爱情里的眼泪",
        "artist": "许嵩",
        "category": "流行",
        "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/ai_qing_li_de_yan_lei.jpg",
        "totalTracks": 1,
        "description": "许嵩原创单曲《爱情里的眼泪》。",
        "createdAt": "2025-10-23T08:34:33Z",
        "updatedAt": "2025-10-23T08:34:33Z"
      },
      {
        "id": "76",
        "title": "半城烟沙",
        "artist": "许嵩",
        "category": "古风",
        "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/ban_cheng_yan_sha.jpg",
        "totalTracks": 1,
        "description": "许嵩代表作之一，古风名曲《半城烟沙》。",
        "createdAt": "2025-10-23T08:34:33Z",
        "updatedAt": "2025-10-23T08:34:33Z"
      }
    ],
    "total": "74",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 8. `RandomAlbums` ✅

**说明**: 随机推荐专辑 (ORDER BY RAND())

**Request**:
```json
{"limit": 3}
```

**Response**:
```json
{
  "items": [
    {
      "id": "79",
      "title": "花萍生",
      "artist": "许嵩",
      "category": "古风",
      "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/hua_ping_sheng.jpg",
      "totalTracks": 1,
      "description": "古风意境歌曲《花萍生》。",
      "createdAt": "2025-10-23T08:34:33Z",
      "updatedAt": "2025-10-23T08:34:33Z"
    },
    {
      "id": "76",
      "title": "半城烟沙",
      "artist": "许嵩",
      "category": "古风",
      "coverUrl": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/ban_cheng_yan_sha.jpg",
      "totalTracks": 1,
      "description": "许嵩代表作之一，古风名曲《半城烟沙》。",
      "createdAt": "2025-10-23T08:34:33Z",
      "updatedAt": "2025-10-23T08:34:33Z"
    },
    {
      "id": "13",
      "title": "情话",
      "artist": "本兮",
      "category": "流行",
      "coverUrl": "https://s3-static.bukahou.com/Music/benxi/danzhuanji/qing_hua.jpg",
      "totalTracks": 1,
      "description": "本兮单曲《情话》",
      "createdAt": "2025-10-23T07:46:47Z",
      "updatedAt": "2025-10-23T07:46:47Z"
    }
  ]
}
```

---

## 9. `IncrementPlayCount` ✅

**说明**: 专辑播放 +1

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---

## 10. `IncrementFavoriteCount` ✅

**说明**: 专辑收藏 +1

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---

## 11. `DecrementFavoriteCount` ✅

**说明**: 专辑取消收藏 -1 (保底 0)

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---

## 12. `GetTrackByID` ✅

**说明**: 按 ID 取曲目详情 (含所属 album)

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{
  "detail": {
    "track": {
      "id": "1",
      "albumId": "1",
      "title": "20分钟",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/20_fen_zhong.mp3",
      "trackNum": 1,
      "playCount": "3",
      "createdAt": "2025-10-23T07:36:28Z"
    },
    "album": {
      "id": "1",
      "title": "溺爱",
      "artist": "本兮",
      "category": "流行",
      "coverUrl": "https://s3-static.bukahou.com/Music/benxi/niai/ni_ai.jpg",
      "totalTracks": 11,
      "description": "本兮专辑《溺爱》",
      "playCount": "4",
      "createdAt": "2025-10-23T07:35:47Z",
      "updatedAt": "2026-05-18T04:51:49Z"
    }
  }
}
```

---

## 13. `ListTracksByAlbumID` ✅

**说明**: 取某专辑所有曲目 (按 track_num 升序)

**Request**:
```json
{"albumId": 1}
```

**Response**:
```json
{
  "tracks": [
    {
      "id": "1",
      "albumId": "1",
      "title": "20分钟",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/20_fen_zhong.mp3",
      "trackNum": 1,
      "playCount": "3",
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "2",
      "albumId": "1",
      "title": "会不会",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/hui_bu_hui.mp3",
      "trackNum": 2,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "3",
      "albumId": "1",
      "title": "I Miss U",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/imissu.mp3",
      "trackNum": 3,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "4",
      "albumId": "1",
      "title": "某个心跳",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/mou_ge_xin_tiao.mp3",
      "trackNum": 4,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "5",
      "albumId": "1",
      "title": "溺爱",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/ni_ai.mp3",
      "trackNum": 5,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "6",
      "albumId": "1",
      "title": "让寂寞别走",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/rang_ji_mo_bie_zou.mp3",
      "trackNum": 6,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "7",
      "albumId": "1",
      "title": "天都黑了",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/tian_dou_hei_le.mp3",
      "trackNum": 7,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "8",
      "albumId": "1",
      "title": "我不说",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/wo_bu_shuo.mp3",
      "trackNum": 8,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "9",
      "albumId": "1",
      "title": "我想要的音乐到底该是什么风格",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/wo_xiang_yao_de_yin_yue.mp3",
      "trackNum": 9,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "10",
      "albumId": "1",
      "title": "一个人也不错",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/yi_ge_ren_ye_bu_cuo.mp3",
      "trackNum": 10,
      "createdAt": "2025-10-23T07:36:28Z"
    },
    {
      "id": "11",
      "albumId": "1",
      "title": "一厘米之外",
      "url": "https://s3-static.bukahou.com/Music/benxi/niai/yi_li_mi_zhi_wai.mp3",
      "trackNum": 11,
      "createdAt": "2025-10-23T07:36:28Z"
    }
  ]
}
```

---

## 14. `SearchTracksByTitle` ✅

**说明**: 按曲目名模糊搜索

**Request**:
```json
{"title": "我", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "180",
        "albumId": "40",
        "title": "如此懦弱的我",
        "url": "https://s3-static.bukahou.com/Music/xuliang/qing_hua/ru_ci_nuo_ruo_de_wo.mp3",
        "trackNum": 9,
        "createdAt": "2025-10-23T08:09:52Z"
      },
      {
        "id": "243",
        "albumId": "47",
        "title": "我无所谓",
        "url": "https://s3-static.bukahou.com/Music/xusong/xun_wu_qi_shi/wo_wu_suo_wei.mp3",
        "trackNum": 7,
        "createdAt": "2025-10-23T08:25:32Z"
      },
      {
        "id": "287",
        "albumId": "49",
        "title": "我的Baby",
        "url": "https://s3-static.bukahou.com/Music/xusong/danqu/wo_de_baby.mp3",
        "trackNum": 34,
        "createdAt": "2025-10-23T08:28:08Z"
      }
    ],
    "total": "13",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 15. `RandomTracks` ✅

**说明**: 随机推荐曲目

**Request**:
```json
{"limit": 3}
```

**Response**:
```json
{
  "tracks": [
    {
      "id": "308",
      "albumId": "87",
      "title": "没想到",
      "url": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/mei_xiang_dao.mp3",
      "trackNum": 1,
      "createdAt": "2025-10-23T08:34:39Z"
    },
    {
      "id": "229",
      "albumId": "46",
      "title": "大千世界",
      "url": "https://s3-static.bukahou.com/Music/xusong/xun_bao_you_xi/da_qian_shi_jie.mp3",
      "trackNum": 2,
      "createdAt": "2025-10-23T08:16:46Z"
    },
    {
      "id": "304",
      "albumId": "83",
      "title": "今念咏",
      "url": "https://s3-static.bukahou.com/Music/xusong/danzhuanji/jin_nian_yong.mp3",
      "trackNum": 1,
      "createdAt": "2025-10-23T08:34:39Z"
    }
  ]
}
```

---

## 16. `IncrementTrackPlayCount` ✅

**说明**: 单曲播放 +1

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---

## 17. `IncrementTrackFavoriteCount` ✅

**说明**: 单曲收藏 +1

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---

## 18. `DecrementTrackFavoriteCount` ✅

**说明**: 单曲取消收藏 -1 (保底 0)

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{}
```

---
