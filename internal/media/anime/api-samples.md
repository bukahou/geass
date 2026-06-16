# anime — RPC 响应实测数据

> Service: `media.anime.v1.AnimeService`
> RPC 数: 18
> 数据源: 本地 MySQL `geass_v2`

---

## 1. `GetByID` ✅

**说明**: 按 ID 取详情 (含 episodes + tag IDs)

**Request**:
```json
{"id": 1}
```

**Response**:
```json
{
  "detail": {
    "anime": {
      "id": "1",
      "titleCn": "为美好的世界献上祝福！3",
      "titleJp": "この素晴らしい世界に祝福を！３",
      "titleEn": "KonoSuba: God's Blessing on This Wonderful World! 3",
      "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲームを愛するひきこもりの佐藤和真（カズマ）は、ひょんなことから、女神アクアを道連れに異世界へ転生する。\r\n冒険者生活や勇者への憧れに胸を高鳴らせたのも束の間、転生したカズマには厄介なことばかり降りかかる。\r\nトラブルメーカーの駄女神・アクア、中二病をこじらせた魔法使い・めぐみん、妄想ノンストップな女騎士・ダクネスという、能力だけは高いのにとんでもなく残念な３人とパーティを組むことになったり、魔王軍幹部を討伐したり、王女様の遊び相手になったり、たまに死んだり……。\r\nこのお話は、そんなカズマと仲間たちの冒険のひと幕――",
      "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kono-Subarashii-Sekai-S3.jpg",
      "animeType": "TV",
      "totalEpisodes": 11,
      "isCompleted": true,
      "studio": "Drive",
      "director": "安部祐二郎",
      "releaseDate": "2025-04-24T15:00:00Z",
      "season": "2025春",
      "viewCount": "31",
      "favoriteCount": "10",
      "createdAt": "2025-12-31T06:37:43Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    "episodes": [
      {
        "episode": {
          "id": "1",
          "animeId": "1",
          "episodeNum": 1,
          "title": "この明るい未来に祝杯を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/01/index.m3u8"
      },
      {
        "episode": {
          "id": "2",
          "animeId": "1",
          "episodeNum": 2,
          "title": "この笑わない少女に微笑みを！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/02/index.m3u8"
      },
      {
        "episode": {
          "id": "3",
          "animeId": "1",
          "episodeNum": 3,
          "title": "この賢しい少女に再教育を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/03/index.m3u8"
      },
      {
        "episode": {
          "id": "4",
          "animeId": "1",
          "episodeNum": 4,
          "title": "このイケメン義賊に天誅を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/04/index.m3u8"
      },
      {
        "episode": {
          "id": "5",
          "animeId": "1",
          "episodeNum": 5,
          "title": "この箱入り王女に悪友を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/05/index.m3u8"
      },
      {
        "episode": {
          "id": "6",
          "animeId": "1",
          "episodeNum": 6,
          "title": "この素敵な暮らしにさよならを！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/06/index.m3u8"
      },
      {
        "episode": {
          "id": "7",
          "animeId": "1",
          "episodeNum": 7,
          "title": "この成り上がり冒険者にも安息を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/07/index.m3u8"
      },
      {
        "episode": {
          "id": "8",
          "animeId": "1",
          "episodeNum": 8,
          "title": "この湖の主に永遠の眠りを！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/08/index.m3u8"
      },
      {
        "episode": {
          "id": "9",
          "animeId": "1",
          "episodeNum": 9,
          "title": "この家出娘に説教を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/09/index.m3u8"
      },
      {
        "episode": {
          "id": "10",
          "animeId": "1",
          "episodeNum": 10,
          "title": "この身勝手な花嫁に祝福を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/10/index.m3u8"
      },
      {
        "episode": {
          "id": "11",
          "animeId": "1",
          "episodeNum": 11,
          "title": "この変わらない日常に祝福を！",
          "createdAt": "2025-12-31T06:37:43Z"
        },
        "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/11/index.m3u8"
      }
    ],
    "tagIds": [
      "1",
      "3",
      "5",
      "6",
      "12",
      "14",
      "20",
      "28",
      "32"
    ]
  }
}
```

---

## 2. `ListByIDs` ✅

