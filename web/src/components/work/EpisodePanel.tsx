"use client";

/**
 * 选集面板 (播放页右栏) —— 有分集标题就列表 (01 标题 时长), 没有就 5 列编号格子。
 * ⭐ 当前集琥珀底 (琥珀只给"正在进行"的事); 打开时滚到当前集; 固定高度, 超出自己滚。
 */
import { useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import type { Episode } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { episodeLabel } from "./format";

/** watched = 观看记录里的集号 (没有记录 / 访客为 null) —— 「看到 EP x」只在有真实记录时出现, ⛔ 不把默认的第一集说成"看到" */
export function EpisodePanel({ episodes, current, watched, playing, onPick }: { episodes: Episode[]; current: number | null; watched: number | null; playing: boolean; onPick: (num: number) => void }) {
  const t = useTranslations("work");
  const list = useRef<HTMLDivElement>(null);
  const titled = episodes.some((e) => e.title);
  useEffect(() => {
    list.current?.querySelector<HTMLElement>("[aria-current='true']")?.scrollIntoView({ block: "nearest" });
  }, [current]);
  return (
    <section className="w-panel lift">
      <header className="w-panel-head">
        <h2>{t("episodes")}</h2>
        <span className="font-mono text-numeric text-faint">{episodes.length}</span>
        <span className="flex-1" />
        {playing && current !== null ? (
          <span className="text-card-sub text-accent-text">{t("nowPlaying", { ep: episodeLabel(current) })}</span>
        ) : (
          watched !== null && <span className="text-card-sub text-accent-text">{t("resumeAt", { ep: episodeLabel(watched) })}</span>
        )}
      </header>
      <div ref={list} className={cn("ep-list", !titled && "grid")}>
        {episodes.map((e) => (
          <button key={e.num} type="button" aria-current={e.num === current ? "true" : undefined} onClick={() => onPick(e.num)} title={e.title}>
            <span className="n">{episodeLabel(e.num)}</span>
            {titled && <span className="tt">{e.title}</span>}
          </button>
        ))}
      </div>
    </section>
  );
}
