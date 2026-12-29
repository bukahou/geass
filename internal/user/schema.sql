-- user 服务的表 (用户 / 会话 / 权限 / 登录历史 / 第三方身份 / 设置 / 统计 / 验证码 / 登录失败计数)
--
-- 下面的建表语句由 dev 库的 SHOW CREATE TABLE 导出 (⛔ 不手抄), 去掉了表选项里的 AUTO_INCREMENT 计数。
-- 生产库的结构以 TiDB Cloud 为准, 依赖它之前先在生产库只读核对。Go 不调 GORM AutoMigrate;
-- 本文件用于代码对齐参考, 以及 CI 给落库测试建库 (见 .github/workflows/test.yml)。

CREATE TABLE IF NOT EXISTS `users` (
  `id` binary(16) NOT NULL COMMENT 'UUIDv7 (RFC 9562), 时间有序',
  `username` varchar(64) COLLATE utf8mb4_general_ci NOT NULL COMMENT '唯一登录标识; OIDC 可能无邮箱但必有 username',
  `status` tinyint NOT NULL DEFAULT '0' COMMENT '0=inactive 1=active 2=banned; ⚠️ 零值刻意是 inactive, Go 零值不得等于"可登录"',
  `created_at` datetime NOT NULL,
  `updated_at` datetime NOT NULL,
  `password_hash` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT 'BCrypt; NULL=纯 OIDC 账号, ⛔ 无找回/改密',
  `password_changed_at` datetime DEFAULT NULL COMMENT '改密吊销此前全部 token',
  `email` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '本应用验证过的',
  `email_verified` tinyint(1) NOT NULL DEFAULT '0',
  `upstream_email` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL COMMENT '上游 IdP 声称的; ⛔ 永不提升为 email',
  `display_name` varchar(128) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `avatar_url` varchar(500) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `locale` varchar(16) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `last_login_at` datetime DEFAULT NULL,
  `last_login_ip` varbinary(16) DEFAULT NULL COMMENT '⚠️ 解析后的可信 IP (CF-Connecting-IP), ⛔ 不是 XFF 整条链',
  `deleted_at` datetime DEFAULT NULL COMMENT '软删除',
  `kind` tinyint NOT NULL DEFAULT '0' COMMENT '账号种类: 0=未知 1=本地 2=第三方; 零值刻意是未知, 建号时定下、之后不变',
  `internal_id` varchar(64) COLLATE utf8mb4_bin DEFAULT NULL COMMENT '第三方账号的稳定键, 由身份内核给; 没有就是 NULL (⛔ 不存空串); ⛔ 不外泄、不进日志',
  `upstream_email_verified` tinyint(1) NOT NULL DEFAULT '0' COMMENT '上游说 upstream_email 验证过没有; ⛔ 与 email_verified (本应用验证过的) 是两回事',
  `must_change` tinyint(1) NOT NULL DEFAULT '0' COMMENT '下次登录必须先改口令',
  PRIMARY KEY (`id`) /*T![clustered_index] CLUSTERED */,
  UNIQUE KEY `uk_username` (`username`),
  UNIQUE KEY `uk_email` (`email`) COMMENT '⚠️ NULL 豁免唯一约束 —— 所以多个纯 OIDC 账号(email 为 NULL)不会互撞; 而两个密码账号不得共用邮箱, 否则按邮箱找回密码会有歧义',
  UNIQUE KEY `uk_internal_id` (`internal_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='用户主体; ⛔ 无 role 列, 权限在 user_permissions';

-- prev_refresh_hash 另有一个用处: 重用宽限内认出刚被换下的那一把 (见 repository/session_store.go)。
CREATE TABLE IF NOT EXISTS `user_sessions` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `user_id` binary(16) NOT NULL,
  `refresh_hash` binary(32) DEFAULT NULL COMMENT 'SHA-256(refresh_token); ⛔ 明文永不入库',
  `prev_refresh_hash` binary(32) DEFAULT NULL COMMENT '上一个哈希; ⭐ 重放检测的归属判定依据, 不是宽限期',
  `device_info` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `ip_address` varchar(45) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `user_agent` text COLLATE utf8mb4_general_ci DEFAULT NULL,
  `expires_at` datetime NOT NULL,
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `last_active_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `is_valid` tinyint(1) DEFAULT '1',
  `authenticated_at` datetime DEFAULT NULL COMMENT '这次登录认证完成的时刻; NULL=没记',
  `upstream` varchar(32) COLLATE utf8mb4_bin DEFAULT NULL COMMENT '经哪个上游登录的 (google); NULL=不是经身份内核的第三方登录',
  PRIMARY KEY (`id`) /*T![clustered_index] CLUSTERED */,
  UNIQUE KEY `uk_refresh_hash` (`refresh_hash`),
  KEY `idx_user_id` (`user_id`),
  KEY `idx_expires` (`expires_at`),
  KEY `idx_valid` (`is_valid`),
  KEY `idx_prev_refresh_hash` (`prev_refresh_hash`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE IF NOT EXISTS `user_permissions` (
  `user_id` binary(16) NOT NULL,
  `permission` varchar(64) COLLATE utf8mb4_general_ci NOT NULL COMMENT '<资源>:<动作> 或 *; ⛔ 只精确匹配与单个 *, 不做部分通配',
  `granted_at` datetime NOT NULL,
  `expires_at` datetime DEFAULT NULL COMMENT '留列(VIP 天然有期限), 逻辑可后做',
  `granted_by` binary(16) DEFAULT NULL COMMENT '仅 atlhyper 需要(破坏性集群操作的审计要素)',
  PRIMARY KEY (`user_id`,`permission`) /*T![clustered_index] CLUSTERED */,
  KEY `idx_permission` (`permission`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='权限; ⭐ 刚注册用户权限集为空是事实不是缺陷';

CREATE TABLE IF NOT EXISTS `user_logins` (
  `id` int NOT NULL AUTO_INCREMENT,
  `user_id` binary(16) NOT NULL,
  `login_time` datetime DEFAULT CURRENT_TIMESTAMP,
  `logout_time` datetime DEFAULT NULL,
  `ip_address` varchar(50) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `device_info` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `login_status` varchar(50) COLLATE utf8mb4_general_ci DEFAULT 'Success',
  `failure_reason` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL,
  PRIMARY KEY (`id`) /*T![clustered_index] CLUSTERED */,
  KEY `idx_user` (`user_id`),
  KEY `idx_time` (`login_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='用户登录记录';

CREATE TABLE IF NOT EXISTS `identities` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `user_id` binary(16) NOT NULL,
  `provider` varchar(32) NOT NULL COMMENT '固定 akasha; 预留将来直连其他 IdP',
  `subject` varchar(255) NOT NULL COMMENT 'akasha 给的 sub (pairwise, 仅对 geass 有效)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`) /*T![clustered_index] CLUSTERED */,
  UNIQUE KEY `uk_provider_subject` (`provider`,`subject`),
  KEY `idx_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='上游身份 → geass 账号的映射; 一个上游身份永远只对应一个账号';

-- 每寄一封信记一行, 给后台看发信是不是坏了。
-- ⛔ 不存收件地址、验证码、链接, 也不存发信服务器回的原文 (里面常带着地址)。
CREATE TABLE IF NOT EXISTS `mail_deliveries` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `sent_at` datetime NOT NULL COMMENT '寄出或没寄成的时刻',
  `kind` varchar(64) NOT NULL COMMENT '哪种信: code:<验证码的用途> 或 notice:<通知的种类>',
  `locale` varchar(16) NOT NULL COMMENT '信的语言',
  `failure` varchar(16) DEFAULT NULL COMMENT '没寄出的原因大类: unreachable / auth / refused / timeout / other; NULL = 寄出了 (发信服务器收下了, 不等于对方收到)',
  PRIMARY KEY (`id`) /*T![clustered_index] CLUSTERED */,
  KEY `idx_sent_at` (`sent_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='每寄一封信记一行; 不含收件地址与内容';

CREATE TABLE IF NOT EXISTS `verification_tokens` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `purpose` varchar(32) COLLATE utf8mb4_general_ci NOT NULL,
  `subject` varchar(255) COLLATE utf8mb4_general_ci NOT NULL,
  `payload` varchar(255) COLLATE utf8mb4_general_ci DEFAULT NULL,
  `verifier_hash` binary(32) NOT NULL,
  `attempts` tinyint NOT NULL DEFAULT '0',
  `expires_at` datetime NOT NULL,
  `consumed_at` datetime DEFAULT NULL,
  `created_at` datetime NOT NULL,
  PRIMARY KEY (`id`) /*T![clustered_index] CLUSTERED */,
  KEY `idx_subject_purpose` (`subject`,`purpose`,`consumed_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE IF NOT EXISTS `login_failures_account` (
  `key` varchar(255) COLLATE utf8mb4_general_ci NOT NULL,
  `count` int NOT NULL DEFAULT '0',
  `first_fail_at` datetime NOT NULL,
  `last_fail_at` datetime NOT NULL,
  PRIMARY KEY (`key`) /*T![clustered_index] CLUSTERED */,
  KEY `idx_last_fail` (`last_fail_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='登录失败计数(账号维度); key 含用户提交原文, 按 PII 对待, 须有保留期';

CREATE TABLE IF NOT EXISTS `login_failures_ip` (
  `key` varchar(64) NOT NULL,
  `count` int NOT NULL DEFAULT '0',
  `first_fail_at` datetime NOT NULL,
  `last_fail_at` datetime NOT NULL,
  PRIMARY KEY (`key`) /*T![clustered_index] CLUSTERED */,
  KEY `idx_last_fail` (`last_fail_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='登录失败计数(IP维度); 与账号维度必须是两个独立计数器, 不得合成复合键';
