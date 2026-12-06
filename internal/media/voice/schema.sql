-- ============================================================
-- voice 资源相关 DB schema (开发参考)
-- ============================================================
-- 音声作品: 中文个人录音 / 有声作品, 纯音频, 【没有封面】。
-- 数据由 voice-info skill (阶段一) + process-voice.sh (阶段二) 入库。
--
-- devdb 与 TiDB Cloud 都有这两张表。
-- ⭐ 2026-09-17 加第 20 列 voice_type（数据侧先改的 DB，后端随后跟进）。
--   ⚠️ 这一列【不建索引】（用户已裁）：表几百行，过滤走全表扫描足够。
--   ⚠️ 喊麦与剧情音声的差别是"是什么"而不是"讲什么" ⇒ 它与 tags 分层，
--   ⛔ 不做成一个叫「喊麦」的标签，也⛔不提成第 6 个 mediaType（那要动全站枚举与所有客户端）。
-- ⭐ studio / season: 四层「出品方 → 季 → 小系列 → 集」的上两层 (数据侧先改的 DB, 后端随后跟进)。
--   小系列的身份 = (studio, series): 不同出品方可有同名系列; studio 为 NULL 也是身份的一部分。不建索引 (理由同 voice_type)。
-- ⚠️ media_folder 是 /voice/<name>/ (B2 上 voice/<name>/index.m3u8), ⛔ 不是 /audio/…。

CREATE TABLE `voice` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `title` varchar(255) COLLATE utf8mb4_general_ci NOT NULL COMMENT '单集标题（文件名解析，如 人妻律师的出轨1）',
  `studio` varchar(64) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '出品方（如 步非烟 / 小苮儿）；不知道 = NULL',
  `season` tinyint unsigned DEFAULT NULL COMMENT '季：出品方内的季号（步非烟 1–4）；没有 = NULL。显示名「第N季」由后端生成',
  `series` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '所属系列',
  `episode_no` int DEFAULT NULL COMMENT '集号',
  `author` varchar(100) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '作者/CV（文件名解析）',
  `voice_type` enum('audio_drama','hanmai') COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'audio_drama' COMMENT '作品类型：audio_drama=剧情演绎音声 / hanmai=喊麦',
  `description` text COLLATE utf8mb4_general_ci COMMENT '简介（约200字，可空）',
  `description_source` enum('ai','manual') COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '简介来源：ai=本地模型生成 / manual=人工',
  `source` varchar(16) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'telegram' COMMENT 'telegram|manual',
  `source_code` varchar(32) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '频道流水号 如 B139（⚠️ 不唯一，仅参考）',
  `source_md5` char(32) COLLATE utf8mb4_general_ci NOT NULL COMMENT '原始文件 md5（查完全相同文件）',
  `audio_fingerprint` mediumtext COLLATE utf8mb4_general_ci NOT NULL COMMENT 'Chromaprint 原始帧值（fpcalc -raw -length 0 全长，uint32 小端打包后 base64，约 115KB/45 分钟）；Mac 本地倒排索引由此重建',
  `duration_sec` int DEFAULT NULL COMMENT '时长(秒)',
  `source_bitrate_k` int DEFAULT NULL COMMENT '源音频码率 kbps（ffprobe 实测）',
  `media_folder` varchar(500) COLLATE utf8mb4_general_ci NOT NULL COMMENT '媒体文件夹相对路径',
  `media_format` enum('hls','mp3') COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'hls' COMMENT '媒体格式',
  `play_count` bigint NOT NULL DEFAULT '0' COMMENT '播放次数',
  `favorite_count` bigint NOT NULL DEFAULT '0' COMMENT '收藏次数',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_source_md5` (`source_md5`),
  UNIQUE KEY `uk_media_folder` (`media_folder`),
  KEY `idx_series` (`series`),
  KEY `idx_author` (`author`),
  KEY `idx_plays` (`play_count`),
  KEY `idx_favorites` (`favorite_count`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='音声作品表（个人录音/有声作品，无封面）';

-- 标签关联。标签本体在共用的 tags 表, tag_type='voice', id 号段 120100 起。
-- ⚠️ 这套标签是人工词表, 没有 dmm_genre_id (与 lifan 不同)。
CREATE TABLE `voice_tags` (
  `voice_id` bigint NOT NULL,
  `tag_id` bigint NOT NULL,
  PRIMARY KEY (`voice_id`,`tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
