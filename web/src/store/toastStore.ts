/**
 * 轻提示 (toast) —— 操作反馈: 「已加入播放列表」「已暂停音乐，开始播放视频」……
 *
 * ⭐ 一次只显示一条, 新的顶掉旧的: 连续操作时堆一列提示反而看不清最新那条。
 * ⭐ 约 2.2 秒自动消失, 不需要用户点掉 (提示的是"已经发生了什么", 不是要用户决定什么)。
 */
import { create } from "zustand";

interface ToastState {
  message: string | null;
  /** 每次 show 自增, 让同一句话连说两次也会重新计时 */
  seq: number;
  show: (message: string) => void;
  clear: () => void;
}

export const useToastStore = create<ToastState>((set) => ({
  message: null,
  seq: 0,
  show: (message) => set((s) => ({ message, seq: s.seq + 1 })),
  clear: () => set({ message: null }),
}));

/** 在组件外 (事件回调 / 工具函数) 里弹提示 */
export const toast = (message: string) => useToastStore.getState().show(message);
