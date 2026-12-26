"use client";

/**
 * 搜索 —— 公开 (/search) 与私密 (/private/search) 两页, 同一个组件 (检索分开)。
 *
 *   (矮头部) 搜索 · 「许嵩」 72 个结果      ← 总数 = 各组命中总数之和 (不是本页条数)
 *   [🔍 许嵩                              ]
 *   专辑 50                        全部 50 个 ›   ← 每组前 12 条; 有更多时「全部 ›」
 *   [  ][  ][  ][  ][  ][  ]                     ← 横版的类是横版卡, 其余小封面 (ResultCards)
 *   ?type=album  →  只看这一类, 滚到底自动加载 (后端每组分页)
 *
 * ⭐ 哪些类型属于哪个领域【全由后端决定】: 前端只传 domain (public / private), ⛔ 不列类型清单。
 *   私密页挂在 /private 下, 自动套上私密区的权限判断与隐私遮罩 —— 公开页上永远不出现私密结果。
 * ⭐ 权限、分组、组序都是后端给的; 前端不判断权限、不排序、不合并。
 * ⭐ 关键词与类型都在网址里: 可分享、可收藏、后退回到上一次搜索。
 * ⚠️ 输入停 300ms 才搜 (防抖); 迟到的旧响应由 useSection 兜住, 不覆盖新状态。
 * ⚠️ 只收前 100 个字 (契约上限 200, 再长后端回 400), 超出的截断。
 * ⚠️ 搜得太快被后端拦下 (429): 说清楚、留着已显示的结果, 不自动重试 (SearchTooFast)。
 */
import Link from "next/link";
import { Suspense, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { ChevronLeft, Search } from "lucide-react";
import { useTranslations } from "next-intl";
import { searchAll } from "@/api/v2/generated/search/search";
import { isTooManyRequests } from "@/api/core/error";
import type { MediaType, ContentDomain, SearchGroup } from "@/api/v2/generated/model";
import { MissingNote, SectionEmpty, SectionFailure, ShelfRow, buttonClass, useInfiniteCards, useMediaTypeLabel, useSection } from "@/components/desk";
import { PageHero } from "@/components/shell/PageHero";
import { useVeiled } from "@/components/private/veil";
import { useCrumbs } from "@/components/shell/chrome";
import { SongRows } from "@/components/music/SongRows";
import { ActressHits } from "./ActressHits";
import { ResultCards, ResultSkeleton } from "./ResultCards";
import { SearchTooFast } from "./SearchTooFast";
import { foundOf, mergeFound, typesToRetry, type Found } from "./foundGroups";
import { KEYWORD_MAX, keywordOf } from "./keyword";
import s from "./Search.module.css";

/** 分组总览每组几条 (更多走「全部 ›」) */
const PER_GROUP = 12;
/** 单类型视图每页几条 (契约上限 20) */
const PER_PAGE = 20;

export function SearchPage({ domain = "public" }: { domain?: ContentDomain }) {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <SearchContent domain={domain} />
    </Suspense>
  );
}

