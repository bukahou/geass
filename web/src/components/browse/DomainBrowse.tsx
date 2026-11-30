"use client";

/**
 * 单类浏览页 —— 视频 (/video?type=) 与私密 (/private?type=) 共用, 差别全在领域配置 (domains.ts)。
 *
 *   动漫 104   往下滚就是往回翻时间            [按季度 | 按评分 | 按题材]
 *   (题材 / 主演 / 音声分类的胶囊)
 *   网格 (滚到底自动加载) / 季度时间河 / 音声行列表
 *
 * 网址就是状态 (可分享、后退回到上一个):
 *   ?type=anime                     按季度 (时间河)          &season=2024-autumn  单独一季
 *   ?type=anime&view=rating         按评分  (&completed=1 已完结 / 0 连载中)
 *   ?type=anime&view=tags[&tag=12]  按题材
 *   ?type=movie[&sort=added]        最新上映 (默认, 只在配了 released 的类型上有) / 最新入库
 *   ?type=x&tag=12                  某个题材         ?type=av&actress=名  某位主演
 *   ?type=voice&sub=hanmai          音声的子分类
 * ⭐ 选了题材或主演时, 「最新上映 / 入库」不起作用 (按维度筛的顺序由后端定), 切换就不显示。
 * ⚠️ 网址里没有合法的 type (手改的 / 过时的) → 回领域首页, ⛔ 不猜一个默认类型。
 */
import { useEffect, type ReactNode } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { listAnimeBySeason, queryAnimeV2 } from "@/api/v2/generated/browse/browse";
import type { Season } from "@/api/v2/generated/model";
import { ChipRow, ScopeChip, SectionFailure, Seg, gridColumns, useMediaTypeLabel, useSection, type LoadPage, type SegItem } from "@/components/desk";
import { PageHeader, Wrap } from "@/components/shell/PageHeader";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { PosterGrid } from "@/components/video/PosterGrid";
import { releasedDivider, releasedSubtitleParts } from "@/components/video/cardSubtitle";
import { SEASONS, useSeasonName } from "@/components/video/season";
import { ChipPanel } from "./ChipPanel";
import { SeasonRiver } from "./SeasonRiver";
import { InfiniteRows } from "./VoiceRows";
import { sourceOf, type Domain, type TypeSource } from "./domain";
import s from "./Browse.module.css";

const PAGE_SIZE = 40;
const TAG_LIMIT = 50;

type AnimeView = "season" | "rating" | "tags";

export function DomainBrowse({ domain }: { domain: Domain }) {
  const params = useSearchParams();
  const router = useRouter();
  const src = sourceOf(domain, params.get("type"));
  useEffect(() => {
    if (!src) router.replace(domain.homeHref);
  }, [src, router, domain.homeHref]);
  if (!src) return null;
  // ⭐ key: 换类型时整页重建 —— 筛选状态与已加载的卡片一并清空, 旧类型的东西不会闪一下
  return <TypeBrowse key={src.mediaType} domain={domain} src={src} params={params} />;
}