**说明**: 批量取主体 (轻量, 不含 episodes/tags)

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
      "titleCn": "为美好的世界献上祝福！3",
      "titleJp": "この素晴らしい世界に祝福を！３",
      "titleEn": "KonoSuba: God's Blessing on This Wonderful World! 3",
      "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲームを愛するひきこもりの佐藤和真（カズマ）は、ひょんなことから、女神アクアを道連れに異世界へ転生する。\r\n冒険者生活や勇者への憧れに胸を高鳴らせたのも束の間、転生したカズマには厄介なことばかり降りかかる。\r\nトラブルメーカーの駄女神・アクア、中二病をこじらせた魔法使い・めぐみん、妄想ノンストップな女騎士・ダクネスという、能力だけは高いのにとんでもなく残念な３人とパーティを組むことになったり、魔王軍幹部を討伐したり、王女様の遊び相手になったり、たまに死んだり……。\r\nこのお話は、そんなカズマと仲間たちの冒険のひと幕――",
      "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kono-Subarashii-Sekai-S3.jpg",
      "animeType": "TV",
      "totalEpisodes": 11,
      "isCompleted": true,
      "studio": "Drive",
      "director": "安部祐二郎",
      "releaseDate": "2025-04-24T15:00:00Z",
      "season": "2025春",
      "viewCount": "31",
      "favoriteCount": "10",
      "createdAt": "2025-12-31T06:37:43Z",
      "updatedAt": "2026-05-18T01:31:22Z"
    },
    {
      "id": "2",
      "titleCn": "魔法科高校的劣等生 第3季",
      "titleJp": "魔法科高校の劣等生 第3シーズン",
      "titleEn": "The Irregular at Magic High School Season 3",
      "description": "魔法。\r\nそれが現実の技術として確立されてから約一世紀が過ぎていた。\r\n国立魔法大学附属第一高校、通称“第一高校”に\r\nとある兄妹が入学する。\r\n魔法師として致命的な欠陥を抱える劣等生の兄・達也。\r\nすべてが完全無欠な優等生の妹・深雪。\r\n\r\n二人の学生生活は激動に次ぐ激動の日々だった。\r\n政治結社《ブランシュ》の襲撃。\r\n九校戦への香港系国際犯罪シンジケート《無頭竜ノー・ヘッド・ドラゴン》の介入。\r\n大亜連合軍の横浜への侵攻。\r\n人の精神に取り憑いて変質させる魔物パラサイトの出現。\r\nそしてUSNA軍魔法師部隊スターズ総隊長アンジー・シリウスことアンジェリーナ＝クドウ＝シールズの来訪。\r\n\r\n波乱に満ちた一年が終わり、二年生になった二人の生活も少しずつ変化する。\r\n四葉家から使わされた桜井水波が達也たちと同居することになり、\r\n達也は新設された魔法工学科、通称《魔工科》に転科する。\r\n深雪と共に平穏な学園生活を送るはずだったが\r\nそれを世界が許すはずもなく…。\r\nそして、──波乱の日々が、再び幕開く。",
      "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Mahouka_Koukou_no_Rettousei_S3.jpg",
      "animeType": "TV",
      "totalEpisodes": 13,
      "isCompleted": true,
      "studio": "8bit",
      "director": "Jimmy Stone",
      "releaseDate": "2024-04-04T15:00:00Z",
      "season": "2024春",
      "viewCount": "18",
      "favoriteCount": "1",
      "createdAt": "2025-12-31T06:38:35Z",
      "updatedAt": "2026-04-09T06:36:49Z"
    },
    {
      "id": "3",
      "titleCn": "无职转生～到了异世界就拿出真本事～II",
      "titleJp": "無職転生Ⅱ ～異世界行ったら本気だす～",
      "titleEn": "Mushoku Tensei: Jobless Reincarnation Season 2",
      "description": "无职转生第二季",
      "coverUrl": "https://s3-static.bukahou.com/img/animeimg/MushokuTensei-II.jpg",
      "animeType": "TV",
      "totalEpisodes": 24,
      "isCompleted": true,
      "studio": "Studio Bind",
      "director": "平野宏樹",
      "releaseDate": "2023-07-01T15:00:00Z",
      "season": "2023夏",
      "viewCount": "8",
      "favoriteCount": "3",
      "createdAt": "2025-12-31T06:38:54Z",
      "updatedAt": "2026-04-09T06:49:29Z"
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
        "id": "180064",
        "titleCn": "间谍过家家 第三季",
        "titleJp": "SPY×FAMILY Season 3",
        "titleEn": "SPY×FAMILY Season 3",
        "description": "凄腕スパイの〈黄昏〉は、精神科医ロイド・フォージャーに扮し、超能力者の娘アーニャ、殺し屋の妻ヨルと共に偽りの家族として日々を過ごしていた。東西冷戦の緊張が続く中、フォージャー家の平穏な日常の裏では新たな脅威が迫る。",
        "coverUrl": "https://s3-static.bukahou.com/videos/anime_hls/Spy_x_Family_S3/season03/cover.jpg",
        "animeType": "TV",
        "totalEpisodes": 13,
        "studio": "WIT STUDIO × CloverWorks",
        "director": "原田孝宏",
        "releaseDate": "2025-10-03T15:00:00Z",
        "season": "2025秋",
        "rating": 8,
        "createdAt": "2026-04-09T17:24:47Z",
        "updatedAt": "2026-04-09T17:24:47Z"
      },
      {
        "id": "270064",
        "titleCn": "蜡笔小新：超华丽！灼热的春日部舞者们",
        "titleJp": "映画クレヨンしんちゃん 超カッコー！灼熱のカスカベダンサーズ",
        "titleEn": "Crayon Shin-chan: Super Cool! Scorching Kasukabe Dancers",
        "description": "しんのすけたちが灼熱のダンスバトルに挑む！おなじみのキャラクターたちが繰り広げる、笑いと感動の劇場版最新作。",
        "coverUrl": "https://s3-static.bukahou.com/videos/anime_hls/Crayon_Shinchan_Shakunetsu_no_Kasukabe_Dancers/season01/cover.png",
        "animeType": "Movie",
        "totalEpisodes": 1,
        "isCompleted": true,
        "studio": "シンエイ動画",
        "director": "ムトウユージ",
        "releaseDate": "2025-08-07T15:00:00Z",
        "season": "2025夏",
        "rating": 7,
        "createdAt": "2026-04-11T21:44:48Z",
        "updatedAt": "2026-04-11T21:44:48Z"
      },
      {
        "id": "1",
        "titleCn": "为美好的世界献上祝福！3",
        "titleJp": "この素晴らしい世界に祝福を！３",
        "titleEn": "KonoSuba: God's Blessing on This Wonderful World! 3",
        "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲームを愛するひきこもりの佐藤和真（カズマ）は、ひょんなことから、女神アクアを道連れに異世界へ転生する。\r\n冒険者生活や勇者への憧れに胸を高鳴らせたのも束の間、転生したカズマには厄介なことばかり降りかかる。\r\nトラブルメーカーの駄女神・アクア、中二病をこじらせた魔法使い・めぐみん、妄想ノンストップな女騎士・ダクネスという、能力だけは高いのにとんでもなく残念な３人とパーティを組むことになったり、魔王軍幹部を討伐したり、王女様の遊び相手になったり、たまに死んだり……。\r\nこのお話は、そんなカズマと仲間たちの冒険のひと幕――",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kono-Subarashii-Sekai-S3.jpg",
        "animeType": "TV",
        "totalEpisodes": 11,
        "isCompleted": true,
        "studio": "Drive",
        "director": "安部祐二郎",
        "releaseDate": "2025-04-24T15:00:00Z",
        "season": "2025春",
        "viewCount": "31",
        "favoriteCount": "10",
        "createdAt": "2025-12-31T06:37:43Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      }
    ],
    "total": "79",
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
{"animeType": "TV", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "180064",
        "titleCn": "间谍过家家 第三季",
        "titleJp": "SPY×FAMILY Season 3",
        "titleEn": "SPY×FAMILY Season 3",
        "description": "凄腕スパイの〈黄昏〉は、精神科医ロイド・フォージャーに扮し、超能力者の娘アーニャ、殺し屋の妻ヨルと共に偽りの家族として日々を過ごしていた。東西冷戦の緊張が続く中、フォージャー家の平穏な日常の裏では新たな脅威が迫る。",
        "coverUrl": "https://s3-static.bukahou.com/videos/anime_hls/Spy_x_Family_S3/season03/cover.jpg",
        "animeType": "TV",
        "totalEpisodes": 13,
        "studio": "WIT STUDIO × CloverWorks",
        "director": "原田孝宏",
        "releaseDate": "2025-10-03T15:00:00Z",
        "season": "2025秋",
        "rating": 8,
        "createdAt": "2026-04-09T17:24:47Z",
        "updatedAt": "2026-04-09T17:24:47Z"
      },
      {
        "id": "1",
        "titleCn": "为美好的世界献上祝福！3",
        "titleJp": "この素晴らしい世界に祝福を！３",
        "titleEn": "KonoSuba: God's Blessing on This Wonderful World! 3",
        "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲームを愛するひきこもりの佐藤和真（カズマ）は、ひょんなことから、女神アクアを道連れに異世界へ転生する。\r\n冒険者生活や勇者への憧れに胸を高鳴らせたのも束の間、転生したカズマには厄介なことばかり降りかかる。\r\nトラブルメーカーの駄女神・アクア、中二病をこじらせた魔法使い・めぐみん、妄想ノンストップな女騎士・ダクネスという、能力だけは高いのにとんでもなく残念な３人とパーティを組むことになったり、魔王軍幹部を討伐したり、王女様の遊び相手になったり、たまに死んだり……。\r\nこのお話は、そんなカズマと仲間たちの冒険のひと幕――",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kono-Subarashii-Sekai-S3.jpg",
        "animeType": "TV",
        "totalEpisodes": 11,
        "isCompleted": true,
        "studio": "Drive",
        "director": "安部祐二郎",
        "releaseDate": "2025-04-24T15:00:00Z",
        "season": "2025春",
        "viewCount": "31",
        "favoriteCount": "10",
        "createdAt": "2025-12-31T06:37:43Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      },
      {
        "id": "210064",
        "titleCn": "野生的最终BOSS出现了",
        "titleJp": "野生のラスボスが現れた！",
        "titleEn": "A Wild Last Boss Appeared!",
        "description": "『WORLD OF LEADALE』——かつて隆盛を極めた、とあるMMORPG。その世界でトッププレイヤーとして君臨していた少女ルファスは、ある日突然、ゲームの世界へと転移してしまう。しかもそこは、彼女が引退してから200年後の世界。かつての仲間や配下たちは伝説となり、世界は大きく変貌を遂げていた。最強の力を持つ「野生のラスボス」として再び立ち上がる彼女の冒険が始まる。",
        "coverUrl": "https://s3-static.bukahou.com/videos/anime_hls/Yasei_no_Last_Boss_ga_Arawareta/season01/cover.jpg",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "スタジオぴえろ",
        "director": "大庭秀昭",
        "releaseDate": "2025-01-09T15:00:00Z",
        "season": "2025冬",
        "rating": 6.5,
        "createdAt": "2026-04-09T18:02:18Z",
        "updatedAt": "2026-04-09T18:02:18Z"
      }
    ],
    "total": "56",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 5. `ListByStudio` ✅

