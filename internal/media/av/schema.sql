-- ============================================================
-- av 资源相关 DB schema (开发参考, 非 migration 文件)
-- ============================================================
-- 跟 anime/drama 的核心差异:
--   1. 业务唯一键: code (番号, UNIQUE) — 主要查询方式; dmm_cid 是外部稳定键 (DMM Content ID)
--   2. 单集型: 转码脚本 process-video.sh 用 encode_single, URL 只有 1 个
--   3. 无 total_episodes 字段 (本质就 1 集)
--   4. 独有字段: code / dmm_cid / actress / maker / label / series / duration / stills_count
--   5. 无 studio / season / country 等概念 (director 自 2026-08-23 起有)
--
-- 2026-08-23 加 6 列 + 3 索引 (dmm_cid / title_en / label / series / director / stills_count),
--            并删除冗余索引 idx_code (与 UNIQUE KEY code 完全重复, UNIQUE 本身就是索引):
--   - raspi 镜像已执行; TiDB 生产待执行 (两库必须一致, 否则 tidbdump 回灌会冲掉)
--   - GORM model / proto / OpenAPI 尚未对齐, 见 README「待对齐」
--   - 剧照不单独建表: stills_count 只记张数, 路径约定 <media_folder>stills/jp-{1..N}.jpg,
--     service 层循环拼 URL 给前端 (前端不知道约定)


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
  `dmm_cid` varchar(50) DEFAULT NULL COMMENT 'DMM Content ID (外部稳定键, 图片 URL 构造参数)',
  `title` varchar(500) DEFAULT NULL COMMENT '作品名',
  `title_en` varchar(500) DEFAULT NULL COMMENT '英文标题 (r18.dev)',
  `actress` varchar(500) NOT NULL COMMENT '出演者 (多人逗号分隔)',
  `maker` varchar(100) DEFAULT NULL COMMENT 'メーカー / 制造商',
  `label` varchar(100) DEFAULT NULL COMMENT 'レーベル (与 maker 不同维度: 1 maker 多 label)',
  `series` varchar(255) DEFAULT NULL COMMENT 'シリーズ',
  `director` varchar(255) DEFAULT NULL COMMENT '監督',
  `release_date` date DEFAULT NULL COMMENT '発売日',
  `duration` int DEFAULT NULL COMMENT '收录时间 (分钟)',
  `cover_url` varchar(500) NOT NULL COMMENT '封面图片 (相对, service 拼 CDN; 2026-08-23 起为 DMM pl 横版 800×538)',
  `stills_count` int NOT NULL DEFAULT '0' COMMENT '剧照张数, 路径约定 <media_folder>stills/jp-{1..N}.jpg',
  `media_folder` varchar(500) NOT NULL COMMENT '视频路径 (如 /videos/video_hls/X/season01/)',
  `media_format` enum('hls','mp4','mkv') DEFAULT 'hls' COMMENT '视频格式',
  `view_count` bigint DEFAULT '0' COMMENT '观看数',
  `favorite_count` bigint DEFAULT '0' COMMENT '收藏数',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `code` (`code`),
  UNIQUE KEY `uk_dmm_cid` (`dmm_cid`),
  KEY `idx_actress` (`actress`),
  KEY `idx_maker` (`maker`),
  KEY `idx_label` (`label`),
  KEY `idx_series` (`series`),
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
