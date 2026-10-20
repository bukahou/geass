"use client";

/**
 * 搜索 —— 公开 (/search) 与私密 (/private/search) 两页, 同一个组件 (用户 2026-10-11 裁定: 检索分开)。
 *
 *   「许嵩」 72 个结果                         ← 总数 = 各组命中总数之和 (不是本页条数)
 *   专辑 50                          全部 ›    ← 每组前 12 条; 有更多时「全部 ›」
 *   [  ][  ][  ][  ][  ][  ]
 *   ?type=album  →  只看这一类, 滚到底自动加载 (后端每组分页)
 *
 * ⭐ 哪些类型属于哪个领域【全由后端决定】: 前端只传 domain (public / private), ⛔ 不列类型清单。
 *   私密页挂在 /private 下, 自动套上私密区的权限判断与隐私遮罩 —— 公开页上永远不出现私密结果。
 * ⭐ 权限、分组、组序都是后端给的; 前端不判断权限、不排序、不合并。
 * ⭐ 音声后端额外搜简介 (它没封面、标题短, 简介是唯一可靠的检索面) —— 前端无需知道这件事。
 * ⭐ 关键词与类型都在网址里: 可分享、可收藏、后退回到上一次搜索。
 * ⚠️ 输入停 300ms 才搜 (防抖); 迟到的旧响应由 useSection 兜住, 不覆盖新状态。
 * ⚠️ 契约: q 长度 1–100, 超出的截断而不是让后端 400。
 */
import Link from "next/link";
import { Suspense, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Search } from "lucide-react";
import { useTranslations } from "next-intl";
import { searchAll } from "@/api/v2/generated/search/search";
import type { MediaCard, MediaType, ContentDomain, SearchGroup } from "@/api/v2/generated/model";
import { MediaCardTile, SectionEmpty, SectionFailure, coverAspect, useInfiniteCards, useMediaTypeLabel, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { PageHeader } from "@/components/shell/PageHeader";
import { workHref } from "@/components/shell/routes";
import { SongRows } from "@/components/music/SongRows";
import { PosterGrid } from "@/components/video/PosterGrid";
import { cardStat, cardSubtitleParts } from "@/components/video/cardSubtitle";

const MAX_Q = 100;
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
  const typeLabel = useMediaTypeLabel();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const q = (params.get("q") ?? "").trim().slice(0, MAX_Q);
  const type = (params.get("type") || null) as MediaType | null;
  const [draft, setDraft] = useState(q);
  const [total, setTotal] = useState<number | null>(null);
  const input = useRef<HTMLInputElement>(null);
  // 本页自己上一次写进网址的词 —— 用来分辨网址的变化是"自己写的"还是"外部改的"
  const pushed = useRef(q);

  useEffect(() => input.current?.focus(), []);

  // ⭐ 网址里的词被【外部】改了 (顶栏搜索 / 按 "/" / 后退前进) → 输入框跟上。
  //   ⚠️ 2026-10-20 之前输入框只在挂载时取一次 q: 在本页用顶栏搜新词, 页面不重挂,
  //   输入框还是旧词, 下面的防抖 0.3 秒后把旧词写回网址 —— 结果跳回旧词。
  //   ⛔ 自己防抖写进去的不同步: 那时用户可能还在继续打字, 同步会吞掉刚敲的字。
  useEffect(() => {
    if (q === pushed.current) return;
    pushed.current = q;
    setDraft(q);
  }, [q]);

  // 防抖: 停止输入 300ms 后写进网址 (replace: 打字过程不该堆历史条目); 换关键词回到分组总览
  useEffect(() => {
    const next = draft.trim().slice(0, MAX_Q);
    if (next === q) return;
    const timer = setTimeout(() => {
      pushed.current = next;
      router.replace(next ? `${pathname}?q=${encodeURIComponent(next)}` : pathname, { scroll: false });
    }, 300);
    return () => clearTimeout(timer);
  }, [draft, q, router, pathname]);

  const title = q ? `「${q}」` : t(domain === "private" ? "titlePrivate" : "title");
  return (
    <>
      <PageHeader
        eyebrow={q && type ? typeLabel(type) : domain === "private" ? t("titlePrivate") : undefined}
        title={title}
        sub={q && total !== null ? t("count", { n: total }) : undefined}
      />
      <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-8 px-4 py-6 min-[900px]:px-8">
        <label className="flex items-center gap-3 rounded-full border-[0.5px] border-line bg-raised px-4 py-2.5 focus-within:border-ink">
          <Search className="size-5 shrink-0 text-muted" />
          <input
            ref={input}
            type="search"
            value={draft}
            maxLength={MAX_Q}
            onChange={(e) => setDraft(e.target.value)}
            placeholder={t(domain === "private" ? "placeholderPrivate" : "placeholder")}
            aria-label={title}
            className="min-w-0 flex-1 bg-transparent text-row-title text-ink outline-none placeholder:text-faint"
          />
        </label>
        {!q ? (
          <p className="py-10 text-center text-caption text-muted">{t(domain === "private" ? "hintPrivate" : "hint")}</p>
        ) : type ? (
          <TypeResults key={`${q}-${type}`} q={q} domain={domain} type={type} onTotal={setTotal} />
        ) : (
          <Results key={q} q={q} domain={domain} onTotal={setTotal} />
        )}
      </div>
    </>
  );
}

