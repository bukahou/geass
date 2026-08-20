#!/usr/bin/env python3
"""
电影元数据补全 (TMDb)

电影是标准化程度最高的媒介 —— 手工录 18 个字段不现实, 但 TMDb 一次调用即可
拿到全部。录入因此简化为: 填片名搜出 tmdb_id → 本脚本补全其余一切。

用法:
    # ① 按片名搜索, 挑出正确的 tmdb_id
    python3 scripts/fetch_movie_info.py search "星际穿越"

    # ② 预览将写入的内容 (不落库不传图, 默认行为)
    python3 scripts/fetch_movie_info.py fetch 157336 --folder /videos/movie_hls/interstellar/

    # ③ 确认无误后真正执行 (写 DB + 传封面到 S3)
    python3 scripts/fetch_movie_info.py fetch 157336 --folder /videos/movie_hls/interstellar/ --write

依赖:
    pip install requests mysql-connector-python
    (封面上传依赖 aws CLI, 已登录 profile bukahou)

环境变量:
    TMDB_API_KEY        必填, TMDb API key (https://www.themoviedb.org/settings/api)
    GEASS_DB_HOST       默认 localhost
    GEASS_DB_USERNAME / GEASS_DB_PASSWORD
    GEASS_S3_BUCKET     默认 geass-static
    AWS_PROFILE         默认 bukahou
"""

import argparse
import os
import subprocess
import sys
import tempfile
from dataclasses import dataclass, field
from typing import Any, Optional

try:
    import requests
except ImportError:
    sys.exit("请先安装依赖: pip install requests")

# mysql.connector 惰性导入 —— search 子命令只查 TMDb 不碰库,
# 不该因为没装 DB 驱动就用不了。

TMDB_API = "https://api.themoviedb.org/3"
TMDB_IMG = "https://image.tmdb.org/t/p"
# 海报取 w500 (列表卡最大也就 300px 宽, 再大是浪费带宽);
# 剧照取 w1280 (详情页顶部大图, 需要横向清晰度)
POSTER_SIZE = "w500"
BACKDROP_SIZE = "w1280"

# TMDb 官方 genre 中文名 → 本站 tags(tag_type='movie') 的 name。
# TMDb 的 zh-CN 本地化已经给出中文 genre 名, 绝大多数直接同名命中;
# 这里只列需要改写的少数几个, 其余原样透传。
GENRE_ALIAS = {
    "科幻": "科幻",
    "动作": "动作",
    "冒险": "冒险",
    "动画": "动画",
    "喜剧": "喜剧",
    "犯罪": "犯罪",
    "纪录": "纪录片",
    "剧情": "剧情",
    "家庭": "家庭",
    "奇幻": "奇幻",
    "历史": "历史",
    "恐怖": "恐怖",
    "音乐": "音乐",
    "悬疑": "悬疑",
    "爱情": "爱情",
    "电视电影": "电视电影",
    "惊悚": "惊悚",
    "战争": "战争",
    "西部": "西部",
}

# 主演取前 N 位 —— 电影演员表动辄几十人, 全存进 VARCHAR(500) 既装不下
# 也让 used-actors 下拉变成噪音。
MAX_ACTORS = 5
MAX_WRITERS = 3


@dataclass
class MovieInfo:
    """一部电影的完整元数据 (对应 movie 表)。"""
    tmdb_id: int
    title_cn: str
    title_original: str = ""
    release_date: Optional[str] = None
    runtime: int = 0
    country: str = ""
    language: str = ""
    director: str = ""
    writers: str = ""
    actors: str = ""
    tagline: str = ""
    description: str = ""
    rating: float = 0.0
    imdb_id: str = ""
    poster_path: str = ""      # TMDb 相对路径, 下载用
    backdrop_path: str = ""
    genres: list = field(default_factory=list)


