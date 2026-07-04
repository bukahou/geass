"use client";

/**
 * 同步滚动歌词面板 (网易云式)。
 * - LRC 带时间轴: 当前行高亮放大 + 自动滚动居中 + 点击行 seek
 * - 纯文本: 静态整段展示 (降级)
 * - 无歌词: "未收录"
 */
import { useMemo, useEffect, useRef } from "react";
import { useLocale } from "next-intl";
import { parseLyrics, activeLyricIndex } from "@/utils/lrcParser";

interface LyricsPanelProps {
  lyrics?: string | null;
  currentTime: number;
  onSeek?: (seconds: number) => void;
}

export function LyricsPanel({ lyrics, currentTime, onSeek }: LyricsPanelProps) {
  const locale = useLocale();
  const zh = locale === "zh";
  const containerRef = useRef<HTMLDivElement>(null);

  const parsed = useMemo(() => parseLyrics(lyrics), [lyrics]);
  const activeIndex = parsed?.synced ? activeLyricIndex(parsed.lines, currentTime) : -1;

  // 当前行滚动居中 (手动算 scrollTop, 不用 scrollIntoView 避免带动页面滚动)
  useEffect(() => {
    const container = containerRef.current;
    if (!container || activeIndex < 0) return;
    const lineEl = container.querySelector<HTMLElement>(`[data-lyric-index="${activeIndex}"]`);
    if (!lineEl) return;
    container.scrollTo({
      top: lineEl.offsetTop - container.clientHeight / 2 + lineEl.clientHeight / 2,
      behavior: "smooth",
    });
  }, [activeIndex]);

  if (!parsed) {
    return (
      <div className="flex items-center justify-center h-full text-white/40 text-xl">
        {zh ? "未收录" : "歌詞なし"}
      </div>
    );
  }

  // 纯文本降级: 静态展示
  if (!parsed.synced) {
    return (
      <div ref={containerRef} className="h-full overflow-y-auto scrollbar-none">
        <div className="text-white/80 leading-relaxed text-center lg:text-left text-lg space-y-2">
          {parsed.lines.map((l, i) => (
            <p key={i}>{l.text}</p>
          ))}
        </div>
      </div>
    );
  }

  // LRC 同步滚动 (Apple Music 式: 距当前行越远越透明+轻微模糊, 当前行放大加粗)
  return (
    <div ref={containerRef} className="h-full overflow-y-auto scrollbar-none py-[40%]">
      <div className="space-y-2 text-center lg:text-left">
        {parsed.lines.map((l, i) => {
          const distance = activeIndex < 0 ? 99 : Math.abs(i - activeIndex);
          return (
            <p
              key={`${l.time}-${i}`}
              data-lyric-index={i}
              onClick={() => onSeek?.(l.time)}
              className={`cursor-pointer transition-all duration-500 leading-relaxed py-1 origin-left
                hover:!text-white/80 hover:!blur-none
                ${lyricLineClass(distance)}`}
            >
              {l.text}
            </p>
          );
        })}
      </div>
    </div>
  );
}

/** 按与当前行的距离分级: 当前行突出, 越远越透明并轻微模糊 (Apple Music 式) */
function lyricLineClass(distance: number): string {
  if (distance === 0) {
    return "text-white text-2xl font-bold scale-[1.03] drop-shadow-[0_0_12px_rgba(255,255,255,0.25)]";
  }
  if (distance === 1) return "text-white/45 text-lg";
  if (distance === 2) return "text-white/30 text-lg blur-[0.6px]";
  return "text-white/[0.18] text-lg blur-[1px]";
}
