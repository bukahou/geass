"use client";

/**
 * 私密作品页的接线 —— 视频类走 private/work 的作品页 (取数、播放、进度上报沿用 work/*), 卡的样子与相关作品的端点取自 privateDomain。
 * ⭐ 音声例外: 纯音频, 走自己的 VoiceView (全站音频播放器), ⛔ 不用视频播放器。
 */
import { notFound } from "next/navigation";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { PrivateWorkView } from "@/components/private/work/PrivateWorkView";
import { VoiceView } from "@/components/voice/VoiceView";

export function PrivateWork({ type, id }: { type: string; id: number }) {
  const src = sourceOf(privateDomain, type);
  if (!src) notFound();
  if (src.homeAs === "rows") return <VoiceView key={id} mediaId={id} />;
  return <PrivateWorkView key={`${src.mediaType}-${id}`} src={src} mediaId={id} />;
}
