"use client";

/**
 * 视频作品页的接线: 相关作品端点、标签去处、卡的样子都取自 videoDomain (与首页 / 浏览页同一份配置)。
 * ⭐ key 带上作品: 从一部的相关作品点到另一部时整页重来 (播放器、折叠状态不沿用上一部的)。
 */
import { notFound } from "next/navigation";
import { sourceOf } from "@/components/browse/domain";
import { videoDomain } from "@/components/browse/domains";
import { WorkView } from "@/components/work/WorkView";

export function VideoWork({ type, id }: { type: string; id: number }) {
  const src = sourceOf(videoDomain, type);
  if (!src) notFound();
  return (
    <WorkView
      key={`${src.mediaType}-${id}`}
      mediaType={src.mediaType}
      mediaId={id}
      cardShape={src.card ?? "poster"}
      loadRelated={src.related}
      tagHref={(tag) => videoDomain.browseHref(src.mediaType, { tag })}
      backHref={videoDomain.browseHref(src.mediaType)}
    />
  );
}
