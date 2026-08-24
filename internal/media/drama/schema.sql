-- ============================================================
-- drama 资源相关 DB schema (开发参考, 非 migration 文件)
-- ============================================================
-- 用途:
--   - 写 model.go / repository.go / mapper.go 时对照字段定义
--   - 改 schema 时同步更新本文件 (TiDB 改 → 同步本文件 → commit)
--   - 不会被任何工具执行 (我们不用 Atlas / golang-migrate, schema 真理在 TiDB)
--
-- 跟 anime 的核心差异 (写代码时注意):
--   1. 标题字段: drama 只有 title_cn + title_original (跨语言), anime 是 cn/jp/en 三语
--   2. 类型字段: drama_type ≠ anime_type
--   3. 国家字段: drama 有 country (CN/JP/KR/US/UK/TW/HK), anime 无
--   4. 季度信息: drama 无 season, 但有 season_number (TMDb 季号)
--   5. 字段类型: drama view_count/favorite_count 是 INT, anime 是 BIGINT
--
-- 2026-08-23 接入 TMDb, 主表 16 → 25 字段:
--   +tmdb_id / season_number / director / actors / rating / backdrop_url
--   +stills_count / episode_runtime / end_date
--   +UNIQUE uk_tmdb_season(tmdb_id, season_number)  ← 同一部剧的不同季是**独立行**
--   +KEY idx_rating
--   并**启用 drama_episodes 子表** (此前集数靠 total_episodes 硬生成, 丢失集标题)
--
-- 契约取舍 (与 av.dmm_cid 同理):
--   - tmdb_id 是外部稳定键, 仅入库去重 / 回填用, **不出 proto / OpenAPI**
--   - stills_count 不出契约, 以拼好的 still_urls 形式出现在 DramaDetail
--   - season_number 要出 (详情页展示"第 N 季")
--
-- 数据陷阱:
--   - end_date 填充率低 (TMDb 未必给), **不可据此判断是否完结** —— 用 is_completed
--   - episode_runtime 是"单集通用时长", 不是每集各自的实际时长
--   - country 是单值 varchar(10) + 精确匹配筛选 (movie 是逗号分隔多值), 合拍剧会失效


-- ============================================================
-- 表 1: drama (主表, 25 字段)
-- ============================================================
-- 业务说明:
--   - 国际电视剧 (CN/JP/KR/US 等), drama_type = TV / Web / Movie
--   - 集数来自 drama_episodes 子表; 子表无记录时 service 降级按 total_episodes 生成
--   - URL 拼接: 多集型 (跟 anime 一致, 用 BuildMultiEpisodeURL)

CREATE TABLE `drama` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `tmdb_id` int DEFAULT NULL COMMENT 'TMDb 剧集 ID (外部稳定键)',
  `season_number` tinyint DEFAULT NULL COMMENT 'TMDb 季号 (一条目多季, 本行对应第几季)',
  `title_cn` varchar(255) utf8mb4_unicode_ci NOT NULL COMMENT '中文名',
  `title_original` varchar(255) utf8mb4_unicode_ci DEFAULT NULL COMMENT '原名（其他语言）',
  `description` text utf8mb4_unicode_ci DEFAULT NULL COMMENT '简介',
  `director` varchar(255) utf8mb4_unicode_ci DEFAULT NULL COMMENT '导演, 逗号分隔',
  `actors` varchar(500) utf8mb4_unicode_ci DEFAULT NULL COMMENT '主演前 5 位, 逗号分隔',
  `rating` decimal(3,1) DEFAULT NULL COMMENT 'TMDb 评分 0-10 (中文剧样本量小, 仅供参考)',
  `cover_url` varchar(512) utf8mb4_unicode_ci NOT NULL COMMENT '封面图片路径',
  `backdrop_url` varchar(512) utf8mb4_unicode_ci DEFAULT NULL COMMENT '横版剧照 16:9 (相对路径, service 拼 CDN)',
  `stills_count` int NOT NULL DEFAULT '0' COMMENT '剧照张数, 路径约定 <media_folder>stills/N.jpg',
  `media_folder` varchar(512) utf8mb4_unicode_ci NOT NULL COMMENT '视频文件夹路径',
  `media_format` varchar(20) utf8mb4_unicode_ci DEFAULT 'hls' COMMENT '视频格式: hls/mp4',
  `drama_type` varchar(50) utf8mb4_unicode_ci DEFAULT 'TV' COMMENT '类型: TV/Web/Movie',
  `country` varchar(10) utf8mb4_unicode_ci DEFAULT 'CN' COMMENT '国家: CN/JP/KR/US/UK/TW/HK等',
  `total_episodes` int DEFAULT '1' COMMENT '总集数',
  `episode_runtime` int DEFAULT NULL COMMENT '单集时长 (分钟)',
  `is_completed` tinyint(1) DEFAULT '1' COMMENT '是否完结',
  `release_date` date DEFAULT NULL COMMENT '首播日期',
  `end_date` date DEFAULT NULL COMMENT '完结日期',
  `view_count` int DEFAULT '0' COMMENT '观看次数',
  `favorite_count` int DEFAULT '0' COMMENT '收藏次数',
  `created_at` timestamp DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) ,
  KEY `idx_country` (`country`),
  KEY `idx_release_date` (`release_date`),
  KEY `idx_view_count` (`view_count`),
  KEY `idx_favorite_count` (`favorite_count`),
  UNIQUE KEY `uk_tmdb_season` (`tmdb_id`,`season_number`),
  KEY `idx_rating` (`rating`)
)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='电视剧表';


