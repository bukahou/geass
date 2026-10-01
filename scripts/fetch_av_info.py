#!/usr/bin/env python3
"""
fetch_av_info.py — 按番号从 JavBus + r18.dev + DMM CDN 拉 AV 元数据与图片。

被 ~/.claude/skills/av-info 调用, 也可单独使用。只读外部数据源, 不写 DB, 不动视频文件。

用法:
    fetch_av_info.py <CODE> <target_dir> [--video <mp4路径>] [--no-stills]

产出 (写入 target_dir):
    cover.jpg          DMM `pl` 封套大图原样 (800×538 横版, 不裁切)
    stills/jp-N.jpg    剧照 (子目录, 避开转码脚本的 *.jpg glob)
    .av_meta.json      全部元数据 + tag 分组, 供 skill 生成 info.yaml

数据源:
    JavBus 日文页  标题 / 演员 / 発売日 / 時長 / 監督 / メーカー / レーベル / シリーズ / ジャンル / 样品图 URL (含 DMM cid)
    r18.dev JSON   罗马字演员名 (仅供核对) / 英文标题
    DMM CDN        pics.dmm.co.jp/digital/video/{cid}/{cid}pl.jpg, {cid}jp-N.jpg  (无需任何验证)

依赖: 仅 Python 标准库 + ffprobe (可选, 取真实时长)。
"""
import argparse
import hashlib
import html
import json
import os
import re
import subprocess
import sys
import time
import urllib.request

UA = "Mozilla/5.0 (X11; Linux x86_64) Chrome/120"
JAVBUS_COOKIE = "age=verified; existmag=all; dv=1"
TIMEOUT = 20
PLACEHOLDER_MAX_BYTES = 4096     # DMM CDN 对不存在的图返回 200 + ~2.7KB 占位图, 不是 404
# DMM 还有一种 ~19KB 的 "NOW PRINTING" 占位封套 (590×800), 体积过滤抓不到, 按 md5 识别
PLACEHOLDER_MD5 = {"8c6455760bf9c0c487142280fcef1877"}


def is_placeholder(path, size):
    if size < PLACEHOLDER_MAX_BYTES:
        return True
    with open(path, "rb") as f:
        return hashlib.md5(f.read()).hexdigest() in PLACEHOLDER_MD5

# ── tags 词表 (与 DB tags 表 tag_type='av' 对齐, 36 个; 改动需同步 SKILL.md) ──
# id 53-76 原有 24 个; 102-113 为 2026-08-23 新增 (两库均已入库)
VOCAB = set("""巨乳 美乳 スレンダー むっちり 人妻 痴女 素人 OL
女教師 ナース メイド 中出し 顔射 3P 乱交 潮吹き
フェラ 制服 コスプレ 水着 ランジェリー デビュー 専属 ベスト
パイズリ 長身 巨尻 熟女 女子校生 騎乗位 无码 寝取り・寝取られ
超乳 淫乱・ハード系 ローション アクメ・オーガズム ドラマ パイパン 女子大生 イラマチオ
美少女 不倫 汗だく お風呂 辱め 母乳 着エロ M女
淫語 監禁 羞恥 ディルド 盗撮・のぞき ハーレム 女上司 手コキ
エステ 放尿 野外・露出 姉・妹 お姉さん デジモ おもちゃ ハメ撮り
主観 温泉 ごっくん 幼なじみ スポーツ アイドル・芸能人 看護婦・ナース 義母
花嫁・若妻 女捜査官 オナニー ぶっかけ 女医 ギャル キャバ嬢・風俗嬢 拘束""".split())

# 文件名含 "-UC" = 无码版 → 自动加 tag (用户约定, 2026-09-12)
# 2026-08-23 至 2026-09-12 用的是 ".restored"，已废弃：那个转码软件不可用了。
# 用正则而非子串，避免误伤 "-UCHIDA" 这类；允许 "-UC.mp4" / "-UC..mp4" / "-UC (2).mp4"
UNCENSORED_RE = re.compile(r"-UC(?![A-Za-z0-9])", re.I)
UNCENSORED_TAG = "无码"

