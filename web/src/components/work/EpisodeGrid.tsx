"use client";

/**
 * 头图下面的「选集」(还没播放时; 播放时选集在播放器右边, 这里不重复)。
 *
 * ⭐ 有分集标题 ⇒ 带标题的格子 (大集号 + 标题); 没有 ⇒ 数字格。
 * ⭐ 看过的打勾变淡; 上次看到、没看完的那一集描强调色的边, 写到几分几秒, 底下一条进度。
 * ⭐ 「看过」「看到哪」都看每一集自己的记录, ⛔ 不按集号推 —— 直接跳到第 5 集的人没看过前 4 集。看到一半的点了就从那里接着放。
 */
import { Check, ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import type { Episode } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { clockText, episodeLabel } from "./format";
import { myEpisode } from "./startPoint";
import type { Playback } from "./usePlayback";
import s from "./WorkBody.module.css";

interface EpisodeGridProps {
  id: string;
  episodes: Episode[];
  pb: Playback;
  /** 底下那条进度 (0–100), 后端给的; 没有就不画 */
  progressPercent?: number;
  /** 「28 集 · 已完结」 */
  summary: string;
}

export function EpisodeGrid({ id, episodes, pb, progressPercent, summary }: EpisodeGridProps) {
  const t = useTranslations("work");
  const titled = episodes.some((e) => e.title);
  return (
    <section id={id} className={s.blk}>
      <div className={s.blkH}>
        <h2>{t("nav.episodes")}</h2>
        <span>{summary}</span>
        {pb.resumeEp !== undefined && (
          <button type="button" className={s.blkMore} onClick={() => pb.play(pb.resumeEp)}>
            {t("resumeEp", { ep: pb.resumeEp })}
            <ChevronRight />
          </button>
        )}
      </div>
      <ol className={cn(s.epg, !titled && s.num)}>
        {episodes.map((e) => {
          const cur = e.num === pb.resumeEp;
          const mine = myEpisode(e, pb.saved);
          const done = !cur && !!mine.isCompleted;
          const seenTo = mine.resumeSeconds ?? (cur ? pb.resumeAt : undefined);
          return (
            <li key={e.num} className={cn(cur && s.cur, done && s.seen)}>
              <button type="button" onClick={() => pb.play(e.num)} aria-label={e.title ? t("epTitled", { ep: e.num, title: e.title }) : t("epN", { ep: e.num })}>
                <span className={s.n}>{episodeLabel(e.num)}</span>
                {titled && <span className={s.t}>{e.title ?? t("epN", { ep: e.num })}</span>}
                {seenTo ? <span className={s.st}>{t("watchedTo", { time: clockText(seenTo) })}</span> : null}
                {done && (
                  <span className={s.st} aria-label={t("seen")}>
                    <Check />
                  </span>
                )}
                {cur && progressPercent ? (
                  <span className={s.pg} aria-hidden>
                    <i style={{ width: `${Math.min(progressPercent, 100)}%` }} />
                  </span>
                ) : null}
              </button>
            </li>
          );
        })}
      </ol>
    </section>
  );
}
