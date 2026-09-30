"use client";

/**
 * 播放器 —— 浏览器原生 <video> 控件 + hls.js。
 *
 * ⭐ 为什么用原生控件: 键盘操作、全屏、画中画、倍速、读屏都是浏览器现成的,
 *   自绘控件要把这些重做一遍, 而且每个都容易做得比原生差。
 * ⚠️ HLS 的两条路: Safari 原生支持 m3u8 直接给 src; 其余浏览器走 hls.js (MSE)。
 *   ⛔ 顺序不能反 —— Safari 上也能跑 hls.js, 但原生的更省电、更稳。
 * ⭐ 地址是后端拼好的完整 m3u8 URL (设计原则 #11), 这里只消费, ⛔ 不拼路径。
 */
import { useEffect, useRef } from "react";
import Hls from "hls.js";
import { usePlaybackReporter, type PlaybackTarget } from "./usePlaybackReporter";

interface VideoPlayerProps {
  src: string;
  target: PlaybackTarget;
  /** 续播起点 (秒); 0 或缺省 = 从头 */
  startAt?: number;
  onEnded?: () => void;
}

export function VideoPlayer({ src, target, startAt, onEnded }: VideoPlayerProps) {
  const video = useRef<HTMLVideoElement>(null);
  usePlaybackReporter(video, target);

  useEffect(() => {
    const el = video.current;
    if (!el) return;
    let hls: Hls | null = null;

    const seek = () => {
      // ⚠️ 离结尾不到 5 秒的续播点等于"已经看完", 从头放 —— 否则一打开就直接结束
      if (startAt && startAt > 0 && Number.isFinite(el.duration) && startAt < el.duration - 5) {
        el.currentTime = startAt;
      }
      // 用户是点了"播放"才来到这里的, 浏览器的自动播放策略一般会放行; 被拦了就等用户自己点
      el.play().catch(() => {});
    };
    el.addEventListener("loadedmetadata", seek, { once: true });

    if (el.canPlayType("application/vnd.apple.mpegurl")) {
      el.src = src;
    } else if (Hls.isSupported()) {
      hls = new Hls();
      hls.loadSource(src);
      hls.attachMedia(el);
    } else {
      el.src = src; // 两条路都不通时交给浏览器, 至少会显示它自己的"无法播放"
    }

    return () => {
      el.removeEventListener("loadedmetadata", seek);
      hls?.destroy();
      el.removeAttribute("src");
      el.load();
    };
  }, [src, startAt]);

  return (
    <video
      ref={video}
      controls
      playsInline
      onEnded={onEnded}
      className="aspect-video w-full rounded-panel bg-black"
    />
  );
}