class TMDbClient:
    def __init__(self, api_key: str):
        self.session = requests.Session()
        self.session.params = {"api_key": api_key, "language": "zh-CN"}

    def search(self, query: str) -> list:
        r = self.session.get(f"{TMDB_API}/search/movie", params={"query": query}, timeout=15)
        r.raise_for_status()
        return r.json().get("results", [])

    def fetch(self, tmdb_id: int) -> MovieInfo:
        # append_to_response 把 credits 并进同一次请求 —— 少一轮往返, 也少一次限流计数
        r = self.session.get(
            f"{TMDB_API}/movie/{tmdb_id}",
            params={"append_to_response": "credits"},
            timeout=15,
        )
        r.raise_for_status()
        d = r.json()

        crew = d.get("credits", {}).get("crew", [])
        cast = d.get("credits", {}).get("cast", [])
        directors = [c["name"] for c in crew if c.get("job") == "Director"]
        writers = [c["name"] for c in crew if c.get("department") == "Writing"]

        return MovieInfo(
            tmdb_id=d["id"],
            title_cn=d.get("title") or d.get("original_title", ""),
            title_original=d.get("original_title", ""),
            release_date=d.get("release_date") or None,
            runtime=d.get("runtime") or 0,
            country=",".join(c["iso_3166_1"] for c in d.get("production_countries", [])),
            language=d.get("original_language", ""),
            director=",".join(dedupe(directors)),
            writers=",".join(dedupe(writers)[:MAX_WRITERS]),
            actors=",".join(c["name"] for c in cast[:MAX_ACTORS]),
            tagline=d.get("tagline", ""),
            description=d.get("overview", ""),
            rating=round(d.get("vote_average") or 0.0, 1),
            imdb_id=d.get("imdb_id") or "",
            poster_path=d.get("poster_path") or "",
            backdrop_path=d.get("backdrop_path") or "",
            genres=[GENRE_ALIAS.get(g["name"], g["name"]) for g in d.get("genres", [])],
        )


def dedupe(items: list) -> list:
    """保序去重 (同一人可能挂多个 job, 如诺兰既是导演又是编剧)。"""
    seen, out = set(), []
    for x in items:
        if x not in seen:
            seen.add(x)
            out.append(x)
    return out


class MovieWriter:
    """把 MovieInfo 落进 movie / movie_tags 两表。"""

    def __init__(self):
        try:
            import mysql.connector
        except ImportError:
            sys.exit("写库需要 DB 驱动: pip install mysql-connector-python")
        self.conn = mysql.connector.connect(
            host=os.environ.get("GEASS_DB_HOST", "localhost"),
            port=3306,
            user=os.environ.get("GEASS_DB_USERNAME", ""),
            password=os.environ.get("GEASS_DB_PASSWORD", ""),
            database="geass_v2",
            charset="utf8mb4",
        )
        self.cursor = self.conn.cursor(dictionary=True)

    def exists(self, title_cn: str) -> Optional[int]:
        self.cursor.execute("SELECT id FROM movie WHERE title_cn = %s", (title_cn,))
        row = self.cursor.fetchone()
        return row["id"] if row else None

    def insert(self, m: MovieInfo, folder: str, cover_url: str,
               backdrop_url: str, resolution: str) -> int:
        self.cursor.execute(
            """
            INSERT INTO movie
              (title_cn, title_original, release_date, runtime, country, language,
               director, writers, actors, tagline, description,
               cover_url, backdrop_url, rating, tmdb_id, imdb_id,
               media_folder, media_format, resolution)
            VALUES (%s,%s,%s,%s,%s,%s, %s,%s,%s,%s,%s, %s,%s,%s,%s,%s, %s,'hls',%s)
            """,
            (m.title_cn, m.title_original or None, m.release_date, m.runtime or None,
             m.country or None, m.language or None,
             m.director or None, m.writers or None, m.actors or None,
             m.tagline or None, m.description or None,
             cover_url or None, backdrop_url or None,
             m.rating or None, m.tmdb_id, m.imdb_id or None,
             folder, resolution or None),
        )
        movie_id = self.cursor.lastrowid
        self._link_tags(movie_id, m.genres)
        self.conn.commit()
        return movie_id

    def _link_tags(self, movie_id: int, genre_names: list) -> None:
        """按名字关联 tag_type='movie' 的标签。

        词表里没有的 genre 直接跳过并告警 —— 不自动建标签:
        标签词表是有意维护的封闭集合, 让抓取脚本随手插入会让它慢慢变成垃圾场。
        """
        for name in genre_names:
            self.cursor.execute(
                "SELECT id FROM tags WHERE tag_type='movie' AND name=%s", (name,))
            row = self.cursor.fetchone()
            if not row:
                print(f"  ⚠ 标签词表无 '{name}', 已跳过 (需要就手动加进 tags 表)")
                continue
            self.cursor.execute(
                "INSERT IGNORE INTO movie_tags (movie_id, tag_id) VALUES (%s,%s)",
                (movie_id, row["id"]))


