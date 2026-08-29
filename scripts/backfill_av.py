#!/usr/bin/env python3
"""
backfill_av.py — 存量 av 行回填: 按番号从 JavBus / r18.dev / DMM CDN / S3 m3u8 取最新信息,
下载封面与剧照到 S3 镜像目录, 生成差异报告 + 两个可重放 SQL。

阶段 ① (本脚本): 只读抓取, 不写 DB。产物全部落在 --out 目录:
    videos/video_hls/<name>/season01/cover.jpg, stills/jp-N.jpg   ← 镜像 S3 布局, 直接 aws s3 sync
    .meta/<CODE>.json        每条原始结果 (断点续跑: 已存在则跳过抓取)
    report.md                差异报告 (人审)
    backfill_meta.sql        ③ 元数据 (dmm_cid/title_en/label/series/director/duration/有差异的 title 等/tags 并集/code 规范化)
    backfill_media.sql       ④ cover_url → <media_folder>cover.jpg + stills_count  (S3 上传后再执行)
    failed.txt               未命中清单

用法:
    backfill_av.py [--out DIR] [--limit N] [--only CODE,CODE] [--no-stills] [--sleep 1.5]

依赖: fetch_av_info.py (同目录), mysql CLI (MYSQL_PWD 环境变量), 标准库。
"""
import argparse
import importlib.util
import json
import os
import re
import subprocess
import sys
import time
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
_spec = importlib.util.spec_from_file_location("fetch_av_info", os.path.join(HERE, "fetch_av_info.py"))
fav = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(fav)

DB = dict(host="192.168.0.20", port="3306", user="bukahou", name="geass_v2")
CDN = "https://s3-static.bukahou.com"
OVERWRITE_IF_DIFF = ["title", "actress", "maker", "release_date"]   # 有差异才覆盖, 差异进报告


# ───────────────────────────── DB 读 ─────────────────────────────
def mysql_rows(sql):
    """用 JSON_OBJECT 逐行输出, 避免 tab/换行切分问题"""
    r = subprocess.run(["mysql", "-h", DB["host"], "-P", DB["port"], "-u", DB["user"], DB["name"],
                        "-N", "-B", "--raw", "-e", sql],
                       capture_output=True, text=True, env=dict(os.environ))
    if r.returncode != 0:
        raise RuntimeError(f"mysql 失败: {r.stderr.strip()}")
    return [json.loads(l) for l in r.stdout.splitlines() if l.strip()]


def load_rows(only):
    where = ""
    if only:
        codes = ",".join(f"'{c}'" for c in only)
        where = f" WHERE code IN ({codes})"
    return mysql_rows(
        "SELECT JSON_OBJECT('id',id,'code',code,'title',IFNULL(title,''),'actress',actress,"
        "'maker',IFNULL(maker,''),'release_date',IFNULL(DATE_FORMAT(release_date,'%Y-%m-%d'),''),"
        "'duration',IFNULL(duration,0),'cover_url',cover_url,'media_folder',media_folder) "
        f"FROM av{where} ORDER BY id;")


def load_tag_ids():
    rows = mysql_rows("SELECT JSON_OBJECT('id',id,'name',name) FROM tags WHERE tag_type='av';")
    return {r["name"]: int(r["id"]) for r in rows}


def load_existing_tags():
    rows = mysql_rows("SELECT JSON_OBJECT('av_id',av_id,'tag_id',tag_id) FROM av_tags;")
    m = {}
    for r in rows:
        m.setdefault(int(r["av_id"]), set()).add(int(r["tag_id"]))
    return m


# ───────────────────────────── S3 m3u8 真实时长 ─────────────────────────────
def m3u8_minutes(media_folder):
    url = f"{CDN}{media_folder}index.m3u8"
    try:
        req = urllib.request.Request(url, headers={"User-Agent": fav.UA})
        with urllib.request.urlopen(req, timeout=15) as r:
            body = r.read().decode("utf-8", errors="ignore")
    except Exception:          # noqa: BLE001
        return None
    secs = sum(float(m) for m in re.findall(r"^#EXTINF:([\d.]+)", body, re.M))
    return int(round(secs / 60)) if secs > 0 else None


