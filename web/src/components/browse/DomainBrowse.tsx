"use client";

/**
 * 单类浏览页 —— 视频 (/video?type=) 与私密 (/private?type=) 共用。
 *
 * 宽屏 (≥900): 左侧类型栏 + 右侧内容              窄屏: 顶部页签选类型, 其余同右侧
 *   ┌────────────┬──────────────────────────
 *   │ 类型        │ 最新入库              全部作品 ›     ← 第一条: 这一类最新
 *   │ ▌动漫   95  │ [  ][  ][  ][  ][  ] →
 *   │  剧集    4  │ 奇幻 12                  全部 ›     ← 之后每个标签一条货架 (作品数从多到少)
 *   │  电影   30  │ [  ][  ][  ][  ][  ] →
 *   └────────────┴──────────────────────────
 *
 * 右侧四种状态 (都在网址里, 可分享、后退回到上一个):
 *   ?type=x              → 货架 (上图)
 *   ?type=x&tag=12       → 该标签的完整网格
 *   ?type=av&actress=名  → 额外维度 (目前只有 av 的主演) 某个取值的完整网格
 *   ?type=x&all=1        → 这一类全部作品的完整网格 (最新入库)
 *   ?type=x&all=1&sort=released → 同上, 按发布日 (最新发布; 只在配了 released 的类型上有效)
 *
 * # ⭐ 为什么是这样 (2026-09-30 用户裁定)
 * ① 类型与标签原先是同一种胶囊上下两排, 用户反馈「几乎和 tag 标签一样了」—— 类型移到左侧栏。
 * ② 标签没有放进侧栏也没有做成一排胶囊, 而是参考 iOS 片库 (TagShelf): 每个标签一条货架。
 *    胶囊只告诉你"有这个标签", 货架直接让你看到这个标签下是什么片。
 * ⭐ 第一条是"最新入库" —— ⚠️ 没有它的话, 身上没有任何标签的作品在这一页上【找不到入口】。
 * ⭐ 货架懒加载: 进入视野 (提前一屏) 才取那一条的封面; 段头的名字与数量来自标签清单那一次请求, 不用等。
 * ⭐ 额外维度 (av 的主演, 2026-09-30 用户裁定) 放在「最新入库」上方: 胶囊自动换行, 默认两行, 可展开。
 *   它与标签【互斥】—— by-facet 一次只接一个维度; 以单人最多几十部的量, 组合筛选收益很小。
 * ⭐ 音声的 音声/喊麦 子筛选放在货架上方: 它决定下面出哪些标签 (后端只统计那一档作品身上的标签)。
 * ⭐ 「全部作品」网格顶部的「最新入库 / 最新发布」切换 (用户 2026-11-09 裁定 D6): 默认仍是最新入库,
 *   选择写在网址里。只在配了 released 的类型上出现 —— 组件里不判断类型。
 * ⚠️ 网址里没有合法的 type (手改的 / 过时的) → 回领域首页, ⛔ 不猜一个默认类型。
 */
import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { ChevronLeft } from "lucide-react";
import { getLibraryOverview } from "@/api/v2/generated/browse/browse";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import {
  MediaCardTile,
  ScopeChip,
  SectionEmpty,
  SectionFailure,
  SectionSkeleton,
  Shelf,
  gridColumns,
  useMediaTypeLabel,
  useSection,
  type LoadPage,
} from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { PosterGrid } from "@/components/video/PosterGrid";
import { cardStat, cardSubtitleParts, releasedDivider, releasedSubtitleParts } from "@/components/video/cardSubtitle";
import { InfiniteRows, RowList } from "./VoiceRows";
import { sourceOf, type BrowseOpts, type Domain, type TypeSource } from "./domain";

const PAGE_SIZE = 40;
/** 契约允许的上限 —— 货架是懒加载的, 50 条也只取看到的那几条 */
const TAG_LIMIT = 50;
/** 每条货架取几张 (与 iOS 一致); 其余走"全部 ›" */
const SHELF_SIZE = 12;
const POSTER_WIDTH = 140;

