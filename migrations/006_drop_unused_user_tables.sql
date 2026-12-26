-- 删掉没有代码读写的两张表: user_settings (偏好)、user_stats (观看统计)。
-- 表的现状写在 internal/user/schema.sql (那里已经没有这两张表)。
--
-- ⚠️ 顺序: 与上代码的先后无关 (新旧代码都不读不写)。执行前确认两张都是空的:
--    SELECT (SELECT COUNT(*) FROM `user_settings`) AS settings_rows, (SELECT COUNT(*) FROM `user_stats`) AS stats_rows;

DROP TABLE IF EXISTS `user_settings`;
DROP TABLE IF EXISTS `user_stats`;

-- 回滚: 两张表的建表语句在本文件加入之前的 internal/user/schema.sql 里。