**说明**: 按制作公司模糊筛选

**Request**:
```json
{"studio": "京都", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "240065",
        "titleCn": "小林家的龙女仆 怕寂寞的龙",
        "titleJp": "小林さんちのメイドラゴン 寂しがりやのドラゴン",
        "titleEn": "Miss Kobayashi's Dragon Maid: The Lonely Dragon",
        "description": "小林さんちのメイドラゴンの完全新作劇場版。トールたちドラゴンと小林さんの日常を描きながら、新たな竜との出会いを通じて「寂しさ」と「つながり」をテーマに物語が展開される。",
        "coverUrl": "https://s3-static.bukahou.com/videos/anime_hls/Kobayashi_san_Chi_no_Maidragon_Movie/season01/cover.png",
        "animeType": "Movie",
        "totalEpisodes": 1,
        "isCompleted": true,
        "studio": "京都アニメーション",
        "director": "石原立也",
        "releaseDate": "2025-03-13T15:00:00Z",
        "season": "2025春",
        "rating": 7.8,
        "createdAt": "2026-04-09T19:33:57Z",
        "updatedAt": "2026-04-09T19:33:57Z"
      }
    ],
    "total": "1",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 6. `ListBySeason` ✅

**说明**: 按季度筛选

**Request**:
```json
{"season": "2024冬", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "36",
        "titleCn": "机动战士高达 SEED FREEDOM",
        "titleJp": "機動戦士ガンダムSEED FREEDOM",
        "titleEn": "Mobile Suit Gundam SEED FREEDOM",
        "description": "C.E.（コズミック・イラ）――\r\n遺伝子を調整し、生まれながらにして優れた\r\n身体能力や頭脳を持つ人類（コーディネイター）と\r\n自然のままに生まれた人類（ナチュラル）が存在する時代。\r\n「機動戦士ガンダムSEEDシリーズ」は、\r\nこのC.E.を舞台にコーディネイターとナチュラルの間の\r\n戦いを描いた作品である。\r\n\r\nC.E.71～を描いた\r\n『機動戦士ガンダムSEED』（2002～2003年）、\r\nC.E.73～を描いた\r\n『機動戦士ガンダムSEED DESTINY』（2004～2005年）が\r\nTVアニメーションとして放送され、\r\nその後も様々なメディアで展開された。\r\n\r\nそしてC.E.75を完全新作ストーリーで描く\r\n『機動戦士ガンダムSEED FREEDOM』が、\r\n2024年、ファン待望の劇場公開！",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kidou_Senshi_Gundam_SEED_FREEDOM.jpg",
        "animeType": "Movie",
        "totalEpisodes": 1,
        "isCompleted": true,
        "studio": "Sunrise",
        "director": "福田己津央",
        "releaseDate": "2024-01-25T15:00:00Z",
        "season": "2024冬",
        "viewCount": "1",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:28Z"
      },
      {
        "id": "63",
        "titleCn": "北海道辣妹超可爱",
        "titleJp": "道産子ギャルはなまらめんこい",
        "titleEn": "Hokkaido Gals Are Super Adorable!",
        "description": "四季翼从东京转校至北海道北见市的高中，他在迷路的时候被身处严冬也赤脚加迷你裙的“北海道辣妹”冬木美波所救。知道了彼此上的是同一所高中后，美波一下子就和翼成为了朋友。\r\n因为经常靠得很近，天真烂漫的美波让翼的心怦怦直跳。但是，在和美波相处的日子中，翼渐渐喜欢上了之前一无所知的北海道。不久，那种感情也改变了二人的关系。\r\n与金古锥（超可爱）的激情北海道辣妹的浪漫爱情喜剧就此开幕。",
        "coverUrl": "https://s3-static.bukahou.com/videos/anime_hls/KTXP_Hokkaido_Gals_Are_Super_Adorable/season01/Hokkaido_Gals_Are_Super_Adorable.jpg",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "SILVER LINK.×BLADE",
        "director": "湊未来",
        "releaseDate": "2024-01-07T15:00:00Z",
        "season": "2024冬",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:58Z"
      }
    ],
    "total": "2",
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
        "id": "43",
        "titleCn": "在地下城寻求邂逅是否搞错了什么第五季",
        "titleJp": "ダンジョンに出会いを求めるのは間違っているだろうかV 豊穣の女神篇",
        "titleEn": "Is It Wrong to Try to Pick Up Girls in a Dungeon? V",
        "description": "女神祭——那是让迷宫都市欧拉丽笼罩在热闹非凡、庆祝丰收的祭典。\r\n在祭坛供奉象征丰饶的女神们，其中也有那位『美之女神』的身影。\r\n成功自地下城深层的绝境生还、重回日常的『贝尔·克朗尼』本来也期待着女神祭的热闹气氛……\r\n——直到他收到来自某个酒馆少女所寄来的信。\r\n『致贝尔先生，这次的女神祭请和我单独约会。希儿笔』\r\n少女在都市某个角落的小酒馆所立下的决心，将会令少年和迷宫都市陷入混乱。\r\n同时，号称『最强』的『剽悍勇士（Einheriar）』们现在即将开始行动。\r\n这是少年所经历，少女所期望的——【眷族物语（Familiar Myth）】——",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Danjon_ni_Deai_V.jpg",
        "animeType": "TV",
        "totalEpisodes": 13,
        "isCompleted": true,
        "studio": "J.C.Staff",
        "director": "橘秀樹",
        "releaseDate": "2024-10-03T15:00:00Z",
        "season": "2024秋",
        "viewCount": "5",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:35Z"
      },
      {
        "id": "44",
        "titleCn": "刀剑神域外传：Gun Gale Online II",
        "titleJp": "ソードアート・オンライン オルタナティブ ガンゲイル・オンラインII",
        "titleEn": "Sword Art Online Alternative: Gun Gale Online II",
        "description": "故事舞台设定在充满弹药与烟硝味的VRMMO（虚拟实境大型多人线上游戏）《Gun Gale Online》。\r\n因身高而感到自卑的小比类巻香莲，为了拥有另一个更小的自己，因而踏入VR游戏的世界。她化身为游戏角色《莲》，手持爱枪《P90》，挑战团队对抗的死亡对决《Squad Jam（特攻强袭）》。\r\n面对突如其来的全新团队对抗死亡对决大赛，莲、Ｍ、不可次郎、Pitohui所组成的最强团队《LPFM》也将参战。等待着热门夺冠候补的他们的是……「随着时间逐渐淹没的领域」、「潜藏在MAP中央的【UNKNOWN】区域」、以及「无名团队的结盟」等严苛条件。\r\n另外，所有玩家也即将迎来令人震惊的特别规则——\r\n\r\n\r\n\r\n[简介原文]\r\n舞台は、鉛弾が飛び交い硝煙けぶるVRMMO(仮想現実大規模多人数同時参加型オンラインゲーム)《ガンゲイル・オンライン》。\r\n長身がコンプレックスで、小さなもう一人の自分を手に入れるためにVRゲーム空間へ降り立った小比類巻香蓮こと《レン》が愛銃《P90》を携え、チーム対抗デスマッチ《スクワッド・ジャム》へと挑む。\r\n突如アナウンスされた新たなチーム対抗デスマッチ大会に、レン、エム、フカ次郎、ピトフーイの最強チーム《LPFM》が参戦する。優勝候補筆頭と目される彼らを待ち受けるのは、“時間経過とともに海へ沈むフィールド“　“MAP中央に潜む【UNKNOWN】エリア“　“無名チームの結託”　という過酷な状況だった。\r\nさらに、全プレイヤーに驚愕の特別ルールが告げられる――",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Gun_Gale_Online_II.jpg",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "A-1 Pictures",
        "director": "迫井政行",
        "releaseDate": "2024-10-03T15:00:00Z",
        "season": "2024秋",
        "viewCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:36Z"
      },
      {
        "id": "2",
        "titleCn": "魔法科高校的劣等生 第3季",
        "titleJp": "魔法科高校の劣等生 第3シーズン",
        "titleEn": "The Irregular at Magic High School Season 3",
        "description": "魔法。\r\nそれが現実の技術として確立されてから約一世紀が過ぎていた。\r\n国立魔法大学附属第一高校、通称“第一高校”に\r\nとある兄妹が入学する。\r\n魔法師として致命的な欠陥を抱える劣等生の兄・達也。\r\nすべてが完全無欠な優等生の妹・深雪。\r\n\r\n二人の学生生活は激動に次ぐ激動の日々だった。\r\n政治結社《ブランシュ》の襲撃。\r\n九校戦への香港系国際犯罪シンジケート《無頭竜ノー・ヘッド・ドラゴン》の介入。\r\n大亜連合軍の横浜への侵攻。\r\n人の精神に取り憑いて変質させる魔物パラサイトの出現。\r\nそしてUSNA軍魔法師部隊スターズ総隊長アンジー・シリウスことアンジェリーナ＝クドウ＝シールズの来訪。\r\n\r\n波乱に満ちた一年が終わり、二年生になった二人の生活も少しずつ変化する。\r\n四葉家から使わされた桜井水波が達也たちと同居することになり、\r\n達也は新設された魔法工学科、通称《魔工科》に転科する。\r\n深雪と共に平穏な学園生活を送るはずだったが\r\nそれを世界が許すはずもなく…。\r\nそして、──波乱の日々が、再び幕開く。",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Mahouka_Koukou_no_Rettousei_S3.jpg",
        "animeType": "TV",
        "totalEpisodes": 13,
        "isCompleted": true,
        "studio": "8bit",
        "director": "Jimmy Stone",
        "releaseDate": "2024-04-04T15:00:00Z",
        "season": "2024春",
        "viewCount": "18",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:35Z",
        "updatedAt": "2026-04-09T06:36:49Z"
      }
    ],
    "total": "6",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 8. `SearchByKeyword` ✅

