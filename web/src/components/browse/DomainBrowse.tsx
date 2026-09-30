"use client";

/**
 * 单类完整网格 —— 视频 (/video?type=) 与私密 (/private?type=) 共用。
 *
 * 宽屏 (≥900): 左侧筛选栏 + 右侧网格              窄屏: 顶部页签 + 一排胶囊
 *   ┌────────────┬──────────────────────          动漫   剧集   电影          ← 页签 (选类型)
 *   │ 类型        │ [  ][  ][  ][  ][  ]          ━━━━
 *   │ ▌动漫   95  │ [  ][  ][  ][  ][  ]          [奇幻 12] [战斗 9] …  ›     ← 胶囊 (选标签)
 *   │  剧集    4  │                               [  ][  ][  ][  ]
 *   │ 标签        │
 *   │  奇幻   12  │
 *   └────────────┴──────────────────────
 *
 * # ⭐ 为什么是左侧栏 (2026-09-30 用户裁定方案 A)
 * 类型是"去哪个栏目", 标签是"在栏目里怎么筛" —— 之前两者都是同一种胶囊、上下两排,
 * 用户反馈「几乎和 tag 标签一样了」: 层级读不出来。侧栏把"筛选"整块放在左边, 结果在右边;
 * 标签也竖排进去 —— 横向一排只看得到前几个, 其余要横滑, 很多人根本不会发现。
 * 窄屏放不下侧栏, 退化成页签 + 胶囊 (页签与胶囊形状不同, 层级仍分得开)。
 *
 * ⭐ 标签清单只取一次, 侧栏与窄屏共用 (两者按屏宽只显示一个, 各自取数就是每次重复请求)。
 * ⭐ 标签随子筛选变 (后端只统计那一档作品身上的标签); 某一档没有标签时该段整段不渲染 —— 零特判。
 * ⭐ 筛选状态在网址里 (?type=&sub=&tag=): 可分享、可收藏、后退回到上一个筛选。
 * ⚠️ 网址里没有合法的 type (手改的 / 过时的) → 回领域首页, ⛔ 不猜一个默认类型。
 */
import { useCallback, useEffect } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { getLibraryOverview } from "@/api/v2/generated/browse/browse";
import type { MediaType, TagCount } from "@/api/v2/generated/model";
import { ScopeChip, useMediaTypeLabel, useSection, type LoadPage } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { PosterGrid } from "@/components/video/PosterGrid";
import { sourceOf, type Domain, type TypeSource } from "./domain";

const PAGE_SIZE = 40;
/** 侧栏竖排放得下 —— 取契约允许的上限 */
const TAG_LIMIT = 50;

type Go = (type: MediaType, next: { tag?: number | null; sub?: string | null }) => void;

export function DomainBrowse({ domain }: { domain: Domain }) {
  const params = useSearchParams();
  const router = useRouter();
  const src = sourceOf(domain, params.get("type"));
  // 子筛选只认这一类配置里有的值; 其余 (手改的) 当作"全部"
  const sub = src?.subFilters?.find((f) => f.value === params.get("sub"))?.value ?? null;
  const tag = parseTag(params.get("tag"));

  useEffect(() => {
    if (!src) router.replace(domain.homeHref);
  }, [src, router, domain.homeHref]);

  const go: Go = useCallback(
    // ⭐ push 而不是 replace: 每次筛选是一个历史条目, 后退能回到上一个筛选
    (type, next) => router.push(domain.browseHref(type, next), { scroll: false }),
    [router, domain],
  );

  // 各类型的作品数 (侧栏里显示); 取不到就不显示数字, 不影响筛选
  const counts = useSection(async () => {
    const overview = await getLibraryOverview();
    return new Map((overview?.sections ?? []).map((s) => [s.mediaType, s.count]));
  });

  if (!src) return null;
  return (
    <BrowseBody
      // ⭐ 换类型 / 子筛选时整块重建: 标签清单跟着重取, 旧类型的标签不会闪一下
      key={`${src.mediaType}-${sub ?? ""}`}
      domain={domain}
      src={src}
      sub={sub}
      tag={tag}
      go={go}
      counts={counts.state.status === "loaded" ? counts.state.data : undefined}
    />
  );
}

function BrowseBody({
  domain,
  src,
  sub,
  tag,
  go,
  counts,
}: {
  domain: Domain;
  src: TypeSource;
  sub: string | null;
  tag: number | null;
  go: Go;
  counts?: Map<MediaType, number>;
}) {
  const { state } = useSection(() => src.tags({ limit: TAG_LIMIT, sub: sub ?? undefined }));
  const tags = state.status === "loaded" ? state.data.filter((tc) => tc.name) : [];
  const props = { domain, src, sub, tag, go, counts, tags };

  return (
    <div className="mx-auto flex w-full max-w-[1600px] gap-8 px-4 py-5 min-[900px]:px-8">
      <aside className="sticky top-14 hidden max-h-[calc(100dvh-3.5rem)] w-52 shrink-0 self-start overflow-y-auto py-2 min-[900px]:block">
        <Sidebar {...props} />
      </aside>
      <div className="flex min-w-0 flex-1 flex-col gap-5">
        <div className="sticky top-14 z-10 -mx-4 flex flex-col gap-2 bg-surface/95 px-4 py-2 backdrop-blur min-[900px]:hidden">
          <MobileFilters {...props} />
        </div>
        {/* ⭐ key 随筛选条件变: 条件一变整张网格重建, 游标与已加载的卡片一并清空 */}
        <PosterGrid key={`${src.mediaType}-${sub ?? ""}-${tag ?? ""}`} skeletonType={src.mediaType} loadPage={loaderFor(src, sub, tag)} />
      </div>
    </div>
  );
}

