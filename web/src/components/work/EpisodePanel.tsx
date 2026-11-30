"use client";

/**
 * 选集面板 —— 有分集标题就列表 (01 标题), 没有就 5 列编号格子。
 * ⭐ 当前集用强调色 ("正在进行"); 看过的集变淡; 打开时滚到当前集; 固定高度, 超出自己滚。
 * ⭐ 「看到 EP x」只在有真实记录时出现, ⛔ 不把默认的第一集说成"看到"。
 */
import { useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import type { Episode } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { episodeLabel } from "./format";
import s from "./Work.module.css";

export function EpisodePanel({
  episodes,
  current,
  watched,
  playing,
  completed,
  onPick,
}: {
  episodes: Episode[];
  current: number | null;
  /** 观看记录里的集号 (没有记录 / 访客为 null) */
  watched: number | null;
  playing: boolean;
  /** 作品是否已完结 (卡片的 isCompleted); 不知道就不写 */
  completed?: boolean;
  onPick: (num: number) => void;
}) {
  const t = useTranslations("work");
  const list = useRef<HTMLDivElement>(null);
  const titled = episodes.some((e) => e.title);
  useEffect(() => {
    list.current?.querySelector<HTMLElement>("[aria-current='true']")?.scrollIntoView({ block: "nearest" });
  }, [current]);
  return (
    <aside className={s.eps} aria-label={t("episodes")}>
      <div className={s.epsH}>
        <b>{t("episodes")}</b>
        <span>{episodes.length}</span>
        {playing && current !== null ? (
          <em>{t("nowPlaying", { ep: episodeLabel(current) })}</em>
        ) : watched !== null ? (
          <em>{t("resumeAt", { ep: episodeLabel(watched) })}</em>
        ) : completed !== undefined ? (
          <em style={{ color: "rgba(255,255,255,.6)" }}>{t(completed ? "completed" : "airing")}</em>
        ) : null}
      </div>
      <div ref={list} className={cn(s.list, !titled && s.grid)}>
        {episodes.map((e) => (
          <button
            key={e.num}
            type="button"
            aria-current={e.num === current ? "true" : undefined}
            className={cn(watched !== null && e.num < watched && s.seen)}
            onClick={() => onPick(e.num)}
            title={e.title}
          >
            <span className={s.n}>{episodeLabel(e.num)}</span>
            {titled && <span className={s.t}>{e.title}</span>}
            {titled && <span />}
          </button>
        ))}
      </div>
    </aside>
  );
}