function SearchContent({ domain }: { domain: ContentDomain }) {
  const t = useTranslations("search");
  const tp = useTranslations("private");
  const typeLabel = useMediaTypeLabel();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const q = keywordOf(params.get("q"));
  const type = (params.get("type") || null) as MediaType | null;
  const [draft, setDraft] = useState(q);
  const [total, setTotal] = useState<number | null>(null);
  // 最近一次搜到的 (总览按关键词重建, 所以记在外面): 换了词却被拦时接着显示它
  const [latest, setLatest] = useState<Found | null>(null);
  const input = useRef<HTMLInputElement>(null);
  // 本页自己上一次写进网址的词 —— 用来分辨网址的变化是"自己写的"还是"外部改的"
  const pushed = useRef(q);

  const name = t(domain === "private" ? "titlePrivate" : "title");
  // 私密区遮着时, 搜的词 (番号、主演……) 也不写在顶栏上
  const veiled = useVeiled();
  useCrumbs([...(domain === "private" ? [{ label: tp("title"), href: "/private" }] : []), { label: name, href: q ? pathname : undefined }, ...(q && !veiled ? [{ label: `「${q}」` }] : [])]);

  useEffect(() => input.current?.focus(), []);

  // ⭐ 网址里的词被【外部】改了 (搜索面板 / 后退前进) → 输入框跟上。
  //   ⚠️ 输入框只在挂载时取一次 q 的话: 在本页用面板搜新词, 页面不重挂, 输入框还是旧词,
  //   下面的防抖 0.3 秒后把旧词写回网址 —— 结果跳回旧词。
  //   ⛔ 自己防抖写进去的不同步: 那时用户可能还在继续打字, 同步会吞掉刚敲的字。
  useEffect(() => {
    if (q === pushed.current) return;
    pushed.current = q;
    setDraft(q);
  }, [q]);

  // 防抖: 停止输入 300ms 后写进网址 (replace: 打字过程不该堆历史条目); 换关键词回到分组总览
  useEffect(() => {
    const next = keywordOf(draft);
    if (next === q) return;
    const timer = setTimeout(() => {
      pushed.current = next;
      router.replace(next ? `${pathname}?q=${encodeURIComponent(next)}` : pathname, { scroll: false });
    }, 300);
    return () => clearTimeout(timer);
  }, [draft, q, router, pathname]);

  return (
    <>
      <PageHero
        small
        eyebrow={q && type ? `${name} · ${typeLabel(type)}` : name}
        title={q ? `「${q}」` : name}
        count={q && total !== null ? t("count", { n: total }) : undefined}
        sub={q ? undefined : t(domain === "private" ? "hintPrivate" : "hint")}
      />
      <div className={s.wrap}>
        {q && type && (
          <Link href={`${pathname}?q=${encodeURIComponent(q)}`} className={`${buttonClass({ size: "sm" })} ${s.back}`}>
            <ChevronLeft aria-hidden />
            {t("allTypes")}
          </Link>
        )}
        <label className={s.box}>
          <Search aria-hidden />
          <input
            ref={input}
            type="search"
            value={draft}
            maxLength={KEYWORD_MAX}
            onChange={(e) => setDraft(e.target.value)}
            placeholder={t(domain === "private" ? "placeholderPrivate" : "placeholder")}
            aria-label={name}
          />
        </label>
        {!q ? null : type ? (
          <TypeResults key={`${q}-${type}`} q={q} domain={domain} type={type} onTotal={setTotal} />
        ) : (
          <Results key={q} q={q} domain={domain} onTotal={setTotal} latest={latest} onFound={setLatest} />
        )}
      </div>
    </>
  );
}

interface ResultsProps {
  q: string;
  domain: ContentDomain;
  onTotal: (n: number | null) => void;
  latest: Found | null;
  onFound: (found: Found | null) => void;
}

