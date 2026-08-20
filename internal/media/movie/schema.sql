-- movie: 电影资源 (schema 真理源, 手动 SQL 纪律 — 不用 migration 工具, 不调 AutoMigrate)
--
-- 与既有资源的关系:
--   - 结构上最接近 threed/clip 的新式精简 schema (非 drama 的 Java 老 schema)
--   - 但【元数据显著更丰富】: 电影是标准化程度最高的媒介, TMDb 一次调用即可补全
--     导演/编剧/主演/片长/评分/原名/标语/剧照, 手工只需填片名与 tmdb_id
--   - 【恒单集】: 不设 total_episodes, 播放 URL 走扁平结构 BuildSingleEpisodeURL
--     (<folder>/index.m3u8)。上下部影片录成两条记录, 标题带「上/下」
--
-- 执行: mysql -h <host> -u <user> -p geass_v2 < internal/media/movie/schema.sql

CREATE TABLE IF NOT EXISTS movie (
  id             BIGINT AUTO_INCREMENT PRIMARY KEY,

  -- ---- 身份 ----
  title_cn       VARCHAR(255) NOT NULL COMMENT '中文名 (主标题, 去重键)',
  title_original VARCHAR(255) NULL     COMMENT '原名 (外语片): Interstellar',
  release_date   DATE         NULL     COMMENT '上映日期',
  runtime        INT          NULL     COMMENT '片长 (分钟)',

  -- ---- 出品 ----
  country        VARCHAR(64)  NULL     COMMENT '制片国家/地区, 逗号分隔 (合拍片): US,GB',
  language       VARCHAR(32)  NULL     COMMENT '原始语言: en/zh/ja/ko',

  -- ---- 主创 (逗号分隔, 检索走 FIND_IN_SET 精确 token 匹配, 同 clip.actors) ----
  director       VARCHAR(255) NULL     COMMENT '导演',
  writers        VARCHAR(255) NULL     COMMENT '编剧',
  actors         VARCHAR(500) NULL     COMMENT '主演 (取前若干位)',

  -- ---- 呈现 ----
  tagline        VARCHAR(255) NULL     COMMENT '一句话标语',
  description    TEXT         NULL     COMMENT '剧情简介',
  cover_url      VARCHAR(500) NULL     COMMENT '竖版海报 2:3',
  backdrop_url   VARCHAR(500) NULL     COMMENT '横版剧照 16:9 — 详情页大图, 电影特有',

  -- ---- 评价与溯源 ----
  rating         DECIMAL(3,1) NULL     COMMENT '评分 0.0-10.0',
  tmdb_id        INT          NULL     COMMENT 'TMDb ID — 留存以便随时重新拉取更新 (评分会变)',
  imdb_id        VARCHAR(16)  NULL     COMMENT 'tt0816692',

  -- ---- 媒体 (内部实现细节, 不出 API) ----
  media_folder   VARCHAR(500) NOT NULL COMMENT '/videos/movie_hls/<name>/ (扁平, 无集号子目录)',
  media_format   ENUM('hls','mp4','mkv') NOT NULL DEFAULT 'hls',
  resolution     VARCHAR(16)  NULL     COMMENT '源画质: 1080p / 2160p',

  -- ---- 统计 ----
  view_count     BIGINT NOT NULL DEFAULT 0,
  favorite_count BIGINT NOT NULL DEFAULT 0,
  created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,

  UNIQUE KEY uk_title_cn (title_cn),
  KEY idx_release (release_date),
  KEY idx_view (view_count),
  KEY idx_rating (rating),
  KEY idx_country (country),
  KEY idx_tmdb (tmdb_id)
) COMMENT '电影 — 恒单集, 元数据完整体 (TMDb 补全)';

CREATE TABLE IF NOT EXISTS movie_tags (
  movie_id BIGINT NOT NULL,
  tag_id   BIGINT NOT NULL,
  PRIMARY KEY (movie_id, tag_id),
  KEY idx_tag (tag_id)
) COMMENT 'movie ↔ tags 多对多 (tag_type=movie)';

-- 电影类型词表 (TMDb 官方 19 类 genres 的中文映射, 补全脚本直接按名匹配)
INSERT IGNORE INTO tags (name, tag_type) VALUES
  ('动作','movie'), ('冒险','movie'), ('动画','movie'), ('喜剧','movie'),
  ('犯罪','movie'), ('纪录片','movie'), ('剧情','movie'), ('家庭','movie'),
  ('奇幻','movie'), ('历史','movie'), ('恐怖','movie'), ('音乐','movie'),
  ('悬疑','movie'), ('爱情','movie'), ('科幻','movie'), ('电视电影','movie'),
  ('惊悚','movie'), ('战争','movie'), ('西部','movie');
