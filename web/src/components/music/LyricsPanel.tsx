"use client";

/**
 * 歌词面板 —— 播放条上方弹出, 当前一句高亮并自动滚到中间。
 *
 * ⭐ 当前一句用琥珀: "正在进行"的事。
 * ⚠️ 没有时间戳的歌词按纯文本显示, ⛔ 不假装它能滚动 (见 lrc.ts)。
 * ⚠️ 用户手动滚动时暂停自动滚动 3 秒 —— 否则想往回看一句时会被每 250ms 的 timeupdate 拽回去。
 */
import { useEffect, useMemo, useRef } from "react";
import { X } from "lucide-react";
import { useTranslations } from "next-intl";
import { cn } from "@/components/desk/cn";
import { activeLine, parseLrc } from "./lrc";

export function LyricsPanel({ lyrics, time, onClose }: { lyrics: string; time: number; onClose: () => void }) {
  const t = useTranslations("music.player");
  const { lines, timed } = useMemo(() => parseLrc(lyrics), [lyrics]);
  const current = timed ? activeLine(lines, time) : -1;
  const box = useRef<HTMLDivElement>(null);
  const userScrolledAt = useRef(0);

  useEffect(() => {
    const el = box.current;
    if (!el || current < 0 || Date.now() - userScrolledAt.current < 3000) return;
    const row = el.querySelector<HTMLElement>(`[data-line="${current}"]`);
    row?.scrollIntoView({ block: "center", behavior: "smooth" });
  }, [current]);

  return (
    <div className="fixed inset-x-0 bottom-[calc(7.5rem+env(safe-area-inset-bottom))] z-30 mx-auto max-w-xl px-4 min-[600px]:bottom-20">
      <div className="relative rounded-card border-[0.5px] border-line bg-raised shadow-lg">
        <button
          type="button"
          onClick={onClose}
          aria-label={t("closeLyrics")}
          className="absolute right-2 top-2 rounded-full p-1.5 text-muted hover:bg-sunken hover:text-ink"
        >
          <X className="size-4" />
        </button>
        <div
          ref={box}
          onWheel={() => (userScrolledAt.current = Date.now())}
          onTouchMove={() => (userScrolledAt.current = Date.now())}
          className="max-h-[50vh] overflow-y-auto px-6 py-8 text-center"
        >
          {lines.map((line, i) => (
            <p
              key={`${i}-${line.time}`}
              data-line={i}
              className={cn(
                "py-1.5 text-row-title leading-relaxed transition-colors",
                i === current ? "font-semibold text-accent-text" : "text-muted",
              )}
            >
              {line.text || " "}
            </p>
          ))}
        </div>
      </div>
    </div>
  );
}
