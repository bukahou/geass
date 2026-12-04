"use client";

/**
 * 私密作品页的头部 (还没点播放) 与播放态。
 *
 *   ┌ 氛围色 (第一张剧照模糊) + 前几张剧照贴右渐隐 ──────────────────────────┐
 *   │ ┌封面┐  AV · 厂牌                                                     │
 *   │ │ ▶  │  主演 A · 主演 B          ← AV 有主演资料时大字是主演名 (每个名字可点), 片名在下面小一号
 *   │ └────┘  片名 (最多三行)          ← 没有主演资料或其它类型: 大字是片名 (超过 26 字小一档)
 *   │         ACHJ-090 · 2024 年 3 月 1 日 · 2 小时 · 1080p                   │
 *   │         [▶ 播放] [+ 追] [♡ 收藏]                                       │
 *   └──────────────────────────────────────────────────────────────────┘
 * ⭐ 封面: 竖版海报类只露封套正面; 横版类 (3D / 短剧) 按原比例显示, 不裁。点封面也是播放。
 * ⭐ 播放态: 头部换成播放器; 有同系列的右边列各卷, 没有但分集的右边是选集。
 * ⭐ 厂牌 / 工作室那一项可点: 维度取自后端资料行的 facetField, ⛔ 不按类型猜。
 */
import Link from "next/link";
import { Fragment, type ReactNode } from "react";
import { ChevronsUp, Play, SkipForward } from "lucide-react";
import { useTranslations } from "next-intl";
import type { MediaDetail } from "@/api/v2/generated/model";
import { Button, useMediaTypeLabel } from "@/components/desk";
import { SIZES, imageAttrs } from "@/components/desk/image";
import { cn } from "@/components/desk/cn";
import type { TypeSource } from "@/components/browse/domain";
import { facetHref } from "@/components/shell/routes";
import { EpisodePanel } from "@/components/work/EpisodePanel";
import { formatDuration, formatReleaseDate } from "@/components/work/format";
import type { Playback } from "@/components/work/usePlayback";
import { VideoPlayer } from "@/components/work/VideoPlayer";
import { WorkActions, type WorkToggles } from "@/components/work/WorkActions";
import { usePlayLabel } from "@/components/work/WorkHero";
import a from "@/components/work/WorkActions.module.css";
import { castHeadline, headlineOf, workTitleOf } from "../cards/cardText";
import { JacketImage } from "../cards/JacketImage";
import { Progress } from "../cards/JacketCard";
import { VolumeList } from "./Volumes";
import s from "./Work.module.css";

interface HeadProps {
  src: TypeSource;
  detail: MediaDetail;
  pb: Playback;
  toggles: WorkToggles;
}

/** 超过这么多字的片名用小一档的字 */
const LONG_TITLE = 26;
/** 头部右边贴几张剧照 */
const STRIP = 4;

function dotted(parts: ReactNode[]): ReactNode[] {
  return parts.filter(Boolean).map((p, i) => (
    <Fragment key={i}>
      {i > 0 && <i className={s.sep} aria-hidden />}
      {typeof p === "string" ? <span>{p}</span> : p}
    </Fragment>
  ));
}

