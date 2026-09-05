-- 验证码 (批次四 · 注册 / 找回密码 / 改邮箱 共用, §22.3)
--
-- ⛔ 明文不入库: verifier_hash = HMAC-SHA256(pepper, purpose|subject|code)。
-- 6 位码只有 10^6 个可能, 裸哈希在库泄漏时秒破; pepper 在 K8s Secret, 不在库里。
--
-- ⚠️ (subject, purpose) 扮演 selector (人手转录的码没法多抄一段):
--   无未消费行 → 根本没有 → 不计 attempts
--   有行但校验不过 → 找到但不对 → attempts+1, 到上限作废
--
-- ⚠️ subject 的排序规则: 注册时 subject 是 email, 已有用户时是 UUID 字符串。
-- email 的比较必须与 users.email 一致 (utf8mb4_general_ci), 否则 Foo@x.com 与 foo@x.com
-- 会各占一行 —— 与 001_login_failures.sql 的教训同源。

CREATE TABLE IF NOT EXISTS `verification_tokens` (
  `id`            BIGINT       NOT NULL AUTO_INCREMENT,
  `purpose`       VARCHAR(32)  COLLATE utf8mb4_general_ci NOT NULL,
  `subject`       VARCHAR(255) COLLATE utf8mb4_general_ci NOT NULL,
  `payload`       VARCHAR(255) COLLATE utf8mb4_general_ci NULL,
  `verifier_hash` BINARY(32)   NOT NULL,
  `attempts`      TINYINT      NOT NULL DEFAULT 0,
  `expires_at`    DATETIME     NOT NULL,
  `consumed_at`   DATETIME     NULL,
  `created_at`    DATETIME     NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_subject_purpose` (`subject`, `purpose`, `consumed_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