type Go = (type: MediaType, next?: BrowseOpts) => void;

export function DomainBrowse({ domain }: { domain: Domain }) {
  const params = useSearchParams();
  const router = useRouter();
  const src = sourceOf(domain, params.get("type"));
  // 子筛选只认这一类配置里有的值; 其余 (手改的) 当作"全部"
  const sub = src?.subFilters?.find((f) => f.value === params.get("sub"))?.value ?? null;
  const tag = parseTag(params.get("tag"));
  const facetValue = tag === null && src?.facet ? params.get(src.facet.key) || null : null;
  const all = tag === null && facetValue === null && params.get("all") === "1";
  // 只认这一类配了 released 时的 sort=released; 其余 (手改的 / 别的类型带过来的) 当作最新入库
  const released = all && !!src?.released && params.get("sort") === "released";

  useEffect(() => {
    if (!src) router.replace(domain.homeHref);
  }, [src, router, domain.homeHref]);

  const go: Go = useCallback(
    // ⭐ push 而不是 replace: 每次切换是一个历史条目, 后退能回到上一个
    (type, next) => router.push(domain.browseHref(type, next), { scroll: false }),
    [router, domain],
  );

  // 各类型的作品数 (侧栏里显示); 取不到就不显示数字, 不影响浏览
  const counts = useSection(async () => {
    const overview = await getLibraryOverview();
    return new Map((overview?.sections ?? []).map((s) => [s.mediaType, s.count]));
  });

  if (!src) return null;
  return (
    <div className="mx-auto flex w-full max-w-[1600px] gap-8 px-4 py-5 min-[900px]:px-8">
      <aside className="sticky top-14 hidden max-h-[calc(100dvh-3.5rem)] w-48 shrink-0 self-start overflow-y-auto py-2 min-[900px]:block">
        <TypeSidebar
          domain={domain}
          current={src.mediaType}
          go={go}
          counts={counts.state.status === "loaded" ? counts.state.data : undefined}
        />
      </aside>
      <div className="flex min-w-0 flex-1 flex-col gap-5">
        <TypeTabs domain={domain} current={src.mediaType} go={go} />
        {/* ⭐ key: 换类型 / 子筛选时整块重建 —— 标签清单跟着重取, 旧类型的货架不会闪一下 */}
        <BrowseContent
          key={`${src.mediaType}-${sub ?? ""}`}
          src={src}
          sub={sub}
          tag={tag}
          facetValue={facetValue}
          all={all}
          released={released}
          go={go}
        />
      </div>
    </div>
  );
}

/* ───────────────────────── 类型: 宽屏侧栏 / 窄屏页签 ───────────────────────── */

function TypeSidebar({
  domain,
  current,
  go,
  counts,
}: {
  domain: Domain;
  current: MediaType;
  go: Go;
  counts?: Map<MediaType, number>;
}) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  return (
    <nav aria-label={t("typeHeading")} className="flex flex-col gap-0.5">
      <h2 className="eyebrow mb-1.5 px-3">{t("typeHeading")}</h2>
      {domain.types.map((s) => {
        const selected = s.mediaType === current;
        const count = counts?.get(s.mediaType);
        return (
          <button
            key={s.mediaType}
            type="button"
            onClick={() => go(s.mediaType)}
            aria-current={selected ? "page" : undefined}
            className={cn(
              // ⭐ 选中项左边一道琥珀竖线 —— 与右侧内容区的卡片、胶囊都不是同一种形状
              "flex items-baseline gap-2 rounded-panel border-l-2 px-3 py-2 text-left text-row-title transition-colors",
              selected ? "border-accent bg-sunken font-semibold text-ink" : "border-transparent text-muted hover:bg-sunken hover:text-ink",
            )}
          >
            <span className="min-w-0 flex-1 truncate">{typeLabel(s.mediaType)}</span>
            {count !== undefined && <span className="font-mono text-numeric text-faint">{count}</span>}
          </button>
        );
      })}
    </nav>
  );
}

