#!/usr/bin/env python3
"""
fetch_lifan_info.py — 按标题从 FANZA(主) + Getchu(辅) 抓里番元数据与图片, 产出 info.yaml 素材。

产物落在 --dir:
    cover.jpg            封面 (FANZA pics.dmm.co.jp / Getchu package)
    stills/1..N.jpg      剧照 (FANZA 的 -1..-N.jpg / Getchu 的 sampleN)
    .lifan_meta.json     结构化结果, 供 skill 读取后写 info.yaml

用法:
    fetch_lifan_info.py --search "<标题>"                    列候选 (人选 cid)
    fetch_lifan_info.py --dir <目录> --cid <CID> [--source fanza|getchu]
    fetch_lifan_info.py --dir <目录> --auto "<标题>"          搜索+自动匹配 (匹配不上则报候选)

只读外部源, 不写 DB, 不动视频文件。依赖: 标准库 + (可选) ffprobe。
"""
import argparse, json, os, re, subprocess, sys, time, unicodedata, urllib.parse, urllib.request, html

UA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36"
FANZA_CK = "age_check_done=1; ckcy=1; cklg=ja"
GETCHU_CK = "getchu_adalt_flag=getchu.com"

# lifan tag 词表 (tag_type='lifan', 20 个; 改动需同步 SKILL)
VOCAB = set("""NTR 近親 催眠 ギャル 触手 モンスター 調教 凌辱 和姦 百合 ロリ 爆乳 サキュバス エルフ 女騎士 ファンタジー 人妻
学園 巨乳 異世界 美少女 フェラ 中出し ハーレム オナニー ごっくん 母乳 お姉さん ツンデレ お母さん 水着 バック
3P・4P めがね 手コキ 乱交 ホラー ショタ OL 未亡人 娘・養女 ラブコメ お嬢様・令嬢 部活・マネージャー 家庭教師
幼なじみ 女子大生 潮吹き メイド 処女 学生服 時代劇 コスプレ ミニ系 アナル おもちゃ 体操着・ブルマ パイパン 騎乗位""".split())

# FANZA ジャンル → 本地词表
ALIAS = {
    "寝取り・寝取られ・NTR":"NTR", "寝取り・寝取られ":"NTR", "寝取り":"NTR",
    "寝取られ":"NTR", "NTR":"NTR",
    "姉・妹":"近親", "近親相姦":"近親", "母娘":"近親",
    "催眠":"催眠", "洗脳":"催眠",
    "ギャル":"ギャル", "黒ギャル":"ギャル",
    "触手":"触手",
    "モンスター":"モンスター", "魔物":"モンスター", "オーク":"モンスター",
    "SM":"調教", "言葉責め":"調教", "調教":"調教", "奴隷":"調教", "淫語":"調教",
    "凌辱":"凌辱", "強姦":"凌辱", "レイプ":"凌辱", "輪姦":"凌辱", "辱め":"凌辱", "監禁":"凌辱",
    "和姦":"和姦", "ラブラブ":"和姦", "恋愛":"和姦",
    "レズビアン":"百合", "レズ":"百合", "百合":"百合",
    "ロリ系":"ロリ", "ロリ":"ロリ", "幼女":"ロリ",
    "爆乳":"爆乳", "超乳":"爆乳",
    "サキュバス":"サキュバス", "淫魔":"サキュバス", "夢魔":"サキュバス",
    "エルフ":"エルフ",
    "女騎士":"女騎士", "騎士":"女騎士",
    "ファンタジー":"ファンタジー", "剣と魔法":"ファンタジー", "勇者":"ファンタジー",
    "人妻":"人妻", "若妻":"人妻", "熟女":"人妻",
    "人妻・主婦":"人妻", "若妻・幼妻":"人妻", "主婦":"人妻",   # 2026-08-24 实测遗漏, 共 26 次
    "痴女":"調教", "淫乱・ハード系":"調教",
    "お姫様":"ファンタジー", "SF":"ファンタジー",
    "野外・露出":"凌辱", "羞恥":"凌辱",
    "学園もの":"学園", "女教師":"学園", "制服":"学園", "女子校生":"学園", "学園":"学園",
    "巨乳":"巨乳", "おっぱい":"巨乳", "パイズリ":"巨乳",
    "異世界":"異世界", "転生":"異世界",
    # 2026-08-24 入库的 39 个 (id 148-186), FANZA ジャンル 原样入词表
    "美少女":"美少女", "フェラ":"フェラ", "中出し":"中出し", "ハーレム":"ハーレム",
    "オナニー":"オナニー", "ごっくん":"ごっくん", "母乳":"母乳", "お姉さん":"お姉さん",
    "ツンデレ":"ツンデレ", "お母さん":"お母さん", "水着":"水着", "バック":"バック",
    "3P・4P":"3P・4P", "めがね":"めがね", "手コキ":"手コキ", "乱交":"乱交",
    "ホラー":"ホラー", "ショタ":"ショタ", "OL":"OL", "未亡人":"未亡人",
    "娘・養女":"娘・養女", "ラブコメ":"ラブコメ", "お嬢様・令嬢":"お嬢様・令嬢", "部活・マネージャー":"部活・マネージャー",
    "家庭教師":"家庭教師", "幼なじみ":"幼なじみ", "女子大生":"女子大生", "潮吹き":"潮吹き",
    "メイド":"メイド", "処女":"処女", "学生服":"学生服", "時代劇":"時代劇",
    "コスプレ":"コスプレ", "ミニ系":"ミニ系", "アナル":"アナル", "おもちゃ":"おもちゃ",
    "体操着・ブルマ":"体操着・ブルマ", "パイパン":"パイパン", "騎乗位":"騎乗位",
}
# 格式/发行属性等噪音, 固定剔除
NOISE = {"動画","サンプル動画","男性向け","成人向け","3DCG","ボイコミ","VR対応","ハイビジョン",
         "ディスクオンデマンド","UMD商品","VFT商品","ロールプレイング","独占配信","単体作品","特典付き・セット商品","その他フェチ",
         "アニメ","OVA","セル版","DVD","Blu-ray","4K"}

