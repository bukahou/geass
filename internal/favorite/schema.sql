-- favorites 表: 用户收藏
--
-- 关键约束:
--   - UNIQUE KEY (user_id, media_type, media_id) ← 跟 history 不同, DB 强制防重复
--   - 业务层 isFavorited 查重是双保险, DB 是兜底
--
-- mediaType enum 取值 (dev 库实测): anime / av / ura_anime /
--   threed / clip / album / drama / movie / voice   (voice 追加在末尾, 只能往末尾加)
--   Go 服务白名单: 上述【除 album 外全部】(见 model.go 的 validMediaTypes)
--   ⚠️ 本文件曾漏记 clip 与 movie, 而白名单里一直有它们 —— 照这份过期
--   注释会判断出"收藏 movie 会失败", 那是错的。以 DB 为准。
--
-- 跟 history 的差异:
--   - 无进度字段 (只存收藏关系)
--   - 有 UNIQUE 约束 (history 无)
--   - 排序按 created_at DESC (history 按 played_at DESC)
--
-- 下面的建表语句由 dev 库的 SHOW CREATE TABLE 导出 (⛔ 不手抄)。生产库的结构以 TiDB Cloud 为准,
-- 依赖它之前先在生产库只读核对。Go 不调 GORM AutoMigrate, 本文件仅用于代码对齐参考。

CREATE TABLE IF NOT EXISTS `favorites` (
  `id` int NOT NULL AUTO_INCREMENT,
  `user_id` binary(16) NOT NULL,
  `media_type` enum('anime','av','ura_anime','threed','clip','album','drama','movie','voice') COLLATE utf8mb4_general_ci NOT NULL,
  `media_id` bigint NOT NULL,
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_media` (`user_id`,`media_type`,`media_id`),
  KEY `idx_user` (`user_id`),
  KEY `idx_type` (`media_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='用户收藏';

-- ratings 表: 用户评分 (1–5 星), 与收藏同属「某人对某部作品的标记」, 由 favorite 服务读写
--
--   - 主键 (user_id, media_type, media_id): 同一用户同一作品只有一个分数, 改分 = 覆盖
--   - media_type 用 varchar(16) + 应用层白名单 (可打分的类型只在 internal/favorite/rating.go 定义一处),
--     ⛔ 不用 ENUM —— 与 follows / collection_items 同一约定; DB 不兜底非法值, service 层校验是必须的
--   - stars 的 1–5 范围由 service 层校验: TiDB 默认不执行 CHECK 约束 (tidb_enable_check_constraint=OFF),
--     ⛔ 不写一个不生效的 CHECK
--   - idx_user_type_stars: 按「某用户某类型的分数档」取 media_id (聚簇主键的列随二级索引存, 覆盖查询)
--   - updated_at 由 DB 维护: 改分时自动更新; 同一分数重复设不改行 ⇒ 不变
--   - user_id 是 BINARY(16) UUID, 与 users.id / favorites 同型

CREATE TABLE IF NOT EXISTS `ratings` (
  `user_id`    binary(16)  NOT NULL,
  `media_type` varchar(16) COLLATE utf8mb4_general_ci NOT NULL COMMENT '应用层白名单校验, ⛔ 不用 ENUM',
  `media_id`   bigint      NOT NULL,
  `stars`      tinyint     NOT NULL COMMENT '1–5 星, 范围由应用层校验',
  `created_at` datetime    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`user_id`, `media_type`, `media_id`),
  KEY `idx_user_type_stars` (`user_id`, `media_type`, `stars`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='用户评分';

-- 回滚: DROP TABLE `ratings`;
