"use client";

/**
 * 选集 —— 两位集号的格子。
 * ⭐ 正在放的那一集用琥珀标出: 琥珀只给"正在进行"的事, 这里正是 (iOS 同款纪律)。
 */
import type { Episode } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { episodeLabel } from "./format";

export function EpisodeGrid({
  episodes,
  current,
  onPick,
}: {
  episodes: Episode[];
  current: number | null;
  onPick: (num: number) => void;
}) {
  return (
    <ul className="grid grid-cols-[repeat(auto-fill,minmax(52px,1fr))] gap-2">
      {episodes.map((ep) => {
        const active = ep.num === current;
        return (
          <li key={ep.num}>
            <button
              type="button"
              onClick={() => onPick(ep.num)}
              aria-current={active ? "true" : undefined}
              title={ep.title}
              className={cn(
                "w-full rounded-panel border-[0.5px] py-2 font-mono text-numeric transition-colors",
                active
                  ? "border-accent bg-accent-soft font-semibold text-accent-text"
                  : "border-line bg-raised text-ink hover:bg-sunken",
              )}
            >
              {episodeLabel(ep.num)}
            </button>
          </li>
        );
      })}
    </ul>
  );
}
