-- 后台 (internal/admin) 自己的三张表与一个视图。另外还改九张媒体表里的资料列与它们的标签关联表 (work_field.go), 其余的表都只读。
-- 改表走 migrations/ (004_media_quality.sql、005_admin_accounts_view.sql), 本文件是表的现状, 两边的定义必须一致; 落库测试用它建表。

-- ============================================================================
-- media_quality: 播放文件实测的画质, 每集一行
--
-- 一个事实只放一处, 查询时按类型去各自的地方取 (registry.go 的 qualitySource):
--   - 音声的码率与时长在 voice 表里, 不写这张表 (枚举里就没有它)
--   - 里番的片源码率在 ura_anime.source_bitrate_k 里
-- 宽、高、码率可空: 多集的作品可能只量了第一集的画面, 每集都有时长。
-- ============================================================================
CREATE TABLE IF NOT EXISTS `media_quality` (
  `media_type` enum('anime','av','ura_anime','threed','clip','drama','movie') COLLATE utf8mb4_general_ci NOT NULL COMMENT '取值同 history.media_type; 没有音声 (数字在 voice 表) 与音乐 (不看画质)',
  `media_id` bigint NOT NULL COMMENT '各媒体表的 id 会撞号, 必须与 media_type 联用',
  `episode` int NOT NULL DEFAULT 1 COMMENT '第几集, 从 1 开始; 不分集的作品写 1 (与 history.episode 同一约定)',
  `width` int DEFAULT NULL COMMENT '播放文件的宽; NULL = 这一集只量了时长',
  `height` int DEFAULT NULL,
  `bitrate_k` int DEFAULT NULL COMMENT '播放文件的码率 kbps',
  `source_bitrate_k` int DEFAULT NULL COMMENT '转码前片源的码率 kbps, 只有入库时量得到; 里番不写这里 (在 ura_anime.source_bitrate_k)',
  `duration_s` int NOT NULL COMMENT '播放文件的时长 (秒)',
  `measured_at` datetime NOT NULL COMMENT '量的时间, UTC 墙上时间 (写 UTC_TIMESTAMP(), ⛔ 不写 NOW(): 它随会话时区变)',
  PRIMARY KEY (`media_type`,`media_id`,`episode`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='播放文件实测的画质, 每集一行';

-- ============================================================================
-- media_issues: 作品的问题。后台只写 issue_type = 'low_quality' 的行 (画质标记), 每部作品最多一行:
--   要换源 = 未解决 (resolved_at 为空), blocking = 0
--   就这样 = 已解决, resolution = 'accepted'
-- detail 是标的时候量到的数 (JSON), 用来认出「标过之后文件换了」。撤销 = 删掉这一行, 经过记在 admin_operations。
-- 其他种类的问题 (hls_missing 等) 后台不读也不写。
-- ============================================================================
CREATE TABLE IF NOT EXISTS `media_issues` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `media_type` enum('anime','av','ura_anime','threed','clip','album','drama','movie','voice') COLLATE utf8mb4_general_ci NOT NULL COMMENT '与 history/favorites 同一套枚举',
  `media_id` bigint NOT NULL COMMENT '各表 id 会撞号，必须与 media_type 联用',
  `issue_type` varchar(32) COLLATE utf8mb4_general_ci NOT NULL COMMENT 'hls_missing / cover_missing / low_quality / duration_mismatch / duplicate …',
  `blocking` tinyint(1) NOT NULL DEFAULT '1' COMMENT '1=影响播放, 列表不展示; 0=只记录。⚠️ 零值刻意=不展示',
  `detail` varchar(500) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `detected_by` varchar(32) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'manual' COMMENT 'manual / 检查脚本名',
  `detected_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `resolved_at` datetime DEFAULT NULL,
  `resolution` varchar(500) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '怎么修好的; low_quality 的取值见文件头',
  `open_key` tinyint GENERATED ALWAYS AS (if((`resolved_at` is null),1,NULL)) STORED COMMENT '未解决=1 / 已解决=NULL，用于同一问题只能有一条未解决记录',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_open_issue` (`media_type`,`media_id`,`issue_type`,`open_key`),
  KEY `idx_media_open` (`media_type`,`media_id`,`resolved_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='全库媒体问题记录';

-- ============================================================================
-- admin_operations: 后台的每一次写。批量操作对每个对象各写一行, 用 operation_id 归到一起
-- ============================================================================
CREATE TABLE IF NOT EXISTS `admin_operations` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `operation_id` binary(16) NOT NULL COMMENT '一次操作一个编号 (UUIDv7); 批量操作对每个对象各写一行, 编号相同',
  `actor_id` binary(16) NOT NULL COMMENT '操作人, = users.id',
  `action` varchar(48) COLLATE utf8mb4_general_ci NOT NULL COMMENT '做了什么, 如 quality.mark; 取值在 internal/admin 里定',
  `target_type` varchar(32) COLLATE utf8mb4_general_ci NOT NULL COMMENT '对什么: 作品写媒体类型 (取值同 history.media_type), 其余写对象的种类, 如 user',
  `target_id` varchar(64) COLLATE utf8mb4_general_ci NOT NULL COMMENT '对象的编号; 用户是 UUID 的文字形式',
  `before_state` json DEFAULT NULL COMMENT '改之前; 只写改到的部分',
  `after_state` json DEFAULT NULL COMMENT '改之后; 只写改到的部分',
  `created_at` datetime(3) NOT NULL COMMENT '由服务写入 (+09:00 墙上时间, 与 user_logins.login_time 同一约定)。排先后按它, ⛔ 不按 id: TiDB 每个节点各发一段自增编号',
  PRIMARY KEY (`id`),
  KEY `idx_created` (`created_at`),
  KEY `idx_operation` (`operation_id`),
  KEY `idx_target` (`target_type`,`target_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='后台操作记录 (append-only), 与它记的那次写在同一个事务里';

-- ============================================================================
-- admin_accounts: 后台看得到的账号资料 (users 的只读视图)
--
-- 后台连库的账号只授权这个视图, 不授权 users: 那张表里有口令哈希, 而按列授权在 TiDB 上不起作用。
-- 视图以建它的账号的身份读 users (SQL SECURITY DEFINER), 所以用视图的账号不需要 users 的权限。
-- 只有后台在用的几列; 登录方式、注册时间、设备这些由 user 服务给。
-- ⚠️ 依赖 users: 建表顺序在 internal/user/schema.sql 之后; users 改这几列的名字时要一起改。
-- ============================================================================
CREATE OR REPLACE SQL SECURITY DEFINER VIEW `admin_accounts` AS
SELECT `id`, `username`, `display_name`, `avatar_url`, `status`, `last_login_at`
FROM `users`;
