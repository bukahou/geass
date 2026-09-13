-- ============================================================
-- ura_anime 资源相关 DB schema (开发参考)
-- ============================================================
-- 业务名 "lifan" (里番), Go 包名 uraanime, DB 表名 ura_anime。
-- 跟 av 类似的"单集型", 但有 series 概念。
--
-- ⭐ 2026-09-12 整表重建: 旧数据大部分是【捏造的】(无数据源时临时编的) ——
--    description 186 行只有 15 种模板、duration 在 17~25 分钟每值恰好 10 部、
--    13 家厂牌各 18~20 部平分、有整条标题与作品无关、且【无任何外部主键】
--    导致无法校验去重重抓。现已全部换成 FANZA GraphQL 的真值 (186 → 181 行)。


-- ============================================================
-- 表 1: ura_anime (主表)
-- ============================================================
-- 业务说明:
--   - 单集型 (process-lifan.sh 用 encode_single, URL 无 NN 子目录)
--   - ⛔ 没有 episodes 字段 (2026-09-12 删): 重建前 186 行全是 1, 是个恒定值。
--     卷号由 volume 承担, ⚠️ 但 volume 是【第几卷】不是【共几集】, 两者不可互顶。
--   - dmm_cid 是外部主键 (UNIQUE), 有它才能校验 / 去重 / 重抓。
--     ⚠️ source=manual 的行没有 cid (UNIQUE 允许多个 NULL), 目前 1 行。
--   - URL 拼接: shared.URLBuilder.BuildSingleEpisodeURL

-- ⚠️ 2026-09-13: 全部字符串列与表级都显式写 COLLATE utf8mb4_general_ci。
--   此前本表没写, 实测灌进 MySQL 8 得到 utf8mb4_0900_ai_ci、灌进 TiDB 会得到 utf8mb4_bin,
--   都与 raspidb / TiDB 现网的 general_ci 不一致。⛔ 不要依赖服务器默认值。
CREATE TABLE `ura_anime` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `title_jp` varchar(255) COLLATE utf8mb4_general_ci NOT NULL COMMENT '日文标题 (必填)',
  `description` text COLLATE utf8mb4_general_ci COMMENT '作品简介',
  `cover_url` varchar(500) COLLATE utf8mb4_general_ci NOT NULL COMMENT '封面图片 (相对路径)',
  `media_folder` varchar(500) COLLATE utf8mb4_general_ci NOT NULL COMMENT '媒体文件夹路径',
  `media_format` enum('hls','mp4','mkv') COLLATE utf8mb4_general_ci DEFAULT 'hls',
  `series` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '所属系列 (lifan 独有, 同系列作品聚合)',
  `maker` varchar(100) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT 'FANZA メーカー (原 studio —— 那一列装的一直是发行商, 只是名字起错了)',
  `label` varchar(100) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT 'FANZA レーベル (原来只有 studio 一列, 丢了这个维度)',
  `release_date` date DEFAULT NULL COMMENT '发售日期',
  `duration` int DEFAULT NULL COMMENT '时长 (分钟)',
  `resolution` varchar(16) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '源画质: 480p/720p/1080p/2160p（ffprobe 实测，按宽度归档）',
  `source_bitrate_k` int DEFAULT NULL COMMENT '源视频码率 kbps（ffprobe 实测）',
  `view_count` bigint DEFAULT '0',
  `favorite_count` bigint DEFAULT '0',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `dmm_cid` varchar(50) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT 'FANZA cid, 外部主键',
  `source` varchar(16) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'fanza' COMMENT 'fanza|fanza_oldsite|manual',
  `volume` int DEFAULT NULL COMMENT '卷号: 第N巻/＃N/前編=1後編=2 (⛔ 不是集数)',
  `stills_count` int NOT NULL DEFAULT '0' COMMENT '剧照数; ⚠️ 后端目前不读这一列 (uraanime 无 stills 支持)',
  `dmm_maker_id` varchar(20) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `dmm_label_id` varchar(20) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `dmm_series_id` varchar(20) COLLATE utf8mb4_general_ci DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_dmm_cid` (`dmm_cid`),
  KEY `idx_series` (`series`),
  KEY `idx_maker` (`maker`),  -- 2026-09-13 由 idx_studio 改名: 它建在 maker 上, 旧名误导
  KEY `idx_views` (`view_count`),
  KEY `idx_favorites` (`favorite_count`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='里番作品表';


-- ============================================================
-- 表 2: ura_anime_tags
-- ============================================================
CREATE TABLE `ura_anime_tags` (
  `ura_anime_id` bigint NOT NULL,
  `tag_id` bigint NOT NULL,
  PRIMARY KEY (`ura_anime_id`, `tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