# 格式 / 发行属性, 不是内容标签, 固定剔除
NOISE = {"HD", "SUB", "ハイビジョン", "4K", "独占配信", "単体作品", "配信専用",
         "サンプル動画", "ギリモザ", "DMM独占", "独占", "字幕", "4時間以上作品"}

# 归一: JavBus 写法 → 词表写法
ALIAS = {"デビュー作品": "デビュー", "AVデビュー": "デビュー", "初撮り": "デビュー",
         "巨乳フェチ": "巨乳", "3P・4P": "3P"}


# ───────────────────────────── HTTP ─────────────────────────────
def http_get(url, headers=None, retries=3):
    h = {"User-Agent": UA}
    if headers:
        h.update(headers)
    req = urllib.request.Request(url, headers=h)
    last = None
    for i in range(retries):
        try:
            with urllib.request.urlopen(req, timeout=TIMEOUT) as r:
                return r.read()
        except Exception as e:          # noqa: BLE001
            last = e
            time.sleep(1.5 * (i + 1))
    raise RuntimeError(f"GET 失败 {url}: {last}")


def download(url, path, headers=None):
    data = http_get(url, headers)
    with open(path, "wb") as f:
        f.write(data)
    return len(data)


# ───────────────────────────── 番号 ─────────────────────────────
def normalize_code(s):
    """'ebwh052' / 'EBWH-52' / 'EBWH-052 雨宮ひびき.mp4' → 'EBWH-052'
    ⚠️ 前缀允许带前导数字：VR 作品是 '3DSVR-1934'，旧正则会把开头的 3 吃掉 (2026-09-12 修)"""
    m = re.search(r"(\d*[A-Za-z]+)-?(\d+)", s)
    if not m:
        raise ValueError(f"无法从 '{s}' 解析番号")
    return f"{m.group(1).upper()}-{int(m.group(2)):03d}"


# ───────────────────────────── JavBus ─────────────────────────────
def fetch_javbus(code):
    raw = http_get(f"https://www.javbus.com/ja/{code}",
                   {"Cookie": JAVBUS_COOKIE, "Accept-Language": "ja"})
    s = raw.decode("utf-8", errors="ignore")
    t = re.search(r"<title>([^<]*)</title>", s)
    if "<h3>" not in s or (t and "Age Verification" in t.group(1)):
        raise RuntimeError("JavBus 无此番号 / 年龄门未绕过 / 页面结构变化")

    def field(label):
        m = re.search(r'<span class="header">' + label + r':</span>\s*(?:<a[^>]*>)?([^<]+)', s)
        return html.unescape(m.group(1)).strip() if m else ""

    title = html.unescape(re.search(r"<h3>([^<]+)</h3>", s).group(1)).strip()
    title = re.sub(r"^" + re.escape(code) + r"\s*", "", title)      # 去掉开头番号

    # 信息区块 class 是 "col-md-3 info", 不能用 find('class="info"') (得 -1 → 空切片)。
    # 终点是磁链表格: 它里面的 genre 链接 (HD/SUB…) 是噪音, 要排除。
    m_info = re.search(r'class="[^"]*\binfo\b[^"]*"', s)
    start = m_info.start() if m_info else 0
    end = s.find('id="magnet-table"')
    info = s[start:end] if end > start else s[start:]

    genres = [html.unescape(g).strip() for g in re.findall(r'/ja/genre/[^"]+"[^>]*>([^<]+)<', info)]
    actresses = list(dict.fromkeys(
        html.unescape(a).strip() for a in re.findall(r'/ja/star/[^"]+"[^>]*>([^<]+)<', info) if a.strip()))
    samples = re.findall(r'class="sample-box"[^>]*href="([^"]+)"', s)

    cid, cid_src = None, None
    for u in samples:
        m = re.search(r"/digital/video/([a-z0-9_]+)/", u)
        if m:
            cid, cid_src = m.group(1), "javbus"
            break

    # JavBus 自有封面 (同一张 DMM pl 的副本, 需 Referer 才能下). DMM 返回占位图时的兜底
    big = re.search(r'class="bigImage"[^>]*href="([^"]+)"', s)
    cover_javbus = big.group(1) if big else None
    if cover_javbus and cover_javbus.startswith("/"):
        cover_javbus = "https://www.javbus.com" + cover_javbus

    rt = field("収録時間")
    return {
        "title": title,
        "release_date": field("発売日"),
        "runtime": int(re.sub(r"\D", "", rt)) if re.search(r"\d", rt) else None,
        "director": field("監督"),
        "maker": field("メーカー"),
        "label": field("レーベル"),
        "series": field("シリーズ"),
        "genres": list(dict.fromkeys(genres)),
        "actresses": actresses,
        "sample_urls": samples,
        "cid": cid,
        "cid_source": cid_src,
        "cover_javbus": cover_javbus,
    }