# ── FANZA 自主规制的伏字还原 (● 掩掉敏感字, 不还原就永远匹配不上) ──
MASK = {'催●':'催眠','強●':'強姦','レ●プ':'レイプ','痴●':'痴漢','輪●':'輪姦',
        '近●':'近親','調●':'調教','陵●':'陵辱','凌●':'凌辱','孕●':'孕ませ'}
# ⚠ 这些是【正则模式】, 绝不可对它们做 NFKC —— 会破坏转义 (曾把 OVA 的 V 弄丢)
DECOR = [r'^OVA', r'^【アニメ】', r'^【FANZA限定】', r'^\[アニメ\]',
         r'セル版$', r'THE ANIMATION', r'\[DVD Edition\]', r'オリジナル.*?付$']
BUNDLE = [r'\d+&\d+パック', r'パック', r'セット', r'BOX', r'総集編', r'コンプリート',
          # 2026-08-24 实测: 误匹配全部出在这几类重制/合集版上
          r'メガ盛り', r'オカズですよ', r'完全版', r'ディレクターズ', r'ゴールドディスク',
          r'クライマックス', r'ベスト版', r'総集', r'まとめ']


def get(url, cookie, retries=3):
    req = urllib.request.Request(url, headers={"User-Agent": UA, "Cookie": cookie})
    last = None
    for i in range(retries):
        try:
            with urllib.request.urlopen(req, timeout=30) as r:
                return r.read()
        except Exception as e:
            last = e; time.sleep(1.5 * (i + 1))
    raise RuntimeError(f"取得失敗 {url}: {last}")


def clean_title(s):
    """商品标题 → 作品标题: 只剥发行修饰, 保留原有标点与空格。
    norm() 会把 ・～ 等分隔符也去掉, 那是给【匹配】用的, 不能拿来当 title_jp。"""
    s = s.strip()
    # 循环剥到不变 —— 修饰词可能多层嵌套 (【FANZA限定】OVA… セル版 オリジナル…付),
    # 固定顺序只剥一遍会漏中间层。
    for _ in range(6):
        before = s
        s = re.sub(r'^(OVA|OAD|【アニメ】|【FANZA限定】|\[アニメ\])\s*', '', s)
        s = re.sub(r'\s*オリジナル.*?付$', '', s)
        s = re.sub(r'\s*(セル版|レンタル版|DVD版|Blu-ray版|\[DVD Edition\])$', '', s)
        s = s.strip()
        if s == before: break
    return s


