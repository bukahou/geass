-- 身份内核 (akasha pkg/idp 的 localaccount/sqlstore) 自带的表: 登录失败与发码的计数、验证码与设定码、流程状态。
-- 语句由内核给, 这里是逐字的抄本 (有测试比对), ⛔ 不手改; 内核加新的一步时, 在末尾接着抄。
-- 口令、会话、吊销纪元三张用不到 (口令在 users, 会话在 user_sessions, 纪元在 Redis), 随同一步建出来, 空着。

CREATE TABLE IF NOT EXISTS idp_schema_versions (
  component VARCHAR(32) NOT NULL,
  version   INT         NOT NULL,
  PRIMARY KEY (component, version)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_passwords (
  user_id       VARBINARY(128) NOT NULL PRIMARY KEY,
  password_hash VARBINARY(255) NOT NULL,
  must_change   TINYINT        NOT NULL DEFAULT 0,
  changed_at    BIGINT         NULL,
  CHECK (LENGTH(user_id) >= 1),
  CHECK (must_change IN (0, 1))
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_flows (
  flow_key   VARBINARY(128) NOT NULL PRIMARY KEY,
  value      BLOB           NOT NULL,
  nonce      VARBINARY(64)  NOT NULL,
  expires_at BIGINT         NOT NULL,
  KEY idp_local_flows_expires (expires_at),
  CHECK (LENGTH(flow_key) >= 1)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_counters (
  dimension     VARBINARY(32)  NOT NULL,
  counter_key   VARBINARY(255) NOT NULL,
  fail_count    BIGINT         NOT NULL,
  first_fail_at BIGINT         NOT NULL,
  decay_from    BIGINT         NOT NULL,
  PRIMARY KEY (dimension, counter_key),
  KEY idp_local_counters_decay (decay_from),
  CHECK (LENGTH(dimension) >= 1)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_codes (
  purpose     VARBINARY(64)   NOT NULL,
  subject     VARBINARY(255)  NOT NULL,
  id          VARBINARY(64)   NOT NULL,
  code_hash   VARBINARY(64)   NOT NULL,
  payload     VARBINARY(1024) NOT NULL DEFAULT '',
  attempts    BIGINT          NOT NULL DEFAULT 0,
  expires_at  BIGINT          NOT NULL,
  consumed_at BIGINT          NULL,
  PRIMARY KEY (purpose, subject),
  UNIQUE KEY idp_local_codes_id (id),
  KEY idp_local_codes_subject (subject),
  KEY idp_local_codes_expires (expires_at),
  CHECK (LENGTH(purpose) >= 1)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_sessions (
  id                 VARBINARY(64)  NOT NULL PRIMARY KEY,
  user_id            VARBINARY(128) NOT NULL,
  refresh_hash       VARBINARY(64)  NOT NULL,
  prev_hash          VARBINARY(64)  NULL,
  family_hash        VARBINARY(64)  NULL,
  created_at         BIGINT         NOT NULL,
  last_active_at     BIGINT         NOT NULL,
  expires_at         BIGINT         NOT NULL,
  rotated_at         BIGINT         NULL,
  device_description VARBINARY(1024) NOT NULL DEFAULT '',
  device_source      VARBINARY(255) NOT NULL DEFAULT '',
  methods            VARBINARY(255) NOT NULL DEFAULT '',
  assurance_level    INT            NOT NULL DEFAULT 0,
  authenticated_at   BIGINT         NULL,
  revoked            TINYINT        NOT NULL DEFAULT 0,
  UNIQUE KEY idp_local_sessions_hash (refresh_hash),
  UNIQUE KEY idp_local_sessions_family (family_hash),
  KEY idp_local_sessions_user (user_id),
  KEY idp_local_sessions_prev (prev_hash),
  KEY idp_local_sessions_expires (expires_at),
  CHECK (LENGTH(user_id) >= 1),
  CHECK (revoked IN (0, 1))
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_epochs (
  epoch_key VARBINARY(128) NOT NULL PRIMARY KEY,
  epoch     BIGINT         NOT NULL,
  KEY idp_local_epochs_epoch (epoch)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

INSERT INTO idp_schema_versions (component, version) VALUES ('localaccount', 1);
