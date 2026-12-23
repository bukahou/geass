-- 后台看得到的账号资料: users 的只读视图。后台连库的账号只授权视图, 不再授权 users (里面有口令哈希)。
-- 视图的现状写在 internal/admin/schema.sql, 两边的定义必须一致。
--
-- ⚠️ 顺序: 先执行本文件并给后台的连库账号授权, 再上代码 —— 后台凡是显示人名的页都读它。

CREATE OR REPLACE SQL SECURITY DEFINER VIEW `admin_accounts` AS
SELECT `id`, `username`, `display_name`, `avatar_url`, `status`, `last_login_at`
FROM `users`;

-- 回滚 (先把代码退回去):
-- DROP VIEW `admin_accounts`;