/** 分组总览: 每组前 PER_GROUP 条 + 该组命中总数 */
function Results({ q, domain, onTotal, latest, onFound }: ResultsProps) {
  const t = useTranslations("search");
  const { state, reload, refill } = useSection(async (): Promise<Found | "tooFast"> => {
    try {
      return foundOf(q, await searchAll({ q, domain, limit: PER_GROUP }));
    } catch (e) {
      if (isTooManyRequests(e)) return "tooFast";
      throw e;
    }
  });
  const found = state.status === "loaded" && state.data !== "tooFast" ? state.data : null;
  // 有没搜成的类时不报总数 (说不准)
  const total = found && !found.missing?.length ? found.groups.reduce((n, g) => n + g.total, 0) : null;
  useEffect(() => onTotal(total), [total, onTotal]);
  useEffect(() => {
    if (found) onFound(found.groups.length > 0 || found.actresses?.length ? found : null);
  }, [found, onFound]);
  if (state.status === "loading")
    return (
      <ShelfRow first title={" "} noArrows>
        <ResultSkeleton mediaType="anime" />
      </ShelfRow>
    );
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  if (!found)
    return (
      <>
        <SearchTooFast onRetry={reload} keptQ={latest?.q} />
        {latest && <FoundGroups found={latest} />}
      </>
    );
  if (found.groups.length === 0 && !found.actresses?.length) return <SectionEmpty title={t(domain === "private" ? "emptyPrivate" : "empty", { q })} />;
  // 只重搜没搜成的那几类, 已经列出来的不动
  const retryMissing = async () => {
    const next = await refill(async () => mergeFound(found, foundOf(q, await searchAll({ q, domain, types: typesToRetry(found.missing ?? []), limit: PER_GROUP }))));
    return next === "tooFast" ? null : next;
  };
  return (
    <>
      <MissingNote parts={found.missing} onRetry={retryMissing} className={s.missing} />
      <FoundGroups found={found} />
    </>
  );
}

function FoundGroups({ found: { q, groups, actresses } }: { found: Found }) {
  const t = useTranslations("search");
  return (
    <>
      {actresses?.length ? (
        <ShelfRow first title={t("actresses")} sub={String(actresses.length)} noArrows>
          <ActressHits items={actresses} className={s.hits} headClass={s.hitsHead} />
        </ShelfRow>
      ) : null}
      {groups.map((g, i) => (
        <GroupSection key={g.mediaType} q={q} group={g} first={i === 0 && !actresses?.length} />
      ))}
    </>
  );
}

function GroupSection({ q, group, first }: { q: string; group: SearchGroup; first: boolean }) {
  const t = useTranslations("search");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  return (
    <ShelfRow
      first={first}
      title={typeLabel(group.mediaType)}
      sub={String(group.total)}
      more={group.nextCursor ? { label: t("allN", { n: group.total }), href: `${pathname}?q=${encodeURIComponent(q)}&type=${group.mediaType}` } : undefined}
      noArrows
    >
      <ResultCards cards={group.items} mediaType={group.mediaType} />
    </ShelfRow>
  );
}

/** 只看一类: 后端单类型分页, 滚到底自动加载 */
function TypeResults({ q, domain, type, onTotal }: { q: string; domain: ContentDomain; type: MediaType; onTotal: (n: number | null) => void }) {
  const t = useTranslations("search");
  const totalRef = useRef<number | null>(null);
  const [tooFast, setTooFast] = useState(false);
  const { items, status, fetchNext } = useInfiniteCards(async (cursor?: string) => {
    const result = await searchAll({ q, domain, types: type, limit: PER_PAGE, cursor }).catch((e) => {
      setTooFast(isTooManyRequests(e));
      throw e;
    });
    const g = result?.groups?.[0];
    if (totalRef.current === null) onTotal((totalRef.current = g?.total ?? 0));
    return { items: g?.items ?? [], nextCursor: g?.nextCursor };
  });
  useEffect(() => () => onTotal(null), [onTotal]);
  const sentinel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "800px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);

  // 失败后列表停在原处, 点重试才接着取 (上面的滚动监听只在 idle 时开)
  const failure = tooFast ? <SearchTooFast onRetry={fetchNext} /> : <SectionFailure onRetry={fetchNext} />;
  let body;
  if (status === "loading" && items.length === 0) body = type === "song" ? null : <ResultSkeleton mediaType={type} />;
  else if (status === "failed" && items.length === 0) body = failure;
  else if (status === "done" && items.length === 0) body = <SectionEmpty title={t("empty", { q })} />;
  else body = type === "song" ? <SongRows songs={items} /> : <ResultCards cards={items} mediaType={type} />;
  return (
    <div className={s.typeBody}>
      {body}
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "failed" && items.length > 0 && failure}
      {status === "loading" && items.length > 0 && <p className={s.note}>{t("searching")}</p>}
    </div>
  );
}
