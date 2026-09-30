"use client";

/**
 * 私密作品页 /private/{type}/{id} —— 与视频作品页同一个 WorkView (详情与播放同页)。
 * ⚠️ 音声是纯音频: 播放器用的仍是 <video> (hls.js 同样能放只有音轨的流), 画面区是黑的 ——
 *   可以接受; 需要专门的音声播放形态时再单独做。
 */
import { useParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { WorkView } from "@/components/work/WorkView";

export default function Page() {
  const t = useTranslations("work");
  const params = useParams<{ type: string; id: string }>();
  const src = sourceOf(privateDomain, params.type);
  const id = Number(params.id);
  if (!src || !Number.isInteger(id) || id <= 0) {
    return <p className="px-6 py-24 text-center text-row-title text-muted">{t("notFound")}</p>;
  }
  return (
    <WorkView
      mediaType={src.mediaType}
      mediaId={id}
      loadRelated={src.related}
      tagHref={(tag) => privateDomain.browseHref(src.mediaType, { tag })}
    />
  );
}
