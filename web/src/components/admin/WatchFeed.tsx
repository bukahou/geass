"use client";

/** 最近观看: 封面 · 作品名 / 类型 · 谁 · 看了多久 / 什么时候。私密作品按顶栏的开关隐藏标题与封面。 */
import Link from "next/link";
import type { AdminWatchedWork } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { durationText, momentText, whenText } from "./format";
import { usePrivateDisplay } from "./shell/privateDisplay";
import { WorkThumb } from "./WorkThumb";
import s from "./WatchFeed.module.css";

export function WatchFeed({ works, now }: { works: AdminWatchedWork[]; now: string }) {
  const typeLabel = useMediaTypeLabel();
  const shown = usePrivateDisplay((st) => st.shown);
  if (works.length === 0) return <p className={s.empty}>最近没有人看</p>;
  return (
    <ul className={s.feed}>
      {works.map((w) => {
        const hidden = w.private && !shown;
        const name = hidden ? `已隐藏 · #${w.mediaId}` : w.title;
        return (
          <li key={`${w.mediaType}:${w.mediaId}:${w.userName}:${w.watchedAt}`}>
            <WorkThumb mediaType={w.mediaType} coverUrl={w.coverUrl} hidden={hidden} />
            <div>
              {name === undefined ? (
                <b className={s.gone}>已不在片库 · #{w.mediaId}</b>
              ) : (
                <Link href={workHref(w.mediaType, w.mediaId)}>
                  <b>{name}</b>
                </Link>
              )}
              <small>
                {typeLabel(w.mediaType)}
                {w.userName && ` · ${w.userName}`}
              </small>
            </div>
            <div className={s.end}>
              <b>{durationText(w.seconds)}</b>
              <small>
                <time dateTime={w.watchedAt} title={momentText(w.watchedAt)}>
                  {whenText(w.watchedAt, now)}
                </time>
              </small>
            </div>
          </li>
        );
      })}
    </ul>
  );
}