# ───────────────────────────── r18.dev ─────────────────────────────
def fetch_r18(code):
    try:
        d = json.loads(http_get(f"https://r18.dev/videos/vod/movies/detail/-/dvd_id={code}/json"))
    except Exception as e:          # noqa: BLE001
        return {"error": str(e)}
    if "content_id" not in d:
        return {"error": "无此条目"}
    return {
        "content_id": d["content_id"],
        "title_en": d.get("title", ""),
        "actresses_romaji": [a.get("name", "") for a in d.get("actresses", [])],
    }


def same_cid(a, b):
    """'adn712' 与 'adn00712' 视为同一 cid (r18.dev 不补零); 'achj00009' ≠ 'achj00090'"""
    ma, mb = re.fullmatch(r"(.*?)(\d+)", a or ""), re.fullmatch(r"(.*?)(\d+)", b or "")
    return bool(ma and mb) and ma.group(1).lower() == mb.group(1).lower() \
        and int(ma.group(2)) == int(mb.group(2))


# ───────────────────────────── DMM CDN ─────────────────────────────
def dmm_url(cid, suffix):
    return f"https://pics.dmm.co.jp/digital/video/{cid}/{cid}{suffix}.jpg"


def fetch_images(cid, target, want_stills=True, javbus_cover=None, code=""):
    """cover.jpg = DMM pl 原样, 占位图则换 JavBus 封面; stills/jp-N.jpg 按占位图止步"""
    os.makedirs(target, exist_ok=True)
    cover_path = os.path.join(target, "cover.jpg")
    out = {"cover": download(dmm_url(cid, "pl"), cover_path), "cover_source": "dmm"}
    if is_placeholder(cover_path, out["cover"]):
        if not javbus_cover:
            os.remove(cover_path)
            raise RuntimeError(f"DMM pl 是占位图且 JavBus 无封面 (cid={cid} 可能不对)")
        out["cover"] = download(javbus_cover, cover_path,
                                {"Referer": f"https://www.javbus.com/ja/{code}", "Cookie": "age=verified"})
        out["cover_source"] = "javbus (DMM 为占位图)"
        if is_placeholder(cover_path, out["cover"]):
            os.remove(cover_path)
            raise RuntimeError(f"DMM 与 JavBus 封面都是占位图 (cid={cid})")
    if want_stills:
        sd = os.path.join(target, "stills")
        os.makedirs(sd, exist_ok=True)
        n = 0
        for i in range(1, 31):
            p = os.path.join(sd, f"jp-{i}.jpg")
            try:
                size = download(dmm_url(cid, f"jp-{i}"), p)
            except RuntimeError:
                break
            if size < PLACEHOLDER_MAX_BYTES:
                os.remove(p)
                break
            n = i
        out["stills"] = n
    return out


# ───────────────────────────── tags ─────────────────────────────
def map_tags(genres, series, title):
    hit, new, noise = [], [], []
    for g in genres:
        g2 = ALIAS.get(g, g)
        if g in NOISE or g2 in NOISE:
            noise.append(g)
        elif g2 in VOCAB:
            if g2 not in hit:
                hit.append(g2)
        else:
            new.append(g)
    if "専属" in (series + title) and "専属" not in hit:
        hit.append("専属")
    return {"hit": hit, "new": list(dict.fromkeys(new)), "noise": list(dict.fromkeys(noise))}


# ───────────────────────────── ffprobe ─────────────────────────────
def probe_duration(video):
    if not video or not os.path.exists(video):
        return None, "无视频文件"
    try:
        r = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration",
                            "-of", "csv=p=0", video], capture_output=True, text=True, timeout=30)
        if r.returncode != 0 or not r.stdout.strip():
            return None, "ffprobe 失败 (moov 缺失 = 下载未完成?)"
        return int(round(float(r.stdout.strip()) / 60)), "ffprobe"
    except Exception as e:          # noqa: BLE001
        return None, str(e)


