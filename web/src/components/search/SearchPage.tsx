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
import { Suspense, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Search } from "lucide-react";
import { useTranslations } from "next-intl";
import { searchAll } from "@/api/v2/generated/search/search";
import type { MediaCard, MediaType, ContentDomain, SearchGroup } from "@/api/v2/generated/model";
import { BlockSkeleton, SectionEmpty, SectionFailure, ShelfRow, gridColumns, useInfiniteCards, useMediaTypeLabel, useSection } from "@/components/desk";
import { PageHeader, Wrap } from "@/components/shell/PageHeader";
import { SongRows } from "@/components/music/SongRows";
import { PosterGrid } from "@/components/video/PosterGrid";
import { CardGrid } from "@/components/browse/CardGrid";
import s from "./Search.module.css";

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
    <Wrap>
      <PageHeader
        back={q && type ? { href: `${pathname}?q=${encodeURIComponent(q)}`, label: t("allTypes") } : undefined}
        eyebrow={q && type ? typeLabel(type) : undefined}
        title={title}
        sub={q && total !== null ? t("count", { n: total }) : undefined}
      />
      <label className={s.box}>
        <Search aria-hidden />
        <input
          ref={input}
          type="search"
          value={draft}
          maxLength={MAX_Q}
          onChange={(e) => setDraft(e.target.value)}
          placeholder={t(domain === "private" ? "placeholderPrivate" : "placeholder")}
          aria-label={title}
        />
      </label>
      {!q ? (
        <SectionEmpty>{t(domain === "private" ? "hintPrivate" : "hint")}</SectionEmpty>
      ) : type ? (
        <TypeResults key={`${q}-${type}`} q={q} domain={domain} type={type} onTotal={setTotal} />
      ) : (
        <Results key={q} q={q} domain={domain} onTotal={setTotal} />
      )}
    </Wrap>
  );
}

/** 分组总览: 每组前 PER_GROUP 条 + 该组命中总数 */
function Results({ q, domain, onTotal }: { q: string; domain: ContentDomain; onTotal: (n: number | null) => void }) {
  const t = useTranslations("search");
  const { state, reload } = useSection(async () => (await searchAll({ q, domain, limit: PER_GROUP }))?.groups ?? []);
  const total = state.status === "loaded" ? state.data.reduce((n, g) => n + g.total, 0) : null;
  useEffect(() => onTotal(total), [total, onTotal]);
  if (state.status === "loading") return <BlockSkeleton height={300} />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  const groups = state.data.filter((g) => g.items.length > 0);
  if (groups.length === 0) return <SectionEmpty title={t("empty", { q })} />;
  return (
    <>
      {groups.map((g) => (
        <GroupSection key={g.mediaType} q={q} group={g} />
      ))}
    </>
  );
}

function GroupSection({ q, group }: { q: string; group: SearchGroup }) {
  const t = useTranslations("search");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  return (
    <ShelfRow
      title={typeLabel(group.mediaType)}
      sub={String(group.total)}
      more={group.nextCursor ? { label: t("allN", { n: group.total }), href: `${pathname}?q=${encodeURIComponent(q)}&type=${group.mediaType}` } : undefined}
      noArrows
    >
      {group.mediaType === "song" ? <SongRows songs={group.items} /> : <CardGrid cards={group.items} mediaType={group.mediaType} />}
    </ShelfRow>
  );
}

/** 只看一类: 后端单类型分页, 滚到底自动加载 */
function TypeResults({ q, domain, type, onTotal }: { q: string; domain: ContentDomain; type: MediaType; onTotal: (n: number | null) => void }) {
  const totalRef = useRef<number | null>(null);
  const loadPage = async (cursor?: string) => {
    const g = (await searchAll({ q, domain, types: type, limit: PER_PAGE, cursor }))?.groups?.[0];
    if (totalRef.current === null) onTotal((totalRef.current = g?.total ?? 0));
    return { items: g?.items ?? [], nextCursor: g?.nextCursor };
  };
  useEffect(() => () => onTotal(null), [onTotal]);
  return type === "song" ? <SongResults loadPage={loadPage} /> : <PosterGrid loadPage={loadPage} skeletonType={type} columns={gridColumns(type)} />;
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
      <SongRows songs={items} />
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "failed" && items.length > 0 && <SectionFailure onRetry={fetchNext} />}
    </>
  );
}