# 电商文案 (非剧情), 从简介尾部剔除
SHOP_NOISE = [
    r'「コンビニ受取」対象商品です。.*$', r'詳しくは.*?ご覧ください。?', r'※.*?は含まれません。?',
    r'こちらの商品は.*?です。?', r'【.*?特典.*?】.*$', r'ご注意.*$', r'※画像はイメージです。?',
]

def clean_desc(s):
    s = re.sub(r'\s+', ' ', s or '').strip()
    for pat in SHOP_NOISE:
        s = re.sub(pat, '', s)
    return s.strip(' 。・')


def norm(s):
    """标题归一化: NFKC → 伏字还原 → 剥商品修饰 → 去分隔符"""
    s = unicodedata.normalize('NFKC', s)
    for k, v in MASK.items():
        s = s.replace(unicodedata.normalize('NFKC', k), v)
    for d in DECOR:
        s = re.sub(d, '', s)
    return re.sub(r'[\s　・~〜,、。!?「」『』()]', '', s).strip()


def volume(s):
    """卷号: #N / 第N巻 / 第N話 / -0N / VOL.N → int"""
    s = unicodedata.normalize('NFKC', s)
    for pat in (r'#(\d+)', r'第(\d+)[巻話卷]', r'-(\d+)$', r'VOL\.?(\d+)'):
        m = re.search(pat, s)
        if m: return int(m.group(1))
    kj = {'一':1,'二':2,'三':3,'四':4,'五':5,'六':6,'七':7,'八':8,'九':9,'十':10}
    m = re.search(r'第([一二三四五六七八九十]+)[巻話卷]', s)
    return kj.get(m.group(1)) if m else None


def part(s):
    """前編/後編 —— 同卷号的前後編是两部不同作品, 不能互相顶替"""
    n = unicodedata.normalize('NFKC', s)
    if re.search(r'(前編|前篇|Part1|part1)', n): return '前'
    if re.search(r'(後編|後篇|Part2|part2)', n): return '後'
    return None


def stem(s):
    s = norm(s)
    s = re.sub(r'#\d+|第\d+[巻話卷]|-\d+$|VOL\.?\d+|第[一二三四五六七八九十]+[巻話卷]', '', s)
    return re.sub(r'(前編|前篇|後編|後篇|Part[12]|part[12])', '', s)


def reject_reason(cid, title):
    if cid.endswith('t') and ('FANZA限定' in title or title.endswith('付')):
        return "特典版"
    n = unicodedata.normalize('NFKC', title)
    for b in BUNDLE:
        if re.search(b, n): return "合集包"
    return None


def match_score(target, cand_title):
    """0=卷号一致(最优) 1=两边都无卷号 5=一方无卷号 None=不匹配"""
    ts, tv, tp = stem(target), volume(target), part(target)
    cs, cv, cp = stem(cand_title), volume(cand_title), part(cand_title)
    if not ts or not cs: return None
    if not (ts in cs or cs in ts): return None
    # 前編/後編: 两边都标了就必须一致 (第5巻前編 ≠ 第5巻後編)
    if tp and cp and tp != cp: return None
    if tv is not None and cv is not None: return 0 if tv == cv else None
    if tv is None and cv is None: return 1
    return 5


def search_word(title):
    """搜索词: 取主干, 去卷号与副标题"""
    t = re.split(r'\s*(第[一二三四五六七八九十\d]+[巻話卷]|＃\d+|-\d+$|VOL\.|THE ANIMATION|～|〜|,)', title)[0]
    return t.strip()[:14]


# ───────────────────────── FANZA ─────────────────────────
def fanza_search(keyword):
    q = urllib.parse.quote(keyword)
    h = get(f"https://www.dmm.co.jp/search/=/searchstr={q}/", FANZA_CK).decode("utf-8", "ignore")
    seen, out = set(), []
    for m in re.finditer(r'href="(https://www\.dmm\.co\.jp/(?:mono|digital)/anime/-/detail/=/cid=([^"/?]+))', h):
        if m.group(2) in seen: continue
        seen.add(m.group(2)); out.append((m.group(1), m.group(2)))
    return out