def upload_image(tmdb_path: str, size: str, s3_key: str, dry_run: bool) -> str:
    """下载 TMDb 图片并传到 S3, 返回入库用的相对路径 (失败返回空串)。

    入库存相对路径而非完整 URL —— CDN 域名由后端 URLBuilder 统一拼接,
    换 CDN 时不必刷全表 (CLAUDE.md #11)。
    """
    if not tmdb_path:
        return ""
    src = f"{TMDB_IMG}/{size}{tmdb_path}"
    bucket = os.environ.get("GEASS_S3_BUCKET", "geass-static")
    if dry_run:
        print(f"  [预览] {src}\n         → s3://{bucket}{s3_key}")
        return s3_key

    with tempfile.NamedTemporaryFile(suffix=".jpg", delete=False) as tmp:
        r = requests.get(src, timeout=30)
        r.raise_for_status()
        tmp.write(r.content)
        local = tmp.name
    try:
        subprocess.run(
            ["aws", "s3", "cp", local, f"s3://{bucket}{s3_key}",
             "--profile", os.environ.get("AWS_PROFILE", "bukahou"),
             "--content-type", "image/jpeg"],
            check=True, capture_output=True)
        print(f"  ✓ 已上传 s3://{bucket}{s3_key}")
        return s3_key
    finally:
        os.unlink(local)


def cmd_search(args) -> None:
    client = TMDbClient(require_api_key())
    results = client.search(args.query)
    if not results:
        print("无匹配结果")
        return
    print(f"{'tmdb_id':<10} {'年份':<6} 片名")
    for r in results[:10]:
        year = (r.get("release_date") or "----")[:4]
        title = r.get("title", "")
        original = r.get("original_title", "")
        suffix = f"  ({original})" if original and original != title else ""
        print(f"{r['id']:<10} {year:<6} {title}{suffix}")


def cmd_fetch(args) -> None:
    client = TMDbClient(require_api_key())
    m = client.fetch(args.tmdb_id)

    print(f"\n{'='*60}")
    print(f"  {m.title_cn}" + (f"  ({m.title_original})" if m.title_original != m.title_cn else ""))
    print(f"{'='*60}")
    for label, value in [
        ("上映", m.release_date), ("片长", f"{m.runtime} 分钟" if m.runtime else None),
        ("地区", m.country), ("语言", m.language), ("评分", m.rating or None),
        ("导演", m.director), ("编剧", m.writers), ("主演", m.actors),
        ("类型", "/".join(m.genres)), ("标语", m.tagline), ("IMDb", m.imdb_id),
    ]:
        if value:
            print(f"  {label:<4} {value}")
    if m.description:
        print(f"  简介  {m.description[:70]}{'…' if len(m.description) > 70 else ''}")
    print(f"  目录  {args.folder}")

    slug = args.slug or slug_from_folder(args.folder)
    cover_key = f"/covers/movie/{slug}.jpg"
    backdrop_key = f"/covers/movie/{slug}_backdrop.jpg"

    print("\n封面:")
    cover_url = upload_image(m.poster_path, POSTER_SIZE, cover_key, not args.write)
    backdrop_url = upload_image(m.backdrop_path, BACKDROP_SIZE, backdrop_key, not args.write)

    if not args.write:
        print("\n[预览模式] 未写库未传图。确认无误后加 --write 执行。")
        return

    writer = MovieWriter()
    if existing := writer.exists(m.title_cn):
        print(f"\n⚠ 《{m.title_cn}》已存在 (id={existing}), 跳过插入 (去重键 title_cn)")
        return
    movie_id = writer.insert(m, args.folder, cover_url, backdrop_url, args.resolution)
    print(f"\n✓ 已入库 movie.id={movie_id}, 关联标签 {len(m.genres)} 个")


def slug_from_folder(folder: str) -> str:
    """从 media_folder 末段取 slug: /videos/movie_hls/interstellar/ → interstellar"""
    return folder.strip("/").split("/")[-1]


def require_api_key() -> str:
    key = os.environ.get("TMDB_API_KEY", "")
    if not key:
        sys.exit("缺少 TMDB_API_KEY (在 https://www.themoviedb.org/settings/api 申请, "
                 "填进 config 仓 env/geass.env)")
    return key


def main() -> None:
    parser = argparse.ArgumentParser(description="电影元数据补全 (TMDb)")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_search = sub.add_parser("search", help="按片名搜索, 列出候选 tmdb_id")
    p_search.add_argument("query")
    p_search.set_defaults(func=cmd_search)

    p_fetch = sub.add_parser("fetch", help="按 tmdb_id 补全并入库")
    p_fetch.add_argument("tmdb_id", type=int)
    p_fetch.add_argument("--folder", required=True,
                         help="media_folder, 如 /videos/movie_hls/interstellar/")
    p_fetch.add_argument("--slug", help="封面文件名 (默认取 folder 末段)")
    p_fetch.add_argument("--resolution", default="1080p")
    p_fetch.add_argument("--write", action="store_true",
                         help="真正写库并上传封面 (默认只预览)")
    p_fetch.set_defaults(func=cmd_fetch)

    args = parser.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
