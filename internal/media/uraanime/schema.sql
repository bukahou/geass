-- ============================================================
-- ura_anime 资源相关 DB schema (开发参考)
-- ============================================================
-- 业务名 "lifan" (里番), Go 包名 uraanime, DB 表名 ura_anime。
-- 跟 av 类似的"单集型", 但有 series / studio 概念。


-- ============================================================
-- 表 1: ura_anime (主表)
-- ============================================================
-- 业务说明:
--   - 单集型 (process-lifan.sh 用 encode_single, URL 无 NN 子目录)
--   - 虽有 episodes 字段, 但实际转码脚本是 single 模式, URL 仍 1 个
--   - URL 拼接: shared.URLBuilder.BuildSingleEpisodeURL

CREATE TABLE `ura_anime` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `title_jp` varchar(255) NOT NULL COMMENT '日文标题 (必填)',
  `description` text COMMENT '作品简介',
  `cover_url` varchar(500) NOT NULL COMMENT '封面图片 (相对路径)',
  `media_folder` varchar(500) NOT NULL COMMENT '媒体文件夹路径',
  `media_format` enum('hls','mp4','mkv') DEFAULT 'hls',
  `series` varchar(255) DEFAULT NULL COMMENT '所属系列 (lifan 独有, 同系列作品聚合)',
  `studio` varchar(255) DEFAULT NULL COMMENT '制作公司',
  `release_date` date DEFAULT NULL COMMENT '发售日期',
  `episodes` int DEFAULT '1' COMMENT '总集数 (DB 保留, 实际单集型仍是 1 个 URL)',
  `duration` int DEFAULT NULL COMMENT '时长 (分钟)',
  `view_count` bigint DEFAULT '0',
  `favorite_count` bigint DEFAULT '0',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_series` (`series`),
  KEY `idx_studio` (`studio`),
  KEY `idx_views` (`view_count`),
  KEY `idx_favorites` (`favorite_count`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='里番作品表';


-- ============================================================
-- 表 2: ura_anime_tags
-- ============================================================
CREATE TABLE `ura_anime_tags` (
  `ura_anime_id` bigint NOT NULL,
  `tag_id` bigint NOT NULL,
  PRIMARY KEY (`ura_anime_id`, `tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
