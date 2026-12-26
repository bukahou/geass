"use client";

/**
 * 播放器右边的选集 (只在播放时出现) —— 有分集标题就列表 (01 标题), 没有就 5 列数字格。
 * ⭐ 正在放的那一集高亮; 看过的变淡并标「看过」; 看到一半的写到几分几秒, 点它就从那里接着放 —— 都看每一集自己的记录。打开 / 换集时滚到当前集。
 * ⭐ 固定高度 (与播放器等高), 超出自己滚。
 */
import { useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import type { Episode } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { clockText, episodeLabel } from "./format";
import { myEpisode, type SavedEpisodes } from "./startPoint";
import s from "./PlayStage.module.css";

interface EpisodePanelProps {
  episodes: Episode[];
  current?: number;
  /** 上次看到、还没看完的那一集与位置 */
  resumeEp?: number;
  resumeAt?: number;
  saved?: SavedEpisodes;
  /** 作品是否已完结 (卡片的 isCompleted); 不知道就不写 */
  completed?: boolean;
  onPick: (num: number) => void;
}

export function EpisodePanel({ episodes, current, resumeEp, resumeAt, saved, completed, onPick }: EpisodePanelProps) {
  const t = useTranslations("work");
  const list = useRef<HTMLDivElement>(null);
  const titled = episodes.some((e) => e.title);
  useEffect(() => {
    list.current?.querySelector<HTMLElement>("[aria-current='true']")?.scrollIntoView({ block: "nearest" });
  }, [current]);
  return (
    <aside className={s.eps} aria-label={t("nav.episodes")}>
      <div className={s.epsH}>
        <b>{t("nav.episodes")}</b>
        <span>{episodes.length}</span>
        {completed !== undefined && <em>{t(completed ? "completed" : "airing")}</em>}
      </div>
      <div ref={list} className={cn(s.list, !titled && s.grid)}>
        {episodes.map((e) => {
          const mine = myEpisode(e, saved);
          const seenTo = mine.resumeSeconds ?? (e.num === resumeEp ? resumeAt : undefined);
          return (
            <button
              key={e.num}
              type="button"
              aria-current={e.num === current ? "true" : undefined}
              className={cn(mine.isCompleted && s.seen)}
              onClick={() => onPick(e.num)}
              title={e.title ?? t("epN", { ep: e.num })}
            >
              <span className={s.n}>{titled ? episodeLabel(e.num) : e.num}</span>
              {titled && <span className={s.t}>{e.title ?? t("epN", { ep: e.num })}</span>}
              {titled && <span className={s.st}>{seenTo ? clockText(seenTo) : mine.isCompleted ? t("seen") : ""}</span>}
            </button>
          );
        })}
      </div>
    </aside>
  );
}