/** 分组总览: 每组前 PER_GROUP 条 + 该组命中总数 */
function Results({ q, domain, onTotal }: { q: string; domain: ContentDomain; onTotal: (n: number | null) => void }) {
  const t = useTranslations("search");
  const { state, reload } = useSection(async () => (await searchAll({ q, domain, limit: PER_GROUP }))?.groups ?? []);
  const total = state.status === "loaded" ? state.data.reduce((n, g) => n + g.total, 0) : null;
  useEffect(() => onTotal(total), [total, onTotal]);
  if (state.status === "loading") return <div className="skeleton h-40 rounded-card" aria-busy="true" />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  const groups = state.data.filter((g) => g.items.length > 0);
  if (groups.length === 0) return <SectionEmpty>{t("empty", { q })}</SectionEmpty>;
  return (
    <div className="flex flex-col gap-10">
      {groups.map((g) => (
        <GroupSection key={g.mediaType} q={q} group={g} />
      ))}
    </div>
  );
}

function GroupSection({ q, group }: { q: string; group: SearchGroup }) {
  const t = useTranslations("search");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  return (
    <section className="flex flex-col gap-4">
      <header className="flex items-baseline gap-2">
        <h2 className="font-serif text-section font-extrabold text-ink">{typeLabel(group.mediaType)}</h2>
        <span className="font-mono text-numeric text-faint">{group.total}</span>
        <span className="flex-1" />
        {group.nextCursor && (
          <Link href={`${pathname}?q=${encodeURIComponent(q)}&type=${group.mediaType}`} className="text-more text-accent-text hover:underline">
            {t("all")}
          </Link>
        )}
      </header>
      {group.mediaType === "song" ? (
        <div className="rounded-card border-[0.5px] border-line bg-raised p-3">
          <SongRows songs={group.items} />
        </div>
      ) : (
        <CardGrid items={group.items} />
      )}
    </section>
  );
}

/** 只看一类: 后端单类型分页, 滚到底自动加载 */
function TypeResults({ q, domain, type, onTotal }: { q: string; domain: ContentDomain; type: MediaType; onTotal: (n: number | null) => void }) {
  const t = useTranslations("search");
  const pathname = usePathname();
  const totalRef = useRef<number | null>(null);
  const loadPage = async (cursor?: string) => {
    const g = (await searchAll({ q, domain, types: type, limit: PER_PAGE, cursor }))?.groups?.[0];
    if (totalRef.current === null) onTotal((totalRef.current = g?.total ?? 0));
    return { items: g?.items ?? [], nextCursor: g?.nextCursor };
  };
  useEffect(() => () => onTotal(null), [onTotal]);
  return (
    <div className="flex flex-col gap-4">
      <Link href={`${pathname}?q=${encodeURIComponent(q)}`} className="w-fit text-caption text-muted hover:text-accent-text">
        ‹ {t("allTypes")}
      </Link>
      {type === "song" ? <SongResults loadPage={loadPage} /> : <PosterGrid loadPage={loadPage} skeletonType={type} />}
    </div>
  );
}

function SongResults({ loadPage }: { loadPage: (cursor?: string) => Promise<{ items: MediaCard[]; nextCursor?: string }> }) {
  const { items, status, fetchNext } = useInfiniteCards(loadPage);
  const sentinel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "600px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  return (
    <>
      <div className="rounded-card border-[0.5px] border-line bg-raised p-3">
        <SongRows songs={items} />
      </div>
      <div ref={sentinel} aria-hidden className="h-px" />
      {status === "failed" && items.length > 0 && <SectionFailure onRetry={fetchNext} />}
    </>
  );
}

/** 一组内类型相同 ⇒ 封面朝向相同: 横版封面 (AV / 3D / 短剧 …) 给宽格子, 竖版 / 方形给窄格子 (按设计稿) */
function CardGrid({ items }: { items: MediaCard[] }) {
  const tb = useTranslations("browse");
  const wide = items[0] ? coverAspect(items[0].mediaType) > 1 : false;
  return (
    <ul
      className={cn(
        "grid gap-x-4 gap-y-6",
        wide ? "grid-cols-[repeat(auto-fill,minmax(100px,1fr))] min-[900px]:grid-cols-[repeat(auto-fill,minmax(230px,1fr))]" : "grid-cols-[repeat(auto-fill,minmax(100px,1fr))] min-[900px]:grid-cols-[repeat(auto-fill,minmax(150px,1fr))]",
      )}
    >
      {items.map((c) => (
        <li key={`${c.mediaType}-${c.mediaId}`}>
          <Link href={workHref(c.mediaType, c.mediaId)} className="group block">
            <MediaCardTile card={c} subtitle={cardSubtitleParts(c, tb)} stat={cardStat(c, tb)} />
          </Link>
        </li>
      ))}
    </ul>
  );
}
