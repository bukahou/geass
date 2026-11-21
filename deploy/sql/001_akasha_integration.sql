-- 001_akasha_integration.sql
--
-- ⛔ 已执行, 仅作存档, 勿重放: 这些变更已在 dev 库与生产库生效。下面的执行说明与
--    类型描述 (如 user_id INT) 写于用户 id 迁到 UUID 之前, 不代表当前表结构。
--
-- geass 接入 akasha (身份中枢) 所需的 schema 变更。
--
-- # 执行纪律
--
-- 本仓不用 migration 工具, DDL 手动执行 (与 GORM AutoMigrate 的禁令一致)。
-- 变更顺序: 先在 raspi5-zero 的 geass_v2 上执行并验证, 确认无误后再由人工
-- 对 TiDB 生产库执行。本文件是两次执行之间【唯一的真理源】——
-- 它进 git, 有 review 有历史; 直接在库里敲的 SQL 两样都没有。
--
-- 幂等: 全部语句可重复执行 (先判存在再改), 中途失败可以直接重跑。
--
-- ⚠️ 对 TiDB 执行前请确认: 生产 users 表的 email 无重复、无空串,
--    否则第 3 段的唯一索引会失败 (raspi 上已验证通过, 但两库数据量不同)。

-- ─────────────────────────────────────────────────────────────
-- 1. users: 邮箱拆两列
-- ─────────────────────────────────────────────────────────────
--
-- 为什么要拆:
--
--   email          用户【向 geass 证明过】的联系方式 (注册时验过码)
--   upstream_email 【上游说的】, 仅供展示与发信, 不可信
--
-- 混在一列里会让这两种截然不同的可信度看起来一样, 而"找回密码"这类功能
-- 恰恰依赖前者。一旦第三方账号的邮箱进了 email 列, 攻击者就能在邮箱验证
-- 宽松的上游注册并填入受害者邮箱, 再通过"找回密码"拿到受害者【密码账号】
-- 的重置链接 —— 不认亲的隔离被一个"贴心功能"整个抹掉。

SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
             WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'upstream_email');
SET @sql := IF(@col = 0,
  'ALTER TABLE users ADD COLUMN upstream_email VARCHAR(255) NULL COMMENT ''上游 IdP 声称的邮箱; 仅展示与发信, 绝不可用于认证决策'' AFTER email',
  'SELECT ''upstream_email 已存在, 跳过''');
PREPARE s FROM @sql; EXECUTE s; DEALLOCATE PREPARE s;

-- ─────────────────────────────────────────────────────────────
-- 2. users: 显式的账号类型
-- ─────────────────────────────────────────────────────────────
--
-- 为什么不靠 password <> '' 隐式判断: 那是用一个字段的副作用表达另一个语义,
-- 读代码的人要先推理才懂, 而推理会出错。显式一列, 意图写在脸上。

SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
             WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'auth_type');
SET @sql := IF(@col = 0,
  'ALTER TABLE users ADD COLUMN auth_type ENUM(''password'',''federated'') NOT NULL DEFAULT ''password'' COMMENT ''password=本地密码账号; federated=第三方账号(无密码, 不可做任何密码操作)'' AFTER upstream_email',
  'SELECT ''auth_type 已存在, 跳过''');
PREPARE s FROM @sql; EXECUTE s; DEALLOCATE PREPARE s;

-- 存量用户全部是密码账号, DEFAULT 'password' 已经覆盖, 无需回填。

-- password 允许空串: 第三方账号没有密码。
-- 保持 NOT NULL 而非改成 NULL —— 空串与 NULL 在这里语义相同, 但 NOT NULL
-- 能挡住"忘了赋值"这类错误, 而 Go 的 string 零值恰好就是空串。
ALTER TABLE users MODIFY COLUMN password VARCHAR(255) NOT NULL DEFAULT ''
  COMMENT 'BCrypt 哈希; 第三方账号恒为空串';

-- ─────────────────────────────────────────────────────────────
-- 3. users: email 改为唯一
-- ─────────────────────────────────────────────────────────────
--
-- 现状是普通索引 idx_email, 唯一性【只靠应用层先查后插】保证 ——
-- 并发注册可以插进两个相同邮箱。这是先于 akasha 接入就存在的问题。
--
-- NULL 豁免唯一性, 所以第三方账号 (email 为 NULL) 不会互相撞 ——
-- 这正是拆列之后才能安全加上这个约束的原因。

SET @idx := (SELECT COUNT(*) FROM information_schema.STATISTICS
             WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND INDEX_NAME = 'idx_email');
SET @sql := IF(@idx > 0, 'ALTER TABLE users DROP INDEX idx_email', 'SELECT ''idx_email 不存在, 跳过''');
PREPARE s FROM @sql; EXECUTE s; DEALLOCATE PREPARE s;

SET @idx := (SELECT COUNT(*) FROM information_schema.STATISTICS
             WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND INDEX_NAME = 'uk_email');
SET @sql := IF(@idx = 0, 'ALTER TABLE users ADD UNIQUE KEY uk_email (email)', 'SELECT ''uk_email 已存在, 跳过''');
PREPARE s FROM @sql; EXECUTE s; DEALLOCATE PREPARE s;

-- ─────────────────────────────────────────────────────────────
-- 4. identities: 上游身份 → geass 账号
-- ─────────────────────────────────────────────────────────────
--
-- ⚠️ subject 是 akasha 给的 pairwise sub —— 它【只对 geass 有效】。
--    同一个人在 atlhyper / atlantis 拿到的是完全不同的值。所以:
--      · 可以写进本表
--      · 绝不可外传, 也绝不可拿去跟其他应用的标识比对 (比不出任何东西)
--
-- user_id 用 INT 而非 BIGINT: 与 users.id 的类型一致。类型不匹配会让
-- JOIN 走不上索引, 而这张表每次登录都要查。

CREATE TABLE IF NOT EXISTS identities (
  id         BIGINT       NOT NULL AUTO_INCREMENT,
  user_id    INT          NOT NULL COMMENT '指向 users.id',
  provider   VARCHAR(32)  NOT NULL COMMENT '固定 akasha; 预留将来直连其他 IdP',
  subject    VARCHAR(255) NOT NULL COMMENT 'akasha 给的 sub (pairwise, 仅对 geass 有效)',
  created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_provider_subject (provider, subject),
  KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
  COMMENT='上游身份 → geass 账号的映射; 一个上游身份永远只对应一个账号';
