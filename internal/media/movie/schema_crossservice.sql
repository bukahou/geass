-- movie 接入收藏 / 历史所需的枚举扩容
--
-- favorites.media_type 与 history.media_type 是 ENUM 而非自由字符串 ——
-- 新增媒体资源时【必须】同步扩容, 否则收藏一部电影会被 MySQL 拒绝:
--   Error 1265: Data truncated for column 'media_type'
-- (Go 侧的 MediaType 常量白名单只挡住了非法值, 挡不住 DB 枚举缺值。)
--
-- 执行: mysql -h <host> -u <user> -p geass_v2 < internal/media/movie/schema_crossservice.sql

ALTER TABLE favorites
  MODIFY COLUMN media_type
  ENUM('anime','av','ura_anime','threed','clip','album','drama','movie') NOT NULL;

ALTER TABLE history
  MODIFY COLUMN media_type
  ENUM('anime','av','ura_anime','threed','clip','album','drama','movie') NOT NULL;
