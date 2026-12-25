"use client";

/**
 * 视频作品页 / 播放页 —— 详情与播放同一页 (私密作品页另有排法, 见 private/work; 两边共用这里的播放、进度、追 / 收藏几块)。
 *
 *   头图 (封面 · 类别 · 标题 · 别名 · 宣传语 · 评分等 · 播放 / 追番 / 收藏 / 加入片单)   ← 点了播放换成播放器 (PlayStage)
 *   页内导航 (吸顶): 选集 · 简介 · 演职员 · 剧照 · 相关作品
 *   ┌ 左列 ────────────────────────────────┐ ┌ 右列 ┐
 *   │ 选集 (播放时不重复)                    │ │ 资料 │ (吸附)
 *   │ 简介 + 标签        │ 演职员 / 制作     │ │      │
 *   │ 剧照                                  │ └──────┘
 *   └──────────────────────────────────────┘
 *   相关作品 (各组并排)
 *
 * ⭐ 播放状态在网址里 (见 usePlayback); 播放器是浏览器原生控件 (见 VideoPlayer)。
 * ⭐ 详情一个端点一次给全; 相关作品另起一次请求, 首屏不必等它。
 * ⭐ 作品不存在 (接口回 not_found) ⇒ 全站的 404 页。
 * ⚠️ 别名 / 宣传语 / 资料 / 演职员 / 横版剧照都是可选字段: 没有就不画那一块 (资料在没有 info 时用 facets 过渡)。
 */
import { Suspense, useState } from "react";
import { notFound } from "next/navigation";
import { useTranslations } from "next-intl";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaDetail, MediaType, RelatedResponse } from "@/api/v2/generated/model";
import type { CardShape } from "@/components/browse/domain";
import { isNotFound } from "@/api/core/error";
import { BlockSkeleton, ChipRow, ScopeChip, SectionFailure, useMediaTypeLabel, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useWorkCollections } from "@/components/collections/useWorkCollections";
import { useCrumbs } from "@/components/shell/chrome";
import { Credits, creditsTitleKey } from "./Credits";
import { EpisodeGrid } from "./EpisodeGrid";
import { Facts, useFactRows } from "./Facts";
import { PlayStage } from "./PlayStage";
import { RelatedFlow } from "./RelatedFlow";
import { Stills } from "./Stills";
import { SubNav, type SubNavItem } from "./SubNav";
import { usePlayback } from "./usePlayback";
import { useWorkToggles } from "./WorkActions";
import { WorkHero, WorkHeroSkeleton } from "./WorkHero";
import { useOverflow } from "./useOverflow";
import s from "./WorkBody.module.css";

