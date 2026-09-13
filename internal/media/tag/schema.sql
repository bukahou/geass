-- tags 表: 5 大资源共享的标签字典 (anime / drama / av / uraanime, album 不参与)
--
-- 字典模式: 全量 99 条, 几乎不变 (运营手动维护)
-- 关联模式: 通过 xxx_tags 关联表跟主资源建立 M:N 关系
--   - anime_tags    (anime_id, tag_id)
--   - drama_tags    (drama_id, tag_id)
--   - av_tags       (av_id, tag_id)
--   - ura_anime_tags (ura_anime_id, tag_id)
--
-- tag_type 取值约定 (Java 旧版定型, Go 沿用):
--   - "anime"  → 用于 anime 资源
--   - "drama"  → 用于 drama 资源
--   - "av"     → 用于 av 资源
--   - "lifan"  → 用于 uraanime 资源 (注: lifan 是 ura_anime 的老命名, 没改)
--
-- Schema 由 Java 旧版定型, Go service 不调用 GORM AutoMigrate(), 仅用于代码对齐参考。

-- ⚠️ 2026-09-13 按 raspidb 的 SHOW CREATE TABLE 重写。旧版本过期了三处:
--   没有唯一键 uk_name_type · 写着库里早已不存在的 idx_name · 没写排序规则。
-- ⭐ 本表是 utf8mb4_unicode_ci, ⛔ 不是全库其它表用的 utf8mb4_general_ci ——
--   新增字符串列必须跟着用 unicode_ci, 否则同表两种排序规则比较时会报错或走不了索引。
-- dmm_genre_id: FANZA ジャンル 官方 id (目前只有 lifan 类有值)。
--   uk_dmm_genre (dmm_genre_id, tag_type): 同类型下官方 id 唯一; 其它类型为 NULL, 不互撞。
CREATE TABLE IF NOT EXISTS `tags` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `tag_type` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `dmm_genre_id` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'FANZA ジャンル 官方 id',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_name_type` (`name`,`tag_type`),
  UNIQUE KEY `uk_dmm_genre` (`dmm_genre_id`,`tag_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
