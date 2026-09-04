-- 登录失败计数 (批次一 · 爆破防护)
--
-- ⚠️ COLLATE 必须显式写死, 不得继承服务器默认值。
-- 实测: 本地 MySQL 默认 utf8mb4_0900_ai_ci / 生产 TiDB 默认 utf8mb4_bin,
-- 而 users.username 两边都是 utf8mb4_general_ci。忘写 COLLATE 在生产上
-- 会让 alice / Alice / ALICE 各占一个计数桶, 而 users 视作同一账号 —— 退避被绕开。
-- 见 internal/user/repository/failure_repository_test.go 的见证串测试。
--
-- ⚠️ 两张表而不是一张带维度列的表: 两个维度必须是【独立计数器】。
-- 合成复合键 (IP, 账号) 会被两个维度的轮换分别绕开, 严格弱于任一单键。

CREATE TABLE IF NOT EXISTS `login_failures_account` (
  -- 账号维度: 键是用户提交的用户名原文, 排序规则必须 = users.username
  `key`           VARCHAR(255) COLLATE utf8mb4_general_ci NOT NULL,
  `count`         INT          NOT NULL DEFAULT 0,
  `first_fail_at` DATETIME     NOT NULL,
  `last_fail_at`  DATETIME     NOT NULL,
  PRIMARY KEY (`key`),
  KEY `idx_last_fail` (`last_fail_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci
  COMMENT='登录失败计数(账号维度); key 含用户提交原文, 按 PII 对待, 须有保留期';

CREATE TABLE IF NOT EXISTS `login_failures_ip` (
  -- IP 维度: 键是 CF-Connecting-IP 的字符串, 无折叠问题, 用 bin 精确匹配
  `key`           VARCHAR(64)  COLLATE utf8mb4_bin NOT NULL,
  `count`         INT          NOT NULL DEFAULT 0,
  `first_fail_at` DATETIME     NOT NULL,
  `last_fail_at`  DATETIME     NOT NULL,
  PRIMARY KEY (`key`),
  KEY `idx_last_fail` (`last_fail_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin
  COMMENT='登录失败计数(IP维度); 与账号维度必须是两个独立计数器, 不得合成复合键';