**说明**: 跨多字段关键词搜索

**Request**:
```json
{"keyword": "鬼", "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "16",
        "titleCn": "鬼灭之刃刀锻冶之村篇",
        "titleJp": "鬼滅の刃 刀鍛冶の里編",
        "titleEn": "Demon Slayer: Kimetsu no Yaiba Swordsmith Village Arc",
        "description": "故事来到了新的地方——炭治郎的目的地是「刀匠村」。与鬼杀队的最强剑士，霞柱·时透无一郎与恋柱·甘露寺蜜璃再会，而鬼也悄然逼近。炭治郎一行人新的战斗即将开始。",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kimetsu-no-Yaiba-Katanakaji-no-Sato-Hen.jpg",
        "animeType": "TV",
        "totalEpisodes": 11,
        "isCompleted": true,
        "studio": "ufotable",
        "director": "外崎春雄",
        "releaseDate": "2023-04-08T15:00:00Z",
        "season": "2023春",
        "viewCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:05Z"
      },
      {
        "id": "59",
        "titleCn": "东京食尸鬼√A",
        "titleJp": "東京喰種√A",
        "titleEn": "Tokyo Ghoul √A",
        "description": "「 悲劇、2周目。｣\r\n\r\n人間の死肉を喰らう怪人“喰種”が潜む街――東京。\r\n大学生のカネキは、ある事故がきっかけで“喰種”の内臓を移植され、半“喰種”となる。\r\n\r\n人を喰らわば生きていけない、だが喰べたくはない。\r\n人間と“喰種”の狭間で、もがき苦しむカネキ。\r\nどちらの世界にも「居場所」が無い、\r\nそんな彼を受け入れたのは“喰種”芳村が経営する喫茶店「あんていく」だった。\r\nそしてカネキは自らが“喰種”と人間、\r\nふたつの世界に「居場所」を持てる唯一人の存在であると知る。\r\n互いが歪めた世界を正すため、\r\nカネキは“喰種”と人間の想いが交錯する迷宮へと立ち入るが…。\r\n\r\n――僕は“喰種”だ――\r\n\r\n全てを守れる「強さ」を欲したカネキが取った究極の選択は、\r\n自らの人間的な部分を葬り“喰種”として生きることだった。\r\n走り出してしまった決意。暴走する優しさ。\r\n「強さ」の果てに、カネキが見たものとは…？\r\n\r\n原作者・石田スイが紡ぎ出す、もうひとつの「東京喰種」が幕を開ける。",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Tokyo_Ghoul_√A.jpg",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "Studio Pierrot",
        "director": "森田修平",
        "releaseDate": "2015-01-07T15:00:00Z",
        "season": "2015冬",
        "viewCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:54Z"
      }
    ],
    "total": "2",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 9. `ListByOrder` ✅

**说明**: 按字段排序 (观看榜)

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
        "titleCn": "为美好的世界献上祝福！3",
        "titleJp": "この素晴らしい世界に祝福を！３",
        "titleEn": "KonoSuba: God's Blessing on This Wonderful World! 3",
        "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲームを愛するひきこもりの佐藤和真（カズマ）は、ひょんなことから、女神アクアを道連れに異世界へ転生する。\r\n冒険者生活や勇者への憧れに胸を高鳴らせたのも束の間、転生したカズマには厄介なことばかり降りかかる。\r\nトラブルメーカーの駄女神・アクア、中二病をこじらせた魔法使い・めぐみん、妄想ノンストップな女騎士・ダクネスという、能力だけは高いのにとんでもなく残念な３人とパーティを組むことになったり、魔王軍幹部を討伐したり、王女様の遊び相手になったり、たまに死んだり……。\r\nこのお話は、そんなカズマと仲間たちの冒険のひと幕――",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kono-Subarashii-Sekai-S3.jpg",
        "animeType": "TV",
        "totalEpisodes": 11,
        "isCompleted": true,
        "studio": "Drive",
        "director": "安部祐二郎",
        "releaseDate": "2025-04-24T15:00:00Z",
        "season": "2025春",
        "viewCount": "31",
        "favoriteCount": "10",
        "createdAt": "2025-12-31T06:37:43Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      },
      {
        "id": "2",
        "titleCn": "魔法科高校的劣等生 第3季",
        "titleJp": "魔法科高校の劣等生 第3シーズン",
        "titleEn": "The Irregular at Magic High School Season 3",
        "description": "魔法。\r\nそれが現実の技術として確立されてから約一世紀が過ぎていた。\r\n国立魔法大学附属第一高校、通称“第一高校”に\r\nとある兄妹が入学する。\r\n魔法師として致命的な欠陥を抱える劣等生の兄・達也。\r\nすべてが完全無欠な優等生の妹・深雪。\r\n\r\n二人の学生生活は激動に次ぐ激動の日々だった。\r\n政治結社《ブランシュ》の襲撃。\r\n九校戦への香港系国際犯罪シンジケート《無頭竜ノー・ヘッド・ドラゴン》の介入。\r\n大亜連合軍の横浜への侵攻。\r\n人の精神に取り憑いて変質させる魔物パラサイトの出現。\r\nそしてUSNA軍魔法師部隊スターズ総隊長アンジー・シリウスことアンジェリーナ＝クドウ＝シールズの来訪。\r\n\r\n波乱に満ちた一年が終わり、二年生になった二人の生活も少しずつ変化する。\r\n四葉家から使わされた桜井水波が達也たちと同居することになり、\r\n達也は新設された魔法工学科、通称《魔工科》に転科する。\r\n深雪と共に平穏な学園生活を送るはずだったが\r\nそれを世界が許すはずもなく…。\r\nそして、──波乱の日々が、再び幕開く。",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Mahouka_Koukou_no_Rettousei_S3.jpg",
        "animeType": "TV",
        "totalEpisodes": 13,
        "isCompleted": true,
        "studio": "8bit",
        "director": "Jimmy Stone",
        "releaseDate": "2024-04-04T15:00:00Z",
        "season": "2024春",
        "viewCount": "18",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:35Z",
        "updatedAt": "2026-04-09T06:36:49Z"
      },
      {
        "id": "20",
        "titleCn": "游戏人生",
        "titleJp": "ノーゲーム・ノーライフ",
        "titleEn": "No Game No Life",
        "description": "“听说游戏玩家兄妹要征服幻想世界”空与白既是尼特族又是家里蹲，但是在网路上却是被奉为都市传说的天才游戏玩家兄妹。称世界为「烂游戏」的两人，某一天被自称是“神”的少年召唤至异世界，那是个战争为神所禁止，“游戏决定一切”的世界──没错，甚至连国界也一样。\r\n被其他种族逼至绝境，只剩下最后都市的『人类种』，空与白这两个废人兄妹能够成为异世界的『人类救世主』吗？“──来吧，游戏开始了。”",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/No-Game-No-Life.jpg",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "Madhouse",
        "director": "石塚敦子",
        "releaseDate": "2014-04-08T15:00:00Z",
        "season": "2014春",
        "viewCount": "8",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:10Z"
      }
    ],
    "total": "79",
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
    "items": [
      {
        "id": "1",
        "titleCn": "为美好的世界献上祝福！3",
        "titleJp": "この素晴らしい世界に祝福を！３",
        "titleEn": "KonoSuba: God's Blessing on This Wonderful World! 3",
        "description": "交通事故（!?）によりあっけなく人生の幕を閉じるはずだったゲームを愛するひきこもりの佐藤和真（カズマ）は、ひょんなことから、女神アクアを道連れに異世界へ転生する。\r\n冒険者生活や勇者への憧れに胸を高鳴らせたのも束の間、転生したカズマには厄介なことばかり降りかかる。\r\nトラブルメーカーの駄女神・アクア、中二病をこじらせた魔法使い・めぐみん、妄想ノンストップな女騎士・ダクネスという、能力だけは高いのにとんでもなく残念な３人とパーティを組むことになったり、魔王軍幹部を討伐したり、王女様の遊び相手になったり、たまに死んだり……。\r\nこのお話は、そんなカズマと仲間たちの冒険のひと幕――",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kono-Subarashii-Sekai-S3.jpg",
        "animeType": "TV",
        "totalEpisodes": 11,
        "isCompleted": true,
        "studio": "Drive",
        "director": "安部祐二郎",
        "releaseDate": "2025-04-24T15:00:00Z",
        "season": "2025春",
        "viewCount": "31",
        "favoriteCount": "10",
        "createdAt": "2025-12-31T06:37:43Z",
        "updatedAt": "2026-05-18T01:31:22Z"
      },
      {
        "id": "210064",
        "titleCn": "野生的最终BOSS出现了",
        "titleJp": "野生のラスボスが現れた！",
        "titleEn": "A Wild Last Boss Appeared!",
        "description": "『WORLD OF LEADALE』——かつて隆盛を極めた、とあるMMORPG。その世界でトッププレイヤーとして君臨していた少女ルファスは、ある日突然、ゲームの世界へと転移してしまう。しかもそこは、彼女が引退してから200年後の世界。かつての仲間や配下たちは伝説となり、世界は大きく変貌を遂げていた。最強の力を持つ「野生のラスボス」として再び立ち上がる彼女の冒険が始まる。",
        "coverUrl": "https://s3-static.bukahou.com/videos/anime_hls/Yasei_no_Last_Boss_ga_Arawareta/season01/cover.jpg",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "スタジオぴえろ",
        "director": "大庭秀昭",
        "releaseDate": "2025-01-09T15:00:00Z",
        "season": "2025冬",
        "rating": 6.5,
        "createdAt": "2026-04-09T18:02:18Z",
        "updatedAt": "2026-04-09T18:02:18Z"
      },
      {
        "id": "44",
        "titleCn": "刀剑神域外传：Gun Gale Online II",
        "titleJp": "ソードアート・オンライン オルタナティブ ガンゲイル・オンラインII",
        "titleEn": "Sword Art Online Alternative: Gun Gale Online II",
        "description": "故事舞台设定在充满弹药与烟硝味的VRMMO（虚拟实境大型多人线上游戏）《Gun Gale Online》。\r\n因身高而感到自卑的小比类巻香莲，为了拥有另一个更小的自己，因而踏入VR游戏的世界。她化身为游戏角色《莲》，手持爱枪《P90》，挑战团队对抗的死亡对决《Squad Jam（特攻强袭）》。\r\n面对突如其来的全新团队对抗死亡对决大赛，莲、Ｍ、不可次郎、Pitohui所组成的最强团队《LPFM》也将参战。等待着热门夺冠候补的他们的是……「随着时间逐渐淹没的领域」、「潜藏在MAP中央的【UNKNOWN】区域」、以及「无名团队的结盟」等严苛条件。\r\n另外，所有玩家也即将迎来令人震惊的特别规则——\r\n\r\n\r\n\r\n[简介原文]\r\n舞台は、鉛弾が飛び交い硝煙けぶるVRMMO(仮想現実大規模多人数同時参加型オンラインゲーム)《ガンゲイル・オンライン》。\r\n長身がコンプレックスで、小さなもう一人の自分を手に入れるためにVRゲーム空間へ降り立った小比類巻香蓮こと《レン》が愛銃《P90》を携え、チーム対抗デスマッチ《スクワッド・ジャム》へと挑む。\r\n突如アナウンスされた新たなチーム対抗デスマッチ大会に、レン、エム、フカ次郎、ピトフーイの最強チーム《LPFM》が参戦する。優勝候補筆頭と目される彼らを待ち受けるのは、“時間経過とともに海へ沈むフィールド“　“MAP中央に潜む【UNKNOWN】エリア“　“無名チームの結託”　という過酷な状況だった。\r\nさらに、全プレイヤーに驚愕の特別ルールが告げられる――",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Gun_Gale_Online_II.jpg",
        "animeType": "TV",
        "totalEpisodes": 12,
        "isCompleted": true,
        "studio": "A-1 Pictures",
        "director": "迫井政行",
        "releaseDate": "2024-10-03T15:00:00Z",
        "season": "2024秋",
        "viewCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:36Z"
      }
    ],
    "total": "50",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 11. `ListByFilter` ✅

**说明**: 组合筛选 (season + tags)

**Request**:
```json
{"season": "2024冬", "tagIds": [1], "page": 1, "pageSize": 3}
```

**Response**:
```json
{
  "page": {
    "items": [
      {
        "id": "36",
        "titleCn": "机动战士高达 SEED FREEDOM",
        "titleJp": "機動戦士ガンダムSEED FREEDOM",
        "titleEn": "Mobile Suit Gundam SEED FREEDOM",
        "description": "C.E.（コズミック・イラ）――\r\n遺伝子を調整し、生まれながらにして優れた\r\n身体能力や頭脳を持つ人類（コーディネイター）と\r\n自然のままに生まれた人類（ナチュラル）が存在する時代。\r\n「機動戦士ガンダムSEEDシリーズ」は、\r\nこのC.E.を舞台にコーディネイターとナチュラルの間の\r\n戦いを描いた作品である。\r\n\r\nC.E.71～を描いた\r\n『機動戦士ガンダムSEED』（2002～2003年）、\r\nC.E.73～を描いた\r\n『機動戦士ガンダムSEED DESTINY』（2004～2005年）が\r\nTVアニメーションとして放送され、\r\nその後も様々なメディアで展開された。\r\n\r\nそしてC.E.75を完全新作ストーリーで描く\r\n『機動戦士ガンダムSEED FREEDOM』が、\r\n2024年、ファン待望の劇場公開！",
        "coverUrl": "https://s3-static.bukahou.com/img/animeimg/Kidou_Senshi_Gundam_SEED_FREEDOM.jpg",
        "animeType": "Movie",
        "totalEpisodes": 1,
        "isCompleted": true,
        "studio": "Sunrise",
        "director": "福田己津央",
        "releaseDate": "2024-01-25T15:00:00Z",
        "season": "2024冬",
        "viewCount": "1",
        "favoriteCount": "1",
        "createdAt": "2025-12-31T06:38:54Z",
        "updatedAt": "2026-04-09T06:37:28Z"
      }
    ],
    "total": "1",
    "page": 1,
    "pageSize": 3
  }
}
```

---

## 12. `ListEpisodes` ✅

**说明**: 取 anime 所有集 (带播放 URL)

**Request**:
```json
{"animeId": 1}
```

**Response**:
```json
{
  "episodes": [
    {
      "episode": {
        "id": "1",
        "animeId": "1",
        "episodeNum": 1,
        "title": "この明るい未来に祝杯を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/01/index.m3u8"
    },
    {
      "episode": {
        "id": "2",
        "animeId": "1",
        "episodeNum": 2,
        "title": "この笑わない少女に微笑みを！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/02/index.m3u8"
    },
    {
      "episode": {
        "id": "3",
        "animeId": "1",
        "episodeNum": 3,
        "title": "この賢しい少女に再教育を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/03/index.m3u8"
    },
    {
      "episode": {
        "id": "4",
        "animeId": "1",
        "episodeNum": 4,
        "title": "このイケメン義賊に天誅を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/04/index.m3u8"
    },
    {
      "episode": {
        "id": "5",
        "animeId": "1",
        "episodeNum": 5,
        "title": "この箱入り王女に悪友を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/05/index.m3u8"
    },
    {
      "episode": {
        "id": "6",
        "animeId": "1",
        "episodeNum": 6,
        "title": "この素敵な暮らしにさよならを！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/06/index.m3u8"
    },
    {
      "episode": {
        "id": "7",
        "animeId": "1",
        "episodeNum": 7,
        "title": "この成り上がり冒険者にも安息を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/07/index.m3u8"
    },
    {
      "episode": {
        "id": "8",
        "animeId": "1",
        "episodeNum": 8,
        "title": "この湖の主に永遠の眠りを！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/08/index.m3u8"
    },
    {
      "episode": {
        "id": "9",
        "animeId": "1",
        "episodeNum": 9,
        "title": "この家出娘に説教を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/09/index.m3u8"
    },
    {
      "episode": {
        "id": "10",
        "animeId": "1",
        "episodeNum": 10,
        "title": "この身勝手な花嫁に祝福を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/10/index.m3u8"
    },
    {
      "episode": {
        "id": "11",
        "animeId": "1",
        "episodeNum": 11,
        "title": "この変わらない日常に祝福を！",
        "createdAt": "2025-12-31T06:37:43Z"
      },
      "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/11/index.m3u8"
    }
  ]
}
```

---

## 13. `GetEpisodeByNum` ✅

**说明**: 取指定集 (带播放 URL)

**Request**:
```json
{"animeId": 1, "episodeNum": 1}
```

**Response**:
```json
{
  "episode": {
    "episode": {
      "id": "1",
      "animeId": "1",
      "episodeNum": 1,
      "title": "この明るい未来に祝杯を！",
      "createdAt": "2025-12-31T06:37:43Z"
    },
    "url": "https://s3-static.bukahou.com/videos/anime_hls/Kono_Subarashii_Sekai_S3_/season01/01/index.m3u8"
  }
}
```

---

## 14. `GetTagIDs` ✅

**说明**: 取关联 tag ID 列表

**Request**:
```json
{"animeId": 1}
```

**Response**:
```json
{
  "tagIds": [
    "1",
    "3",
    "5",
    "6",
    "12",
    "14",
    "20",
    "28",
    "32"
  ]
}
```

---

## 15. `IncrementViewCount` ✅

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

## 16. `IncrementFavoriteCount` ✅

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

## 17. `DecrementFavoriteCount` ✅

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

## 18. `ListUsedTagIDs` ✅

**说明**: 取所有 anime 在用的 tag_id (去重)。区别于按 tag_type 取的全量字典 (全量含未被任何 anime 使用的预留标签)。无入参 — `anime_tags` 全表聚合。

**Request**:
```json
{}
```

**Response**:
```json
{
  "tagIds": [
    "1",
    "3",
    "5",
    "6",
    "12",
    "14",
    "20",
    "28",
    "32",
    "4",
    "13",
    "2",
    "26",
    "29",
    "31",
    "7",
    "8",
    "21",
    "11",
    "15",
    "19",
    "17",
    "22",
    "18",
    "30",
    "9",
    "16"
  ]
}
```

---
