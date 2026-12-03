"use client";

/**
 * 私密作品页的接线 —— 与视频作品页同一个 WorkView (封面按原比例), 取数与卡的样子取自 privateDomain。
 * ⭐ 音声例外: 纯音频, 走自己的 VoiceView (全站音频播放器), ⛔ 不用视频播放器。
 */
import { notFound } from "next/navigation";
import { useTranslations } from "next-intl";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { WorkView } from "@/components/work/WorkView";
import { VoiceView } from "@/components/voice/VoiceView";

export function PrivateWork({ type, id }: { type: string; id: number }) {
  const tp = useTranslations("private");
  const src = sourceOf(privateDomain, type);
  if (!src) notFound();
  const rootCrumb = { label: tp("title"), href: privateDomain.homeHref };
  if (src.mediaType === "voice") return <VoiceView key={id} mediaId={id} rootCrumb={rootCrumb} />;
  return (
    <WorkView
      key={`${src.mediaType}-${id}`}
      mediaType={src.mediaType}
      mediaId={id}
      cardShape={src.card ?? "poster"}
      loadRelated={src.related}
      tagHref={(tag) => privateDomain.browseHref(src.mediaType, { tag })}
      backHref={privateDomain.browseHref(src.mediaType)}
      rootCrumb={rootCrumb}
    />
  );
}