function TypeTabs({ domain, current, go }: { domain: Domain; current: MediaType; go: Go }) {
  const typeLabel = useMediaTypeLabel();
  if (domain.types.length < 2) return null;
  return (
    <div className="shelf-scroll -mx-4 flex gap-1 overflow-x-auto border-b-[0.5px] border-line px-4 min-[900px]:hidden">
      {domain.types.map((s) => {
        const selected = s.mediaType === current;
        return (
          <button
            key={s.mediaType}
            type="button"
            onClick={() => go(s.mediaType)}
            aria-current={selected ? "page" : undefined}
            className={cn(
              "shrink-0 border-b-2 px-3 py-2 text-row-title",
              selected ? "border-accent font-semibold text-ink" : "border-transparent text-muted",
            )}
          >
            {typeLabel(s.mediaType)}
          </button>
        );
      })}
    </div>
  );
}

/* ───────────────────────── 右侧内容 ───────────────────────── */

function BrowseContent({
  src,
  sub,
  tag,
  facetValue,
  all,
  released,
  go,
}: {
  src: TypeSource;
  sub: string | null;
  tag: number | null;
  facetValue: string | null;
  all: boolean;
  /** 「全部作品」按最新发布 (已确认这一类配了 released) */
  released: boolean;
  go: Go;
}) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const { state, reload } = useSection(() => src.tags({ limit: TAG_LIMIT, sub: sub ?? undefined }));
  const tags = state.status === "loaded" ? state.data.filter((tc) => tc.name) : null;
  const back = () => go(src.mediaType, { sub });

  // 完整网格: 某个标签 / 某个维度取值 (主演) / 全部作品
  if (tag !== null || facetValue !== null || all) {
    const current = tag !== null ? tags?.find((tc) => tc.id === tag) : undefined;
    // ⚠️ 标签不在前 50 个里 (比如分享来的冷门标签) 时拿不到名字, 退回写"标签" —— 筛选本身不受影响
    const title = all ? t("allWorks") : (facetValue ?? current?.name ?? t("tagHeading"));
    return (
      <>
        <header className="flex flex-col gap-1">
          <button type="button" onClick={back} className="flex w-fit items-center gap-0.5 text-caption text-muted hover:text-ink">
            <ChevronLeft className="size-3.5" />
            {typeLabel(src.mediaType)}
          </button>
          <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
            <div className="flex items-baseline gap-2">
              <h1 className="font-serif text-page font-black text-ink">{title}</h1>
              {current && <span className="font-mono text-numeric text-faint">{current.count}</span>}
            </div>
            {all && src.released && (
              <div role="group" aria-label={t("sort.label")} className="flex gap-2">
                <ScopeChip selected={!released} onClick={() => go(src.mediaType, { sub, all: true })}>
                  {t("sort.added")}
                </ScopeChip>
                <ScopeChip selected={released} onClick={() => go(src.mediaType, { sub, all: true, sort: "released" })}>
                  {t("sort.released")}
                </ScopeChip>
              </div>
            )}
          </div>
        </header>
        {/* ⭐ key 随条件变: 条件一变整张网格重建, 游标与已加载的卡片一并清空 */}
        {src.homeAs === "rows" ? (
          <InfiniteRows key={`${tag ?? ""}-${facetValue ?? ""}`} loadPage={loaderFor(src, sub, tag, facetValue, false)} />
        ) : (
          <PosterGrid
            key={`${tag ?? ""}-${facetValue ?? ""}-${released ? "released" : ""}`}
            skeletonType={src.mediaType}
            loadPage={loaderFor(src, sub, tag, facetValue, released)}
            columns={gridColumns(src.mediaType)}
            subtitleFor={released ? (c) => releasedSubtitleParts(c, t) : undefined}
            dividerBefore={released ? (prev, c) => releasedDivider(prev, c, t) : undefined}
          />
        )}
      </>
    );
  }

  return (
    <>
      {src.subFilters?.length ? (
        <div className="shelf-scroll flex gap-2 overflow-x-auto">
          <ScopeChip selected={sub === null} onClick={() => go(src.mediaType)}>
            {t("sub.all")}
          </ScopeChip>
          {src.subFilters.map((f) => (
            <ScopeChip key={f.value} selected={sub === f.value} onClick={() => go(src.mediaType, { sub: f.value })}>
              {t(`sub.${f.labelKey}`)}
            </ScopeChip>
          ))}
        </div>
      ) : null}

      {src.facet && (
        <FacetPanel
          label={t(`facet.${src.facet.key}`)}
          options={src.facet.options}
          onPick={(value) => go(src.mediaType, { sub, facet: { key: src.facet!.key, value } })}
        />
      )}

      <ShelfSection
        title={t("latest")}
        more={t("allWorks")}
        onMore={() => go(src.mediaType, { sub, all: true })}
        // ⭐ 「按发布日 ›」直达最新发布网格 (用户 2026-11-09 裁定 b): 只有切换藏在「全部作品」里时, 用户找不到入口。
        //   只在配了 released 的类型出现 —— 组件里不判断类型。
        secondary={src.released ? { label: t("byRelease"), onClick: () => go(src.mediaType, { sub, all: true, sort: "released" }) } : undefined}
        mediaType={src.mediaType}
        rows={src.homeAs === "rows"}
        load={async () => (await src.latest({ limit: SHELF_SIZE, sub: sub ?? undefined }))?.items ?? []}
      />

      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {tags === null && state.status === "loading" && <SectionSkeleton mediaType={src.mediaType} />}
      {tags?.map((tc) => (
        <ShelfSection
          key={tc.id}
          title={tc.name}
          count={tc.count}
          // ⭐ 只有超出一条货架的张数时才给"全部 ›" —— 否则是个点了没变化的入口
          more={tc.count > SHELF_SIZE ? t("more") : undefined}
          onMore={() => go(src.mediaType, { sub, tag: tc.id })}
          mediaType={src.mediaType}
          rows={src.homeAs === "rows"}
          load={async () => (await src.byTag({ tagId: tc.id, limit: SHELF_SIZE }))?.items ?? []}
        />
      ))}
    </>
  );
}

