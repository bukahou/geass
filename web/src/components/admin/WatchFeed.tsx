"use client";

/** 最近观看: 封面 · 作品名 / 类型 · 谁 · 看了多久 / 什么时候。点一条打开那部作品的侧板, 点人名打开那个人的。私密作品按顶栏的开关隐藏标题与封面。 */
import type { AdminWatchedWork } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { durationText } from "./format";
import { OpenUserLink, OpenWorkLink, useOpenHref, useRowLink } from "./OpenWorkLink";
import { hiddenName, useHidden } from "./workName";
import { When } from "./When";
import { WorkThumb } from "./WorkThumb";
import s from "./WatchFeed.module.css";

export function WatchFeed({ works, now, withUser = true }: { works: AdminWatchedWork[]; now: string; /** 只列一个人的时不写人名 */ withUser?: boolean }) {
  const typeLabel = useMediaTypeLabel();
  const isHidden = useHidden();
  const open = useOpenHref();
  const rowLink = useRowLink();
  if (works.length === 0) return <p className={s.empty}>最近没有人看</p>;
  return (
    <ul className={s.feed}>
      {works.map((w) => {
        const hidden = isHidden(w.private);
        const gone = w.title === undefined;
        return (
          <li
            key={`${w.mediaType}:${w.mediaId}:${w.userId ?? w.userName}:${w.watchedAt}`}
            className={gone ? undefined : s.openable}
            onClick={gone ? undefined : rowLink(open(w.mediaType, w.mediaId), { scroll: false })}
          >
            <WorkThumb mediaType={w.mediaType} coverUrl={w.coverUrl} hidden={hidden} />
            <div>
              {gone ? (
                <b className={s.gone}>已不在片库 · #{w.mediaId}</b>
              ) : (
                <OpenWorkLink mediaType={w.mediaType} mediaId={w.mediaId}>
                  <b>{hidden ? hiddenName(w.mediaId) : w.title}</b>
                </OpenWorkLink>
              )}
              <small>
                {typeLabel(w.mediaType)}
                {withUser && w.userName && (
                  <>
                    {" · "}
                    <OpenUserLink userId={w.userId}>{w.userName}</OpenUserLink>
                  </>
                )}
              </small>
            </div>
            <div className={s.end}>
              <b>{durationText(w.seconds)}</b>
              <small>
                <When at={w.watchedAt} now={now} />
              </small>
            </div>
          </li>
        );
      })}
    </ul>
  );
}
