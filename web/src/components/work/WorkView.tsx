"use client";

/**
 * 作品页 —— 详情与播放【同一页】。真理源 (要素): iOS `WorkView`; 版式按网页重新排。
 *
 *   未播放                                   播放中
 *   ┌────────┐  标题                         ┌──────────────────────────┐
 *   │  海报  │  类型 · 年 · 12 集 · 连载中   │        播放器 16:9         │
 *   │        │  发售日                       └──────────────────────────┘
 *   └────────┘  [▶ 继续看 EP 03] [♡] [+追]    标题 · 正在播 EP 03
 *   选集 [01][02][03]…                        选集 [01][02][03]…
 *   简介 · 标签 · 属性 · 剧照                  简介 · 标签 · 属性 · 剧照
 *   相关推荐 (后端分组)                        相关推荐
 *
 * ⭐ 播放状态在网址里 (?play=1&ep=3): 分享出去对方打开就是同一集; 后退回到详情。
 * ⭐ 与私密领域共用 —— 私密作品页 (/private/{type}/{id}) 做到时直接复用本组件。
 * ⚠️ 契约: 详情一个端点一次给全 (作品 + 分集 + 属性 + 我的状态); 推荐另起一次请求,
 *   首屏不必等推荐算完。
 */
import Link from "next/link";
import { Suspense, useCallback } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaDetail, MediaType, RelatedResponse } from "@/api/v2/generated/model";
import { DeskCover, SectionFailure, coverAspect, useMediaTypeLabel, useSection } from "@/components/desk";
import { EpisodeGrid } from "./EpisodeGrid";
import { RelatedGroups } from "./RelatedGroups";
import { VideoPlayer } from "./VideoPlayer";
import { WorkActions } from "./WorkActions";
import { episodeLabel, formatDuration, formatReleaseDate } from "./format";

interface WorkViewProps {
  mediaType: MediaType;
  mediaId: number;
  /** 取推荐的函数 —— 每类是不同的端点, 由路由层按类型给 */
  loadRelated?: (id: number) => Promise<RelatedResponse>;
  /** 标签点下去去哪 (视频: /video?type=&tag=) */
  tagHref?: (tagId: number) => string;
}

export function WorkView(props: WorkViewProps) {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <WorkContent {...props} />
    </Suspense>
  );
}

function WorkContent({ mediaType, mediaId, loadRelated, tagHref }: WorkViewProps) {
  const { state, reload } = useSection(() => getMediaDetail(mediaType, mediaId));
  return (
    <div className="mx-auto flex w-full max-w-[1280px] flex-col gap-8 px-4 py-6 min-[900px]:px-8">
      {state.status === "loading" && <WorkSkeleton mediaType={mediaType} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && <WorkBody detail={state.data} tagHref={tagHref} />}
      {state.status === "loaded" && loadRelated && (
        <RelatedGroups mediaType={mediaType} load={() => loadRelated(mediaId)} />
      )}
    </div>
  );
}