def fanza_detail(url):
    h = get(url + "/", FANZA_CK).decode("utf-8", "ignore")
    def clean(x): return re.sub(r'\s+', ' ', html.unescape(re.sub(r'<[^>]+>', ' ', x))).strip()
    tm = re.search(r'<title>(.*?)</title>', h, re.S)
    title = re.split(r'\s+-\s+(?:アダルト|通販|FANZA)', clean(tm.group(1)))[0].strip() if tm else ""
    d = {"title": clean_title(title), "title_raw": title, "source": "fanza"}
    for key, fld in (('メーカー','studio'), ('レーベル','label'), ('シリーズ','series'),
                     ('収録時間','duration_raw'), ('発売日','release_date'),
                     ('商品発売日','release_date2'), ('品番','product_no'), ('監督','director')):
        m = re.search(rf'>{key}[：:]?\s*</td>\s*<td[^>]*>(.*?)</td>', h, re.S)
        if m:
            v = clean(m.group(1))
            if v and v != '----': d[fld] = v
    # ⚠ 必须从【ジャンル 单元格】里取, 不能全页 findall article=keyword ——
    # 侧边栏/推荐区/相关作品的标签会被一起抓进来 (实测污染出 9 个假 tag,
    # 导致 触手/百合/凌辱 在 90% 的作品上"命中")。
    gm = re.search(r'>ジャンル[：:]?\s*</td>\s*<td[^>]*>(.*?)</td>', h, re.S)
    g = [x.strip() for x in re.findall(r'>([^<]{1,22})</a>', gm.group(1))] if gm else []
    d["genres_raw"] = list(dict.fromkeys(x for x in g if x))
    dm = (re.search(r'class="mg-b20 lh4"[^>]*>(.*?)</div>', h, re.S)
          or re.search(r'商品説明.*?<p[^>]*>(.*?)</p>', h, re.S))
    d["description"] = clean_desc(clean(dm.group(1))) if dm else ""
    # DMM 图片三类: <cid>pl.jpg 封面 564x800 / <cid>ps.jpg 缩略 / <dcid>-N.jpg 剧照【缩略图 120x90】
    # 剧照大图要把 -N 换成 jp-N (800x450), 与 av-info 用的是同一套命名。
    urls = sorted(set(re.findall(r'(https://pics\.dmm\.co\.jp/[^"\']+?\.jpg)', h)))
    d["cover_url"] = next((u for u in urls if u.endswith('pl.jpg')), '')
    thumbs = [u for u in urls if re.search(r'-\d+\.jpg$', u)]
    def num(u):
        m = re.search(r'-(\d+)\.jpg$', u); return int(m.group(1)) if m else 999
    d["still_urls"] = [re.sub(r'-(\d+)\.jpg$', r'jp-\1.jpg', u) for u in sorted(thumbs, key=num)]
    d["images"] = urls
    return d


# ───────────────────────── Getchu ─────────────────────────
def getchu_search(keyword):
    try:
        q = urllib.parse.quote(keyword.replace('～', '〜'), '', encoding='euc-jp')
    except UnicodeEncodeError:
        q = urllib.parse.quote(keyword, '', encoding='euc-jp', errors='ignore')
    h = get(f"https://www.getchu.com/php/search.phtml?search_keyword={q}"
            f"&genre=anime_dvd&search_title=1", GETCHU_CK).decode("euc-jp", "ignore")
    out, seen = [], set()
    for m in re.finditer(r'soft\.phtml\?id=(\d+)[^>]*>\s*([^<]{4,80})', h):
        t = html.unescape(m.group(2)).strip()
        if not t or t.startswith('http') or m.group(1) in seen: continue
        seen.add(m.group(1)); out.append((m.group(1), t))
    return out


