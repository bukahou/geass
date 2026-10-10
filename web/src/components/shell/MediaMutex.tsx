"use client";

/**
 * 媒体互斥 —— 同一时间只允许一个在出声 (2026-10-10 用户: 音乐与视频必须互阻)。
 *
 * ⭐ 挂在 document 上用捕获阶段听 play (媒体的 play 事件不冒泡, 但捕获阶段收得到):
 *   任何 <audio>/<video> 开始播放 → 其余正在播放的全部暂停, 并 toast 告诉用户。
 *   不按"哪个播放器"写分支 —— 以后再加播放器自动遵守, ⛔ 不用改这里。
 * ⚠️ 只暂停不销毁: 被打断的一方保留进度, 切回去点播放从原处继续。
 *   音乐被暂停时, 播放条自己的 onPause 会把 store 的 playing 置 false, 状态不会错位。
 */
import { useEffect } from "react";
import { useTranslations } from "next-intl";
import { toast } from "@/store/toastStore";

export function MediaMutex() {
  const t = useTranslations("mediaMutex");
  useEffect(() => {
    const kind = (m: Element) => (m.tagName === "VIDEO" ? t("video") : t("music"));
    const onPlay = (e: Event) => {
      const started = e.target;
      if (!(started instanceof HTMLMediaElement)) return;
      const stopped = [...document.querySelectorAll<HTMLMediaElement>("audio, video")].filter((m) => m !== started && !m.paused);
      stopped.forEach((m) => m.pause());
      if (stopped.length) toast(t("switched", { from: kind(stopped[0]), to: kind(started) }));
    };
    document.addEventListener("play", onPlay, true);
    return () => document.removeEventListener("play", onPlay, true);
  }, [t]);
  return null;
}
