-- diaries 表: 用户日记
--
-- ⭐ 2026-09-08 新建 (本仓第一张【不是从 Java 旧版继承】的表)。
-- 建表顺序: raspi (dev) 先建并跑通 → 用户批准 → TiDB (prod)。
--
-- 关键设计:
--   - user_id binary(16): UUIDv7, 与 users.id / history.user_id / favorites.user_id 同型
--   - entry_date DATE: 归属日期(JST)。⚠️ 不唯一 —— 一天可以写多条,
--     "一天一条"的约束会让用户在同一天想起第二件事时无处可写
--   - mood NULL = 没标。⛔ 不用 0 表示没标 (0 会变成一个合法心情值)
--   - media_type / media_id 可空: 日记是【用户自己的内容】, 作品是可选的
--   - deleted_at 软删除, 与 users 表一致
--
-- 索引:
--   - idx_user_date   日历视图 (按日期区间查我的日记)
--   - idx_user_created 列表视图 (最近在前)
--
-- ⛔ 永不调用 GORM AutoMigrate。schema 的真理源是 TiDB。

CREATE TABLE IF NOT EXISTS `diaries` (
  `id`         bigint       NOT NULL AUTO_INCREMENT,
  `user_id`    binary(16)   NOT NULL COMMENT 'UUIDv7, 与 users.id 同型',
  `entry_date` date         NOT NULL COMMENT '归属日期(JST); 一天可多条',
  `content`    text         NOT NULL COMMENT '正文',
  `mood`       tinyint      DEFAULT NULL COMMENT '1-5; NULL=没标, ⛔ 不用 0 表示没标',
  `media_type` enum('anime','av','ura_anime','threed','clip','album','drama','movie')
                            DEFAULT NULL COMMENT '可选关联作品; 与 favorites/history 同一套取值',
  `media_id`   bigint       DEFAULT NULL,
  `created_at` datetime     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` datetime     DEFAULT NULL COMMENT '软删除; 与 users 一致',
  PRIMARY KEY (`id`),
  KEY `idx_user_date` (`user_id`, `entry_date`),
  KEY `idx_user_created` (`user_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='用户日记';

-- 回滚 (仅 dev; prod 上执行前请确认表内无数据):
-- DROP TABLE `diaries`;
