#!/usr/bin/env python3
"""
fetch_drama_info.py — 按 TMDb 抓电视剧元数据 / 分集标题 / 图片, 产出可重放 SQL。

阶段 ① (本脚本): 只读抓取, 不写 DB。产物落在 --out:
    videos/drama_hls/<name>/season01/cover.jpg      poster 2000×3000 竖版
                                     backdrop.jpg   backdrop 3840×2160
                                     stills/1..N.jpg  按 TMDb 投票取前 N 张
    .meta/<code>.json     每部原始结果 (断点续跑)
    report.md             差异报告 (人审)
    backfill_drama_meta.sql    ② 9 列 + drama_episodes
    backfill_drama_media.sql   ④ cover_url/backdrop_url/stills_count (S3 上传后执行)

用法:
    fetch_drama_info.py --map "1:71496:1,2:95842:2,3:95842:1,4:96738:1" [--out DIR] [--stills 5]
    映射格式 <drama_id>:<tmdb_id>:<season_number>

依赖: TMDB_READ_ACCESS_TOKEN 环境变量, mysql CLI (MYSQL_PWD), 标准库。
"""
import argparse
import json
import os
import re
import subprocess
import sys
import time
import urllib.request
from urllib.parse import urlencode, quote

API = "https://api.themoviedb.org/3"
IMG = "https://image.tmdb.org/t/p/original"
DB = dict(host="192.168.0.20", port="3306", user="bukahou", name="geass_v2")
TOKEN = os.environ.get("TMDB_READ_ACCESS_TOKEN", "")

# drama tag 词表 (tag_type='drama', 23 个; 改动需同步 SKILL)
VOCAB = set("""战争 历史 军旅 谍战 年代 都市 家庭 言情 武侠 仙侠 古装 刑侦
职场 青春 励志 喜剧 国产 日剧 韩剧 美剧 权谋 剧情 悬疑""".split())

# TMDb TV genre → 本地词表 (TMDb 的 TV genre 有未翻译的英文)
ALIAS = {
    "War & Politics": "战争", "Sci-Fi & Fantasy": "仙侠", "Action & Adventure": "武侠",
    "Drama": "剧情", "Comedy": "喜剧", "Crime": "刑侦", "Mystery": "悬疑",
    "Family": "家庭", "History": "历史", "War": "战争", "Documentary": "纪录片",
    "动作冒险": "武侠", "科幻奇幻": "仙侠", "战争与政治": "战争", "犯罪": "刑侦",
    "神秘": "悬疑", "爱情": "言情", "动画": "剧情",
}
# 国别 → 地域 tag (按 origin_country 自动补)
COUNTRY_TAG = {"CN": "国产", "JP": "日剧", "KR": "韩剧", "US": "美剧"}


def api(path, **params):
    # 必须 urlencode: --search 会带中文剧名, 直接拼 URL 会抛 ascii codec 错。
    # safe="," 保住 include_image_language="null,zh,en" 这类逗号分隔值的可读性。
    q = urlencode(params, quote_via=quote, safe=",") if params else ""
    url = f"{API}{path}?{q}" if q else f"{API}{path}"
    req = urllib.request.Request(url, headers={
        "Authorization": f"Bearer {TOKEN}", "Accept": "application/json"})
    last = None
    for i in range(3):
        try:
            with urllib.request.urlopen(req, timeout=25) as r:
                return json.loads(r.read().decode("utf-8"))
        except Exception as e:                     # noqa: BLE001
            last = e
            time.sleep(1.5 * (i + 1))
    raise RuntimeError(f"TMDb 失败 {url}: {last}")


def download(url, path):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    req = urllib.request.Request(url, headers={"User-Agent": "geass-media-tool"})
    with urllib.request.urlopen(req, timeout=60) as r:
        data = r.read()
    with open(path, "wb") as f:
        f.write(data)
    return len(data)


def mysql_rows(sql):
    r = subprocess.run(["mysql", "-h", DB["host"], "-P", DB["port"], "-u", DB["user"],
                        DB["name"], "-N", "-B", "--raw", "-e", sql],
                       capture_output=True, text=True, env=dict(os.environ))
    if r.returncode != 0:
        raise RuntimeError(f"mysql 失败: {r.stderr.strip()}")
    return [json.loads(l) for l in r.stdout.splitlines() if l.strip()]