function TypeBrowse({ domain, src, params }: { domain: Domain; src: TypeSource; params: URLSearchParams }) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const type = src.mediaType;
  const isAnime = type === "anime" && domain.key === "video";
  const sub = src.subFilters?.find((f) => f.value === params.get("sub"))?.value ?? null;
  const tag = parseTag(params.get("tag"));
  const facetValue = tag === null && src.facet ? params.get(src.facet.key) || null : null;
  const view: AnimeView | null = isAnime ? (params.get("view") === "rating" ? "rating" : tag !== null || params.get("view") === "tags" ? "tags" : "season") : null;
  const released = !!src.released && params.get("sort") !== "added";
  const season = isAnime && view === "season" ? parseSeason(params.get("season")) : null;

  /** 改网址里的某几项 (其余保留); push: 每次切换一个历史条目, 后退回到上一个 */
  const href = (patch: Record<string, string | null>) => {
    const q = new URLSearchParams(params);
    for (const [k, v] of Object.entries(patch)) {
      if (v === null) q.delete(k);
      else q.set(k, v);
    }
    return `${domain.key === "video" ? "/video" : "/private"}?${q}`;
  };

  let segItems: SegItem[] | null = null;
  let segValue: string | null = null;
  if (isAnime) {
    segItems = [
      { key: "season", label: t("view.season"), href: href({ view: null, tag: null, season: null, completed: null }) },
      { key: "rating", label: t("view.rating"), href: href({ view: "rating", tag: null, season: null }) },
      { key: "tags", label: t("view.tags"), href: href({ view: "tags", season: null, completed: null }) },
    ];
    segValue = view;
  } else if (src.released && tag === null && facetValue === null) {
    segItems = [
      { key: "released", label: t("sort.released"), href: href({ sort: null }) },
      { key: "added", label: t("sort.added"), href: href({ sort: "added" }) },
    ];
    segValue = released ? "released" : "added";
  }

  const subtitle = isAnime ? t(`viewHint.${view}`) : segValue ? t(`sortHint.${segValue}`) : undefined;

  return (
    <Wrap>
      <PageHeader
        title={typeLabel(type)}
        count={counts?.get(type)}
        sub={subtitle}
        actions={segItems && <Seg items={segItems} value={segValue} label={t("sort.label")} />}
      />
      {src.subFilters?.length ? (
        <div className={s.filters}>
          <Seg
            value={sub ?? "all"}
            label={t("typeHeading")}
            items={[{ key: "all", label: t("sub.all"), href: href({ sub: null, tag: null }) }, ...src.subFilters.map((f) => ({ key: f.value, label: t(`sub.${f.labelKey}`), href: href({ sub: f.value, tag: null }) }))]}
          />
        </div>
      ) : null}
      {src.facet && (!isAnime || view !== "season") && <FacetChips src={src} value={facetValue} href={href} />}
      {(!isAnime || view === "tags") && <TagChips src={src} sub={sub} tag={tag} href={href} />}
      {isAnime && view === "rating" && <CompletedChips value={params.get("completed")} href={href} />}
      <Content src={src} view={view} season={season} sub={sub} tag={tag} facetValue={facetValue} released={released} completed={params.get("completed")} seasonHref={(y, x) => href({ season: `${y}-${x}` })} />
    </Wrap>
  );
}

function Content({
  src,
  view,
  season,
  sub,
  tag,
  facetValue,
  released,
  completed,
  seasonHref,
}: {
  src: TypeSource;
  view: AnimeView | null;
  season: { year: number; season: Season } | null;
  sub: string | null;
  tag: number | null;
  facetValue: string | null;
  released: boolean;
  completed: string | null;
  seasonHref: (year: number, season: Season) => string;
}) {
  const t = useTranslations("browse");
  const type = src.mediaType;
  if (view === "season" && !season) return <SeasonRiver seasonHref={seasonHref} />;

  let loadPage: LoadPage;
  let key: string;
  let byRelease = false;
  let ranked = false;
  if (season) {
    loadPage = (cursor) => listAnimeBySeason(season.year, season.season, { limit: PAGE_SIZE, cursor });
    key = `season-${season.year}-${season.season}`;
  } else if (view === "rating") {
    const isCompleted = completed === "1" ? true : completed === "0" ? false : undefined;
    loadPage = (cursor) => queryAnimeV2({ order: "rating_desc", isCompleted, limit: PAGE_SIZE, cursor });
    key = `rating-${completed ?? ""}`;
    ranked = true;
  } else if (tag !== null) {
    loadPage = (cursor) => src.byTag({ tagId: tag, limit: PAGE_SIZE, cursor });
    key = `tag-${tag}`;
  } else if (facetValue !== null && src.facet) {
    const facet = src.facet;
    loadPage = (cursor) => facet.byValue({ value: facetValue, limit: PAGE_SIZE, cursor });
    key = `facet-${facetValue}`;
  } else if (released && src.released) {
    const list = src.released;
    loadPage = (cursor) => list({ limit: PAGE_SIZE, cursor });
    key = "released";
    byRelease = true;
  } else {
    loadPage = (cursor) => src.latest({ limit: PAGE_SIZE, cursor, sub: sub ?? undefined });
    key = `latest-${sub ?? ""}`;
  }

  return (
    <>
      {season && <SeasonTitle season={season} />}
      {src.homeAs === "rows" ? (
        <InfiniteRows key={key} loadPage={loadPage} />
      ) : (
        <PosterGrid
          key={key}
          skeletonType={type}
          columns={gridColumns(type)}
          loadPage={loadPage}
          subtitleFor={byRelease ? (c) => releasedSubtitleParts(c, t) : undefined}
          dividerBefore={byRelease ? (prev, c) => releasedDivider(prev, c, t) : undefined}
          ranked={ranked}
        />
      )}
    </>
  );
}