-- ============================================================
-- 表 2: drama_episodes (子表, 2026-08-23 启用)
-- ============================================================
-- 业务说明:
--   - 每集一行, (drama_id, episode_num) 唯一
--   - 只存集号与标题; 播放 URL 由 service 用 BuildMultiEpisodeURL 现拼, 不入库
--   - 存量剧可能没有子表记录 → service.buildEpisodeViews 降级为无标题的编号列表

CREATE TABLE `drama_episodes` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `drama_id` bigint NOT NULL COMMENT '关联的剧集ID',
  `episode_num` int NOT NULL COMMENT '集数编号',
  `title` varchar(255) DEFAULT NULL COMMENT '剧集标题',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_drama_episode` (`drama_id`, `episode_num`),
  KEY `idx_drama` (`drama_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='电视剧剧集详情表';


-- ============================================================
-- 表 3: drama_tags (drama × tag 关联表, 多对多)
-- ============================================================
-- 业务说明:
--   - 复合主键 (drama_id, tag_id), 同一对组合不重复
--   - 删除 drama 时**不会**级联删 drama_tags (业务层负责清理)
--   - 查询 anime 的多 tag AND 语义实现:
--     SELECT drama_id FROM drama_tags WHERE tag_id IN (?) GROUP BY drama_id HAVING COUNT(DISTINCT tag_id) = ?

CREATE TABLE `drama_tags` (
  `drama_id` bigint NOT NULL,
  `tag_id` bigint NOT NULL,
  PRIMARY KEY (`drama_id`, `tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 表 3: tags (跨资源共享的标签字典)
-- ============================================================
-- 业务说明:
--   - 多个资源类型共享同一张 tags 表 (anime / drama / av / uraanime)
--   - tag_type 区分用途 (如 "genre" / "studio" / "country" 等)
--   - 删除 drama 后 tag 仍然存在 (因为其他资源可能引用)
--   - drama 包查 tag 详情时不要直接 SELECT tags 表 (跨资源耦合),
--     应该只返回 tag_ids, 让 caller (gateway / 前端) 调 tag service 拿名字

CREATE TABLE `tags` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` varchar(50) NOT NULL,
  `tag_type` varchar(20) NOT NULL COMMENT '标签类型 (genre / country / ...)',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_name_type` (`name`, `tag_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 业务约束 (代码层强制, 非 DB 约束):
-- ============================================================
--   1. drama.media_folder 末尾必须有或没有 `/` 都行, service 层 normalizePath 兜底
--   2. drama 跟 anime 一样是"多集型" (即使 total_episodes=1 也按 NN 子目录组织 HLS)
--   3. URL 拼接走 shared.URLBuilder.BuildMultiEpisodeURL (不要用 SingleEpisodeURL)
--   4. drama 没有 episodes 子表, GetEpisodes 服务方法应该按 total_episodes 动态生成 URL 列表
--   5. 写权限: 业务层禁止调 AutoMigrate, schema 变更走 TiDB 手动 SQL → 同步本文件
