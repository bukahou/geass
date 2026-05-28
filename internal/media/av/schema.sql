-- ============================================================
-- av 资源相关 DB schema (开发参考, 非 migration 文件)
-- ============================================================
-- 跟 anime/drama 的核心差异:
--   1. 业务唯一键: code (番号, UNIQUE) — 主要查询方式
--   2. 单集型: 转码脚本 process-video.sh 用 encode_single, URL 只有 1 个
--   3. 无 total_episodes 字段 (本质就 1 集)
--   4. 独有字段: code / actress / maker / duration
--   5. 无 director / studio / season / country 等概念


-- ============================================================
-- 表 1: av (主表)
-- ============================================================
-- 业务说明:
--   - code 是番号 (SSIS-936 / FSDSS-001 等), UNIQUE, 业务最常用查询键
--   - actress 多人出演时逗号分隔
--   - URL 拼接: 单集型, 用 shared.URLBuilder.BuildSingleEpisodeURL

CREATE TABLE `av` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `code` varchar(50) NOT NULL COMMENT '番号 (UNIQUE, 业务唯一键)',
  `title` varchar(500) DEFAULT NULL COMMENT '作品名',
  `actress` varchar(500) NOT NULL COMMENT '出演者 (多人逗号分隔)',
  `maker` varchar(100) DEFAULT NULL COMMENT 'メーカー / 制造商',
  `release_date` date DEFAULT NULL COMMENT '発売日',
  `duration` int DEFAULT NULL COMMENT '收录时间 (分钟)',
  `cover_url` varchar(500) NOT NULL COMMENT '封面图片 (相对, service 拼 CDN)',
  `media_folder` varchar(500) NOT NULL COMMENT '视频路径 (如 /videos/video_hls/X/season01/)',
  `media_format` enum('hls','mp4','mkv') DEFAULT 'hls' COMMENT '视频格式',
  `view_count` bigint DEFAULT '0' COMMENT '观看数',
  `favorite_count` bigint DEFAULT '0' COMMENT '收藏数',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `code` (`code`),
  KEY `idx_code` (`code`),
  KEY `idx_actress` (`actress`),
  KEY `idx_maker` (`maker`),
  KEY `idx_release` (`release_date`),
  KEY `idx_views` (`view_count`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='AV作品信息表';


-- ============================================================
-- 表 2: av_tags (av × tag 关联表)
-- ============================================================
CREATE TABLE `av_tags` (
  `av_id` bigint NOT NULL,
  `tag_id` bigint NOT NULL,
  PRIMARY KEY (`av_id`, `tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;


-- ============================================================
-- 业务约束:
-- ============================================================
--   1. URL 拼接走 shared.URLBuilder.BuildSingleEpisodeURL (不要用 Multi)
--   2. AVDetail.URL 是单字段 string (非数组), 因为本质就 1 个视频文件
--   3. GetByCode 是业务高频 RPC (前端按番号搜索), 务必加索引 (UNIQUE 已自带)