interface FilterProps {
  domain: Domain;
  src: TypeSource;
  sub: string | null;
  tag: number | null;
  go: Go;
  counts?: Map<MediaType, number>;
  tags: TagCount[];
}

/* ───────────────────────── 宽屏: 左侧栏 ───────────────────────── */

function Sidebar({ domain, src, sub, tag, go, counts, tags }: FilterProps) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  return (
    <nav aria-label={t("filters")} className="flex flex-col gap-6">
      {domain.types.length > 1 && (
        <SideGroup title={t("typeHeading")}>
          {domain.types.map((s) => (
            <SideItem
              key={s.mediaType}
              selected={s.mediaType === src.mediaType}
              onClick={() => go(s.mediaType, {})}
              count={counts?.get(s.mediaType)}
            >
              {typeLabel(s.mediaType)}
            </SideItem>
          ))}
        </SideGroup>
      )}
      {src.subFilters?.length ? (
        <SideGroup title={t("subHeading")}>
          <SideItem selected={sub === null} onClick={() => go(src.mediaType, {})}>
            {t("sub.all")}
          </SideItem>
          {src.subFilters.map((f) => (
            <SideItem key={f.value} selected={sub === f.value} onClick={() => go(src.mediaType, { sub: f.value })}>
              {t(`sub.${f.labelKey}`)}
            </SideItem>
          ))}
        </SideGroup>
      ) : null}
      {tags.length > 0 && (
        <SideGroup title={t("tagHeading")}>
          <SideItem selected={tag === null} onClick={() => go(src.mediaType, { sub })}>
            {t("allTags")}
          </SideItem>
          {tags.map((tc) => (
            <SideItem
              key={tc.id}
              selected={tag === tc.id}
              // 选标签时保留当前子筛选; 再点一次已选中的标签 = 取消
              onClick={() => go(src.mediaType, { sub, tag: tag === tc.id ? null : tc.id })}
              count={tc.count}
            >
              {tc.name}
            </SideItem>
          ))}
        </SideGroup>
      )}
    </nav>
  );
}

function SideGroup({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="flex flex-col gap-0.5">
      <h2 className="eyebrow mb-1.5 px-3">{title}</h2>
      {children}
    </section>
  );
}

/** 侧栏里的一项 —— ⭐ 选中项左边一道琥珀竖线 + 墨色字, 与右侧内容区的卡片分得开 */
function SideItem({
  selected,
  onClick,
  count,
  children,
}: {
  selected: boolean;
  onClick: () => void;
  count?: number;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={selected}
      className={cn(
        "flex items-baseline gap-2 rounded-panel border-l-2 px-3 py-1.5 text-left text-row-title transition-colors",
        selected ? "border-accent bg-sunken font-semibold text-ink" : "border-transparent text-muted hover:bg-sunken hover:text-ink",
      )}
    >
      <span className="min-w-0 flex-1 truncate">{children}</span>
      {count !== undefined && <span className="font-mono text-numeric text-faint">{count}</span>}
    </button>
  );
}

/* ───────────────────────── 窄屏: 页签 + 胶囊 ───────────────────────── */

function MobileFilters({ domain, src, sub, tag, go, tags }: FilterProps) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const hasSubs = !!src.subFilters?.length;
  return (
    <>
      {domain.types.length > 1 && (
        // ⭐ 页签 (下划线) 与下面的胶囊形状不同 —— 层级靠形状分开
        <div className="shelf-scroll flex gap-1 overflow-x-auto border-b-[0.5px] border-line">
          {domain.types.map((s) => {
            const selected = s.mediaType === src.mediaType;
            return (
              <button
                key={s.mediaType}
                type="button"
                onClick={() => go(s.mediaType, {})}
                aria-pressed={selected}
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
      )}
      {(hasSubs || tags.length > 0) && (
        <div className="shelf-scroll flex items-center gap-2 overflow-x-auto">
          {hasSubs && (
            <>
              <ScopeChip selected={sub === null && tag === null} onClick={() => go(src.mediaType, {})}>
                {t("sub.all")}
              </ScopeChip>
              {src.subFilters!.map((f) => (
                <ScopeChip key={f.value} selected={sub === f.value && tag === null} onClick={() => go(src.mediaType, { sub: f.value })}>
                  {t(`sub.${f.labelKey}`)}
                </ScopeChip>
              ))}
            </>
          )}
          {tags.length > 0 && (
            <>
              {hasSubs && <span aria-hidden className="mx-1 h-5 w-px shrink-0 bg-line" />}
              {tags.map((tc) => (
                <ScopeChip
                  key={tc.id}
                  selected={tag === tc.id}
                  onClick={() => go(src.mediaType, { sub, tag: tag === tc.id ? null : tc.id })}
                  count={tc.count}
                >
                  {tc.name}
                </ScopeChip>
              ))}
            </>
          )}
        </div>
      )}
    </>
  );
}

function loaderFor(src: TypeSource, sub: string | null, tag: number | null): LoadPage {
  if (tag !== null) return (cursor) => src.byTag({ tagId: tag, limit: PAGE_SIZE, cursor });
  return (cursor) => src.latest({ limit: PAGE_SIZE, cursor, sub: sub ?? undefined });
}

function parseTag(raw: string | null): number | null {
  const n = Number(raw);
  return raw && Number.isInteger(n) && n > 0 ? n : null;
}