interface WorkViewProps {
  mediaType: MediaType;
  mediaId: number;
  /** 相关作品里这一类用哪种卡 (领域配置的 card) */
  cardShape: CardShape;
  /** 取相关作品的函数 —— 每类是不同的端点, 由路由层按类型给 */
  loadRelated?: (id: number) => Promise<RelatedResponse>;
  /** 标签点下去去哪 (视频: /video?type=&tag=) */
  tagHref?: (tagId: number) => string;
  /** 这一类的浏览页 */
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

function WorkContent({ mediaType, mediaId, cardShape, loadRelated, tagHref, backHref }: WorkViewProps) {
  const typeLabel = useMediaTypeLabel();
  const { state, reload } = useSection(
    () => getMediaDetail(mediaType, mediaId).catch((e: unknown) => (isNotFound(e) ? null : Promise.reject(e))),
    mediaId,
  );
  const title = state.status === "loaded" ? state.data?.card.title : undefined;
  useCrumbs([{ label: typeLabel(mediaType), href: backHref }, ...(title ? [{ label: title }] : [])]);

  if (state.status === "loading")
    return (
      <div aria-busy="true">
        <WorkHeroSkeleton />
        <div className={s.body}>
          <BlockSkeleton height={220} />
        </div>
      </div>
    );
  if (state.status === "failed")
    return (
      <div className={s.failed}>
        <SectionFailure onRetry={reload} />
      </div>
    );
  if (!state.data) notFound();
  return <WorkBody detail={state.data} cardShape={cardShape} loadRelated={loadRelated} tagHref={tagHref} backHref={backHref} />;
}

type WorkBodyProps = Pick<WorkViewProps, "cardShape" | "loadRelated" | "tagHref" | "backHref"> & { detail: MediaDetail };

function WorkBody({ detail, cardShape, loadRelated, tagHref, backHref }: WorkBodyProps) {
  const t = useTranslations("work");
  const { card, episodes, myState } = detail;
  const pb = usePlayback(detail);
  const toggles = useWorkToggles(card.mediaType, card.mediaId, myState);
  const collect = useWorkCollections(card.mediaType, card.mediaId, myState?.canCollect);
  const related = useSection<RelatedResponse | undefined>(() => (loadRelated ? loadRelated(card.mediaId) : Promise.resolve(undefined)), card.mediaId);
  const facts = useFactRows(detail);
  const [descOpen, setDescOpen] = useState(false);
  const [descRef, descOverflow] = useOverflow<HTMLParagraphElement>(detail.description);

  const watched = myState?.episode;
  const seen = (num: number) => watched !== undefined && (num < watched || (num === watched && !!myState?.isCompleted));
  const showEps = pb.multi && !pb.playing;
  const credits = detail.credits ?? [];
  const stills = detail.stills ?? [];
  const hasIntro = !!detail.description || detail.tags.length > 0;
  const hasRelated = related.state.status === "failed" || (related.state.status === "loaded" && !!related.state.data?.groups.some((g) => g.items.length));
  const epsTotal = card.totalEpisodes && card.totalEpisodes > 1 ? card.totalEpisodes : episodes.length;
  const epsSummary = [t("meta.eps", { n: epsTotal }), card.isCompleted === undefined ? null : t(card.isCompleted ? "completed" : "airing")].filter(Boolean).join(" · ");

  const nav: SubNavItem[] = [
    showEps ? { id: "eps", label: t("nav.episodes"), count: episodes.length } : null,
    hasIntro ? { id: "intro", label: t("nav.intro") } : null,
    credits.length ? { id: "credits", label: t(`nav.${creditsTitleKey(credits)}`), count: credits.length } : null,
    stills.length ? { id: "stills", label: t("nav.stills"), count: stills.length } : null,
    hasRelated ? { id: "related", label: t("nav.related") } : null,
  ].filter((x): x is SubNavItem => x !== null);

  return (
    <>
      {pb.playing ? <PlayStage detail={detail} pb={pb} toggles={toggles} collect={collect} seen={seen} /> : <WorkHero detail={detail} pb={pb} toggles={toggles} collect={collect} backHref={backHref} />}
      <SubNav items={nav} />
      <div className={cn(s.body, facts.length === 0 && s.noSide)}>
        <div className={s.left}>
          {showEps && <EpisodeGrid id="eps" episodes={episodes} pb={pb} seen={seen} progressPercent={myState?.progressPercent} summary={epsSummary} />}
          {(hasIntro || credits.length > 0) && (
            <div className={cn(s.two, !(hasIntro && credits.length) && s.one)}>
              {hasIntro && (
                <section id="intro" className={s.blk}>
                  <div className={s.blkH}>
                    <h2>{t("nav.intro")}</h2>
                  </div>
                  {detail.description && (
                    <>
                      <p ref={descRef} className={cn(s.desc, !descOpen && s.clamp)}>
                        {detail.description}
                      </p>
                      {(descOverflow || descOpen) && (
                        <button type="button" className={s.more} onClick={() => setDescOpen((v) => !v)} aria-expanded={descOpen}>
                          {t(descOpen ? "collapse" : "expand")}
                        </button>
                      )}
                    </>
                  )}
                  {detail.tags.length > 0 && (
                    <div className={s.tags}>
                      <ChipRow label={t("tags")}>
                        {detail.tags.map((tag) => (
                          <ScopeChip key={tag.id} href={tagHref?.(tag.id)}>
                            {tag.name}
                          </ScopeChip>
                        ))}
                      </ChipRow>
                    </div>
                  )}
                </section>
              )}
              {credits.length > 0 && <Credits id="credits" credits={credits} mediaType={card.mediaType} />}
            </div>
          )}
          {stills.length > 0 && <Stills id="stills" urls={stills} />}
        </div>
        {facts.length > 0 && (
          <aside className={s.right}>
            <Facts rows={facts} />
          </aside>
        )}
      </div>
      <RelatedFlow id="related" shape={cardShape} state={related.state} onRetry={related.reload} />
    </>
  );
}