# ───────────────────────────── 单条处理 ─────────────────────────────
def process_row(row, out, want_stills, sleep):
    code_raw = row["code"]
    code = fav.normalize_code(code_raw)
    meta_path = os.path.join(out, ".meta", f"{code}.json")
    if os.path.exists(meta_path):
        return json.load(open(meta_path, encoding="utf-8")), True

    name = row["media_folder"].rstrip("/").split("/")[-2]          # .../<name>/season01/
    img_dir = os.path.join(out, "videos", "video_hls", name, "season01")
    meta = {"id": row["id"], "code_raw": code_raw, "code": code, "name": name,
            "media_folder": row["media_folder"], "old": row}

    try:
        jb = fav.fetch_javbus(code)
    except Exception as e:      # noqa: BLE001
        meta["error"] = f"javbus: {e}"
        _save(meta_path, meta)
        return meta, False
    r18 = fav.fetch_r18(code)
    time.sleep(sleep)

    cid, cid_src = jb["cid"], jb["cid_source"]
    if not cid:
        m = re.match(r"([A-Z]+)-(\d+)", code)
        cid, cid_src = f"{m.group(1).lower()}{int(m.group(2)):05d}", "derived"

    try:
        imgs = fav.fetch_images(cid, img_dir, want_stills,
                                javbus_cover=jb.get("cover_javbus"), code=code)
    except Exception as e:      # noqa: BLE001
        imgs = {"error": str(e), "cover": 0, "stills": 0}

    real_min = m3u8_minutes(row["media_folder"])

    meta.update({
        "new": {
            "title": jb["title"], "actress": ", ".join(jb["actresses"]),
            "maker": jb["maker"], "release_date": jb["release_date"],
            "duration": real_min if real_min else jb["runtime"],
            "label": jb["label"], "series": jb["series"], "director": jb["director"],
            "dmm_cid": cid, "title_en": r18.get("title_en", ""),
        },
        "duration_source": "m3u8" if real_min else ("javbus" if jb["runtime"] else "none"),
        "duration_javbus": jb["runtime"],
        "cid_source": cid_src,
        "tags": fav.map_tags(jb["genres"], jb["series"], jb["title"]),
        "images": imgs,
    })
    _save(meta_path, meta)
    return meta, False


def _save(path, obj):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        json.dump(obj, f, ensure_ascii=False, indent=2)


# ───────────────────────────── SQL / 报告 ─────────────────────────────
def q(s):
    """SQL 单引号字符串; 空 → NULL"""
    if s is None or s == "":
        return "NULL"
    return "'" + str(s).replace("\\", "\\\\").replace("'", "''") + "'"


def clean_actress(s):
    """去掉 JavBus 的别名括注: '森沢かな（飯岡かなこ）, 由良かな' → '森沢かな, 由良かな'"""
    s = re.sub(r"[（(][^（）()]*[）)]", "", s)
    return ", ".join(p.strip() for p in s.split(",") if p.strip())