# ───────────────────────────── main ─────────────────────────────
def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("code")
    ap.add_argument("target_dir")
    ap.add_argument("--video", help="mp4 路径, 用于 ffprobe 真实时长")
    ap.add_argument("--no-stills", action="store_true")
    a = ap.parse_args()

    code = normalize_code(a.code)
    print(f"[1/4] JavBus  {code} …", file=sys.stderr)
    jb = fetch_javbus(code)

    print("[2/4] r18.dev …", file=sys.stderr)
    r18 = fetch_r18(code)

    if not jb["cid"]:
        m = re.match(r"(\d*[A-Z]+)-(\d+)", code)
        jb["cid"] = f"{m.group(1).lower()}{int(m.group(2)):05d}"
        jb["cid_source"] = "derived (⚠ 推算值, JavBus 无样品图)"

    # r18.dev 按番号查会模糊命中别的作品 (2026-10-01 实测 10 部错 2 部: ACHJ-090→achj00009,
    # ADN-801→adn00081) ⇒ 核对 content_id 与 DMM cid, 不符则整条丢弃
    if "content_id" in r18 and not same_cid(r18["content_id"], jb["cid"]):
        r18 = {"error": f"条目不符: r18.dev 返回 {r18['content_id']}, 期望 {jb['cid']}"}

    print(f"[3/4] DMM CDN 图片 cid={jb['cid']} …", file=sys.stderr)
    imgs = fetch_images(jb["cid"], a.target_dir, not a.no_stills,
                        javbus_cover=jb.get("cover_javbus"), code=code)

    print("[4/4] 时长 …", file=sys.stderr)
    dur, dur_src = probe_duration(a.video)
    if dur is None:
        dur, dur_src = jb["runtime"], f"JavBus ({dur_src})"

    romaji = (r18.get("actresses_romaji") or [""])[0]

    tags = map_tags(jb["genres"], jb["series"], jb["title"])
    uncensored = bool(a.video) and bool(UNCENSORED_RE.search(os.path.basename(a.video)))
    if uncensored and UNCENSORED_TAG not in tags["hit"]:
        tags["hit"].append(UNCENSORED_TAG)

    meta = {
        "code": code,
        # 2026-10-01 目录重构: /av/<小写番号>/。⛔ 不再有 name 字段 —— media_folder 是路径的唯一来源
        "media_folder": f"/av/{code.lower()}/",
        "title": jb["title"], "title_en": r18.get("title_en", ""),
        "actress": ", ".join(jb["actresses"]), "actress_romaji": romaji,
        "maker": jb["maker"], "label": jb["label"], "series": jb["series"],
        "director": jb["director"],
        "release_date": jb["release_date"],
        "duration": dur, "duration_source": dur_src,
        "dmm_cid": jb["cid"], "cid_source": jb["cid_source"],
        "tags": tags,
        "uncensored": uncensored,
        "genres_raw": jb["genres"],
        "images": imgs,
        "r18_error": r18.get("error"),
    }
    with open(os.path.join(a.target_dir, ".av_meta.json"), "w", encoding="utf-8") as f:
        json.dump(meta, f, ensure_ascii=False, indent=2)

    t = meta["tags"]
    print(f"""
番号      {code}   cid={meta['dmm_cid']} ({meta['cid_source']})
media     {meta['media_folder']}
title     {meta['title']}
title_en  {meta['title_en'][:70]}
actress   {meta['actress'] or '⚠ 空'}   (romaji: {romaji or '⚠ 空'})
maker     {meta['maker']}   label: {meta['label']}   series: {meta['series']}
director  {meta['director']}
date      {meta['release_date']}   duration: {dur} 分 [{dur_src}]
图片      cover.jpg {imgs['cover']}B [{imgs['cover_source']}] / stills {imgs.get('stills', 0)} 张
tags 命中 {t['hit']}{'   (含 无码: 文件名带 -UC)' if uncensored else ''}
tags 新   {t['new']}
tags 噪音 {t['noise']}
→ {os.path.join(a.target_dir, '.av_meta.json')}""")


if __name__ == "__main__":
    main()