function WorkBody({ detail, tagHref }: { detail: MediaDetail; tagHref?: (tagId: number) => string }) {
  const t = useTranslations("work");
  const typeLabel = useMediaTypeLabel();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const { card, episodes, myState } = detail;

  const playing = params.get("play") === "1";
  const multi = episodes.length > 1;
  const epParam = Number(params.get("ep"));
  // 当前集: 网址指定的 → 上次看到的 → 第一集
  const currentNum =
    episodes.find((e) => e.num === epParam)?.num ?? episodes.find((e) => e.num === myState?.episode)?.num ?? episodes[0]?.num ?? null;
  const current = episodes.find((e) => e.num === currentNum);
  const next = episodes.find((e) => currentNum !== null && e.num > currentNum);

  const play = useCallback(
    (num: number | null) => {
      const q = new URLSearchParams({ play: "1" });
      if (multi && num !== null) q.set("ep", String(num));
      // replace: 换集不该堆历史 (后退应回到详情而不是上一集)
      router.replace(`${pathname}?${q}`, { scroll: true });
    },
    [router, pathname, multi],
  );

  // ⭐ 续播: 只有"正要播的就是上次那一集且没看完"才从上次的位置开始
  const startAt =
    myState && !myState.isCompleted && (!multi || myState.episode === currentNum) ? myState.watchedSeconds : undefined;

  const meta = [
    typeLabel(card.mediaType),
    card.year ? String(card.year) : null,
    card.totalEpisodes && card.totalEpisodes > 1 ? t("meta.episodes", { n: card.totalEpisodes }) : null,
    formatDuration(card.durationSeconds, t),
    card.isCompleted === undefined ? null : card.isCompleted ? t("meta.completed") : t("meta.ongoing"),
    detail.sourceResolution ?? null,
    card.rating ? `★ ${card.rating.toFixed(1)}` : null,
  ].filter(Boolean);
  const release = formatReleaseDate(detail.releaseDate, t);

  return (
    <>
      {playing && current ? (
        <section className="flex flex-col gap-3">
          <VideoPlayer
            key={current.url}
            src={current.url}
            target={{ mediaType: card.mediaType, mediaId: card.mediaId, episode: multi ? current.num : undefined }}
            startAt={startAt}
            onEnded={next ? () => play(next.num) : undefined}
          />
          <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            <h1 className="font-serif text-section font-extrabold text-ink">{card.title}</h1>
            {multi && <span className="font-mono text-numeric text-accent-text">{t("nowPlaying", { ep: episodeLabel(current.num) })}</span>}
          </div>
        </section>
      ) : (
        <section className="flex flex-col gap-6 min-[700px]:flex-row">
          <div className="w-44 shrink-0 min-[700px]:w-56">
            <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} />
          </div>
          <div className="flex min-w-0 flex-col gap-3">
            <h1 className="font-serif text-page font-black leading-tight text-ink">{card.title}</h1>
            {meta.length > 0 && <p className="text-caption text-muted">{meta.join(" · ")}</p>}
            {release && <p className="text-caption text-faint">{t("released", { date: release })}</p>}
            <WorkActions
              mediaType={card.mediaType}
              mediaId={card.mediaId}
              myState={myState}
              multiEpisode={multi}
              onPlay={() => play(currentNum)}
            />
            {detail.description && (
              <p className="max-w-[65ch] whitespace-pre-line text-row-title leading-relaxed text-ink">{detail.description}</p>
            )}
          </div>
        </section>
      )}

      {multi && (
        <section className="flex flex-col gap-3">
          <h2 className="font-serif text-section font-extrabold text-ink">{t("episodes")}</h2>
          <EpisodeGrid episodes={episodes} current={playing ? currentNum : null} onPick={play} />
        </section>
      )}

      {playing && detail.description && (
        <p className="max-w-[65ch] whitespace-pre-line text-row-title leading-relaxed text-ink">{detail.description}</p>
      )}

      <Attributes detail={detail} tagHref={tagHref} />

      {detail.stills && detail.stills.length > 0 && (
        <section className="flex flex-col gap-3">
          <h2 className="font-serif text-section font-extrabold text-ink">{t("stills")}</h2>
          {/* 高度固定、宽度随原图比例 —— 剧照横竖不一, 固定宽度会裁掉或留白 */}
          <ul className="shelf-scroll flex gap-2 overflow-x-auto">
            {detail.stills.map((src) => (
              <li key={src} className="shrink-0">
                <a href={src} target="_blank" rel="noreferrer">
                  <img src={src} alt="" loading="lazy" className="h-36 w-auto rounded-panel border-[0.5px] border-line" />
                </a>
              </li>
            ))}
          </ul>
        </section>
      )}
    </>
  );
}

/**
 * 标签与属性。
 * ⭐ 标签可点 (进该类的标签网格); 其余属性 (工作室 / 导演 …) 暂只显示 ——
 *   按属性筛选的页面还没有, ⛔ 不做点了没去处的链接。
 * ⭐ 属性名按 field 翻译 (决策 ④), ⛔ 不用后端给的中文 label。
 */
function Attributes({ detail, tagHref }: { detail: MediaDetail; tagHref?: (tagId: number) => string }) {
  const t = useTranslations("work");
  const facets = detail.facets.filter((f) => f.field !== "tag" && f.value);
  if (detail.tags.length === 0 && facets.length === 0) return null;
  return (
    <section className="flex flex-col gap-3">
      {facets.length > 0 && (
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-caption">
          {facets.map((f) => (
            <div key={`${f.field}-${f.value}`} className="contents">
              <dt className="text-faint">{t.has(`facet.${f.field}`) ? t(`facet.${f.field}`) : f.label}</dt>
              <dd className="text-ink">{f.value}</dd>
            </div>
          ))}
        </dl>
      )}
      {detail.tags.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {detail.tags.map((tag) => (
            <li key={tag.id}>
              {tagHref ? (
                <Link
                  href={tagHref(tag.id)}
                  className="inline-block rounded-full bg-sunken px-3 py-1 text-caption text-ink hover:bg-line"
                >
                  {tag.name}
                </Link>
              ) : (
                <span className="inline-block rounded-full bg-sunken px-3 py-1 text-caption text-ink">{tag.name}</span>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function WorkSkeleton({ mediaType }: { mediaType: MediaType }) {
  return (
    <div className="flex flex-col gap-6 min-[700px]:flex-row" aria-busy="true">
      <div className="skeleton w-44 shrink-0 rounded-cover min-[700px]:w-56" style={{ aspectRatio: coverAspect(mediaType) }} />
      <div className="flex flex-1 flex-col gap-3">
        <div className="skeleton h-8 w-2/3 rounded" />
        <div className="skeleton h-4 w-1/2 rounded" />
        <div className="skeleton h-10 w-64 rounded-full" />
      </div>
    </div>
  );
}
