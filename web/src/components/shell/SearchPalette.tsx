"use client";

/**
 * 搜索面板 (宽 1180) —— 顶栏的搜索框 / 任何页面按 "/" 都打开它, 不离开当前页面。
 *
 *   [🔍 搜索片名、歌名、歌手                 Esc]
 *   [公开片库 | 私密空间]   ← 只对有私密权限的人出现
 *   电影 7                              全部 7 个 ›
 *   [横版][横版][横版][横版]                ← 横版的类一行四张, 其余小封面一行八张 (search/ResultCards)
 *
 * ⭐ 公开与私密分开检索: 前端只传 domain, 哪些类型属于哪个领域由后端决定。默认按当前所在区域。
 * ⭐ 没输入时给几个去处 (公开: 动画 / 电影 / 剧集 / 音乐; 私密: 私密各类, 带数量); 没结果一句话。
 * ⭐ 私密域的结果最上面多一组「主演」(后端给的命中, 见 search/ActressHits)。
 * ⭐ 每组只放一行, 「全部 N 个 ›」去完整的搜索页 (单类无限滚动)。回车也去那里。
 * ⚠️ 输入停 300ms 才搜 (防抖); 迟到的旧响应不覆盖新结果。只收前 100 个字 (契约上限 200), 超出的截断。
 * ⚠️ 搜得太快被后端拦下 (429): 说清楚、留着上一次的结果, 不自动重试 (search/SearchTooFast)。
 * ⭐ 在私密区里而内容正遮着: 私密空间的结果先不出 (面板在遮罩上面), 点「显示内容」之后才搜。
 * ⚠️ 关闭: Esc / 点空白处 / 跳转之后 / 私密区重新遮上时。打开时页面不滚动。
 */
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { ChevronRight, Eye, Search } from "lucide-react";
import { useTranslations } from "next-intl";
import { searchAll } from "@/api/v2/generated/search/search";
import type { ContentDomain } from "@/api/v2/generated/model";
import { Button, MissingNote, Seg, useMediaTypeLabel } from "@/components/desk";
import { PRIVATE_TYPE_NAV } from "@/components/private/shell/privateNav";
import { useVeil, useVeiled } from "@/components/private/veil";
import { isTooManyRequests } from "@/api/core/error";
import { ActressHits } from "@/components/search/ActressHits";
import { PER_ROW, ResultCards, perRowOf } from "@/components/search/ResultCards";
import { SearchTooFast } from "@/components/search/SearchTooFast";
import { foundOf, mergeFound, typesToRetry, type Found } from "@/components/search/foundGroups";
import { useAuthStore } from "@/store/authStore";
import { KEYWORD_MAX, keywordOf } from "@/components/search/keyword";
import { CONTENT_NAV } from "./nav";
import { PERM_ADULT, searchPageHref } from "./routes";
import { useLibraryCounts } from "./useLibraryCounts";
import { useSearchUi } from "./searchUi";
import { usePermissions } from "./usePermissions";
import s from "./SearchPalette.module.css";

type Loaded = Found & { status: "loaded"; domain: ContentDomain };
type Result = { status: "idle" } | { status: "veiled" } | { status: "loading" } | Loaded | { status: "failed" } | { status: "tooFast" };

export function SearchPalette() {
  const open = useSearchUi((st) => st.open);
  if (!open) return null;
  return <Panel />;
}

