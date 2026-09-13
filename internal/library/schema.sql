-- library 服务的三张表: follows / collections / collection_items
--
-- ⭐ 2026-09-08 新建。建表顺序: raspi (dev) 先建并跑通, 生产另行批准后再建。
--
-- ⚠️⚠️ media_type 用 varchar(16) + 应用层白名单, 【不用 ENUM】——
-- 与 favorites / history 那两张老表【刻意不一致】。理由:
-- 再复制三份 ENUM 就意味着加一个媒体类型要改五处 DDL, 而白名单只有一处
-- (internal/library/model.go 的 validMediaTypes)。
-- ⛔ 代价是 DB 不再兜底非法值 —— 所以 service 层的白名单校验是【必须】的,
-- 不是可选的防御。
--
-- ⚠️ 全部 user_id 是 BINARY(16) UUID, 与 users.id / history / favorites 同型。
--
-- ⛔ 永不调用 GORM AutoMigrate。

CREATE TABLE IF NOT EXISTS `follows` (
  `user_id`    binary(16)  NOT NULL,
  `media_type` varchar(16) COLLATE utf8mb4_general_ci NOT NULL COMMENT '应用层白名单校验, ⛔ 不用 ENUM',
  `media_id`   bigint      NOT NULL,
  `since`      datetime    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`user_id`, `media_type`, `media_id`),
  KEY `idx_user_since` (`user_id`, `since`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='追番/追剧关系';

CREATE TABLE IF NOT EXISTS `collections` (
  `id`           bigint      NOT NULL AUTO_INCREMENT,
  `user_id`      binary(16)  NOT NULL,
  `name`         varchar(64) COLLATE utf8mb4_general_ci NOT NULL,
  `kind`         enum('manual','auto') COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'manual',
  `auto_key`     varchar(32) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT 'favorites|following|completed-this-year; manual 为 NULL',
  `is_shareable` tinyint(1)  NOT NULL DEFAULT 0,
  `share_token`  varchar(32) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '不可猜的分享串; 未开分享为 NULL',
  `created_at`   datetime    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`   datetime    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_auto` (`user_id`, `auto_key`) COMMENT '每个 auto 片单每人一份; NULL 豁免唯一 ⇒ manual 不互撞',
  UNIQUE KEY `uk_share_token` (`share_token`),
  KEY `idx_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='片单/歌单';

CREATE TABLE IF NOT EXISTS `collection_items` (
  `collection_id` bigint      NOT NULL,
  `media_type`    varchar(16) COLLATE utf8mb4_general_ci NOT NULL,
  `media_id`      bigint      NOT NULL,
  `added_at`      datetime    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`collection_id`, `media_type`, `media_id`),
  KEY `idx_coll_added` (`collection_id`, `added_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='片单成员';


-- 回滚 (仅 dev):
-- DROP TABLE `collection_items`; DROP TABLE `collections`; DROP TABLE `follows`;
