"use client";

/**
 * 作品页 / 播放页 —— 详情与播放同一页。
 *
 *   ┌ 深色舞台 (背后是封面氛围光) ─────────────────────────┐
 *   │ 动漫 / 葬送的芙莉莲                                    │
 *   │ [ 播放器 (未播放: 封面 + ▶ + 一句话) ]  [ 选集 28 ]    │
 *   └────────────────────────────────────────────────────┘
 *   标题 · ★ 评分 · 年份 · 集数             ┌ 封面 ┐
 *   [▶ 播放] [+ 追番] [♡ 收藏]                │ 工作室│
 *   简介三行 (点开全文) · 标签                └ 导演 ┘
 *   剧照 · 相关推荐 (每组一条货架)
 *
 * ⭐ 播放器始终在首屏 —— 这一页的主角是看片。播放器是浏览器原生控件 (见 VideoPlayer)。
 * ⭐ 播放状态在网址里 (?play=1&ep=3): 分享出去对方打开就是同一集; 换集用 replace, 后退回详情。
 * ⭐ 维度 (工作室 / 导演 …) 可点 → 维度结果页; 标签可点 → 该类的题材网格。
 * ⭐ 进度这次取不到 (progressUnavailable): 不续播、不上报, 并明说 —— ⛔ 照常上报会用从头播放的位置覆盖真实进度。
 * ⚠️ 详情一个端点一次给全; 推荐另起一次请求, 首屏不必等推荐算完。
 */