/** 单独一季的标题 (从「跳到季度」进来的) */
function SeasonTitle({ season }: { season: { year: number; season: Season } }) {
  const seasonName = useSeasonName();
  return (
    <h2 style={{ margin: "0 0 18px", fontSize: 24, fontWeight: 800 }}>
      {season.year} {seasonName(season.season)} · <span style={{ fontWeight: 500, fontSize: 15, color: "var(--tx3)" }}>{seasonName(season.season, "months")}</span>
    </h2>
  );
}

function TagChips({ src, sub, tag, href }: { src: TypeSource; sub: string | null; tag: number | null; href: (p: Record<string, string | null>) => string }) {
  const t = useTranslations("browse");
  const { state, reload } = useSection(() => src.tags({ limit: TAG_LIMIT, sub: sub ?? undefined }));
  // 取不到要说出来并能重试: 题材是这一页的主要入口, 静默消失会被当成「没有题材」
  if (state.status === "failed") return <FilterFailure label={t("tagHeading")} onRetry={reload} />;
  if (state.status !== "loaded") return null;
  const tags = state.data.filter((tc) => tc.name);
  if (tags.length === 0) return null;
  return (
    <ChipPanel label={t("tagHeading")} count={tags.length}>
      <ScopeChip selected={tag === null} keepScroll href={href({ tag: null })}>
        {t("sub.all")}
      </ScopeChip>
      {tags.map((tc) => (
        <ScopeChip key={tc.id} selected={tag === tc.id} keepScroll href={href({ tag: String(tc.id), view: src.mediaType === "anime" ? "tags" : null })} count={tc.count}>
          {tc.name}
        </ScopeChip>
      ))}
    </ChipPanel>
  );
}

/** 额外维度 (目前只有 AV 的主演): 后端按作品数排好, 前端不排、不拆、不算 */
function FacetChips({ src, value, href }: { src: TypeSource; value: string | null; href: (p: Record<string, string | null>) => string }) {
  const t = useTranslations("browse");
  const facet = src.facet!;
  const { state, reload } = useSection(facet.options);
  if (state.status === "failed") return <FilterFailure label={t(`facet.${facet.key}`)} onRetry={reload} />;
  if (state.status !== "loaded" || state.data.length === 0) return null;
  return (
    <ChipPanel label={t(`facet.${facet.key}`)} count={state.data.length}>
      <ScopeChip selected={value === null} keepScroll href={href({ [facet.key]: null })}>
        {t("sub.all")}
      </ScopeChip>
      {state.data.map((o) => (
        <ScopeChip key={o.value} selected={value === o.value} keepScroll href={href({ [facet.key]: o.value, tag: null })} count={o.count}>
          {o.value}
        </ScopeChip>
      ))}
    </ChipPanel>
  );
}

function CompletedChips({ value, href }: { value: string | null; href: (p: Record<string, string | null>) => string }) {
  const t = useTranslations("browse");
  const opts: [string | null, ReactNode][] = [
    [null, t("sub.all")],
    ["1", t("completed")],
    ["0", t("airing")],
  ];
  return (
    <div className={s.filters}>
      <b>{t("only")}</b>
      <ChipRow>
        {opts.map(([v, label]) => (
          <ScopeChip key={v ?? "all"} selected={value === v || (v === null && value !== "1" && value !== "0")} keepScroll href={href({ completed: v })}>
            {label}
          </ScopeChip>
        ))}
      </ChipRow>
    </div>
  );
}

function parseTag(raw: string | null): number | null {
  const n = Number(raw);
  return raw && Number.isInteger(n) && n > 0 ? n : null;
}

function parseSeason(raw: string | null): { year: number; season: Season } | null {
  const m = raw?.match(/^(\d{4})-(winter|spring|summer|autumn)$/);
  if (!m) return null;
  const season = m[2] as Season;
  return SEASONS.includes(season) ? { year: Number(m[1]), season } : null;
}


function FilterFailure({ label, onRetry }: { label: string; onRetry: () => void }) {
  return (
    <div className={s.filters}>
      <b>{label}</b>
      <SectionFailure onRetry={onRetry} />
    </div>
  );
}