/**
 * 额外维度的按钮块 (主演): 胶囊自动换行, 默认只露两行, 超出时给「展开」。
 * ⚠️ "超不超出"是量出来的 (scrollHeight > 可见高度), ⛔ 不按个数猜 —— 名字长短不一, 同样 12 个人有时一行有时两行。
 * ⭐ 取不到或为空时整块不渲染: 它是筛选入口不是内容, 失败了不该在页面顶上占一块报错。
 */
function FacetPanel({
  label,
  options,
  onPick,
}: {
  label: string;
  options: () => Promise<{ value: string; count: number }[]>;
  onPick: (value: string) => void;
}) {
  const t = useTranslations("browse");
  const { state } = useSection(options);
  const box = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [overflows, setOverflows] = useState(false);
  const items = state.status === "loaded" ? state.data : [];

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const measure = () => setOverflows(el.scrollHeight > el.clientHeight + 1);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [items.length]);

  if (state.status !== "loaded" || items.length === 0) return null;
  return (
    <section className="flex flex-col gap-2">
      <h2 className="eyebrow">{label}</h2>
      <div
        ref={box}
        // 两行胶囊的高度: 胶囊约 28px + 行距 8px
        className={cn("flex flex-wrap gap-2", !open && "max-h-[64px] overflow-hidden")}
      >
        {items.map((o) => (
          <ScopeChip key={o.value} selected={false} onClick={() => onPick(o.value)} count={o.count}>
            {o.value}
          </ScopeChip>
        ))}
      </div>
      {(overflows || open) && (
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          className="w-fit text-more text-accent-text hover:underline"
        >
          {open ? t("collapse") : t("expand", { n: items.length })}
        </button>
      )}
    </section>
  );
}

