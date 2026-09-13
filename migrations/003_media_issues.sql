-- 全库媒体问题记录 (2026-09-13 新建, 先在 raspidb 执行并实测)
--
-- 用途: 统一记录"坏掉的资源"—— HLS 缺失 / 封面缺失 / 画质过低 / 时长不符 / 重复 ……
-- 暂无归属模块, 所以放在共用迁移目录。
--
-- ⭐ 选型 (用户拍板): 全库一张表 + (media_type, media_id), 以本表为"可见性"的唯一真相。
--   否决过: 软删除 deleted_at (播不了是可修复故障不是删除, 会误伤收藏/历史)
--           各资源表加 status 列 (与本表双写必然漂移) · 每资源一张问题表 (8 份重复)
--
-- ⚠️ 各资源表的 id 互相撞号 (anime∩ura_anime 60 个、av∩ura_anime 116 个)
--   ⇒ media_id 【必须】与 media_type 联用, 单看 media_id 没有意义。
-- ⚠️ issue_type 故意不用 ENUM: 加一种问题类型不该需要 DDL。
-- ⚠️ blocking 的零值刻意 = 不展示 (沿用"零值不得等于放行"的原则)。
--
-- ⭐ open_key 是 STORED 计算列: 未解决=1, 已解决=NULL。
--   唯一键里含 NULL 的行互不冲突 ⇒ uk_open_issue 保证
--   "同一作品同类问题最多一条未解决记录, 已解决的历史不限"。
--   (MySQL 没有部分唯一索引 WHERE resolved_at IS NULL, 用计算列绕过去)
--   ⛔ 这个写法已在 raspidb(MySQL) 实测; TiDB 上要单独实测, 不能拿 MySQL 的结果代替。
--
-- ⚠️ 字符串列全部显式 COLLATE: TiDB 服务器默认 utf8mb4_bin, 不写就可能继承成大小写敏感。

CREATE TABLE IF NOT EXISTS `media_issues` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `media_type` enum('anime','av','ura_anime','threed','clip','album','drama','movie') COLLATE utf8mb4_general_ci NOT NULL COMMENT '与 history/favorites 同一套枚举',
  `media_id` bigint NOT NULL COMMENT '各表 id 会撞号，必须与 media_type 联用',
  `issue_type` varchar(32) COLLATE utf8mb4_general_ci NOT NULL COMMENT 'hls_missing / cover_missing / low_quality / duration_mismatch / duplicate …',
  `blocking` tinyint(1) NOT NULL DEFAULT '1' COMMENT '1=影响播放, 列表不展示; 0=只记录。⚠️ 零值刻意=不展示',
  `detail` varchar(500) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `detected_by` varchar(32) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'manual' COMMENT 'manual / 检查脚本名',
  `detected_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `resolved_at` datetime DEFAULT NULL,
  `resolution` varchar(500) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '怎么修好的',
  `open_key` tinyint GENERATED ALWAYS AS (if((`resolved_at` is null),1,NULL)) STORED COMMENT '未解决=1 / 已解决=NULL，用于同一问题只能有一条未解决记录',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_open_issue` (`media_type`,`media_id`,`issue_type`,`open_key`),
  KEY `idx_media_open` (`media_type`,`media_id`,`resolved_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='全库媒体问题记录';

-- 回滚:
-- DROP TABLE `media_issues`;