import Link from "next/link";
import { Suspense, useCallback, useState } from "react";
import { Play, Star } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaDetail, MediaType, RelatedResponse } from "@/api/v2/generated/model";
import { ASPECT, Badge, BlockSkeleton, ChipRow, DeskCover, ScopeChip, SectionFailure, coverAspect, useMediaTypeLabel, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { Wrap } from "@/components/shell/PageHeader";
import { facetHref, loginHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { EpisodePanel } from "./EpisodePanel";
import { RelatedRows } from "./RelatedRows";
import { Stills } from "./Stills";
import { VideoPlayer } from "./VideoPlayer";
import { WorkActions } from "./WorkActions";
import { episodeLabel, formatDuration, formatReleaseDate } from "./format";
import s from "./Work.module.css";

interface WorkViewProps {
  mediaType: MediaType;
  mediaId: number;
  /** 取推荐的函数 —— 每类是不同的端点, 由路由层按类型给 */
  loadRelated?: (id: number) => Promise<RelatedResponse>;
  /** 标签点下去去哪 (视频: /video?type=&tag=) */
  tagHref?: (tagId: number) => string;
  /** 面包屑里类型名的去处 (这一类的浏览页) */
  backHref: string;
}

export function WorkView(props: WorkViewProps) {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <WorkContent {...props} />
    </Suspense>
  );
}

function WorkContent({ mediaType, mediaId, loadRelated, tagHref, backHref }: WorkViewProps) {
  const { state, reload } = useSection(() => getMediaDetail(mediaType, mediaId));
  if (state.status === "loading")
    return (
      <div className={s.skel} aria-busy="true">
        <BlockSkeleton height="min(56vw, 600px)" />
        <Wrap>
          <BlockSkeleton height={160} />
        </Wrap>
      </div>
    );
  if (state.status === "failed")
    return (
      <Wrap>
        <SectionFailure onRetry={reload} />
      </Wrap>
    );
  return (
    <>
      <WorkBody detail={state.data} tagHref={tagHref} backHref={backHref} />
      {loadRelated && (
        <Wrap>
          <RelatedRows load={() => loadRelated(mediaId)} />
        </Wrap>
      )}
    </>
  );
}

/** 当前集与换集 —— 播放器与选集面板共用同一份网址状态 */
function usePlayback(detail: MediaDetail) {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const { episodes, myState } = detail;
  const playing = params.get("play") === "1";
  const multi = episodes.length > 1;
  const epParam = Number(params.get("ep"));
  // 当前集: 网址指定的 → 上次看到的 → 第一集
  const currentNum = episodes.find((e) => e.num === epParam)?.num ?? episodes.find((e) => e.num === myState?.episode)?.num ?? episodes[0]?.num ?? null;
  const play = useCallback(
    (num: number | null) => {
      const q = new URLSearchParams({ play: "1" });
      if (multi && num !== null) q.set("ep", String(num));
      // replace: 换集不该堆历史 (后退应回到详情而不是上一集)
      router.replace(`${pathname}?${q}`, { scroll: false });
      window.scrollTo({ top: 0 });
    },
    [router, pathname, multi],
  );
  return { playing, multi, currentNum, play };
}

function WorkBody({ detail, tagHref, backHref }: { detail: MediaDetail; tagHref?: (tagId: number) => string; backHref: string }) {
  const t = useTranslations("work");
  const typeLabel = useMediaTypeLabel();
  const authed = useAuthStore((st) => st.isAuthenticated);
  const pathname = usePathname();
  const { card, episodes, myState } = detail;
  const { playing, multi, currentNum, play } = usePlayback(detail);
  const current = episodes.find((e) => e.num === currentNum);
  const next = episodes.find((e) => currentNum !== null && e.num > currentNum);
  const [descOpen, setDescOpen] = useState(false);
  const progressUnavailable = !!myState?.progressUnavailable;
  // ⭐ 续播: 只有"正要播的就是上次那一集且没看完"才从上次的位置开始
  const startAt = myState && !myState.isCompleted && (!multi || myState.episode === currentNum) ? myState.watchedSeconds : undefined;
  const resumable = !!myState && !myState.isCompleted && !!myState.watchedSeconds;
  const cta = !episodes.length
    ? t("unavailable")
    : myState?.episode && !myState.isCompleted && myState.watchedSeconds
      ? t("resumeEp", { ep: episodeLabel(myState.episode) })
      : multi
        ? t("fromFirst")
        : t("play");
  const wide = coverAspect(card.mediaType) > ASPECT.square;
  const facets = detail.facets.filter((f) => f.field !== "tag" && f.value);
  const facetLabel = (f: (typeof facets)[number]) => (t.has(`facet.${f.field}`) ? t(`facet.${f.field}`) : f.label);
  const length = multi ? (card.totalEpisodes && card.totalEpisodes > 1 ? t(card.isCompleted ? "meta.completedEps" : "meta.ongoingEps", { n: card.totalEpisodes }) : t("meta.eps", { n: episodes.length })) : formatDuration(card.durationSeconds, t);
  // 有发布日就不再单列年份 (日期里已经有年)
  const meta = [detail.releaseDate ? null : card.year ? String(card.year) : null, formatReleaseDate(detail.releaseDate, t), length, detail.sourceResolution ?? null].filter(Boolean) as string[];

  return (
    <>
      <section className={s.stage}>
        {card.coverUrl && <div className={s.amb} style={{ backgroundImage: `url("${card.coverUrl}")` }} aria-hidden />}
        <nav className={s.crumb} aria-label={t("crumb")}>
          <Link href={backHref}>{typeLabel(card.mediaType)}</Link>
          <span>/</span>
          <span>{card.title}</span>
        </nav>
        <div className={cn(s.stageIn, !multi && s.solo)}>
          <div className={cn(s.player, wide && s.wide)}>
            {playing && current ? (
              <VideoPlayer
                key={current.url}
                src={current.url}
                target={progressUnavailable ? null : { mediaType: card.mediaType, mediaId: card.mediaId, episode: multi ? current.num : undefined }}
                startAt={progressUnavailable ? undefined : startAt}
                onEnded={next ? () => play(next.num) : undefined}
              />
            ) : (
              <button type="button" className={s.cta} disabled={!episodes.length} onClick={() => play(currentNum)} aria-label={cta}>
                <span className={s.ctaBg} style={card.coverUrl ? { backgroundImage: `url("${card.coverUrl}")` } : undefined} />
                {card.coverUrl && !wide && (
                  <span className={s.ctaPoster}>
                    <img src={card.coverUrl} alt="" />
                  </span>
                )}
                <span className={s.ring}>
                  <Play fill="currentColor" strokeWidth={0} />
                </span>
                <span className={s.cap}>
                  {resumable && <Badge tone="ac">{t("resumeBadge")}</Badge>}
                  {cta}
                </span>
                {resumable && myState?.progressPercent ? (
                  <span className={s.pline}>
                    <i style={{ width: `${Math.min(myState.progressPercent, 100)}%` }} />
                  </span>
                ) : null}
              </button>
            )}
          </div>
          {multi && (
            <EpisodePanel
              episodes={episodes}
              current={currentNum}
              watched={myState?.episode ?? null}
              playing={playing}
              completed={card.isCompleted}
              onPick={play}
            />
          )}
        </div>
        {progressUnavailable && <p className={s.note}>{t("progressUnavailable")}</p>}
      </section>

      <Wrap>
        <section className={s.work}>
          <div>
            <h1>{card.title}</h1>
            <div className={s.sub}>
              {card.rating ? (
                <b>
                  <Star fill="currentColor" strokeWidth={0} />
                  {card.rating.toFixed(1)}
                </b>
              ) : null}
              {meta.map((m, i) => (
                <span key={m} style={{ display: "contents" }}>
                  {(i > 0 || !!card.rating) && <i className={s.sep} aria-hidden />}
                  <span>{m}</span>
                </span>
              ))}
            </div>
            <div className={s.acts}>
              <WorkActions mediaType={card.mediaType} mediaId={card.mediaId} myState={myState} multiEpisode={multi} onPlay={episodes.length ? () => play(currentNum) : undefined} />
            </div>
            {!authed && (
              <p className={s.hint}>
                {t("guestHint")} <Link href={loginHref(pathname)}>{t("login")}</Link>
              </p>
            )}
            {detail.description && (
              <>
                <p className={cn(s.desc, !descOpen && s.clamp)} onClick={() => setDescOpen((v) => !v)}>
                  {detail.description}
                </p>
                <button type="button" className={s.more} onClick={() => setDescOpen((v) => !v)} aria-expanded={descOpen}>
                  {t(descOpen ? "collapse" : "expand")}
                </button>
              </>
            )}
            {detail.tags.length > 0 && (
              <div className={s.tags}>
                <ChipRow label={t("tags")}>
                  {detail.tags.map((tag) =>
                    tagHref ? (
                      <ScopeChip key={tag.id} href={tagHref(tag.id)}>
                        {tag.name}
                      </ScopeChip>
                    ) : (
                      <ScopeChip key={tag.id}>{tag.name}</ScopeChip>
                    ),
                  )}
                </ChipRow>
              </div>
            )}
          </div>
          <aside className={s.credits}>
            <div>
              <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} />
            </div>
            {facets.length > 0 && (
              <dl>
                {facets.map((f) => (
                  <div key={`${f.field}-${f.value}`} style={{ display: "contents" }}>
                    <dt>{facetLabel(f)}</dt>
                    <dd>
                      {(f.values?.length ? f.values : [f.value]).map((v, i) => (
                        <span key={v}>
                          {i > 0 && " / "}
                          <Link href={facetHref(card.mediaType, f.field, v, facetLabel(f))}>{v}</Link>
                        </span>
                      ))}
                    </dd>
                  </div>
                ))}
              </dl>
            )}
          </aside>
        </section>
        {detail.stills && detail.stills.length > 0 && <Stills urls={detail.stills} />}
      </Wrap>
    </>
  );
}
