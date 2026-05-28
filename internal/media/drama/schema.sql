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
--   4. 制作信息: drama 无 studio/director, anime 有
--   5. 季度信息: drama 无 season, anime 有
--   6. 评分: drama 无 rating, anime 有 (排序时无 RATING 候选)
--   7. 子表: drama 无 drama_episodes (anime 有 anime_episodes, drama 直接按 total_episodes 数值动态生成 URL 列表)
--   8. 字段类型: drama view_count/favorite_count 是 INT, anime 是 BIGINT


-- ============================================================
-- 表 1: drama (主表, 16 字段)
-- ============================================================
-- 业务说明:
--   - 国际电视剧 (CN/JP/KR/US 等), drama_type = TV / Web / Movie
--   - 没有 episodes 子表, 集数靠 total_episodes 字段
--   - URL 拼接: 多集型 (跟 anime 一致, 用 BuildMultiEpisodeURL)

CREATE TABLE `drama` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `title_cn` varchar(255) NOT NULL COMMENT '中文名',
  `title_original` varchar(255) DEFAULT NULL COMMENT '原名（其他语言, 不限定日文/英文）',
  `description` text COMMENT '简介',
  `cover_url` varchar(512) NOT NULL COMMENT '封面图片路径 (相对, service 拼 CDN)',
  `media_folder` varchar(512) NOT NULL COMMENT '视频文件夹路径 (如 /videos/drama_hls/X/season01/)',
  `media_format` varchar(20) DEFAULT 'hls' COMMENT '视频格式: hls/mp4',
  `drama_type` varchar(50) DEFAULT 'TV' COMMENT '类型: TV / Web / Movie',
  `country` varchar(10) DEFAULT 'CN' COMMENT '国家: CN / JP / KR / US / UK / TW / HK 等',
  `total_episodes` int DEFAULT '1' COMMENT '总集数',
  `is_completed` tinyint(1) DEFAULT '1' COMMENT '是否完结 (0-连载中 1-已完结, drama 默认完结)',
  `release_date` date DEFAULT NULL COMMENT '首播日期',
  `view_count` int DEFAULT '0' COMMENT '观看次数 (注意: INT 不是 BIGINT, 跟 anime 不同)',
  `favorite_count` int DEFAULT '0' COMMENT '收藏次数 (同上)',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_country` (`country`),
  KEY `idx_release_date` (`release_date`),
  KEY `idx_view_count` (`view_count`),
  KEY `idx_favorite_count` (`favorite_count`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='电视剧表';


-- ============================================================
-- 表 2: drama_tags (drama × tag 关联表, 多对多)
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
