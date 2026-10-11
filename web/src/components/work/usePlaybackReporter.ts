"use client";

/**
 * 播放记录上报 —— 挂在 <video> / <audio> 上, 自己听事件, 页面不必关心。
 * (音声走全站音频播放器, 也经这里上报 —— target 为 null 时不报, 如音乐)
 *
 * # 两个端点, 两件事 (契约刻意分开)
 *   开始播放 → POST /me/playback/started   只更新"最近播放时间" (让刚打开的作品立刻进「继续看」)
 *   看到哪了 → PUT  /me/playback/progress  上报 (看到第几秒, 总共几秒)
 * ⛔ 百分比与"是否看完"【不在这里算】—— 契约: 由下游算, 三处各算一次必然漂移。
 *
 * # 什么时候报进度
 *   播放中每 10 秒一次 · 暂停时 · 看完时 · 页面被切走时 · 离开页面时
 * ⚠️ 只报 10 秒一次而不是每次 timeupdate (一秒四次): 那是每秒四个请求打到 history 服务。
 * ⚠️ 上报失败【不打断播放】—— 记录是附带的, 看片才是主业; 下一次上报会带着最新的位置补上。
 */
import { useEffect, useRef, type RefObject } from "react";
import { recordPlaybackStarted, updatePlaybackProgress } from "@/api/v2/generated/me/me";
import type { MediaType } from "@/api/v2/generated/model";
import { useAuthStore } from "@/store/authStore";

const INTERVAL_MS = 10_000;

export interface PlaybackTarget {
  mediaType: MediaType;
  mediaId: number;
  /** 多集作品才带; 单集 (电影) 省略 */
  episode?: number;
}

export function usePlaybackReporter(video: RefObject<HTMLMediaElement | null>, target: PlaybackTarget | null) {
  // ⚠️ target 每次渲染都是新对象; 用 ref 持有最新值, 事件监听只挂一次
  const current = useRef(target);
  current.current = target;
  // ⭐ 访客 (免登录浏览) 没有观看记录: 不上报 (打了也是 401)
  const authed = useAuthStore((s) => s.isAuthenticated);

  useEffect(() => {
    const el = video.current;
    // ⚠️ 在 effect 开始时取下这一次的目标: ref 在渲染时就已换成【下一个】目标,
    //   清理时 (换集 / 换曲) 若再读 ref, 会把上一个的进度写到下一个头上
    const reportTo = current.current;
    if (!el || !reportTo || !authed) return;
    let started = false;
    let lastSent = 0;

    const report = () => {
      const total = el.duration;
      // ⚠️ 直播流 / 元数据还没到时 duration 是 NaN 或 Infinity —— 那时报上去就是脏数据
      if (!Number.isFinite(total) || total <= 0) return;
      lastSent = Date.now();
      updatePlaybackProgress({
        ...reportTo,
        watchedSeconds: Math.floor(el.currentTime),
        totalSeconds: Math.floor(total),
      }).catch(() => {});
    };

    const onPlaying = () => {
      if (started) return;
      started = true;
      recordPlaybackStarted(reportTo).catch(() => {});
    };
    const onTime = () => {
      if (!el.paused && Date.now() - lastSent >= INTERVAL_MS) report();
    };
    const onHidden = () => document.visibilityState === "hidden" && report();

    el.addEventListener("playing", onPlaying);
    el.addEventListener("timeupdate", onTime);
    el.addEventListener("pause", report);
    el.addEventListener("ended", report);
    document.addEventListener("visibilitychange", onHidden);
    return () => {
      // 离开页面 / 换集: 最后报一次当前位置
      if (started) report();
      el.removeEventListener("playing", onPlaying);
      el.removeEventListener("timeupdate", onTime);
      el.removeEventListener("pause", report);
      el.removeEventListener("ended", report);
      document.removeEventListener("visibilitychange", onHidden);
    };
    // ⚠️ 换集时 (episode 变) 要重新计"开始播放" —— 那是另一集的一次新播放
  }, [video, target?.mediaType, target?.mediaId, target?.episode, authed]);
}
