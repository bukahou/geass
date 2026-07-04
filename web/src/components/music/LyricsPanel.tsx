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

  // LRC 同步滚动
  return (
    <div ref={containerRef} className="h-full overflow-y-auto scrollbar-none py-[40%]">
      <div className="space-y-1 text-center lg:text-left">
        {parsed.lines.map((l, i) => {
          const isActive = i === activeIndex;
          return (
            <p
              key={`${l.time}-${i}`}
              data-lyric-index={i}
              onClick={() => onSeek?.(l.time)}
              className={`cursor-pointer transition-all duration-300 leading-relaxed py-1.5
                ${
                  isActive
                    ? "text-white text-xl font-semibold scale-[1.02] origin-left"
                    : "text-white/40 text-lg hover:text-white/70"
                }`}
            >
              {l.text}
            </p>
          );
        })}
      </div>
    </div>
  );
}