/** 一条货架: 段头 (名字 + 数量 + 全部 ›) + 横排封面。⭐ 进入视野才取封面。 */
function ShelfSection({
  title,
  count,
  more,
  onMore,
  secondary,
  mediaType,
  rows = false,
  load,
}: {
  title: ReactNode;
  count?: number;
  more?: string;
  onMore: () => void;
  /** 段头右侧、「全部 ›」前面的第二个入口 (目前只有「按发布日 ›」) */
  secondary?: { label: string; onClick: () => void };
  mediaType: MediaType;
  /** 行列表 (音声: 没有封面) */
  rows?: boolean;
  load: () => Promise<MediaCard[]>;
}) {
  const box = useRef<HTMLElement>(null);
  const visible = useInView(box);
  return (
    <section ref={box} className="flex flex-col gap-3">
      <header className="flex items-baseline gap-2">
        <h2 className="font-serif text-section font-extrabold text-ink">{title}</h2>
        {count !== undefined && <span className="font-mono text-numeric text-faint">{count}</span>}
        <span className="flex-1" />
        {secondary && (
          <button type="button" onClick={secondary.onClick} className="text-more text-accent-text hover:underline">
            {secondary.label}
          </button>
        )}
        {more && (
          <button type="button" onClick={onMore} className="text-more text-accent-text hover:underline">
            {more}
          </button>
        )}
      </header>
      {!visible ? <SectionSkeleton mediaType={mediaType} /> : rows ? <ShelfRows load={load} /> : <ShelfCards mediaType={mediaType} load={load} />}
    </section>
  );
}

function ShelfRows({ load }: { load: () => Promise<MediaCard[]> }) {
  const t = useTranslations("browse");
  const { state, reload } = useSection(load);
  if (state.status === "loading") return <RowList items={null} />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  if (state.data.length === 0) return <SectionEmpty>{t("grid.empty")}</SectionEmpty>;
  return <RowList items={state.data.slice(0, 6)} />;
}

function ShelfCards({ mediaType, load }: { mediaType: MediaType; load: () => Promise<MediaCard[]> }) {
  const t = useTranslations("browse");
  const { state, reload } = useSection(load);
  if (state.status === "loading") return <SectionSkeleton mediaType={mediaType} />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  if (state.data.length === 0) return <SectionEmpty>{t("grid.empty")}</SectionEmpty>;
  return (
    <Shelf
      items={state.data}
      mediaType={mediaType}
      posterWidth={POSTER_WIDTH}
      itemKey={(c) => `${c.mediaType}-${c.mediaId}`}
      renderItem={(c) => (
        <Link href={workHref(c.mediaType, c.mediaId)} className="group block">
          <MediaCardTile card={c} subtitle={cardSubtitleParts(c, t)} stat={cardStat(c, t)} />
        </Link>
      )}
    />
  );
}

/** 进入视野 (提前一屏) 后变 true 且不再变回 —— 滚走再回来不重取 */
function useInView(ref: React.RefObject<HTMLElement | null>): boolean {
  const [seen, setSeen] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el || seen) return;
    const io = new IntersectionObserver((entries) => entries[0]?.isIntersecting && setSeen(true), {
      rootMargin: "600px 0px",
    });
    io.observe(el);
    return () => io.disconnect();
  }, [ref, seen]);
  return seen;
}

function loaderFor(src: TypeSource, sub: string | null, tag: number | null, facetValue: string | null, released: boolean): LoadPage {
  if (tag !== null) return (cursor) => src.byTag({ tagId: tag, limit: PAGE_SIZE, cursor });
  if (released && src.released) {
    const list = src.released;
    return (cursor) => list({ limit: PAGE_SIZE, cursor });
  }
  if (facetValue !== null && src.facet) {
    const facet = src.facet;
    return (cursor) => facet.byValue({ value: facetValue, limit: PAGE_SIZE, cursor });
  }
  return (cursor) => src.latest({ limit: PAGE_SIZE, cursor, sub: sub ?? undefined });
}

function parseTag(raw: string | null): number | null {
  const n = Number(raw);
  return raw && Number.isInteger(n) && n > 0 ? n : null;
}