def q(s):
    if s is None or s == "":
        return "NULL"
    return "'" + str(s).replace("\\", "\\\\").replace("'", "''") + "'"


def map_tags(genres, country):
    hit, new = [], []
    for g in genres:
        g2 = ALIAS.get(g, g)
        if g2 in VOCAB:
            if g2 not in hit:
                hit.append(g2)
        else:
            new.append(g)
    ct = COUNTRY_TAG.get((country or [""])[0] if isinstance(country, list) else country)
    if ct and ct in VOCAB and ct not in hit:
        hit.append(ct)
    return {"hit": hit, "new": list(dict.fromkeys(new))}


def pick_images(d, s, season, season_slot, total_slots, pool, n_stills):
    """
    多季共用一个 TMDb 条目时, 整剧级 backdrop 只有一张, 各季会撞图。
    分配规则 (season_slot 从 0 起, 按季号升序):
        backdrop: slot0 → 整剧 backdrop_path;  slotN → 池[N-1]
        stills  : 从池[total_slots-1] 起, 每季连续切 n_stills 张, 全程不重复
    池不足时用该季的分集剧照 (episode still_path) 兜底 —— 天然季级, 覆盖率近 100%。
    """
    ep_stills = [e["still_path"] for e in s.get("episodes", []) if e.get("still_path")]
    # 整剧主 backdrop 通常也在 backdrops 池里, 不剔除会让 slot0 的 backdrop 与自己的 stills 撞图
    main_bd = d.get("backdrop_path")
    pool = [x for x in pool if x.get("file_path") != main_bd]
    reserved = max(total_slots - 1, 0)          # 前 reserved 张留给 slot>=1 的 backdrop

    if season_slot == 0:
        bd = d.get("backdrop_path")
    else:
        idx = season_slot - 1
        bd = pool[idx]["file_path"] if idx < len(pool) else None
    bd_src = "series" if season_slot == 0 else "pool"
    if not bd and ep_stills:                    # 兜底: 该季 E1 剧照
        bd, bd_src = ep_stills[0], "episode"

    start = reserved + season_slot * n_stills
    picked = [x["file_path"] for x in pool[start:start + n_stills]]
    st_src = "pool"
    if len(picked) < n_stills and ep_stills:    # 兜底: 该季分集剧照均匀取
        need = n_stills - len(picked)
        step = max(len(ep_stills) // need, 1)
        extra = [p for p in ep_stills[::step] if p != bd][:need]
        picked += extra
        st_src = "pool+episode" if picked[:1] else "episode"
    return bd, bd_src, picked[:n_stills], st_src


def fetch_one(drama_id, tmdb_id, season, row, out, n_stills, season_slot=0, total_slots=1):
    meta_path = os.path.join(out, ".meta", f"{drama_id}.json")
    if os.path.exists(meta_path):
        return json.load(open(meta_path, encoding="utf-8"))

    d = api(f"/tv/{tmdb_id}", language="zh-CN", append_to_response="credits")
    s = api(f"/tv/{tmdb_id}/season/{season}", language="zh-CN")
    imgs = api(f"/tv/{tmdb_id}/images", include_image_language="null,zh,en")

    cr = d.get("credits", {})
    eps = s.get("episodes", [])
    # 剧照: 按投票排序, 只要宽 >= 1920
    backdrops = sorted([b for b in imgs.get("backdrops", []) if b.get("width", 0) >= 1920],
                       key=lambda b: (-b.get("vote_average", 0), -b.get("vote_count", 0)))

    name = row["media_folder"].strip("/").split("/")[-2]      # /videos/drama_hls/<name>/season01
    season_dir = row["media_folder"].strip("/").split("/")[-1]
    img_dir = os.path.join(out, "videos", "drama_hls", name, season_dir)

    files = {}
    # 封面优先用【季级】海报: 多季剧各季海报不同, 用整剧的会让 S1/S2 拿到同一张
    poster = s.get("poster_path") or d.get("poster_path")
    files["cover_source"] = "season" if s.get("poster_path") else "series"
    if poster:
        files["cover"] = download(IMG + poster, os.path.join(img_dir, "cover.jpg"))

    bd, bd_src, still_paths, st_src = pick_images(
        d, s, season, season_slot, total_slots, backdrops, n_stills)
    files["backdrop_source"] = bd_src
    files["stills_source"] = st_src
    if bd:
        files["backdrop"] = download(IMG + bd, os.path.join(img_dir, "backdrop.jpg"))
    n = 0
    for i, p in enumerate(still_paths, 1):
        download(IMG + p, os.path.join(img_dir, "stills", f"{i}.jpg"))
        n = i
    files["stills"] = n

    m = {
        "drama_id": drama_id, "tmdb_id": tmdb_id, "season_number": season,
        "name": name, "season_dir": season_dir, "media_folder": row["media_folder"],
        "old": row,
        "new": {
            "title_cn": d.get("name", ""), "title_original": d.get("original_name", ""),
            # 季级 overview 优先 (多季剧各季剧情不同); 季级为空才退回整剧级
            "description": ((s.get("overview") or d.get("overview") or "").replace("\n", " ").strip()),
            "description_source": "season" if (s.get("overview") or "").strip() else "series",
            "director": ", ".join(c["name"] for c in cr.get("crew", []) if c.get("job") == "Director"),
            "actors": ", ".join(c["name"] for c in cr.get("cast", [])[:5]),
            "rating": d.get("vote_average"),
            "vote_count": d.get("vote_count"),
            "country": (d.get("origin_country") or ["CN"])[0],
            "release_date": s.get("air_date") or d.get("first_air_date") or "",
            "end_date": d.get("last_air_date") or "",
            "episode_runtime": (d.get("episode_run_time") or [None])[0],
            "season_episode_count": len(eps),
            "status": d.get("status"), "in_production": d.get("in_production"),
        },
        "genres_raw": [g["name"] for g in d.get("genres", [])],
        "tags": map_tags([g["name"] for g in d.get("genres", [])], d.get("origin_country")),
        "episodes": [{"num": e["episode_number"], "title": (e.get("name") or "").strip()} for e in eps],
        "images": files,
        "backdrops_total": len(imgs.get("backdrops", [])),
    }
    os.makedirs(os.path.dirname(meta_path), exist_ok=True)
    json.dump(m, open(meta_path, "w", encoding="utf-8"), ensure_ascii=False, indent=2)
    return m


def build(metas, out, tag_ids):
    meta_sql = ["-- backfill_drama_meta.sql  (阶段 ②, 幂等; TiDB 建表后可原样重放)",
                "START TRANSACTION;", ""]
    media_sql = ["-- backfill_drama_media.sql  (阶段 ④, S3 上传完成后执行)",
                 "START TRANSACTION;", ""]
    rep = ["# drama 回填报告 (阶段 ① 只读)\n"]
    diffs, ep_rows, tag_rows, all_new_tags = [], 0, 0, set()

    for m in metas:
        o, n, i = m["old"], m["new"], m["drama_id"]
        # ⚠️ TMDb 的 name / overview / last_air_date 是【整剧级】, 不分季。
        # 庆余年 S1/S2 会拿到完全相同的标题与简介, 覆盖会把 DB 现有的季级正确数据写坏。
        # 因此只填【本来为空的新列】, 存量列 (title_original/description/country/release_date) 一律不动。
        multi_season = any(x["tmdb_id"] == m["tmdb_id"] and x["drama_id"] != m["drama_id"] for x in metas)
        end_date = "NULL" if multi_season else q(n["end_date"])   # 多季剧的 last_air_date 属整剧, 不可用
        sets = [f"tmdb_id={m['tmdb_id']}", f"season_number={m['season_number']}",
                f"director={q(n['director'])}", f"actors={q(n['actors'])}",
                f"rating={n['rating'] if n['rating'] else 'NULL'}",
                f"episode_runtime={n['episode_runtime'] or 'NULL'}",
                f"end_date={end_date}"]
        for col in ("title_original", "description", "country", "release_date"):
            if n.get(col) and str(n[col]) != str(o.get(col, "")):
                diffs.append((o["title_cn"], col, o.get(col, ""), n[col]))   # 仅报告, 不写入
        meta_sql.append(f"UPDATE drama SET {', '.join(sets)} WHERE id={i};")

        for e in m["episodes"]:
            if e["title"]:
                meta_sql.append(f"INSERT IGNORE INTO drama_episodes (drama_id, episode_num, title) "
                                f"VALUES ({i}, {e['num']}, {q(e['title'])});")
                ep_rows += 1
        for t in m["tags"]["hit"]:
            tid = tag_ids.get(t)
            if tid:
                meta_sql.append(f"INSERT IGNORE INTO drama_tags (drama_id, tag_id) VALUES ({i}, {tid});  -- {t}")
                tag_rows += 1
        all_new_tags.update(m["tags"]["new"])

        # media_folder 结尾斜杠不统一 (亮剑带 /, 其余不带), TRIM 掉再拼, 避免出现 //cover.jpg。
        # 不改 media_folder 本身 —— 那是存量字段, 且转码脚本依赖它。
        st = m["images"].get("stills", 0)
        base = "TRIM(TRAILING '/' FROM media_folder)"
        media_sql.append(f"UPDATE drama SET cover_url=CONCAT({base},'/cover.jpg'), "
                         f"backdrop_url=CONCAT({base},'/backdrop.jpg'), stills_count={st} WHERE id={i};")

    meta_sql += ["", "COMMIT;"]
    media_sql += ["", "COMMIT;"]

    rep.append("| 项 | 数 |\n|---|---|")
    rep.append(f"| 剧集 | {len(metas)} |")
    rep.append(f"| 分集行 | {ep_rows} |")
    rep.append(f"| tag 关联 | {tag_rows} |")
    rep.append(f"| 值有差异的列 | {len(diffs)} |")
    rep.append(f"| 词表外 genre | {len(all_new_tags)} |\n")
    rep.append("## 逐部明细\n")
    for m in metas:
        n, o = m["new"], m["old"]
        rep.append(f"### {o['title_cn']}  (drama_id={m['drama_id']}, tmdb={m['tmdb_id']} S{m['season_number']})\n")
        rep.append(f"- 导演 `{n['director']}` / 主演 `{n['actors']}`")
        rep.append(f"- 评分 **{n['rating']}** ({n['vote_count']} 票)  单集 {n['episode_runtime']} 分")
        rep.append(f"- 播出 {n['release_date']} ~ {n['end_date']}   status={n['status']}")
        rep.append(f"- DB 集数 {o['total_episodes']} / TMDb 本季 {n['season_episode_count']} "
                   f"{'✅' if str(o['total_episodes'])==str(n['season_episode_count']) else '⚠️ 不一致 (以 DB 为准)'}")
        rep.append(f"- 分集标题 {sum(1 for e in m['episodes'] if e['title'])}/{len(m['episodes'])}   "
                   f"例: {', '.join(e['title'] for e in m['episodes'][:3])}")
        rep.append(f"- genres {m['genres_raw']} → 命中 {m['tags']['hit']}"
                   + (f" / 词表外 {m['tags']['new']}" if m["tags"]["new"] else ""))
        im = m["images"]
        rep.append(f"- 图片 cover {im.get('cover',0)//1024}KB [{im.get('cover_source','?')}] "
                   f"/ backdrop {im.get('backdrop',0)//1024}KB [{im.get('backdrop_source','?')}] "
                   f"/ stills {im.get('stills',0)} 张 [{im.get('stills_source','?')}] (池共 {m['backdrops_total']} 张)")
        rep.append(f"- TMDb 季级简介 [{n.get('description_source','?')}级]: {n['description'][:60]}…\n")
    if diffs:
        rep.append("## TMDb 与 DB 的差异 (**仅供参考, 均未写入**)\n")
        rep.append("TMDb 的 name/overview 是整剧级不分季, DB 现有的季级数据更准, 故不覆盖。\n")
        rep.append("| 剧 | 列 | DB 现值 (保留) | TMDb 值 (丢弃) |\n|---|---|---|---|")
        rep += [f"| {a} | {b} | {str(c)[:40]} | {str(d)[:40]} |" for a, b, c, d in diffs]
        rep.append("")
    if all_new_tags:
        rep.append(f"## 词表外 genre (未入库)\n\n{', '.join(sorted(all_new_tags))}\n")

    open(f"{out}/backfill_drama_meta.sql", "w", encoding="utf-8").write("\n".join(meta_sql) + "\n")
    open(f"{out}/backfill_drama_media.sql", "w", encoding="utf-8").write("\n".join(media_sql) + "\n")
    open(f"{out}/report.md", "w", encoding="utf-8").write("\n".join(rep) + "\n")
    return ep_rows, tag_rows, len(diffs), all_new_tags


# ═══════════════════════════════════════════════════════════════════
# skill 模式 (drama-info): 处理【新下载】的剧集, 产出 info.yaml 的素材。
#
# 与上面【回填模式】的区别 —— 两条路径刻意不合并:
#   回填: 已在 DB 的存量记录, 需要 old/new 对比, 输出可重放 SQL
#   skill: 尚未入库的新剧, 无 DB 依赖, 输出图片 + .drama_meta.json,
#          再由 skill 决策后写 info.yaml, 交给 process-drama.sh 入库
# 共用 api / download / map_tags / pick_images, 各自的组装逻辑独立。
# ═══════════════════════════════════════════════════════════════════

def search_tv(query, limit=8):
    """TMDb 剧集搜索。返回候选供人选 tmdb_id —— 同名剧很多, 不能自动取第一个。"""
    r = api("/search/tv", query=query, language="zh-CN")
    out = []
    for x in r.get("results", [])[:limit]:
        out.append({
            "tmdb_id": x.get("id"),
            "name": x.get("name", ""),
            "original_name": x.get("original_name", ""),
            "first_air_date": x.get("first_air_date", ""),
            "country": (x.get("origin_country") or [""])[0],
            "overview": (x.get("overview") or "")[:60],
            "vote": x.get("vote_average"),
        })
    return out


def list_seasons(tmdb_id):
    """列出该条目的所有季 —— 一个 tmdb_id 多季时 (如庆余年) 必须让人选季号。"""
    d = api(f"/tv/{tmdb_id}", language="zh-CN")
    return d.get("name", ""), [
        {"season_number": s.get("season_number"), "name": s.get("name", ""),
         "episode_count": s.get("episode_count"), "air_date": s.get("air_date", "")}
        for s in d.get("seasons", []) if s.get("season_number", 0) > 0
    ]


def fetch_skill(tmdb_id, season, target_dir, name, n_stills, season_slot, total_slots):
    """抓一部剧的一季, 图片直接落 target_dir (与 av-info 同布局), 产出 .drama_meta.json。"""
    d = api(f"/tv/{tmdb_id}", language="zh-CN", append_to_response="credits")
    s = api(f"/tv/{tmdb_id}/season/{season}", language="zh-CN")
    imgs = api(f"/tv/{tmdb_id}/images", include_image_language="null,zh,en")

    cr, eps = d.get("credits", {}), s.get("episodes", [])
    backdrops = sorted([b for b in imgs.get("backdrops", []) if b.get("width", 0) >= 1920],
                       key=lambda b: (-b.get("vote_average", 0), -b.get("vote_count", 0)))

    files = {}
    # 封面用【季级】海报: 多季共用一个 tmdb_id 时, 整剧级海报会让各季拿到同一张
    poster = s.get("poster_path") or d.get("poster_path")
    files["cover_source"] = "season" if s.get("poster_path") else "series"
    if poster:
        files["cover"] = download(IMG + poster, os.path.join(target_dir, "cover.jpg"))

    bd, bd_src, still_paths, st_src = pick_images(
        d, s, season, season_slot, total_slots, backdrops, n_stills)
    files["backdrop_source"], files["stills_source"] = bd_src, st_src
    if bd:
        files["backdrop"] = download(IMG + bd, os.path.join(target_dir, "backdrop.jpg"))
    n = 0
    for i, path in enumerate(still_paths, 1):
        download(IMG + path, os.path.join(target_dir, "stills", f"{i}.jpg"))
        n = i
    files["stills"] = n

    genres = [g["name"] for g in d.get("genres", [])]
    status = d.get("status", "")
    m = {
        "tmdb_id": tmdb_id, "season_number": season, "name": name,
        "media_folder": f"/videos/drama_hls/{name}/season01/",
        "title_cn": d.get("name", ""),
        "title_original": d.get("original_name", ""),
        # 季级 overview 优先: 多季剧各季剧情不同, 用整剧级会让 S1/S2 简介一样
        "description": ((s.get("overview") or d.get("overview") or "").replace("\n", " ").strip()),
        "description_source": "season" if (s.get("overview") or "").strip() else "series",
        "director": ", ".join(c["name"] for c in cr.get("crew", []) if c.get("job") == "Director"),
        "actors": ", ".join(c["name"] for c in cr.get("cast", [])[:5]),
        "rating": d.get("vote_average"),
        "vote_count": d.get("vote_count"),
        "country": (d.get("origin_country") or ["CN"])[0],
        "drama_type": "TV",
        "release_date": s.get("air_date") or d.get("first_air_date") or "",
        # 多季共用条目时 last_air_date 是【整剧】的完结日, 挂到单季上是错的
        "end_date": "" if total_slots > 1 else (d.get("last_air_date") or ""),
        "episode_runtime": (d.get("episode_run_time") or [None])[0],
        "total_episodes": len(eps),
        "is_completed": 1 if status in ("Ended", "Canceled") else 0,
        "status": status,
        "genres_raw": genres,
        "tags": map_tags(genres, d.get("origin_country")),
        "episodes": [{"num": e["episode_number"], "title": (e.get("name") or "").strip()} for e in eps],
        "images": files,
        "backdrops_total": len(imgs.get("backdrops", [])),
    }
    json.dump(m, open(os.path.join(target_dir, ".drama_meta.json"), "w", encoding="utf-8"),
              ensure_ascii=False, indent=2)
    return m


def main():
    ap = argparse.ArgumentParser()
    # skill 模式 (drama-info): 处理新下载的剧集
    ap.add_argument("--search", help="按剧名搜 TMDb, 列候选后退出 (同名剧多, 必须人选)")
    ap.add_argument("--seasons", type=int, metavar="TMDB_ID", help="列出该条目所有季后退出")
    ap.add_argument("--dir", help="目标目录: 图片与 .drama_meta.json 落这里")
    ap.add_argument("--tmdb-id", type=int, dest="tmdb_id")
    ap.add_argument("--season", type=int, default=1)
    ap.add_argument("--name", help="S3 路径键, 默认取 --dir 的 basename")
    # 同一 tmdb_id 多季时错开图片分配, 由 skill workflow 决定 (见 pick_images 注释)
    ap.add_argument("--season-slot", type=int, default=0, dest="season_slot")
    ap.add_argument("--total-slots", type=int, default=1, dest="total_slots")
    # 回填模式: 已入库存量记录
    ap.add_argument("--map", help="回填: <drama_id>:<tmdb_id>:<season>,...")
    ap.add_argument("--out", default="/home/wuxiafeng/work/Media/DB-S3/drama")
    ap.add_argument("--stills", type=int, default=5)
    a = ap.parse_args()
    if not TOKEN:
        sys.exit("需要 TMDB_READ_ACCESS_TOKEN")

    # ── skill: 搜索 ──
    if a.search:
        rs = search_tv(a.search)
        if not rs:
            sys.exit(f"TMDb 无结果: {a.search}")
        print(f"「{a.search}」候选 {len(rs)} 条:\n")
        for x in rs:
            print(f"  tmdb_id={x['tmdb_id']:<8} {x['name']}  ({x['original_name']})")
            print(f"    首播 {x['first_air_date'] or '?':<12} 地区 {x['country'] or '?':<4} 评分 {x['vote']}")
            print(f"    {x['overview']}\n")
        return

    # ── skill: 列季 ──
    if a.seasons:
        title, ss = list_seasons(a.seasons)
        print(f"{title} (tmdb_id={a.seasons}) 共 {len(ss)} 季:\n")
        for x in ss:
            print(f"  S{x['season_number']:<3} {x['name']:<12} {x['episode_count']:>3} 集   首播 {x['air_date'] or '?'}")
        if len(ss) > 1:
            print(f"\n  ⚠ 多季条目: 各季分别处理时须传 --season-slot (按季号升序 0,1,2…)")
            print(f"    与 --total-slots {len(ss)}, 否则各季图片会撞车")
        return

    # ── skill: 抓取 ──
    if a.dir:
        if not a.tmdb_id:
            sys.exit("--dir 模式需要 --tmdb-id (先用 --search 找)")
        target = os.path.abspath(a.dir)
        if not os.path.isdir(target):
            sys.exit(f"目录不存在: {target}")
        name = a.name or os.path.basename(target)
        if not re.fullmatch(r"[A-Za-z0-9_-]+", name):
            sys.exit(f"name 必须是 ASCII 字母数字/下划线/连字符 (S3 路径键): {name}")
        m = fetch_skill(a.tmdb_id, a.season, target, name, a.stills,
                        a.season_slot, a.total_slots)
        im = m["images"]
        print(f"\n{m['title_cn']}  tmdb={m['tmdb_id']} S{m['season_number']}")
        print(f"  name        {m['name']}")
        print(f"  原名        {m['title_original']}")
        print(f"  导演        {m['director'] or '(无)'}")
        print(f"  主演        {m['actors'] or '(无)'}")
        print(f"  评分        {m['rating']} ({m['vote_count']} 票)   单集 {m['episode_runtime']} 分")
        print(f"  播出        {m['release_date']} ~ {m['end_date'] or '(未完结/多季)'}   status={m['status']}")
        print(f"  集数        {m['total_episodes']}   有标题 {sum(1 for e in m['episodes'] if e['title'])}")
        print(f"  简介来源    {m['description_source']}")
        print(f"  图片        cover {im.get('cover',0)}B [{im['cover_source']}] / "
              f"backdrop {im.get('backdrop',0)}B [{im['backdrop_source']}] / "
              f"stills {im.get('stills',0)} 张 [{im['stills_source']}]  (池共 {m['backdrops_total']})")
        print(f"  tags 命中   {m['tags']['hit']}")
        if m["tags"]["new"]:
            print(f"  tags 词表外 {m['tags']['new']}")
        print(f"→ {target}/.drama_meta.json")
        return

    # ── 回填模式 (原有路径, 未改动) ──
    if not a.map:
        sys.exit("需要 --search / --seasons / --dir / --map 之一")
    if not os.environ.get("MYSQL_PWD"):
        sys.exit("回填模式需要 MYSQL_PWD")

    plan = []
    for part in a.map.split(","):
        did, tid, sn = part.split(":")
        plan.append((int(did), int(tid), int(sn)))
    ids = ",".join(str(p[0]) for p in plan)
    rows = {r["id"]: r for r in mysql_rows(
        "SELECT JSON_OBJECT('id',id,'title_cn',title_cn,'title_original',IFNULL(title_original,''),"
        "'description',IFNULL(description,''),'country',IFNULL(country,''),"
        "'release_date',IFNULL(DATE_FORMAT(release_date,'%Y-%m-%d'),''),"
        "'total_episodes',total_episodes,'media_folder',media_folder,'cover_url',cover_url) "
        f"FROM drama WHERE id IN ({ids});")}
    tag_ids = {r["name"]: int(r["id"]) for r in mysql_rows(
        "SELECT JSON_OBJECT('id',id,'name',name) FROM tags WHERE tag_type='drama';")}

    # 同一 tmdb_id 的多季按季号升序编 slot, 用于错开图片分配
    from collections import defaultdict
    by_show = defaultdict(list)
    for did, tid, sn in plan:
        by_show[tid].append(sn)
    slot_of = {}
    for tid, sns in by_show.items():
        for i, sn in enumerate(sorted(sns)):
            slot_of[(tid, sn)] = (i, len(sns))

    metas = []
    for k, (did, tid, sn) in enumerate(plan, 1):
        if did not in rows:
            print(f"  ⚠ drama_id={did} 不存在, 跳过", file=sys.stderr); continue
        slot, total = slot_of[(tid, sn)]
        m = fetch_one(did, tid, sn, rows[did], a.out, a.stills, slot, total)
        metas.append(m)
        print(f"[{k}/{len(plan)}] {rows[did]['title_cn']:<8} tmdb={tid} S{sn}  "
              f"{len(m['episodes'])} 集 / tags {m['tags']['hit']} / stills {m['images'].get('stills',0)}",
              file=sys.stderr, flush=True)
        time.sleep(0.5)

    ep, tg, df, newt = build(metas, a.out, tag_ids)
    print(f"\n完成: {len(metas)} 部 / 分集 {ep} 行 / tag {tg} 行 / 差异 {df} / 词表外 genre {sorted(newt)}"
          f"\n→ {a.out}/report.md  backfill_drama_meta.sql  backfill_drama_media.sql", file=sys.stderr)


if __name__ == "__main__":
    main()
