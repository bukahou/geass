-- favorites 表: 用户收藏 (复用 Java 旧版表, 不改 schema)
--
-- 关键约束:
--   - UNIQUE KEY (user_id, media_type, media_id) ← 跟 history 不同, DB 强制防重复
--   - 业务层 isFavorited 查重是双保险, DB 是兜底
--
-- mediaType enum 取值: anime / av / ura_anime / threed / album / drama
--   Go 服务白名单: anime / av / ura_anime / drama (剔除 album + threed)
--
-- 跟 history 的差异:
--   - 无进度字段 (只存收藏关系)
--   - 有 UNIQUE 约束 (history 无)
--   - 排序按 created_at DESC (history 按 played_at DESC)
--
-- Schema 由 Java 旧版定型, Go 不调 GORM AutoMigrate, 仅用于代码对齐参考。

CREATE TABLE IF NOT EXISTS favorites (
    id          INT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id     INT      NOT NULL,
    media_type  ENUM('anime','av','ura_anime','threed','album','drama') NOT NULL,
    media_id    BIGINT   NOT NULL,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_user_media (user_id, media_type, media_id),
    KEY idx_user (user_id),
    KEY idx_type (media_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户收藏';
