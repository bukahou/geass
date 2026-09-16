-- ============================================================
-- 音乐 (music_*) 四张表 —— 2026-09-15 由数据侧以 MusicBrainz 为蓝本重建
-- ============================================================
-- ⚠️ 只存在于 raspidb (dev)。TiDB 尚无这四张表 —— 开发完成后整体迁移 (用户 2026-09-16)。
-- ⚠️ 旧表 albums / tracks 仍在, 由 v1 (web) 读; 以后 web 重构完再删。
-- ⭐ 真理源是数据侧的 ~/work/Media/Music/design/ddl_v0.2.sql, 本文件是它的副本, 供
--    TestSchemaMatchesModel 比对 model。改表要两边一起改。
--
-- 关键约定 (改代码前先读):
--   · 一首歌只存一份, 通过 music_album_song 挂到多张专辑 (目前 1 首: 许嵩《半城烟沙》)
--     ⇒ 「全部歌曲」必须【按歌去重】(music_album_song 313 行 / music_song 312 行)。
--   · album_type ⛔ 不可用 track_count 推断: single 的 track_count 全是 1,
--     但另有 19 张真专辑也只收了 1 首。
--   · release_date 只知到年/月的行补了 01-01 / 01, 由 date_precision 标注,
--     展示前必须截断 (用户 2026-09-16 裁定, 在网关做)。
--   · cover_path 可为 NULL (24 张单曲), 契约里表现为 coverUrl 空串, 客户端画占位徽记。
--   · 不建外键, 引用由导入脚本校验。

CREATE TABLE music_artist (
  id           BIGINT NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  name         VARCHAR(255) NOT NULL COMMENT '显示名，如 许嵩',
  sort_name    VARCHAR(255) DEFAULT NULL COMMENT 'MB sort-name，如 Xu, Song',
  artist_type  ENUM('person','group','other') NOT NULL DEFAULT 'person' COMMENT '个人 / 组合 / 其他',
  country      CHAR(2) DEFAULT NULL COMMENT 'ISO 3166-1，如 CN',
  aliases      JSON DEFAULT NULL COMMENT '别名数组，如 ["許嵩","Vae"]',
  mbid         CHAR(36) DEFAULT NULL COMMENT 'MusicBrainz artist MBID',
  created_at   DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  updated_at   DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (id),
  UNIQUE KEY uk_mbid (mbid),
  KEY idx_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='音乐歌手';

CREATE TABLE music_album (
  id                BIGINT NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  title             VARCHAR(255) NOT NULL COMMENT '专辑名',
  primary_artist_id BIGINT NOT NULL COMMENT '主歌手（按歌手查专辑走这个索引）',
  artist_credit     JSON NOT NULL COMMENT '署名：[{"artist_id":1,"name":"许嵩","join":""}]',
  artist_display    VARCHAR(512) NOT NULL COMMENT '拼好的署名，如 许嵩 / 许嵩 & 何曼婷',
  album_type        ENUM('album','ep','single','compilation','soundtrack','other') NOT NULL COMMENT '专辑 / EP / 单曲 / 合辑 / 原声',
  category          VARCHAR(100) DEFAULT NULL COMMENT '自有分类：流行 / 古风（沿用旧 category 口径）',
  release_date      DATE DEFAULT NULL COMMENT '原始发行日（MB first-release-date 口径，⛔ 不是平台上架日）',
  date_precision    ENUM('day','month','year') NOT NULL DEFAULT 'day' COMMENT '2008-05 只知到月 → month',
  cover_path        VARCHAR(500) DEFAULT NULL COMMENT '封面 CDN 相对路径（沿用现有文件）',
  description       TEXT COMMENT '简介',
  track_count       INT NOT NULL DEFAULT 0 COMMENT '曲目数（= music_album_song 行数，导入时写入）',
  play_count        BIGINT NOT NULL DEFAULT 0 COMMENT '播放次数',
  favorite_count    BIGINT NOT NULL DEFAULT 0 COMMENT '收藏次数',
  mb_release_group_id CHAR(36) DEFAULT NULL COMMENT 'MB release-group MBID',
  mb_release_id     CHAR(36) DEFAULT NULL COMMENT '选定主版本的 MB release MBID',
  external_ids      JSON DEFAULT NULL COMMENT '{"itunes":"1071359379","baike":"https://..."}',
  created_at        DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  updated_at        DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (id),
  UNIQUE KEY uk_mb_release_group (mb_release_group_id),
  KEY idx_primary_artist (primary_artist_id),
  KEY idx_category (category),
  KEY idx_release_date (release_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='音乐专辑（MB release_group + 主 release）';

CREATE TABLE music_song (
  id                BIGINT NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  title             VARCHAR(255) NOT NULL COMMENT '歌名（以 MB / 百科校正后为准）',
  primary_artist_id BIGINT NOT NULL COMMENT '主唱（按歌手查歌走这个索引）',
  artist_credit     JSON NOT NULL COMMENT '署名：[{"artist_id":1,"name":"许嵩","join":" & "}]',
  artist_display    VARCHAR(512) NOT NULL COMMENT '拼好的署名，如 许嵩 & Vong',
  duration          INT DEFAULT NULL COMMENT '时长（秒，本地文件实测）',
  audio_path        VARCHAR(500) NOT NULL COMMENT 'mp3 CDN 相对路径（一首歌只保留一个文件）',
  audio_status      ENUM('ok','truncated') NOT NULL DEFAULT 'ok' COMMENT '文件状态：不完整的标 truncated',
  lyrics            TEXT COMMENT '歌词',
  lyrics_format     ENUM('none','plain','lrc') NOT NULL DEFAULT 'none' COMMENT '无 / 纯文本 / 带时间轴',
  play_count        BIGINT NOT NULL DEFAULT 0 COMMENT '播放次数',
  favorite_count    BIGINT NOT NULL DEFAULT 0 COMMENT '收藏次数',
  mb_recording_id   CHAR(36) DEFAULT NULL COMMENT 'MB recording MBID',
  external_ids      JSON DEFAULT NULL COMMENT '{"lrclib":22869294,"baike":"https://..."}',
  created_at        DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  updated_at        DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (id),
  UNIQUE KEY uk_audio_path (audio_path),
  UNIQUE KEY uk_mb_recording (mb_recording_id),
  KEY idx_primary_artist (primary_artist_id),
  KEY idx_title (title)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='音乐歌曲（MB recording）';

CREATE TABLE music_album_song (
  album_id    BIGINT NOT NULL COMMENT '专辑ID',
  position    INT NOT NULL COMMENT '曲序（按 MB / 官方曲序）',
  song_id     BIGINT NOT NULL COMMENT '歌曲ID',
  PRIMARY KEY (album_id, position),
  UNIQUE KEY uk_album_song (album_id, song_id),
  KEY idx_song (song_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='专辑曲目（MB track）';
