"use client";

/**
 * 私密作品页 /private/{type}/{id} (音声除外, 见 voice/VoiceView):
 *
 *   头部 (封面 · 类别 · 大字 · 片名 · 番号 · 日期 · 片长 · 清晰度 · 播放 / 追 / 收藏)   ← 点了播放换成播放器 (PlayHead)
 *   页内导航 (吸顶): 这一系列 · 选集 · 简介 · 剧照 · 相关作品
 *   ┌ 左 ───────────────────────────────────┐ ┌ 右 (吸附) ┐
 *   │〔有同系列的〕这一系列 (各卷小海报, 本卷描边) │ │ 资料       │
 *   │ 简介 + 题材 (没有简介就只有题材)          │ │ 完整封套   │ (竖版海报类才有)
 *   │ 剧照 (3:2 的格子, 先两行, 点开大图)       │ └───────────┘
 *   └───────────────────────────────────────┘
 *   相关作品 (各组各一排, 带左右翻页)
 *
 * ⭐ 取数、播放与进度上报、追 / 收藏的乐观更新都沿用视频作品页的那几块 (work/*), 这里只换排法。
 * ⭐ 「这一系列」= 详情的 volumes (后端给, 卷号正序, 含本卷, 两卷以上才有); 相关作品另起一次请求, 首屏不必等它。
 * ⭐ 作品不存在 (接口回 not_found) ⇒ 全站的 404 页。
 */
import { Suspense, useState } from "react";
import { notFound } from "next/navigation";
import { Expand } from "lucide-react";
import { useTranslations } from "next-intl";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaDetail, RelatedResponse } from "@/api/v2/generated/model";
import { ApiError } from "@/api/core/error";
import { BlockSkeleton, ChipRow, ScopeChip, SectionFailure, useMediaTypeLabel, useSection } from "@/components/desk";
import { SIZES, imageAttrs } from "@/components/desk/image";
import { cn } from "@/components/desk/cn";
import type { TypeSource } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { useCrumbs } from "@/components/shell/chrome";
import { EpisodeGrid } from "@/components/work/EpisodeGrid";
import { Facts, useFactRows } from "@/components/work/Facts";
import { Gallery, Stills } from "@/components/work/Stills";
import { SubNav, type SubNavItem } from "@/components/work/SubNav";
import { usePlayback } from "@/components/work/usePlayback";
import { useWorkToggles } from "@/components/work/WorkActions";
import { useOverflow } from "@/components/work/useOverflow";
import w from "@/components/work/WorkBody.module.css";
import { RelatedRows } from "./RelatedRows";
import { VolumeRow } from "./Volumes";
import { PlayHead, WorkHead, WorkHeadSkeleton } from "./WorkHead";
import s from "./Work.module.css";

/** not_found 是接口的稳定错误码 (⛔ 不比对报错文案) */
const isNotFound = (e: unknown) => e instanceof ApiError && e.code === "not_found";

export function PrivateWorkView({ src, mediaId }: { src: TypeSource; mediaId: number }) {
  // ⚠️ useSearchParams (播放状态) 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <WorkContent src={src} mediaId={mediaId} />
    </Suspense>
  );
}

function WorkContent({ src, mediaId }: { src: TypeSource; mediaId: number }) {
  const tp = useTranslations("private");
  const typeLabel = useMediaTypeLabel();
  const type = src.mediaType;
  const { state, reload } = useSection(() => getMediaDetail(type, mediaId).catch((e: unknown) => (isNotFound(e) ? null : Promise.reject(e))), mediaId);
  const card = state.status === "loaded" ? state.data?.card : undefined;
  useCrumbs([{ label: tp("title"), href: privateDomain.homeHref }, { label: typeLabel(type), href: privateDomain.browseHref(type) }, ...(card ? [{ label: card.code ?? card.title }] : [])]);
  if (state.status === "loading")
    return (
      <div aria-busy="true">
        <WorkHeadSkeleton />
        <div className={w.body}>
          <BlockSkeleton height={220} />
        </div>
      </div>
    );
  if (state.status === "failed")
    return (
      <div className={w.failed}>
        <SectionFailure onRetry={reload} />
      </div>
    );
  if (!state.data) notFound();
  return <WorkBody src={src} detail={state.data} />;
}