def getchu_detail(sid):
    h = get(f"https://www.getchu.com/soft.phtml?id={sid}", GETCHU_CK).decode("euc-jp", "ignore")
    def clean(x): return re.sub(r'\s+', ' ', html.unescape(re.sub(r'<[^>]+>', ' ', x))).strip()
    d = {"source": "getchu", "genres_raw": []}
    # Getchu 无 <h1 id="soft-title">, 标题在 <title> 里, 形如
    #   「<作品名> (<ブランド>) | ... | 美少女ゲーム・アニメ通販ならGetchu.com」
    tm = re.search(r'<h1[^>]*id="soft-title"[^>]*>(.*?)</h1>', h, re.S)
    if tm:
        d["title"] = clean_title(clean(tm.group(1)).split('(')[0].strip())
    else:
        tm = re.search(r'<title>(.*?)</title>', h, re.S)
        t = clean(tm.group(1)) if tm else ""
        t = t.split('|')[0]                       # 去站点后缀
        t = re.sub(r'\s*[（(][^）)]*[）)]\s*$', '', t)  # 去尾部 (ブランド)
        d["title_raw"] = t.strip()
        d["title"] = clean_title(t.strip())
    for key, fld in (('ブランド','studio'), ('発売日','release_date'), ('品番','product_no')):
        m = re.search(rf'{key}[：:]?\s*</[^>]+>\s*(?:</td>)?\s*<td[^>]*>(.*?)</td>', h, re.S)
        if m:
            v = clean(m.group(1)).split('（')[0].strip()
            if v: d[fld] = v
    m = re.search(r'商品紹介.*?<div[^>]*>(.*?)</div>', h, re.S)
    d["description"] = clean_desc(clean(m.group(1))) if m else ""
    d["cover_url"] = f"https://www.getchu.com/brandnew/{sid}/c{sid}package.jpg"
    d["still_urls"] = [f"https://www.getchu.com/brandnew/{sid}/c{sid}sample{i}.jpg" for i in range(1, 11)]
    d["images"] = [d["cover_url"]] + d["still_urls"]
    return d


# ───────────────────────── 共通 ─────────────────────────
def map_tags(genres):
    hit, new = [], []
    for g in genres:
        if g in NOISE: continue
        t = ALIAS.get(g)
        if t and t in VOCAB:
            if t not in hit: hit.append(t)
        elif g not in new:
            new.append(g)
    return {"hit": hit, "new": new}


def download(url, path, referer=None):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    hdr = {"User-Agent": UA}
    if referer: hdr["Referer"] = referer
    try:
        with urllib.request.urlopen(urllib.request.Request(url, headers=hdr), timeout=45) as r:
            data = r.read()
    except Exception:
        return 0
    if len(data) < 4096:      # 占位图/错误页
        return 0
    with open(path, "wb") as f: f.write(data)
    return len(data)


