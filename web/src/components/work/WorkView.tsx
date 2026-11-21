"use client";

/**
 * 作品页 / 播放页 (B 站番剧播放页式, 对照表 B4) —— 详情与播放同一页。
 *
 *   ┌──────────────────────────────┬──────────────┐
 *   │ 播放器 (未播放: 封面模糊 + ▶)  │ 选集 (可滚)   │
 *   │ 小海报 · 来源 · 标题 · 评分     │ 相关推荐      │
 *   │ 收藏 / 在追 · 简介 · 维度 · 标签│ (每组 6 张)   │
 *   │ 剧照 (网格 + 图集)             │              │
 *   └──────────────────────────────┴──────────────┘
 *
 * ⭐ 播放器始终在首屏 —— 这一页的主角是看片; 作品页不放横幅 (外壳按路径判断)。
 * ⭐ 播放状态在网址里 (?play=1&ep=3): 分享出去对方打开就是同一集; 换集用 replace, 后退回详情。
 * ⭐ 维度 (工作室 / 导演 / 社团 …) 可点 → 维度结果页; 标签可点 → 该类标签网格。
 * ⚠️ 详情一个端点一次给全; 推荐另起一次请求, 首屏不必等推荐算完。
 */
import Link from "next/link";
import { Suspense, useCallback, useState } from "react";
import { Play } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaDetail, MediaType, RelatedResponse } from "@/api/v2/generated/model";
import { DeskCover, SectionFailure, coverAspect, useMediaTypeLabel, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { facetHref } from "@/components/shell/routes";
import { EpisodePanel } from "./EpisodePanel";
import { RelatedPanel } from "./RelatedPanel";
import { Stills } from "./Stills";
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
    <div className="watch">
      <div className="w-main">
        {state.status === "loading" && <WorkSkeleton mediaType={mediaType} />}
        {state.status === "failed" && <SectionFailure onRetry={reload} />}
        {state.status === "loaded" && <WorkBody detail={state.data} tagHref={tagHref} />}
      </div>
      <aside className="w-side">
        {state.status === "loaded" && <EpisodeSlot detail={state.data} />}
        {loadRelated && <RelatedPanel mediaType={mediaType} load={() => loadRelated(mediaId)} />}
      </aside>
    </div>
  );
}

/** 当前集与换集 —— 左边的播放器与右边的选集面板共用同一份网址状态 */
function usePlayback(detail: MediaDetail) {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const { episodes, myState } = detail;
  const playing = params.get("play") === "1";
  const multi = episodes.length > 1;
  const epParam = Number(params.get("ep"));
  // 当前集: 网址指定的 → 上次看到的 → 第一集
  const currentNum =
    episodes.find((e) => e.num === epParam)?.num ?? episodes.find((e) => e.num === myState?.episode)?.num ?? episodes[0]?.num ?? null;
  const play = useCallback(
    (num: number | null) => {
      const q = new URLSearchParams({ play: "1" });
      if (multi && num !== null) q.set("ep", String(num));
      // replace: 换集不该堆历史 (后退应回到详情而不是上一集); 不滚动 —— 播放器本来就在首屏
      router.replace(`${pathname}?${q}`, { scroll: false });
    },
    [router, pathname, multi],
  );
  return { playing, multi, currentNum, play };
}

function EpisodeSlot({ detail }: { detail: MediaDetail }) {
  const { playing, multi, currentNum, play } = usePlayback(detail);
  if (!multi) return null;
  return <EpisodePanel episodes={detail.episodes} current={currentNum} watched={detail.myState?.episode ?? null} playing={playing} onPick={play} />;
}

