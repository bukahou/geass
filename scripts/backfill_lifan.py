#!/usr/bin/env python3
"""
backfill_lifan.py — 批量跑 DB 里的 ura_anime, 抓 FANZA/Getchu 元数据与图片。

与 fetch_lifan_info.py 的分工:
    fetch_lifan_info.py  单部, skill 用, 图片落作品目录
    backfill_lifan.py    批量, 回填用, 图片落 <out>/videos/lifan_hls/<name>/season01/ (对齐 S3)

产物:
    <out>/videos/lifan_hls/<name>/season01/cover.jpg  stills/1..N.jpg
    <out>/.meta/<id>.json     每部结果 (断点续跑靠它)
    <out>/report.md           统计报告

用法: backfill_lifan.py [--out DIR] [--limit N] [--stills 6] [--sleep 1.2]
依赖: MYSQL_PWD 环境变量, 标准库。
"""
import argparse, json, os, re, subprocess, sys, time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import fetch_lifan_info as F

DB = dict(host="192.168.0.20", port="3306", user="bukahou", name="geass_v2")


def rows():
    sql = ("SELECT JSON_OBJECT('id',id,'title',title_jp,'folder',media_folder,"
           "'studio',IFNULL(studio,''),'series',IFNULL(series,''),"
           "'duration',IFNULL(duration,0),'cover',IFNULL(cover_url,''),"
           "'date',IFNULL(DATE_FORMAT(release_date,'%Y-%m-%d'),'')) "
           "FROM ura_anime ORDER BY id;")
    r = subprocess.run(["mysql","-h",DB["host"],"-P",DB["port"],"-u",DB["user"],
                        DB["name"],"-N","-B","--raw","-e",sql],
                       capture_output=True, text=True, env=dict(os.environ))
    if r.returncode: sys.exit(f"mysql 失败: {r.stderr.strip()}")
    return [json.loads(l) for l in r.stdout.splitlines() if l.strip()]


def one(row, out, stills, sleep, max_cands):
    """搜索 → 匹配 → 抓字段 → 下图。返回 meta dict。"""
    title = row["title"]
    name = row["folder"].strip("/").split("/")[-2]      # /videos/lifan_hls/<name>/season01
    img_dir = os.path.join(out, "videos", "lifan_hls", name, "season01")
    kw = F.search_word(title)

    meta, src, cands_seen = None, None, 0
    # ── FANZA (主) ──
    try:
        for url, cid in F.fanza_search(kw)[:max_cands]:
            cands_seen += 1
            d = F.fanza_detail(url)
            time.sleep(sleep)
            if F.reject_reason(cid, d["title"]): continue
            sc = F.match_score(title, d["title"])
            if sc is not None and sc < 5:
                d["cid"] = cid; meta = d; src = "fanza"
                if sc == 0: break
    except Exception as e:
        pass
    # ── Getchu (辅) ──
    if meta is None:
        try:
            for sid, t in F.getchu_search(kw)[:15]:
                cands_seen += 1
                if F.match_score(title, t) is not None:
                    d = F.getchu_detail(sid); d["cid"] = sid
                    meta = d; src = "getchu"; break
            time.sleep(sleep)
        except Exception:
            pass

    rec = {"id": row["id"], "db_title": title, "name": name,
           "matched": meta is not None, "source": src,
           "search_kw": kw, "cands_seen": cands_seen}
    if meta is None:
        rec["fields"] = {}
        return rec

    ref = "https://www.dmm.co.jp/" if src == "fanza" else "https://www.getchu.com/"
    files = {"cover": 0, "stills": 0}
    if meta.get("cover_url"):
        files["cover"] = F.download(meta["cover_url"], os.path.join(img_dir, "cover.jpg"), ref)
    n = 0
    for u in meta.get("still_urls", []):
        if n >= stills: break
        if F.download(u, os.path.join(img_dir, "stills", f"{n+1}.jpg"), ref): n += 1
    files["stills"] = n

    dur = None
    m = re.search(r'(\d+)\s*分', meta.get("duration_raw","") or "")
    if m: dur = int(m.group(1))

    rec["cid"] = meta.get("cid")
    rec["site_title"] = meta.get("title","")
    rec["fields"] = {
        "title_jp": meta.get("title",""),
        "description": meta.get("description",""),
        "studio": meta.get("studio",""),
        "label": meta.get("label",""),
        "series": meta.get("series",""),
        "director": meta.get("director",""),
        "release_date": re.sub(r'[/.]','-', meta.get("release_date") or meta.get("release_date2","")),
        "product_no": meta.get("product_no",""),
        "duration": dur,
    }
    rec["genres_raw"] = meta.get("genres_raw", [])
    rec["tags"] = F.map_tags(meta.get("genres_raw", []))
    rec["images"] = files
    rec["db_old"] = {k: row[k] for k in ("studio","series","duration","cover","date")}
    return rec


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default="/home/wuxiafeng/work/Media/DB-S3/lifan")
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--stills", type=int, default=6)
    ap.add_argument("--sleep", type=float, default=1.2)
    ap.add_argument("--max-cands", type=int, default=12, dest="max_cands")
    a = ap.parse_args()
    if not os.environ.get("MYSQL_PWD"): sys.exit("需要 MYSQL_PWD")

    os.makedirs(os.path.join(a.out, ".meta"), exist_ok=True)
    rs = rows()
    if a.limit: rs = rs[:a.limit]
    print(f"共 {len(rs)} 条, 产物 → {a.out}", flush=True)

    fail_streak, done = 0, 0
    for i, row in enumerate(rs, 1):
        mp = os.path.join(a.out, ".meta", f"{row['id']}.json")
        if os.path.exists(mp):                       # 断点续跑
            print(f"[{i}/{len(rs)}] id={row['id']} 跳过(已有)", flush=True); done += 1; continue
        try:
            rec = one(row, a.out, a.stills, a.sleep, a.max_cands)
        except Exception as e:
            print(f"[{i}/{len(rs)}] id={row['id']} ❌ 异常 {e}", flush=True)
            fail_streak += 1
            if fail_streak >= 8:
                print("❌ 连续 8 次异常, 疑似被限流, 中止", flush=True); break
            time.sleep(a.sleep * 4); continue
        fail_streak = 0
        json.dump(rec, open(mp,"w",encoding="utf-8"), ensure_ascii=False, indent=2)
        done += 1
        mark = f"✅{rec['source']}" if rec["matched"] else "❌未匹配"
        extra = ""
        if rec["matched"]:
            extra = (f" tags{len(rec['tags']['hit'])} 图{rec['images']['cover']>0}"
                     f"/{rec['images']['stills']}")
        print(f"[{i}/{len(rs)}] id={row['id']:<4} {mark:<10} {row['title'][:24]:<26}{extra}", flush=True)
        time.sleep(a.sleep)

    print(f"\n完成 {done}/{len(rs)}", flush=True)


if __name__ == "__main__":
    main()
