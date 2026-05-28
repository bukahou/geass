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

CREATE TABLE IF NOT EXISTS tags (
    id          BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(50) NOT NULL,
    tag_type    VARCHAR(20) NOT NULL,
    created_at  DATETIME    DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