function WorkBody({ detail, tagHref }: { detail: MediaDetail; tagHref?: (tagId: number) => string }) {
  const t = useTranslations("work");
  const typeLabel = useMediaTypeLabel();
  const { card, episodes, myState } = detail;
  const { playing, multi, currentNum, play } = usePlayback(detail);
  const current = episodes.find((e) => e.num === currentNum);
  const next = episodes.find((e) => currentNum !== null && e.num > currentNum);
  const [descOpen, setDescOpen] = useState(false);

  // ⭐ 进度这次取不到 (history 故障): 不续播、不上报 —— ⛔ 照常上报会用从头播放的位置覆盖库里的真实进度
  const progressUnavailable = !!myState?.progressUnavailable;
  // ⭐ 续播: 只有"正要播的就是上次那一集且没看完"才从上次的位置开始
  const startAt =
    myState && !myState.isCompleted && (!multi || myState.episode === currentNum) ? myState.watchedSeconds : undefined;

  const meta = [
    card.year ? String(card.year) : null,
    formatReleaseDate(detail.releaseDate, t),
    card.totalEpisodes && card.totalEpisodes > 1 ? t(card.isCompleted ? "meta.completedEps" : "meta.ongoingEps", { n: card.totalEpisodes }) : null,
    formatDuration(card.durationSeconds, t),
    detail.sourceResolution ?? null,
  ].filter(Boolean);
  const facets = detail.facets.filter((f) => f.field !== "tag" && f.value);
  const facetLabel = (f: (typeof facets)[number]) => (t.has(`facet.${f.field}`) ? t(`facet.${f.field}`) : f.label);
  const cta = !episodes.length
    ? t("unavailable")
    : myState?.episode && !myState.isCompleted && myState.watchedSeconds
      ? t("resumeEp", { ep: episodeLabel(myState.episode) })
      : multi
        ? t("fromFirst")
        : t("play");

  return (
    <>
      <div className="w-player">
        {playing && current ? (
          <VideoPlayer
            key={current.url}
            src={current.url}
            target={progressUnavailable ? null : { mediaType: card.mediaType, mediaId: card.mediaId, episode: multi ? current.num : undefined }}
            startAt={startAt}
            onEnded={next ? () => play(next.num) : undefined}
          />
        ) : (
          <button type="button" className="w-cta" disabled={!episodes.length} onClick={() => play(currentNum)}>
            <span className="w-cta-bg" style={{ backgroundImage: card.coverUrl ? `url("${card.coverUrl}")` : undefined }} />
            <span className="w-cta-ring">
              <Play className="size-7 fill-current" />
            </span>
            <span className="relative">{cta}</span>
          </button>
        )}
      </div>
      {progressUnavailable && <p className="w-note">{t("progressUnavailable")}</p>}

      <section className="w-info">
        <span className={cn("w-poster", coverAspect(card.mediaType) > 1 && "wide")}>
          <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-2.5">
          <div className="text-card-sub text-faint">
            {typeLabel(card.mediaType)}
            {facets[0] && (
              <>
                {" · "}
                <Link href={facetHref(card.mediaType, facets[0].field, facets[0].value, facetLabel(facets[0]))} className="hover:text-accent-text">
                  {facets[0].value}
                </Link>
              </>
            )}
          </div>
          <h1 className="font-serif text-[26px] font-black leading-snug text-ink">{card.title}</h1>
          <div className="flex flex-wrap items-baseline gap-x-3.5 gap-y-1 text-caption text-muted">
            {card.rating ? <span className="font-serif text-[20px] font-black text-accent-text">★ {card.rating.toFixed(1)}</span> : null}
            {meta.map((m) => (
              <span key={m}>{m}</span>
            ))}
          </div>
          <WorkActions mediaType={card.mediaType} mediaId={card.mediaId} myState={myState} multiEpisode={multi} onPlay={() => play(currentNum)} showPlay={false} />
          {detail.description && (
            <p
              className={cn("max-w-[80ch] cursor-pointer whitespace-pre-line text-caption leading-relaxed text-muted", !descOpen && "line-clamp-3")}
              onClick={() => setDescOpen((v) => !v)}
              title={t(descOpen ? "collapse" : "expand")}
            >
              {detail.description}
            </p>
          )}
          {facets.length > 0 && (
            <dl className="flex flex-wrap gap-x-6 gap-y-1.5 text-caption">
              {facets.map((f) => (
                <div key={`${f.field}-${f.value}`} className="flex gap-2">
                  <dt className="text-faint">{facetLabel(f)}</dt>
                  <dd className="text-ink">
                    {(f.values?.length ? f.values : [f.value]).map((v, i) => (
                      <span key={v}>
                        {i > 0 && " / "}
                        <Link href={facetHref(card.mediaType, f.field, v, facetLabel(f))} className="border-b-[0.5px] border-dashed border-line hover:text-accent-text">
                          {v}
                        </Link>
                      </span>
                    ))}
                  </dd>
                </div>
              ))}
            </dl>
          )}
          {detail.tags.length > 0 && (
            <ul className="flex flex-wrap gap-1.5">
              {detail.tags.map((tag) => (
                <li key={tag.id}>
                  {tagHref ? (
                    <Link href={tagHref(tag.id)} className="inline-block rounded-full bg-sunken px-2.5 py-0.5 text-card-sub text-ink hover:bg-line">
                      {tag.name}
                    </Link>
                  ) : (
                    <span className="inline-block rounded-full bg-sunken px-2.5 py-0.5 text-card-sub text-ink">{tag.name}</span>
                  )}
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      {detail.stills && detail.stills.length > 0 && <Stills urls={detail.stills} />}
    </>
  );
}

function WorkSkeleton({ mediaType }: { mediaType: MediaType }) {
  return (
    <div className="flex flex-col gap-5" aria-busy="true">
      <div className="skeleton aspect-video w-full rounded-card" />
      <div className="flex gap-5">
        <div className="skeleton w-28 shrink-0 rounded-cover" style={{ aspectRatio: coverAspect(mediaType) }} />
        <div className="flex flex-1 flex-col gap-3">
          <div className="skeleton h-7 w-2/3 rounded" />
          <div className="skeleton h-4 w-1/2 rounded" />
        </div>
      </div>
    </div>
  );
}
