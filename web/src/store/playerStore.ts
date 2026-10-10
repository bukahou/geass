/**
 * 音乐播放器的状态 —— 队列 + 当前是第几首 + 在不在放。
 *
 * ⭐ 状态在这里, <audio> 元素挂在外壳 (PlayerBar) 上: 切换页面时 store 与元素都不卸载,
 *   所以音乐不中断。页面只调 playQueue / toggle 这类动作, ⛔ 不直接碰 <audio>。
 * ⚠️ 不持久化: 刷新页面后队列清空。持久化需要记住"放到哪一秒"并在打开时自动续放 ——
 *   浏览器的自动播放策略会拦住没有用户手势的播放, 做了也常常是"显示在放、其实没声音"。
 * ⚠️ 不上报播放记录: 后端不记音乐播放历史 (业务约定), ⛔ 不要拿视频的 /me/playback 兜底。
 */
import { create } from "zustand";
import type { PlaybackTarget } from "@/components/work/usePlaybackReporter";

export interface Track {
  /** 队列内唯一 —— 同一首歌可能在队列里出现两次 (两张专辑都收了它) */
  key: string;
  title: string;
  artist?: string;
  coverUrl: string;
  /** 后端拼好的完整音频地址 (设计原则 #11) */
  src: string;
  durationSeconds?: number;
  /** LRC 原文 (带时间戳); 没有歌词时缺省 */
  lyrics?: string;
  /** 所属专辑 —— 全屏「正在播放」里的专辑链接 */
  albumId?: number;
  albumTitle?: string;
  /** 歌曲 id —— 没带歌词时按它取 GET /browse/song/{id}/lyrics (列表刻意不带歌词) */
  songId?: number;

  /** 音声 (B6): 全屏页显示「简介」而非歌词, 封面用音频主视觉 */
  kind?: "song" | "voice";
  /** 音声作品 id —— 主视觉配色 / 作品页链接 */
  voiceId?: number;
  series?: string;
  description?: string;
  /** 从第几秒开始放 (音声续播) */
  startAt?: number;
  /** 播放记录上报目标; 带了才上报 (音声算"看过", 音乐不记) */
  report?: PlaybackTarget;
  /**
   * 播放地址按需取: 列表卡片不带地址 (音声系列), 轮到这一首时才调, 结果补回队列。
   * ⭐ 不在建队列时把每一集的详情都拉一遍 —— 多数队列放不完。
   */
  load?: () => Promise<Partial<Track>>;
}

interface PlayerState {
  queue: Track[];
  index: number;
  playing: boolean;
  /** 从第 startIndex 首开始放这个队列 (替换当前队列) */
  playQueue: (tracks: Track[], startIndex?: number) => void;
  toggle: () => void;
  setPlaying: (playing: boolean) => void;
  next: () => void;
  prev: () => void;
  /** 清空并收起播放条 */
  stop: () => void;
  /** 跳到队列里第 index 首 (全屏页的播放列表) */
  jumpTo: (index: number) => void;
  /** 加到队列末尾; 队列为空时直接开始放 */
  enqueue: (tracks: Track[]) => void;
  /** 按需取到的字段补回队列里那一首 */
  patchTrack: (key: string, patch: Partial<Track>) => void;
}

export const usePlayerStore = create<PlayerState>()((set, get) => ({
  queue: [],
  index: 0,
  playing: false,
  playQueue: (tracks, startIndex = 0) => {
    if (tracks.length === 0) return;
    set({ queue: tracks, index: Math.min(Math.max(startIndex, 0), tracks.length - 1), playing: true });
  },
  toggle: () => set((s) => ({ playing: s.queue.length > 0 ? !s.playing : false })),
  setPlaying: (playing) => set({ playing }),
  next: () => {
    const { index, queue } = get();
    // 放到最后一首之后停下, ⛔ 不自动回到第一首 —— 那会让"放完了"变成"又开始了"
    if (index + 1 < queue.length) set({ index: index + 1, playing: true });
    else set({ playing: false });
  },
  prev: () => set((s) => ({ index: Math.max(s.index - 1, 0), playing: true })),
  stop: () => set({ queue: [], index: 0, playing: false }),
  jumpTo: (index) => set((s) => (index >= 0 && index < s.queue.length ? { index, playing: true } : s)),
  enqueue: (tracks) =>
    set((s) => (s.queue.length ? { queue: [...s.queue, ...tracks] } : { queue: tracks, index: 0, playing: tracks.length > 0 })),
  patchTrack: (key, patch) => set((s) => ({ queue: s.queue.map((tr) => (tr.key === key ? { ...tr, ...patch, load: undefined } : tr)) })),
}));

/**
 * 播放时钟 (当前秒 / 总长) —— 播放条与全屏页共用。
 * ⭐ 单独一个 store: 它一秒变 4 次, 放进上面那个 store 会让所有订阅队列的组件跟着重渲染。
 */
export const usePlayClock = create<{ time: number; duration: number }>(() => ({ time: 0, duration: 0 }));

/** 当前的 <audio> 元素 —— 全屏页的逐字填充要逐帧读 currentTime (时钟一秒只更新 4 次, 填充会一顿一顿的) */
let audioEl: HTMLAudioElement | null = null;
export const setAudioElement = (el: HTMLAudioElement | null) => {
  audioEl = el;
};
export const getAudioElement = () => audioEl;

export function currentTrack(s: Pick<PlayerState, "queue" | "index">): Track | undefined {
  return s.queue[s.index];
}
