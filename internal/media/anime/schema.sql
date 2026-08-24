-- ============================================================
-- anime 资源相关 DB schema (开发参考, 非 migration 文件)
-- ============================================================
-- 用途:
--   - 写 model.go / repository.go / mapper.go 时对照字段定义
--   - 改 schema 时同步更新本文件 (TiDB 改 → 同步本文件 → commit)
--   - 不会被任何工具执行 (我们不用 Atlas / golang-migrate, schema 真理在 TiDB)
--
-- ⚠️ 本文件受 internal/media/schema_consistency_test.go 约束:
--    列名与 model.go 的 gorm:"column:" tag 必须一一对应, 缺一即 CI 失败。
--    该测试是为了防住"DB 加了列, 代码没跟上"这类静默缺口 (drama 曾落后 9 列 6 周)。
--
-- 跟其他资源的核心差异:
--   1. 三语标题: title_cn + title_jp + title_en (drama 只有 cn + original)
--   2. 有 anime_episodes 子表 (每集标题), 与 drama 同构
--   3. 有 rating (评分榜排序) 与 studio (制作公司筛选)
--   4. season 是 "{年}{季度}" 字符串 (如 2024冬), 年份筛选用 LIKE "{year}%" 前缀匹配
--   5. view_count / favorite_count 是 BIGINT (drama 是 INT)


-- ============================================================
-- 表 1: anime (主表, 20 字段)
-- ============================================================
-- 业务说明:
--   - 业务唯一标识是 title_jp ("官方正名"), 但 DB 未建唯一索引, 去重靠转码脚本
--   - URL 拼接: 多集型, 用 shared.URLBuilder.BuildMultiEpisodeURL
--     (<folder>/<NN>/index.m3u8, 即使 total_episodes=1 也走 Multi)

CREATE TABLE `anime` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `title_cn` varchar(255) NOT NULL COMMENT '中文标题',
  `title_jp` varchar(255) DEFAULT NULL COMMENT '日文标题',
  `title_en` varchar(255) DEFAULT NULL COMMENT '英文标题',
  `description` text DEFAULT NULL COMMENT '动漫简介',
  `cover_url` varchar(500) NOT NULL COMMENT '封面图片相对路径',
  `media_folder` varchar(500) NOT NULL COMMENT '媒体文件夹相对路径',
  `media_format` enum('hls','mp4','mkv') DEFAULT 'hls' COMMENT '媒体格式: hls/mp4/mkv',
  `anime_type` enum('TV','Movie','OVA','ONA','Special') DEFAULT 'TV' COMMENT '动漫类型',
  `total_episodes` int DEFAULT '1' COMMENT '总集数',
  `is_completed` tinyint(1) DEFAULT '0' COMMENT '是否完结: 0-连载中 1-已完结',
  `studio` varchar(255) DEFAULT NULL COMMENT '制作公司',
  `director` varchar(255) DEFAULT NULL COMMENT '导演',
  `release_date` date DEFAULT NULL COMMENT '首播日期',
  `season` varchar(20) DEFAULT NULL COMMENT '播出季度 如: 2024春',
  `view_count` bigint DEFAULT '0' COMMENT '观看次数',
  `favorite_count` bigint DEFAULT '0' COMMENT '收藏次数',
  `rating` decimal(3,1) DEFAULT '0.0' COMMENT '评分 0.0-10.0',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  KEY `idx_type` (`anime_type`),
  KEY `idx_release` (`release_date`),
  KEY `idx_season` (`season`),
  KEY `idx_views` (`view_count`),
  KEY `idx_favorites` (`favorite_count`),
  KEY `idx_studio` (`studio`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='动漫信息主表';


-- ============================================================
-- 表 2: anime_episodes (子表, 每集标题)
-- ============================================================
-- 业务说明:
--   - 只存集号与标题; 播放 URL 由 service 现拼, 不入库
--   - (anime_id, episode_num) 唯一

CREATE TABLE `anime_episodes` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `anime_id` bigint NOT NULL COMMENT '关联的动漫ID',
  `episode_num` int NOT NULL COMMENT '集数编号',
  `title` varchar(255) DEFAULT NULL COMMENT '剧集标题',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_anime_episode` (`anime_id`, `episode_num`),
  KEY `idx_anime` (`anime_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='动漫剧集详情表';


-- ============================================================
-- 表 3: anime_tags (anime × tag 关联表)
-- ============================================================
CREATE TABLE `anime_tags` (
  `anime_id` bigint NOT NULL,
  `tag_id` bigint NOT NULL,
  PRIMARY KEY (`anime_id`, `tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
