-- ============================================================
-- threed 资源相关 DB schema (开发参考, 非 migration 文件)
-- ============================================================
-- 跟 anime/drama/av 的核心差异:
--   1. 信息驳杂: 元数据全可选, 只 title + media_folder 必填
--   2. 适用场景: 3D 麻吕本家 (有 studio) / 网友自制 3D CG (字段全 NULL)
--   3. 无 director / season / country / rating / is_completed 等"正规作品"概念
--   4. total_episodes 默认 NULL (不假设 1 集, 不知道就 NULL)
--   5. cover_url 允许 NULL (网友视频常无封面)
--   6. URL 拼接: total_episodes NULL/1 用单集 URL, >1 用多集 URL


-- ============================================================
-- 表 1: threed (主表)
-- ============================================================
-- 业务说明:
--   - title 是唯一必填业务字段, 没有 code / 多语言 title
--   - studio 用作 "正规作品 vs 网友自制" 的隐式区分 (NULL=网友)
--   - tags 通过 threed_tags 关联, tag_type='threed'

CREATE TABLE `threed` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `title` varchar(500) NOT NULL COMMENT '作品名 (唯一必填业务字段)',
  `media_folder` varchar(500) NOT NULL COMMENT '视频路径 (如 /videos/threed_hls/X/season01/)',

  `description` text DEFAULT NULL COMMENT '简介 (网友自制可空)',
  `cover_url` varchar(500) DEFAULT NULL COMMENT '封面图片 (网友自制可空, service 拼 CDN)',
  `studio` varchar(255) DEFAULT NULL COMMENT '制作方 (3D 麻吕本家 / NULL=网友自制)',
  `total_episodes` int DEFAULT NULL COMMENT '集数 (NULL=未知, 1=单集, >1=多集)',
  `release_date` date DEFAULT NULL COMMENT '発売日',

  `media_format` enum('hls','mp4','mkv') DEFAULT 'hls' COMMENT '视频格式',
  `view_count` bigint DEFAULT '0' COMMENT '观看数',
  `favorite_count` bigint DEFAULT '0' COMMENT '收藏数',

  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

  PRIMARY KEY (`id`),
  KEY `idx_studio` (`studio`),
  KEY `idx_release` (`release_date`),
  KEY `idx_views` (`view_count`),
  KEY `idx_favorite` (`favorite_count`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='3D CG 视频信息表 (含 3D 麻吕系列 + 网友自制)';


-- ============================================================
-- 表 2: threed_tags (threed × tag 关联表)
-- ============================================================
CREATE TABLE `threed_tags` (
  `threed_id` bigint NOT NULL,
  `tag_id` bigint NOT NULL,
  PRIMARY KEY (`threed_id`, `tag_id`),
  KEY `idx_tag` (`tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;


-- ============================================================
-- 业务约束:
-- ============================================================
--   1. tags 主表 tag_type 需新增 'threed' 值 (VARCHAR(20), 不需要 schema 改动)
--   2. URL 拼接: total_episodes 为 NULL 或 1 时用 BuildSingleEpisodeURL, >1 用 BuildMultiEpisodeURL
--   3. studio IS NULL → 前端显示 "网友自制" tag (or 啥都不显示)
--   4. cover_url IS NULL → 前端用默认占位图
