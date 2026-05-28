# tag — RPC 响应实测数据

> Service: `media.tag.v1.TagService`
> RPC 数: 3
> 数据源: 本地 MySQL `geass_v2`

---

## 1. `ListAll` ✅

**说明**: 全量取标签字典 (~99 条, 前端启动时缓存用)

**Request**:
```json
{}
```

**Response**:
```json
{
  "items": [
    {
      "id": "1",
      "name": "战斗",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "2",
      "name": "恋爱",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "3",
      "name": "后宫",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "4",
      "name": "校园",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "5",
      "name": "异世界",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "6",
      "name": "日常",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "7",
      "name": "治愈",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "8",
      "name": "催泪",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "9",
      "name": "悬疑",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "10",
      "name": "恐怖",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "11",
      "name": "热血",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "12",
      "name": "搞笑",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "13",
      "name": "科幻",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "14",
      "name": "奇幻",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "15",
      "name": "机甲",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "16",
      "name": "运动",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "17",
      "name": "音乐",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "18",
      "name": "偶像",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "19",
      "name": "美食",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "20",
      "name": "穿越",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "21",
      "name": "公路片",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "22",
      "name": "百合",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "23",
      "name": "耽美",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "24",
      "name": "推理",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "25",
      "name": "剧情",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "26",
      "name": "冒险",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "27",
      "name": "超自然",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "28",
      "name": "轻小说改",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "29",
      "name": "漫画改",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "30",
      "name": "游戏改",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "31",
      "name": "原创",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "32",
      "name": "小说改",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "33",
      "name": "战争",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "34",
      "name": "历史",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "35",
      "name": "军旅",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "36",
      "name": "谍战",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "37",
      "name": "年代",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "38",
      "name": "都市",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "39",
      "name": "家庭",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "40",
      "name": "言情",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "41",
      "name": "武侠",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "42",
      "name": "仙侠",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "43",
      "name": "古装",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "44",
      "name": "刑侦",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "45",
      "name": "职场",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "46",
      "name": "青春",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "47",
      "name": "励志",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "48",
      "name": "喜剧",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "49",
      "name": "国产",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "50",
      "name": "日剧",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "51",
      "name": "韩剧",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "52",
      "name": "美剧",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "53",
      "name": "巨乳",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "54",
      "name": "美乳",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "55",
      "name": "スレンダー",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "56",
      "name": "むっちり",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "57",
      "name": "人妻",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "58",
      "name": "痴女",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "59",
      "name": "素人",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "60",
      "name": "OL",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "61",
      "name": "女教師",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "62",
      "name": "ナース",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "63",
      "name": "メイド",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "64",
      "name": "中出し",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "65",
      "name": "顔射",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "66",
      "name": "3P",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "67",
      "name": "乱交",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "68",
      "name": "潮吹き",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "69",
      "name": "フェラ",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "70",
      "name": "制服",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "71",
      "name": "コスプレ",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "72",
      "name": "水着",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "73",
      "name": "ランジェリー",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "74",
      "name": "デビュー",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "75",
      "name": "専属",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "76",
      "name": "ベスト",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "77",
      "name": "NTR",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "78",
      "name": "近親",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "79",
      "name": "催眠",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "80",
      "name": "ギャル",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "81",
      "name": "触手",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "82",
      "name": "モンスター",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "83",
      "name": "調教",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "84",
      "name": "凌辱",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "85",
      "name": "和姦",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "86",
      "name": "百合",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "87",
      "name": "ロリ",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "88",
      "name": "爆乳",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "89",
      "name": "サキュバス",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "90",
      "name": "エルフ",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "91",
      "name": "女騎士",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "92",
      "name": "ファンタジー",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "93",
      "name": "人妻",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "94",
      "name": "学園",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "95",
      "name": "巨乳",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "96",
      "name": "異世界",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "97",
      "name": "权谋",
      "tagType": "drama",
      "createdAt": "2026-04-09T09:09:13Z"
    },
    {
      "id": "98",
      "name": "剧情",
      "tagType": "drama",
      "createdAt": "2026-04-09T09:09:13Z"
    },
    {
      "id": "99",
      "name": "悬疑",
      "tagType": "drama",
      "createdAt": "2026-04-09T09:09:13Z"
    }
  ]
}
```

---

## 2. `ListByType` ✅

**说明**: 按类型筛选 — anime (32 条)

**Request**:
```json
{"tagType": "anime"}
```