def probe_duration(d):
    """目录里第一个视频的时长(分钟) —— FANZA/Getchu 的収録時間 常缺"""
    vids = sorted([f for f in os.listdir(d) if f.lower().endswith(('.mp4','.mkv','.avi','.wmv'))])
    if not vids: return None, "无视频文件"
    try:
        r = subprocess.run(["ffprobe","-v","error","-show_entries","format=duration",
                            "-of","csv=p=0", os.path.join(d, vids[0])],
                           capture_output=True, text=True, timeout=30)
        if r.returncode: return None, "ffprobe 失败"
        return int(round(float(r.stdout.strip())/60)), "ffprobe"
    except Exception:
        return None, "ffprobe 异常"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--search", help="按标题列候选 (FANZA + Getchu)")
    ap.add_argument("--dir", help="目标目录")
    ap.add_argument("--cid", help="FANZA cid 或 Getchu soft id")
    ap.add_argument("--source", choices=["fanza","getchu"], default="fanza")
    ap.add_argument("--auto", help="搜索并自动匹配该标题, 匹配不上则列候选")
    ap.add_argument("--stills", type=int, default=6)
    ap.add_argument("--max-cands", type=int, default=15, help="最多打开几个候选详情页")
    a = ap.parse_args()

    # ── 搜索模式 ──
    if a.search:
        kw = search_word(a.search)
        print(f"搜索词「{kw}」(源标题: {a.search})\n")
        fz = fanza_search(kw)
        print(f"■ FANZA anime 频道 {len(fz)} 个候选, 打开前 {min(len(fz), a.max_cands)} 个:")
        for url, cid in fz[:a.max_cands]:
            d = fanza_detail(url)
            rj = reject_reason(cid, d["title"])
            sc = match_score(a.search, d["title"])
            flag = "✗"+rj if rj else ("★匹配" if sc == 0 else ("○" if sc is not None else " "))
            print(f"   {flag:<8} cid={cid:<20} {d['title'][:50]}")
            time.sleep(1.0)
        gc = getchu_search(kw)
        print(f"\n■ Getchu {len(gc)} 个候选:")
        for sid, t in gc[:8]:
            sc = match_score(a.search, t)
            print(f"   {'★匹配' if sc==0 else ('○' if sc is not None else ' '):<8} id={sid:<10} {t[:50]}")
        return

    if not a.dir:
        sys.exit("需要 --search 或 --dir")
    target = os.path.abspath(a.dir)
    if not os.path.isdir(target): sys.exit(f"目录不存在: {target}")

    src, meta = a.source, None
    # ── auto: 搜索 + 自动匹配 ──
    if a.auto:
        kw = search_word(a.auto)
        best = None
        for url, cid in fanza_search(kw)[:a.max_cands]:
            d = fanza_detail(url)
            if reject_reason(cid, d["title"]): time.sleep(1.0); continue
            sc = match_score(a.auto, d["title"])
            if sc is not None and sc < 5:
                d["cid"] = cid; best = (sc, d)
                if sc == 0: break
            time.sleep(1.0)
        if not best:
            for sid, t in getchu_search(kw)[:8]:
                if match_score(a.auto, t) == 0:
                    d = getchu_detail(sid); d["cid"] = sid; best = (0, d); src = "getchu"; break
        if not best:
            sys.exit(f"❌ 未能自动匹配「{a.auto}」—— 请用 --search 看候选后 --cid 指定")
        meta = best[1]; src = meta["source"]
    else:
        if not a.cid: sys.exit("--dir 模式需要 --cid 或 --auto")
        if src == "fanza":
            meta = fanza_detail(f"https://www.dmm.co.jp/mono/anime/-/detail/=/cid={a.cid}")
        else:
            meta = getchu_detail(a.cid)
        meta["cid"] = a.cid

    # ── 下图 ──
    ref = "https://www.dmm.co.jp/" if src == "fanza" else "https://www.getchu.com/"
    files = {"cover": 0, "stills": 0}
    if meta.get("cover_url"):
        files["cover"] = download(meta["cover_url"], os.path.join(target, "cover.jpg"), ref)
    n = 0
    for u in meta.get("still_urls", []):
        if n >= a.stills: break
        if download(u, os.path.join(target, "stills", f"{n+1}.jpg"), ref): n += 1
    files["stills"] = n

    dur, dur_src = probe_duration(target)
    if dur is None:
        # 站点的 収録時間 (如 "20分") 作兜底 —— 目录里还没放视频时也能先填上
        m = re.search(r'(\d+)\s*分', meta.get("duration_raw", "") or "")
        if m: dur, dur_src = int(m.group(1)), "站点値"
    tags = map_tags(meta.get("genres_raw", []))
    name = os.path.basename(target)
    out = {
        "source": src, "cid": meta.get("cid"),
        "name": name, "media_folder": f"/videos/lifan_hls/{name}/season01/",
        "title_jp": meta.get("title",""),
        "description": meta.get("description",""),
        "series": meta.get("series",""), "studio": meta.get("studio",""),
        "label": meta.get("label",""), "director": meta.get("director",""),
        "release_date": re.sub(r'[/.]', '-', meta.get("release_date") or meta.get("release_date2","")),
        "product_no": meta.get("product_no",""),
        "episodes": 1,
        "duration": dur, "duration_source": dur_src,
        "duration_site": meta.get("duration_raw",""),
        "genres_raw": meta.get("genres_raw", []), "tags": tags,
        "images": files,
    }
    json.dump(out, open(os.path.join(target, ".lifan_meta.json"), "w", encoding="utf-8"),
              ensure_ascii=False, indent=2)

    print(f"\n{out['title_jp']}   [{src}] cid={out['cid']}")
    print(f"  name        {out['name']}")
    print(f"  studio      {out['studio'] or '(无)'}    label {out['label'] or '-'}")
    print(f"  series      {out['series'] or '(无)'}")
    print(f"  発売日      {out['release_date'] or '(无)'}    品番 {out['product_no'] or '-'}")
    print(f"  時長        {out['duration']} 分 [{dur_src}]   站点值 {out['duration_site'] or '-'}")
    print(f"  简介        {len(out['description'])} 字")
    print(f"  图片        cover {files['cover']}B / stills {files['stills']} 张")
    print(f"  tags 命中   {tags['hit']}")
    if tags["new"]: print(f"  tags 词表外 {tags['new']}")
    print(f"→ {target}/.lifan_meta.json")


if __name__ == "__main__":
    main()
