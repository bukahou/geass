"use client";

/**
 * 音声在私密区之外的显示 (用户 2026-10-11 裁定: 公开与私密分开)。
 * ⭐ 在 /private 之外, 正在放的音声只显示「音声」: 标题 / 作者 / 系列 / 简介都藏起来 ——
 *   播放条与全屏页挂在外壳上, 跟着人去到任何页面, 而那些页面上不该出现私密内容。
 * ⭐ 系统媒体控制 (锁屏 / 通知栏 / 媒体键浮层) 对音声【一律】只给「音声」: 它们不归页面管, 在私密区里也会被旁人看到。
 */
import { usePathname } from "next/navigation";
import type { Track } from "@/store/playerStore";

export const isVoice = (t: Track | undefined) => t?.kind === "voice";

/** 当前页面是否要遮住音声的具体信息 */
export function useVoiceMasked(): boolean {
  return !usePathname().startsWith("/private");
}
