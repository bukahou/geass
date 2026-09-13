-- history 表: 用户播放历史 (复用 Java 旧版表, 不改 schema)
--
-- 关键约束:
--   - 没有 UNIQUE 约束, 业务层做 dedup ("先 SELECT 再 INSERT/UPDATE")
--   - 对于 non-anime 资源, (user_id, media_type, media_id) 业务上唯一
--   - 对于 anime, (user_id, media_type, media_id, episode) 业务上唯一
--   - episode 字段对非 anime 资源恒为 1
--
-- 字段说明:
--   - watch_duration / total_duration (秒): 新字段, 用于计算进度
--   - progress_percent (小数 0-100): 由 service 层算出 (watch / total * 100)
--   - is_completed: progress_percent >= 90% 时为 true
--   - progress / duration: 老字段, Go 不映射 (DB default 0)
--   - played_at: 最近一次操作时间 (insert / update progress / record play 都更新)
--
-- mediaType enum 取值 (2026-09-08 对 DB 实测): anime / av / ura_anime /
--   threed / clip / album / drama / movie
--   Go 服务白名单: 上述【除 album 外全部】(见 model.go 的 validMediaTypes)
--   ⚠️ 本文件曾漏记 clip 与 movie, 而白名单里一直有它们 —— 照这份过期
--   注释会判断出"收藏 movie 会失败", 那是错的。以 DB 为准。
--
-- Schema 由 Java 旧版定型, Go 不调 GORM AutoMigrate, 仅用于代码对齐参考。

CREATE TABLE IF NOT EXISTS history (
    id                INT          NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id           INT          NOT NULL,
    media_type        ENUM('anime','av','ura_anime','threed','clip','album','drama','movie') NOT NULL,
    media_id          BIGINT       NOT NULL,
    episode           INT          DEFAULT 1,
    watch_duration    INT          DEFAULT 0,
    total_duration    INT          DEFAULT 0,
    progress_percent  DECIMAL(5,2) DEFAULT 0.00,
    is_completed      TINYINT(1)   DEFAULT 0,
    progress          INT          DEFAULT 0,    -- 老字段, Go 不映射
    duration          INT          DEFAULT 0,    -- 老字段, Go 不映射
    played_at         DATETIME     DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_user_id (user_id),
    INDEX idx_media (media_type, media_id),
    INDEX idx_played_at (played_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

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