export function WorkHead({ src, detail, pb, toggles }: HeadProps) {
  const t = useTranslations("work");
  const tc = useTranslations("private.card");
  const typeLabel = useMediaTypeLabel();
  const { card, myState } = detail;
  const label = usePlayLabel(detail, pb);
  const playable = detail.episodes.length > 0;
  const stills = detail.stills ?? [];
  const wide = src.card === "wide";
  const makerRow = detail.info?.find((r) => r.facetField && r.value === card.maker);
  const people = castHeadline(card) ? (detail.credits ?? []).filter((c) => c.facetField) : [];
  const resolution = detail.info?.find((r) => r.key === "resolution")?.value ?? detail.sourceResolution;
  const length = pb.multi ? t("meta.eps", { n: card.totalEpisodes && card.totalEpisodes > 1 ? card.totalEpisodes : detail.episodes.length }) : formatDuration(card.durationSeconds, t);
  const progress = pb.resumeAt && myState?.progressPercent ? Math.min(myState.progressPercent, 100) / 100 : undefined;
  return (
    <section className={s.head}>
      <img {...imageAttrs(stills[0] ?? card.coverUrl, SIZES.thumb)} alt="" aria-hidden className={s.amb} />
      {stills.length > 0 && (
        <div className={s.strip}>
          {stills.slice(0, STRIP).map((u) => (
            <img key={u} {...imageAttrs(u, SIZES.half)} alt="" />
          ))}
        </div>
      )}
      <div className={cn(s.in, wide && s.wd)}>
        <button type="button" className={s.poster} onClick={() => pb.play()} disabled={!playable} aria-label={label}>
          {wide ? <img {...imageAttrs(card.coverUrl, SIZES.heroWide)} alt="" /> : <JacketImage url={card.coverUrl} alt={card.title} sizes={SIZES.heroPoster} eager />}
          {playable && (
            <span className={s.go} aria-hidden>
              <Play fill="currentColor" strokeWidth={0} />
            </span>
          )}
          {progress !== undefined && <Progress value={progress} />}
        </button>
        <div className={s.tx}>
          <div className={s.kind}>
            {dotted([typeLabel(card.mediaType), card.maker && makerRow?.facetField ? <Link href={facetHref(card.mediaType, makerRow.facetField, card.maker)}>{card.maker}</Link> : card.maker])}
          </div>
          {people.length > 0 ? (
            <>
              <h1 className={s.by}>
                {people.map((p, i) => (
                  <Fragment key={p.name}>
                    {i > 0 && <i aria-hidden>·</i>}
                    <Link href={facetHref(card.mediaType, p.facetField!, p.name)}>{p.name}</Link>
                  </Fragment>
                ))}
              </h1>
              <p className={s.ti}>{workTitleOf(card)}</p>
            </>
          ) : (
            <h1 className={cn([...headlineOf(card, tc)].length > LONG_TITLE && s.long)}>{headlineOf(card, tc)}</h1>
          )}
          <div className={s.meta}>{dotted([card.code ? <code>{card.code}</code> : null, formatReleaseDate(detail.releaseDate, t), length, resolution ? <em>{resolution}</em> : null])}</div>
          <div className={s.acts}>
            <Button variant="pri" onClick={() => pb.play()} disabled={!playable} className={a.pri}>
              {playable && <Play fill="currentColor" strokeWidth={0} />}
              {label}
            </Button>
            <WorkActions toggles={toggles} dark />
          </div>
          {myState?.progressUnavailable && <p className={s.note}>{t("progressUnavailable")}</p>}
        </div>
      </div>
    </section>
  );
}

export function PlayHead({ src, detail, pb, toggles, seen }: HeadProps & { seen: (num: number) => boolean }) {
  const t = useTranslations("work");
  const tc = useTranslations("private.card");
  const { card, myState } = detail;
  const { current, next, multi } = pb;
  const volumes = detail.volumes ?? [];
  const side = volumes.length > 1 ? "vols" : multi ? "eps" : null;
  const epText = current && multi ? (current.title ? t("epTitled", { ep: current.num, title: current.title }) : t("epN", { ep: current.num })) : null;
  return (
    <section className={cn(s.head, s.play)}>
      <img {...imageAttrs(detail.stills?.[0] ?? card.coverUrl, SIZES.thumb)} alt="" aria-hidden className={s.amb} />
      <div className={cn(s.stage, !side && s.solo)}>
        <div className={s.player}>
          {current && <VideoPlayer key={current.url} src={current.url} target={pb.target} startAt={pb.startAt} onEnded={next ? () => pb.play(next.num) : undefined} />}
        </div>
        {side === "vols" && <VolumeList volumes={volumes} current={card.mediaId} shape={src.card} />}
        {side === "eps" && <EpisodePanel episodes={detail.episodes} current={current?.num} seen={seen} resumeEp={pb.resumeEp} resumeAt={pb.resumeAt} completed={card.isCompleted} onPick={pb.play} />}
      </div>
      {myState?.progressUnavailable && <p className={s.note}>{t("progressUnavailable")}</p>}
      <div className={s.bar}>
        <div className={s.what}>
          <b>{headlineOf(card, tc)}</b>
          {card.code && <code>{card.code}</code>}
          {epText && <span>{epText}</span>}
        </div>
        <div className={s.barActs}>
          {next && (
            <Button size="sm" className={a.dark} onClick={() => pb.play(next.num)}>
              <SkipForward />
              {t("nextEp")}
            </Button>
          )}
          <WorkActions toggles={toggles} dark size="sm" />
          <Button size="sm" className={a.dark} onClick={pb.stop}>
            <ChevronsUp />
            {t("closePlayer")}
          </Button>
        </div>
      </div>
    </section>
  );
}

/** 加载中: 与头部同形同高的深色底 + 封面与字的位置 (⛔ 不出转圈) */
export function WorkHeadSkeleton() {
  return (
    <section className={s.head} aria-hidden>
      <div className={s.in}>
        <i className={cn(s.sk, s.skPoster)} />
        <div className={s.tx}>
          <i className={s.sk} style={{ width: "22%", height: 14 }} />
          <i className={s.sk} style={{ width: "54%", height: 56, marginTop: 16 }} />
          <i className={s.sk} style={{ width: "36%", height: 16, marginTop: 20 }} />
        </div>
      </div>
    </section>
  );
}
