"use client";

/**
 * 视频作品页 /video/{type}/{id}。
 *
 * ⚠️ 路由参数是用户可控的输入: type 不在视频三类里、id 不是正整数 ⇒ 直接显示"找不到",
 *   ⛔ 不拿去打接口 (打了也是 400, 还多一次请求)。
 */
import { useParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { getAnimeRelated, getDramaRelated, getMovieRelated } from "@/api/v2/generated/browse/browse";
import type { MediaType, RelatedResponse } from "@/api/v2/generated/model";
import { VIDEO_TYPES } from "@/components/shell/routes";
import { WorkView } from "@/components/work/WorkView";

/** 每类的推荐是不同的端点 (契约: 每类推荐维度不同, ⛔ 不做 {mediaType} 分发) */
const RELATED: Partial<Record<MediaType, (id: number) => Promise<RelatedResponse>>> = {
  anime: getAnimeRelated,
  drama: getDramaRelated,
  movie: getMovieRelated,
};

export default function Page() {
  const t = useTranslations("work");
  const params = useParams<{ type: string; id: string }>();
  const type = VIDEO_TYPES.find((v) => v === params.type);
  const id = Number(params.id);
  if (!type || !Number.isInteger(id) || id <= 0) {
    return <p className="px-6 py-24 text-center text-row-title text-muted">{t("notFound")}</p>;
  }
  return (
    <WorkView
      mediaType={type}
      mediaId={id}
      loadRelated={RELATED[type]}
      tagHref={(tagId) => `/video?type=${type}&tag=${tagId}`}
    />
  );
}