**Response**:
```json
{
  "items": [
    {
      "id": "1",
      "name": "战斗",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "2",
      "name": "恋爱",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "3",
      "name": "后宫",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "4",
      "name": "校园",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "5",
      "name": "异世界",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "6",
      "name": "日常",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "7",
      "name": "治愈",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "8",
      "name": "催泪",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "9",
      "name": "悬疑",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "10",
      "name": "恐怖",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "11",
      "name": "热血",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "12",
      "name": "搞笑",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "13",
      "name": "科幻",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "14",
      "name": "奇幻",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "15",
      "name": "机甲",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "16",
      "name": "运动",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "17",
      "name": "音乐",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "18",
      "name": "偶像",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "19",
      "name": "美食",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "20",
      "name": "穿越",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "21",
      "name": "公路片",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "22",
      "name": "百合",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "23",
      "name": "耽美",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "24",
      "name": "推理",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "25",
      "name": "剧情",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "26",
      "name": "冒险",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "27",
      "name": "超自然",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "28",
      "name": "轻小说改",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "29",
      "name": "漫画改",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "30",
      "name": "游戏改",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "31",
      "name": "原创",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "32",
      "name": "小说改",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    }
  ]
}
```

---

## 3. `ListByType` ✅

**说明**: 按类型筛选 — drama (23 条)

**Request**:
```json
{"tagType": "drama"}
```

**Response**:
```json
{
  "items": [
    {
      "id": "33",
      "name": "战争",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "34",
      "name": "历史",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "35",
      "name": "军旅",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "36",
      "name": "谍战",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "37",
      "name": "年代",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "38",
      "name": "都市",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "39",
      "name": "家庭",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "40",
      "name": "言情",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "41",
      "name": "武侠",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "42",
      "name": "仙侠",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "43",
      "name": "古装",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "44",
      "name": "刑侦",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "45",
      "name": "职场",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "46",
      "name": "青春",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "47",
      "name": "励志",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "48",
      "name": "喜剧",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "49",
      "name": "国产",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "50",
      "name": "日剧",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "51",
      "name": "韩剧",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "52",
      "name": "美剧",
      "tagType": "drama",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "97",
      "name": "权谋",
      "tagType": "drama",
      "createdAt": "2026-04-09T09:09:13Z"
    },
    {
      "id": "98",
      "name": "剧情",
      "tagType": "drama",
      "createdAt": "2026-04-09T09:09:13Z"
    },
    {
      "id": "99",
      "name": "悬疑",
      "tagType": "drama",
      "createdAt": "2026-04-09T09:09:13Z"
    }
  ]
}
```

---

## 4. `ListByType` ✅

**说明**: 按类型筛选 — av (24 条)

**Request**:
```json
{"tagType": "av"}
```

**Response**:
```json
{
  "items": [
    {
      "id": "53",
      "name": "巨乳",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "54",
      "name": "美乳",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "55",
      "name": "スレンダー",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "56",
      "name": "むっちり",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "57",
      "name": "人妻",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "58",
      "name": "痴女",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "59",
      "name": "素人",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "60",
      "name": "OL",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "61",
      "name": "女教師",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "62",
      "name": "ナース",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "63",
      "name": "メイド",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "64",
      "name": "中出し",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "65",
      "name": "顔射",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "66",
      "name": "3P",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "67",
      "name": "乱交",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "68",
      "name": "潮吹き",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "69",
      "name": "フェラ",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "70",
      "name": "制服",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "71",
      "name": "コスプレ",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "72",
      "name": "水着",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "73",
      "name": "ランジェリー",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "74",
      "name": "デビュー",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "75",
      "name": "専属",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "76",
      "name": "ベスト",
      "tagType": "av",
      "createdAt": "2026-04-09T08:12:01Z"
    }
  ]
}
```

---

## 5. `ListByType` ✅

**说明**: 按类型筛选 — lifan / uraanime (20 条, 历史命名)

**Request**:
```json
{"tagType": "lifan"}
```

**Response**:
```json
{
  "items": [
    {
      "id": "77",
      "name": "NTR",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "78",
      "name": "近親",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "79",
      "name": "催眠",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "80",
      "name": "ギャル",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "81",
      "name": "触手",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "82",
      "name": "モンスター",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "83",
      "name": "調教",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "84",
      "name": "凌辱",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "85",
      "name": "和姦",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "86",
      "name": "百合",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "87",
      "name": "ロリ",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "88",
      "name": "爆乳",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "89",
      "name": "サキュバス",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "90",
      "name": "エルフ",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "91",
      "name": "女騎士",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "92",
      "name": "ファンタジー",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "93",
      "name": "人妻",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "94",
      "name": "学園",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "95",
      "name": "巨乳",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    },
    {
      "id": "96",
      "name": "異世界",
      "tagType": "lifan",
      "createdAt": "2026-04-09T08:33:31Z"
    }
  ]
}
```

---

## 6. `ListByIDs` ✅

**说明**: 批量取 — 跨服务调用 (gateway 拼装 detail 翻译 tagIds)

**Request**:
```json
{"ids": [1, 3, 5, 18, 21]}
```

**Response**:
```json
{
  "items": [
    {
      "id": "1",
      "name": "战斗",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "3",
      "name": "后宫",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "5",
      "name": "异世界",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "18",
      "name": "偶像",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    },
    {
      "id": "21",
      "name": "公路片",
      "tagType": "anime",
      "createdAt": "2026-04-09T08:12:01Z"
    }
  ]
}
```

---