function WorkBody({ src, detail }: { src: TypeSource; detail: MediaDetail }) {
  const t = useTranslations("work");
  const tb = useTranslations("browse");
  const tp = useTranslations("private.work");
  const { card, episodes, myState } = detail;
  const pb = usePlayback(detail);
  const toggles = useWorkToggles(card.mediaType, card.mediaId, myState);
  const related = useSection<RelatedResponse>(() => src.related(card.mediaId), card.mediaId);
  const facts = useFactRows(detail);
  const [descOpen, setDescOpen] = useState(false);
  const [descRef, descOverflow] = useOverflow<HTMLParagraphElement>(detail.description);
  const [jacketOpen, setJacketOpen] = useState(false);

  const watched = myState?.episode;
  const seen = (num: number) => watched !== undefined && (num < watched || (num === watched && !!myState?.isCompleted));
  const volumes = detail.volumes ?? [];
  const showVols = volumes.length > 1 && !pb.playing;
  const showEps = pb.multi && !pb.playing;
  const stills = detail.stills ?? [];
  const hasIntro = !!detail.description || detail.tags.length > 0;
  const hasRelated = related.state.status === "failed" || (related.state.status === "loaded" && related.state.data.groups.some((g) => g.items.length));
  const jacket = src.card === "jacket" && !!card.coverUrl;

  const nav: SubNavItem[] = [
    showVols ? { id: "vols", label: tp("volumes"), count: volumes.length } : null,
    showEps ? { id: "eps", label: t("nav.episodes"), count: episodes.length } : null,
    hasIntro ? { id: "intro", label: detail.description ? t("nav.intro") : tb("tagHeading") } : null,
    stills.length ? { id: "stills", label: t("nav.stills"), count: stills.length } : null,
    hasRelated ? { id: "related", label: t("nav.related") } : null,
  ].filter((x): x is SubNavItem => x !== null);

  return (
    <>
      {pb.playing ? <PlayHead src={src} detail={detail} pb={pb} toggles={toggles} seen={seen} /> : <WorkHead src={src} detail={detail} pb={pb} toggles={toggles} />}
      <SubNav items={nav} />
      <div className={cn(w.body, facts.length === 0 && !jacket && w.noSide)}>
        <div className={w.left}>
          {showVols && <VolumeRow id="vols" series={detail.info?.find((r) => r.key === "series")?.value} volumes={volumes} current={card.mediaId} shape={src.card} />}
          {showEps && <EpisodeGrid id="eps" episodes={episodes} pb={pb} seen={seen} progressPercent={myState?.progressPercent} summary={t("meta.eps", { n: episodes.length })} />}
          {hasIntro && (
            <section id="intro" className={w.blk}>
              <div className={w.blkH}>
                <h2>{detail.description ? t("nav.intro") : tb("tagHeading")}</h2>
              </div>
              {detail.description && (
                <>
                  <p ref={descRef} className={cn(w.desc, !descOpen && w.clamp)}>
                    {detail.description}
                  </p>
                  {(descOverflow || descOpen) && (
                    <button type="button" className={w.more} onClick={() => setDescOpen((v) => !v)} aria-expanded={descOpen}>
                      {t(descOpen ? "collapse" : "expand")}
                    </button>
                  )}
                </>
              )}
              {detail.tags.length > 0 && (
                <div className={detail.description ? w.tags : undefined}>
                  <ChipRow label={t("tags")}>
                    {detail.tags.map((tag) => (
                      <ScopeChip key={tag.id} href={privateDomain.browseHref(card.mediaType, { tag: tag.id })}>
                        {tag.name}
                      </ScopeChip>
                    ))}
                  </ChipRow>
                </div>
              )}
            </section>
          )}
          {stills.length > 0 && <Stills id="stills" urls={stills} gridClass={s.stills} />}
        </div>
        {(facts.length > 0 || jacket) && (
          <aside className={cn(w.right, s.side)}>
            {facts.length > 0 && <Facts rows={facts} />}
            {jacket && (
              <button type="button" className={s.jacket} onClick={() => setJacketOpen(true)}>
                <img {...imageAttrs(card.coverUrl, SIZES.half)} alt="" loading="lazy" decoding="async" />
                <span>
                  <Expand aria-hidden />
                  {tp("jacket")}
                </span>
              </button>
            )}
          </aside>
        )}
      </div>
      {jacketOpen && <Gallery urls={[card.coverUrl]} start={0} onClose={() => setJacketOpen(false)} />}
      <RelatedRows id="related" src={src} state={related.state} onRetry={related.reload} />
    </>
  );
}