function Panel() {
  const t = useTranslations("search");
  const typeLabel = useMediaTypeLabel();
  const setOpen = useSearchUi((st) => st.setOpen);
  const pathname = usePathname();
  const router = useRouter();
  const authed = useAuthStore((st) => st.isAuthenticated);
  const can = usePermissions();
  const allowPrivate = authed && can(PERM_ADULT);
  const [domain, setDomain] = useState<ContentDomain>(allowPrivate && pathname.startsWith("/private") ? "private" : "public");
  const [draft, setDraft] = useState("");
  const [q, setQ] = useState("");
  // 结果记着是哪个领域、哪个词的: 换了而新结果还没到 = 正在搜 (不必在 effect 里同步改状态)
  const [answer, setAnswer] = useState<{ key: string; result: Result } | null>(null);
  // 搜得太快被拦时点「重试」= 同一个词再问一次
  const [attempt, setAttempt] = useState(0);
  const veiled = useVeiled();
  const held = veiled && domain === "private";
  const askKey = `${domain}\u0000${q}\u0000${attempt}`;
  const result: Result = !q ? { status: "idle" } : held ? { status: "veiled" } : answer?.key === askKey ? answer.result : { status: "loading" };
  // 最近一次搜到的: 下一次被拦时接着显示它, 不清空
  const [latest, setLatest] = useState<Loaded | null>(null);
  const shown = result.status === "loaded" ? result : result.status === "tooFast" && latest?.domain === domain ? latest : null;
  const input = useRef<HTMLInputElement>(null);
  const opened = useRef(pathname);

  const close = () => setOpen(false);

  // 跳转之后收起 (点了结果里的作品)
  useEffect(() => {
    if (pathname !== opened.current) setOpen(false);
  }, [pathname, setOpen]);

  useEffect(() => {
    input.current?.focus();
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prev;
    };
  }, [setOpen]);

  // 离开太久回来重新遮上: 面板一起收起 (输入框里可能是私密作品的名字)
  const wasVeiled = useRef(veiled);
  useEffect(() => {
    if (veiled && !wasVeiled.current) setOpen(false);
    wasVeiled.current = veiled;
  }, [veiled, setOpen]);

  // 防抖
  useEffect(() => {
    const next = keywordOf(draft);
    const timer = setTimeout(() => setQ(next), 300);
    return () => clearTimeout(timer);
  }, [draft]);

  useEffect(() => {
    if (!q || held) return;
    let stale = false;
    searchAll({ q, domain, limit: PER_ROW.poster }).then(
      (r) => {
        if (stale) return;
        const loaded: Loaded = { status: "loaded", domain, ...foundOf(q, r) };
        setLatest(loaded.groups.length > 0 || loaded.actresses?.length ? loaded : null);
        setAnswer({ key: askKey, result: loaded });
      },
      (e) => !stale && setAnswer({ key: askKey, result: { status: isTooManyRequests(e) ? "tooFast" : "failed" } }),
    );
    return () => {
      stale = true;
    };
  }, [q, domain, held, askKey]);

  // 只重搜没搜成的那几类, 已经列出来的不动
  const retryMissing = async (now: Loaded) => {
    try {
      const r = await searchAll({ q: now.q, domain: now.domain, types: typesToRetry(now.missing ?? []), limit: PER_ROW.poster });
      const next: Loaded = { ...now, ...mergeFound(now, foundOf(now.q, r)) };
      setLatest(next);
      setAnswer((cur) => (cur?.result === now ? { ...cur, result: next } : cur));
      return next;
    } catch {
      return null;
    }
  };

  const submit = () => {
    const v = keywordOf(draft);
    if (!v) return;
    setOpen(false);
    router.push(searchPageHref(domain, v));
  };

  return (
    <div className={s.scrim} role="dialog" aria-modal="true" aria-label={t("title")} onClick={(e) => e.target === e.currentTarget && close()}>
      <div className={s.pal}>
        <form
          className={s.top}
          onSubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          <Search aria-hidden />
          <input
            ref={input}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder={domain === "private" ? t("placeholderPrivate") : t("placeholder")}
            aria-label={t("title")}
            maxLength={KEYWORD_MAX}
            autoComplete="off"
            enterKeyHint="search"
          />
          <button type="button" className={s.esc} onClick={close}>
            Esc
          </button>
        </form>
        {allowPrivate && (
          <div className={s.sub}>
            <Seg
              value={domain}
              label={t("domain")}
              items={[
                { key: "public", label: t("public"), onClick: () => setDomain("public") },
                { key: "private", label: t("private"), onClick: () => setDomain("private") },
              ]}
            />
          </div>
        )}
        <div className={s.out} aria-live="polite" aria-busy={result.status === "loading"}>
          {result.status === "idle" && <Shortcuts domain={domain} onPick={close} />}
          {result.status === "veiled" && <Veiled onReveal={() => input.current?.focus()} />}
          {result.status === "loading" && <p className={s.empty}>{t("searching")}</p>}
          {result.status === "failed" && <p className={s.empty}>{t("failed")}</p>}
          {result.status === "tooFast" && <SearchTooFast onRetry={() => setAttempt((n) => n + 1)} keptQ={shown?.q} />}
          {result.status === "loaded" && result.groups.length === 0 && !result.actresses?.length && <p className={s.empty}>{t(domain === "private" ? "emptyPrivate" : "empty", { q })}</p>}
          {result.status === "loaded" && <MissingNote parts={result.missing} onRetry={() => retryMissing(result)} />}
          {shown && <ActressHits items={shown.actresses} onPick={close} className={s.group} headClass={s.gh} />}
          {shown &&
            shown.groups.map((g) => {
              const cards = g.mediaType === "song" ? g.items : g.items.slice(0, perRowOf(g.mediaType));
              return (
                <section key={g.mediaType} className={s.group}>
                  <div className={s.gh}>
                    {typeLabel(g.mediaType)}
                    <span>{g.total}</span>
                    {g.total > cards.length && (
                      <Link href={searchPageHref(domain, shown.q, g.mediaType)} onClick={close}>
                        {t("allN", { n: g.total })}
                        <ChevronRight aria-hidden />
                      </Link>
                    )}
                  </div>
                  <ResultCards cards={cards} mediaType={g.mediaType} dense onPick={close} />
                </section>
              );
            })}
        </div>
      </div>
    </div>
  );
}

/** 内容遮着: 说一声, 给「显示内容」 */
function Veiled({ onReveal }: { onReveal: () => void }) {
  const t = useTranslations("private.veil");
  const setRevealed = useVeil((st) => st.setRevealed);
  return (
    <div className={s.veiled}>
      <p className={s.empty}>{t("title")}</p>
      <Button
        size="sm"
        onClick={() => {
          setRevealed(true);
          onReveal();
        }}
      >
        <Eye aria-hidden />
        {t("reveal")}
      </Button>
    </div>
  );
}

/** 没输入时: 一句提示 + 几个去处 (这个领域的内容分类, 带数量) */
function Shortcuts({ domain, onPick }: { domain: ContentDomain; onPick: () => void }) {
  const t = useTranslations("search");
  const nav = useTranslations("nav");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const items =
    domain === "private"
      ? PRIVATE_TYPE_NAV.map((it) => ({ key: it.mediaType, href: it.href, label: typeLabel(it.mediaType), mediaType: it.mediaType }))
      : CONTENT_NAV.filter((it) => it.mediaType).map((it) => ({ key: it.key, href: it.href, label: it.key === "music" ? nav("music") : typeLabel(it.mediaType!), mediaType: it.mediaType! }));
  return (
    <>
      <p className={s.empty}>{t(domain === "private" ? "hintPrivate" : "hint")}</p>
      <div className={s.go}>
        <b>{t("orGo")}</b>
        {items.map((it) => {
          const n = counts?.get(it.mediaType);
          return (
            <Link key={it.key} href={it.href} className={s.qc} onClick={onPick}>
              {it.label}
              {n !== undefined && <small>{n}</small>}
              <ChevronRight aria-hidden />
            </Link>
          );
        })}
      </div>
    </>
  );
}
