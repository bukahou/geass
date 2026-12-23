-- 画质与后台操作记录: 新建 media_quality、admin_operations; media_issues 收音声。
-- 表的现状写在 internal/admin/schema.sql, 两边的定义必须一致。
--
-- ⚠️ 顺序: 先执行本文件, 再上代码 —— 后台总览、外壳都要读 media_quality, 表不在会整页失败。
-- ⚠️ 字符串列显式 COLLATE (同 003)。

-- 1. 每集的播放文件量出来的画质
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

-- 2. 后台的每一次写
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

-- 3. media_issues 收音声: 追加在枚举末尾, 只改元数据, 不重写已有的行
ALTER TABLE `media_issues` MODIFY COLUMN `media_type` enum('anime','av','ura_anime','threed','clip','album','drama','movie','voice') COLLATE utf8mb4_general_ci NOT NULL COMMENT '与 history/favorites 同一套枚举';

-- 回滚 (先把代码退回去; 第三句在有 voice 的行时会失败, 先处理那些行):
-- DROP TABLE `admin_operations`;
-- DROP TABLE `media_quality`;
-- ALTER TABLE `media_issues` MODIFY COLUMN `media_type` enum('anime','av','ura_anime','threed','clip','album','drama','movie') COLLATE utf8mb4_general_ci NOT NULL COMMENT '与 history/favorites 同一套枚举';
