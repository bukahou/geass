"use client";

/**
 * 私密作品页 /private/{type}/{id} —— 与视频作品页同一个 WorkView (详情与播放同页)。
 * ⭐ 音声例外: 纯音频, 走自己的 VoiceView (全站音频播放器, B6), ⛔ 不用视频播放器。
 */
import { useParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { SectionEmpty } from "@/components/desk";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { WorkView } from "@/components/work/WorkView";
import { VoiceView } from "@/components/voice/VoiceView";

export default function Page() {
  const t = useTranslations("work");
  const params = useParams<{ type: string; id: string }>();
  const src = sourceOf(privateDomain, params.type);
  const id = Number(params.id);
  if (!src || !Number.isInteger(id) || id <= 0) {
    return <SectionEmpty title={t("notFound")} />;
  }
  if (src.mediaType === "voice") return <VoiceView mediaId={id} />;
  return (
    <WorkView
      mediaType={src.mediaType}
      mediaId={id}
      loadRelated={src.related}
      tagHref={(tag) => privateDomain.browseHref(src.mediaType, { tag })}
      backHref={privateDomain.browseHref(src.mediaType)}
    />
  );
}
