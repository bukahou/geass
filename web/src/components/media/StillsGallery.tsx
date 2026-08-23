"use client";

/**
 * 剧照画廊: 横滑缩略条 + 点击放大的全屏查看层 (← → 切换, ESC 关闭)。
 *
 * 只消费后端拼好的完整 URL 列表, 不知道也不关心 "stills/jp-N.jpg" 这类路径约定。
 * 查看层挂在 z-[70] (高于详情弹窗的 z-50), 键盘事件用 capture 阶段拦截,
 * 否则 ESC 会同时被外层详情弹窗收到 → 两层一起关。
 */
import Image from "next/image";
import { useCallback, useEffect, useState } from "react";
import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { useTranslations } from "next-intl";

interface StillsGalleryProps {
  urls: string[];
  /** 图片 alt 用的作品标题 */
  title: string;
}

export function StillsGallery({ urls, title }: StillsGalleryProps) {
  const t = useTranslations("detail");
  const [viewing, setViewing] = useState<number | null>(null);

  const total = urls.length;
  const prev = useCallback(() => setViewing((i) => (i === null ? null : (i + total - 1) % total)), [total]);
  const next = useCallback(() => setViewing((i) => (i === null ? null : (i + 1) % total)), [total]);
  const close = useCallback(() => setViewing(null), []);

  useEffect(() => {
    if (viewing === null) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") close();
      else if (e.key === "ArrowLeft") prev();
      else if (e.key === "ArrowRight") next();
      else return;
      // capture 阶段拦下, 不让外层详情弹窗的 ESC 监听再收到
      e.stopImmediatePropagation();
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [viewing, close, prev, next]);

  if (total === 0) return null;

  return (
    <>
      {/* 缩略条 */}
      <div className="flex gap-2 overflow-x-auto pb-1 scrollbar-none">
        {urls.map((url, i) => (
          <button
            key={url}
            onClick={() => setViewing(i)}
            className="relative shrink-0 w-32 aspect-[3/2] rounded-md overflow-hidden bg-gray-100 dark:bg-gray-900
                       ring-1 ring-black/5 dark:ring-white/10 hover:ring-violet-400 transition-shadow"
            aria-label={t("stillsLightbox", { current: i + 1, total })}
          >
            <Image src={url} alt={`${title} ${i + 1}`} fill className="object-cover" sizes="128px" />
          </button>
        ))}
      </div>

      {/* 全屏查看层 */}
      {viewing !== null && (
        <div
          className="fixed inset-0 z-[70] bg-black/95 flex items-center justify-center select-none"
          onClick={close}
        >
          <div className="relative w-full h-full max-w-6xl" onClick={(e) => e.stopPropagation()}>
            <Image
              src={urls[viewing]}
              alt={`${title} ${viewing + 1}`}
              fill
              className="object-contain"
              sizes="100vw"
              priority
            />
          </div>

          <button
            onClick={close}
            className="absolute top-4 right-4 p-2 rounded-full bg-white/10 hover:bg-white/25 text-white transition-colors"
            aria-label={t("close")}
          >
            <X className="w-6 h-6" />
          </button>

          {total > 1 && (
            <>
              <button
                onClick={(e) => { e.stopPropagation(); prev(); }}
                className="absolute left-3 top-1/2 -translate-y-1/2 p-2 rounded-full bg-white/10 hover:bg-white/25 text-white transition-colors"
                aria-label="previous"
              >
                <ChevronLeft className="w-7 h-7" />
              </button>
              <button
                onClick={(e) => { e.stopPropagation(); next(); }}
                className="absolute right-3 top-1/2 -translate-y-1/2 p-2 rounded-full bg-white/10 hover:bg-white/25 text-white transition-colors"
                aria-label="next"
              >
                <ChevronRight className="w-7 h-7" />
              </button>
            </>
          )}

          <span className="absolute bottom-4 left-1/2 -translate-x-1/2 text-sm text-white/70 tabular-nums">
            {t("stillsLightbox", { current: viewing + 1, total })}
          </span>
        </div>
      )}
    </>
  );
}
