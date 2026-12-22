-- history 表: 用户播放历史
--
-- 关键约束:
--   - 一集一行: (user_id, media_type, media_id, episode) 唯一, 所有类型都一样,
--     由唯一键 uk_history_user_media_episode 保证 (并发写同一集时, 后到的变成更新)
--   - 单集资源与未带集号的请求 episode = 1
--   - ⚠️ episode 允许 NULL, 而唯一键不管 NULL: 写 NULL 就绕过了这条约束 (服务不会写 NULL)
--   - 写入语句在没有这个键的库上也能工作, 只是不防并发 (先加键还是先上代码都不会出错)
--   - 作品级视图 (列表、作品进度) 取该作品 played_at 最近的那一行
--
-- 字段说明:
--   - watch_duration / total_duration (秒): 新字段, 用于计算进度
--   - progress_percent (小数 0-100): 由 service 层算出 (watch / total * 100)
--   - is_completed: progress_percent >= 90% 时为 true
--   - progress / duration: 老字段, Go 不映射 (DB default 0)
--   - played_at: 这一集最近一次操作时间 (insert / update progress / record play 都更新)
--
-- mediaType enum 取值 (dev 库实测): anime / av / ura_anime /
--   threed / clip / album / drama / movie / voice   (voice 追加在末尾, 只能往末尾加)
--   Go 服务白名单: 上述【除 album 外全部】(见 model.go 的 validMediaTypes)
--   ⚠️ 本文件曾漏记 clip 与 movie, 而白名单里一直有它们 —— 照这份过期
--   注释会判断出"收藏 movie 会失败", 那是错的。以 DB 为准。
--
-- 下面的建表语句由 dev 库的 SHOW CREATE TABLE 导出 (⛔ 不手抄)。生产库的结构以 TiDB Cloud 为准,
-- 依赖它之前先在生产库只读核对。Go 不调 GORM AutoMigrate, 本文件仅用于代码对齐参考。

CREATE TABLE IF NOT EXISTS `history` (
  `id` int NOT NULL AUTO_INCREMENT,
  `user_id` binary(16) NOT NULL,
  `media_type` enum('anime','av','ura_anime','threed','clip','album','drama','movie','voice') COLLATE utf8mb4_general_ci NOT NULL,
  `media_id` bigint NOT NULL,
  `episode` int DEFAULT '1' COMMENT '集数/曲目',
  `watch_duration` int DEFAULT '0',
  `total_duration` int DEFAULT '0',
  `progress_percent` decimal(5,2) DEFAULT '0.00',
  `is_completed` tinyint(1) DEFAULT '0',
  `progress` int DEFAULT '0' COMMENT '播放进度(秒)',
  `duration` int DEFAULT '0' COMMENT '总时长(秒)',
  `played_at` datetime DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_history_user_media_episode` (`user_id`,`media_type`,`media_id`,`episode`),
  KEY `idx_user` (`user_id`),
  KEY `idx_type` (`media_type`),
  KEY `idx_time` (`played_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='播放历史';

-- ============================================================================
-- watch_log: 观看时长日志 (append-only) —— 日记的原料
-- ============================================================================
--
-- ⭐ 2026-09-08 新增。为什么需要它: 现有 history 只存【位置】(看到第几秒),
-- 算不出【看了多久】。而日记要画的是热力日历与月度小结, 那需要时长。
--
-- 写入规则 (在 UpdateProgress 内部, ⛔ 不改它的请求/响应形状):
--   delta = clamp(新位置 − 上次位置, 0, 距上次上报的真实经过时间)
--   delta > 0 时追加一行; 同一 (user,type,id,episode) 且距上一行 < 5 分钟则并入上一行
--
-- ⚠️ clamp 的上界是必须的: 用户拖动进度条会让"位置差"远大于"真实观看时长",
-- ⛔ 不 clamp 的话拖一下进度条就能刷出几小时观看量。
--
-- ⚠️ 上线后日记【只从上线那天开始有数据】—— 历史进度点里没有时长这个信息,
-- 回算不出来。这一点要如实告诉用户, ⛔ 不要让它看起来像 bug。

CREATE TABLE IF NOT EXISTS `watch_log` (
  `id`         bigint      NOT NULL AUTO_INCREMENT,
  `user_id`    binary(16)  NOT NULL,
  `media_type` varchar(16) COLLATE utf8mb4_general_ci NOT NULL,
  `media_id`   bigint      NOT NULL,
  `episode`    int         NOT NULL DEFAULT 1,
  `started_at` datetime    NOT NULL COMMENT '本段观看的开始',
  `seconds`    int         NOT NULL COMMENT '本段实际观看秒数',
  PRIMARY KEY (`id`),
  KEY `idx_user_started` (`user_id`, `started_at`),
  KEY `idx_merge` (`user_id`, `media_type`, `media_id`, `episode`, `started_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='观看时长日志(append-only), 日记的原料';

-- 回滚 (仅 dev):
-- DROP TABLE `watch_log`;
