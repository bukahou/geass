"use client";

/**
 * 「这一系列」—— 详情的 volumes (后端给: 同系列全部各卷, 卷号正序, 含本卷)。
 *   VolumeRow   作品页左列: 各卷的小海报横排, 本卷描边
 *   VolumeList  播放态右边: 各卷一行 (小图 · 第几卷 · 年月 · 片长), 点了接着在播放态打开那一卷
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import type { MediaCard } from "@/api/v2/generated/model";
import { SIZES, imageAttrs } from "@/components/desk/image";
import { cn } from "@/components/desk/cn";
import type { CardShape } from "@/components/browse/domain";
import { workHref } from "@/components/shell/routes";
import { formatDuration } from "@/components/work/format";
import w from "@/components/work/WorkBody.module.css";
import { JacketImage } from "../cards/JacketImage";
import s from "./Work.module.css";

function Thumb({ card, shape }: { card: MediaCard; shape?: CardShape }) {
  return shape === "wide" ? <img {...imageAttrs(card.coverUrl, SIZES.thumb)} alt="" loading="lazy" /> : <JacketImage url={card.coverUrl} sizes={SIZES.thumb} />;
}

function useVolumeName() {
  const t = useTranslations("private.card");
  return (v: MediaCard) => (v.volume !== undefined ? t("volumeN", { n: v.volume }) : v.title);
}

export function VolumeRow({ id, series, volumes, current, shape }: { id: string; series?: string; volumes: MediaCard[]; current: number; shape?: CardShape }) {
  const t = useTranslations("private.work");
  const name = useVolumeName();
  return (
    <section id={id} className={w.blk}>
      <div className={w.blkH}>
        <h2>{t("volumes")}</h2>
        <span>{[series, t("volumesN", { n: volumes.length })].filter(Boolean).join(" · ")}</span>
      </div>
      <div className={cn(s.vols, shape === "wide" && s.volsWide)}>
        {volumes.map((v) => (
          <Link key={v.mediaId} href={workHref(v.mediaType, v.mediaId)} className={cn(v.mediaId === current && s.cur)} aria-current={v.mediaId === current ? "page" : undefined}>
            <span className={s.vthumb}>
              <Thumb card={v} shape={shape} />
            </span>
            <b>{name(v)}</b>
            <small>{v.releaseDate?.slice(0, 7).replace("-", ".")}</small>
          </Link>
        ))}
      </div>
    </section>
  );
}

export function VolumeList({ volumes, current, shape }: { volumes: MediaCard[]; current: number; shape?: CardShape }) {
  const t = useTranslations("private.work");
  const tw = useTranslations("work");
  const name = useVolumeName();
  return (
    <aside className={s.vlist}>
      <div className={s.vlistH}>
        <b>{t("volumes")}</b>
        <span>{t("volumesN", { n: volumes.length })}</span>
      </div>
      <ol>
        {volumes.map((v) => (
          <li key={v.mediaId}>
            <Link href={workHref(v.mediaType, v.mediaId, { play: true })} className={cn(v.mediaId === current && s.cur)} aria-current={v.mediaId === current ? "page" : undefined}>
              <span className={cn(s.lthumb, shape === "wide" && s.lthumbWide)}>
                <Thumb card={v} shape={shape} />
              </span>
              <span>
                <b>{name(v)}</b>
                <small>{[v.releaseDate?.slice(0, 7).replace("-", "."), formatDuration(v.durationSeconds, tw)].filter(Boolean).join(" · ")}</small>
              </span>
            </Link>
          </li>
        ))}
      </ol>
    </aside>
  );
}
