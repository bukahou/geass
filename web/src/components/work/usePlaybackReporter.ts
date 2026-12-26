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
 * ⚠️ 上报失败【不打断播放】—— 记录是附带的, 看片才是主业; 下一次上报会带着最新的位置补上,
 *   离开时的那一次没有下一次, 失败了隔一小会儿再发一次 (见 playbackReports)。
 */
import { useEffect, useRef, type RefObject } from "react";
import { recordPlaybackStarted, updatePlaybackProgress } from "@/api/v2/generated/me/me";
import { useAuthStore } from "@/store/authStore";
import type { ProgressResult } from "@/api/v2/generated/model";
import { createPlaybackReports, type PlaybackTarget } from "./playbackReports";

export type { PlaybackTarget };

const INTERVAL_MS = 10_000;

/** 全站一份: 视频与音声、上一集与下一集的上报要排出先后 */
const reports = createPlaybackReports({
  started: (target) => recordPlaybackStarted(target),
  // 走 fetch keepalive: 普通请求 (XHR) 在标签页关闭时会被浏览器取消, keepalive 请求在页面卸载后仍会发完
  progress: (position, leaving) => updatePlaybackProgress(position, leaving ? { adapter: "fetch", fetchOptions: { keepalive: true } } : undefined),
  account: () => useAuthStore.getState().user?.id,
  now: Date.now,
});

/** @param onSaved 报上去之后后端的回答 (看完没有、下次从第几秒放) */
export function usePlaybackReporter(video: RefObject<HTMLMediaElement | null>, target: PlaybackTarget | null, onSaved?: (episode: number | undefined, result: ProgressResult) => void) {
  // ⚠️ target 每次渲染都是新对象; 用 ref 持有最新值, 事件监听只挂一次
  const current = useRef(target);
  current.current = target;
  const saved = useRef(onSaved);
  saved.current = onSaved;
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
    const answer = (result: ProgressResult) => saved.current?.(reportTo.episode, result);

    // leaving = 页面被切走 / 离开时的最后一次上报
    const report = (leaving = false) => {
      const total = el.duration;
      // ⚠️ 直播流 / 元数据还没到时 duration 是 NaN 或 Infinity —— 那时报上去就是脏数据
      if (!Number.isFinite(total) || total <= 0) return;
      lastSent = Date.now();
      reports.progress({ ...reportTo, watchedSeconds: Math.floor(el.currentTime), totalSeconds: Math.floor(total) }, leaving, answer);
    };
    const reportNow = () => report();

    const onPlaying = () => {
      if (started) return;
      started = true;
      reports.started(reportTo);
    };
    const onTime = () => {
      if (!el.paused && Date.now() - lastSent >= INTERVAL_MS) report();
    };
    const onHidden = () => document.visibilityState === "hidden" && report(true);

    el.addEventListener("playing", onPlaying);
    el.addEventListener("timeupdate", onTime);
    el.addEventListener("pause", reportNow);
    el.addEventListener("ended", reportNow);
    document.addEventListener("visibilitychange", onHidden);
    return () => {
      // 离开页面 / 换集: 最后报一次当前位置
      if (started) report(true);
      el.removeEventListener("playing", onPlaying);
      el.removeEventListener("timeupdate", onTime);
      el.removeEventListener("pause", reportNow);
      el.removeEventListener("ended", reportNow);
      document.removeEventListener("visibilitychange", onHidden);
    };
    // ⚠️ 换集时 (episode 变) 要重新计"开始播放" —— 那是另一集的一次新播放
  }, [video, target?.mediaType, target?.mediaId, target?.episode, authed]);
}