def build_outputs(metas, out, tag_ids, existing_tags, keep_actress=frozenset(), strip_alias=False):
    ok = [m for m in metas if "error" not in m]
    failed = [m for m in metas if "error" in m]
    meta_sql, media_sql, rep = [], [], []
    diffs, tag_adds, code_fix, cid_derived, orphan, img_err = [], 0, [], [], [], []

    meta_sql += ["-- backfill_meta.sql  (阶段 ③, 幂等; TiDB schema 同步后可原样重放)",
                 "START TRANSACTION;", ""]
    media_sql += ["-- backfill_media.sql  (阶段 ④, S3 上传完成后执行)",
                  "START TRANSACTION;", ""]

    for m in ok:
        o, i = m["old"], m["id"]
        n = dict(m["new"])
        if strip_alias:
            n["actress"] = clean_actress(n["actress"])
        if m["code"] in keep_actress:          # 同一人改名: 保留 DB 的统一现用名
            n["actress"] = o["actress"]
        sets = [f"dmm_cid={q(n['dmm_cid'])}", f"title_en={q(n['title_en'])}",
                f"label={q(n['label'])}", f"series={q(n['series'])}", f"director={q(n['director'])}"]
        if n["duration"]:
            sets.append(f"duration={int(n['duration'])}")
            if int(o["duration"]) != int(n["duration"]):
                diffs.append((m["code"], "duration", o["duration"], n["duration"]))
        for col in OVERWRITE_IF_DIFF:
            if n[col] and n[col] != o[col]:
                sets.append(f"{col}={q(n[col])}")
                diffs.append((m["code"], col, o[col], n[col]))
        if m["code"] != m["code_raw"]:
            sets.append(f"code={q(m['code'])}")
            code_fix.append((m["code_raw"], m["code"]))
        meta_sql.append(f"UPDATE av SET {', '.join(sets)} WHERE id={i};")

        have = existing_tags.get(i, set())
        for t in m["tags"]["hit"]:
            tid = tag_ids.get(t)
            if tid and tid not in have:
                meta_sql.append(f"INSERT IGNORE INTO av_tags (av_id, tag_id) VALUES ({i}, {tid});  -- {t}")
                tag_adds += 1

        if m["images"].get("cover"):
            media_sql.append(f"UPDATE av SET cover_url=CONCAT(media_folder,'cover.jpg'), "
                             f"stills_count={m['images'].get('stills', 0)} WHERE id={i};")
        else:
            img_err.append((m["code"], m["images"].get("error", "?")))
        if m["cid_source"] == "derived":
            cid_derived.append(m["code"])
        if m["duration_source"] != "m3u8":
            orphan.append((m["code"], m["media_folder"], m["duration_source"]))

    meta_sql += ["", "COMMIT;"]
    media_sql += ["", "COMMIT;"]

    # ── report ──
    rep.append(f"# av 回填报告 (阶段 ① 只读)\n")
    rep.append(f"| 项 | 数 |\n|---|---|")
    rep.append(f"| 总行数 | {len(metas)} |")
    rep.append(f"| JavBus 命中 | {len(ok)} |")
    rep.append(f"| **未命中 (跳过)** | **{len(failed)}** |")
    rep.append(f"| 图片下载成功 | {len(ok) - len(img_err)} |")
    rep.append(f"| duration 来源 m3u8 | {sum(1 for m in ok if m['duration_source']=='m3u8')} |")
    rep.append(f"| cid 推算 (非 JavBus) | {len(cid_derived)} |")
    rep.append(f"| 值有差异的列 (行×列) | {len(diffs)} |")
    rep.append(f"| tags 新增关联 | {tag_adds} |")
    rep.append(f"| code 规范化 | {len(code_fix)} |\n")

    if failed:
        rep.append("## 未命中 (不写任何列)\n")
        rep += [f"- `{m['code']}`: {m['error']}" for m in failed]
        rep.append("")
    if orphan:
        rep.append("## m3u8 读不到 (S3 无视频? duration 用 JavBus 兜底)\n")
        rep += [f"- `{c}` {f} → {s}" for c, f, s in orphan]
        rep.append("")
    if img_err:
        rep.append("## 图片失败 (media SQL 未包含)\n")
        rep += [f"- `{c}`: {e}" for c, e in img_err]
        rep.append("")
    if code_fix:
        rep.append("## code 规范化\n")
        rep += [f"- `{a}` → `{b}`" for a, b in code_fix]
        rep.append("")
    if cid_derived:
        rep.append(f"## cid 为推算值 (JavBus 无样品图)\n\n{', '.join(cid_derived)}\n")

    rep.append("## 覆盖差异 (旧 → 新)\n")
    by_col = {}
    for c, col, a, b in diffs:
        by_col.setdefault(col, []).append((c, a, b))
    for col in ["duration"] + OVERWRITE_IF_DIFF:
        rows = by_col.get(col, [])
        rep.append(f"### {col} ({len(rows)} 条)\n")
        if rows:
            rep.append("| code | 旧 | 新 |\n|---|---|---|")
            rep += [f"| {c} | {str(a)[:60]} | {str(b)[:60]} |" for c, a, b in rows]
        rep.append("")

    with open(os.path.join(out, "backfill_meta.sql"), "w", encoding="utf-8") as f:
        f.write("\n".join(meta_sql) + "\n")
    with open(os.path.join(out, "backfill_media.sql"), "w", encoding="utf-8") as f:
        f.write("\n".join(media_sql) + "\n")
    with open(os.path.join(out, "report.md"), "w", encoding="utf-8") as f:
        f.write("\n".join(rep) + "\n")
    with open(os.path.join(out, "failed.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(f"{m['code']}\t{m['error']}" for m in failed) + ("\n" if failed else ""))
    return len(ok), len(failed), len(diffs), tag_adds


# ───────────────────────────── main ─────────────────────────────
def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--out", default="/home/wuxiafeng/work/Media/AV/DB-S3")
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--only", help="逗号分隔番号")
    ap.add_argument("--no-stills", action="store_true")
    ap.add_argument("--sleep", type=float, default=1.5)
    ap.add_argument("--keep-actress", default="",
                    help="逗号分隔番号: 这些行 actress 保留 DB 值 (同一人改名, 不要拆成两个名字)")
    ap.add_argument("--strip-alias", action="store_true",
                    help="去掉 JavBus 演员名里的别名括注, 如 森沢かな（飯岡かなこ）→ 森沢かな")
    a = ap.parse_args()

    if not os.environ.get("MYSQL_PWD"):
        sys.exit("需要 MYSQL_PWD 环境变量")
    only = [fav.normalize_code(c) for c in a.only.split(",")] if a.only else None
    rows = load_rows(only)
    if a.limit:
        rows = rows[:a.limit]
    tag_ids, existing = load_tag_ids(), load_existing_tags()
    print(f"待处理 {len(rows)} 行 | av 词表 {len(tag_ids)} | 输出 {a.out}", file=sys.stderr)

    metas, cached = [], 0
    for k, row in enumerate(rows, 1):
        m, from_cache = process_row(row, a.out, not a.no_stills, a.sleep)
        metas.append(m)
        cached += from_cache
        st = "缓存" if from_cache else ("❌ " + m["error"][:40] if "error" in m else
              f"ok  dur={m['new']['duration']}({m['duration_source']}) tags+{len(m['tags']['hit'])} stills={m['images'].get('stills', 0)}")
        print(f"[{k}/{len(rows)}] {m['code']:<10} {st}", file=sys.stderr, flush=True)
        if not from_cache:
            time.sleep(a.sleep)

    keep = frozenset(fav.normalize_code(c) for c in a.keep_actress.split(",") if c.strip())
    ok, failed, diffs, tag_adds = build_outputs(metas, a.out, tag_ids, existing,
                                                keep_actress=keep, strip_alias=a.strip_alias)
    print(f"\n完成: 命中 {ok} / 未命中 {failed} / 缓存复用 {cached} / 差异 {diffs} / tags+{tag_adds}"
          f"\n→ {a.out}/report.md  backfill_meta.sql  backfill_media.sql", file=sys.stderr)


if __name__ == "__main__":
    main()
