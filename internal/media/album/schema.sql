-- ============================================================
-- album 资源相关 DB schema (开发参考)
-- ============================================================
-- 跟视频资源 (anime/drama/av/uraanime) 的核心差异:
--   1. 协议: mp3 直接文件 (非 HLS 切片), URL = <cdn>/<file_path> 直接拼
--   2. 子表 tracks 是核心 (不是辅助字段), 业务焦点是单曲
--   3. 无 album_tags 关联表 (album 不参与 tag 系统)
--   4. 统计字段叫 play_count (跟视频 view_count 不同)
--   5. folder 字段叫 folder_path (跟视频 media_folder 不同)
--   6. Go 包名 album (单数), DB 表名 albums (复数, TableName 显式指定)
--   7. Track 无 updated_at 字段 (只有 created_at)


-- ============================================================
-- 表 1: albums (主表, 1 个专辑)
-- ============================================================
CREATE TABLE `albums` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `title` varchar(255) NOT NULL COMMENT '专辑名称',
  `artist` varchar(255) NOT NULL COMMENT '艺术家 / 歌手',
  `category` varchar(100) DEFAULT NULL COMMENT '分类: 动漫 / 流行 / 古风 等',
  `cover_url` varchar(500) DEFAULT NULL COMMENT '封面图片相对路径',
  `folder_path` varchar(500) DEFAULT NULL COMMENT '专辑文件夹相对路径 (跟 tracks.file_path 同源)',
  `release_date` date DEFAULT NULL COMMENT '发行日期',
  `total_tracks` int DEFAULT '0' COMMENT '总曲目数',
  `description` text COMMENT '专辑简介',
  `play_count` bigint DEFAULT '0' COMMENT '播放次数 (跟视频 view_count 不同名)',
  `favorite_count` bigint DEFAULT '0',
  `external_id` bigint DEFAULT NULL COMMENT '外部元数据ID (itunes collectionId / deezer albumId)',
  `metadata_source` varchar(16) DEFAULT NULL COMMENT '元数据来源: itunes / deezer',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_artist` (`artist`),
  KEY `idx_category` (`category`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='音乐专辑表';


-- ============================================================
-- 表 2: tracks (子表, N 首曲目)
-- ============================================================
-- 业务说明:
--   - album_id 外键关联到 albums.id
--   - file_path 是单首 mp3 的相对路径 (如 /Music/X/song.mp3)
--   - URL 拼接: <cdn>/<file_path> 直接拼 (用 shared.URLBuilder.BuildCoverURL 复用)
--   - 无 updated_at 字段 (只 created_at)

CREATE TABLE `tracks` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `album_id` bigint NOT NULL COMMENT '所属专辑ID',
  `title` varchar(255) NOT NULL COMMENT '曲目名称',
  `file_path` varchar(500) NOT NULL COMMENT '音频文件相对路径 (单首 mp3)',
  `duration` int DEFAULT NULL COMMENT '时长(秒)',
  `track_num` int DEFAULT NULL COMMENT '曲目序号',
  `lyrics` text COMMENT '歌词',
  `play_count` bigint DEFAULT '0',
  `favorite_count` bigint DEFAULT '0',
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_album` (`album_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='音乐曲目表';


-- ============================================================
-- 业务约束:
-- ============================================================
--   1. URL 拼接走 shared.URLBuilder.BuildCoverURL (cover + file_path 同模式)
--   2. AlbumDetail.tracks 是核心数据 (不是辅助字段, 跟 anime episodes 不同)
--   3. Track 没有 updated_at 字段
--   4. 无 album_tags 表 (album 不参与 tag 系统)
--   5. Random 用 ORDER BY RAND() 即可 (albums 表 ~100 条, 性能足够)
