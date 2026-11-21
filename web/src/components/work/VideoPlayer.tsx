"use client";

/**
 * 播放器 —— 浏览器原生 <video> 控件 + hls.js。
 *
 * ⭐ 为什么用原生控件: 键盘操作、全屏、画中画、倍速、读屏都是浏览器现成的,
 *   自绘控件要把这些重做一遍, 而且每个都容易做得比原生差。
 * ⚠️ HLS 的两条路 (Safari 原生 / 其余浏览器按需加载 hls.js) 与出错恢复都在 attachStream ——
 *   与全站音频播放条共用一份。⛔ 不要在这里再 import hls.js: 静态 import 会让每个作品页
 *   多下载约 156 KB (gz), 连根本用不到它的 Safari 也要下。
 * ⭐ 恢复不了的错误显示「加载失败 + 重试」—— 之前出错时播放器静默卡住, 用户不知道发生了什么。
 * ⭐ 地址是后端拼好的完整 m3u8 URL, 这里只消费, ⛔ 不拼路径。
 */
import { useEffect, useRef, useState } from "react";
import { RotateCw } from "lucide-react";
import { useTranslations } from "next-intl";
import { attachStream } from "./attachStream";
import { usePlaybackReporter, type PlaybackTarget } from "./usePlaybackReporter";

interface VideoPlayerProps {
  src: string;
  /** 上报目标; null = 这次播放不上报 (进度取不到时, 免得覆盖库里的真实位置) */
  target: PlaybackTarget | null;
  /** 续播起点 (秒); 0 或缺省 = 从头 */
  startAt?: number;
  onEnded?: () => void;
}

export function VideoPlayer({ src, target, startAt, onEnded }: VideoPlayerProps) {
  const t = useTranslations("work");
  const video = useRef<HTMLVideoElement>(null);
  const [failed, setFailed] = useState(false);
  // 点「重试」= 重新挂一次音源
  const [attempt, setAttempt] = useState(0);
  usePlaybackReporter(video, target);

  useEffect(() => {
    const el = video.current;
    if (!el) return;
    setFailed(false);

    const seek = () => {
      // ⚠️ 离结尾不到 5 秒的续播点等于"已经看完", 从头放 —— 否则一打开就直接结束
      if (startAt && startAt > 0 && Number.isFinite(el.duration) && startAt < el.duration - 5) {
        el.currentTime = startAt;
      }
      // 用户是点了"播放"才来到这里的, 浏览器的自动播放策略一般会放行; 被拦了就等用户自己点
      el.play().catch(() => {});
    };
    el.addEventListener("loadedmetadata", seek, { once: true });
    const detach = attachStream(el, src, { onFatal: () => setFailed(true) });

    return () => {
      el.removeEventListener("loadedmetadata", seek);
      detach();
    };
  }, [src, startAt, attempt]);

  return (
    <div className="relative h-full">
      <video
        ref={video}
        controls
        playsInline
        onEnded={onEnded}
        className="aspect-video w-full rounded-panel bg-black"
      />
      {failed && (
        <div role="alert" className="absolute inset-0 flex flex-col items-center justify-center gap-3 rounded-panel bg-black/80 text-white">
          <p className="text-row-title">{t("playFailed")}</p>
          <button
            type="button"
            onClick={() => setAttempt((n) => n + 1)}
            className="inline-flex items-center gap-1.5 rounded-full bg-white/15 px-4 py-1.5 text-caption hover:bg-white/25"
          >
            <RotateCw className="size-4" />
            {t("retry")}
          </button>
        </div>
      )}
    </div>
  );
}
