-- ============================================================
-- clip 资源相关 DB schema (开发参考, 非 migration 文件)
-- ============================================================
-- 命名来由: "clip" = 通用术语 (YouTube/Twitch Clips), 涵盖驳杂网络成人短视频
-- 跟 av 的核心差异:
--   1. 信息驳杂: 无 code (番号) / actress 不强制 / cover 可空 / description 可空
--   2. 适用场景: 麻豆本家 (有 maker + actors) / 网友剪辑 (字段全 NULL)
--   3. 多集型: total_episodes 字段, 单集多集都支持
--   4. 无 director / season / country / rating / is_completed / duration 概念
-- 跟 threed 的核心差异:
--   1. 多 maker / actors 字段 (短剧业务特征: 厂牌 + 演员是主检索维度)


-- ============================================================
-- 表 1: clip (主表)
-- ============================================================
-- 业务说明:
--   - title 是唯一必填业务字段
--   - maker 用作 "正规厂牌 vs 网友自制" 的隐式区分 (NULL=网友)
--   - actors 多人出演时逗号分隔 (跟 av.actress 同 pattern)
--   - tags 通过 clip_tags 关联, tag_type='clip'

CREATE TABLE `clip` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `title` varchar(500) NOT NULL COMMENT '作品名 (唯一必填业务字段)',
  `media_folder` varchar(500) NOT NULL COMMENT '视频路径 (如 /videos/clip_hls/X/season01/)',

  `description` text DEFAULT NULL COMMENT '简介 (网友自制可空)',
  `cover_url` varchar(500) DEFAULT NULL COMMENT '封面图片 (网友自制可空, service 拼 CDN)',
  `maker` varchar(255) DEFAULT NULL COMMENT 'メーカー / 厂牌 (麻豆/蜜桃/天美 / NULL=网友自制)',
  `actors` varchar(500) DEFAULT NULL COMMENT '演员 (多人逗号分隔, 可空)',
  `total_episodes` int DEFAULT NULL COMMENT '集数 (NULL=未知, 1=单集, >1=多集)',
  `release_date` date DEFAULT NULL COMMENT '発売日',

  `media_format` enum('hls','mp4','mkv') DEFAULT 'hls' COMMENT '视频格式',
  `view_count` bigint DEFAULT '0' COMMENT '观看数',
  `favorite_count` bigint DEFAULT '0' COMMENT '收藏数',

  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

  PRIMARY KEY (`id`),
  KEY `idx_maker` (`maker`),
  KEY `idx_release` (`release_date`),
  KEY `idx_views` (`view_count`),
  KEY `idx_favorite` (`favorite_count`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='网络成人短剧信息表 (含麻豆系列 + 网友自制)';


-- ============================================================
-- 表 2: clip_tags (clip × tag 关联表)
-- ============================================================
CREATE TABLE `clip_tags` (
  `clip_id` bigint NOT NULL,
  `tag_id` bigint NOT NULL,
  PRIMARY KEY (`clip_id`, `tag_id`),
  KEY `idx_tag` (`tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;


-- ============================================================
-- 业务约束:
-- ============================================================
--   1. tags 主表 tag_type 需新增 'clip' 值 (VARCHAR(20), 不需要 schema 改动)
--   2. favorites/history 表 media_type ENUM 需扩展 'clip' (ALTER TABLE)
--   3. URL 拼接: total_episodes 为 NULL 或 1 时用 BuildSingleEpisodeURL, >1 用 BuildMultiEpisodeURL
--   4. maker IS NULL → 前端显示 "网友自制" tag
--   5. actors IS NULL → 前端隐藏演员栏
--   6. cover_url IS NULL → 前端用默认占位图
