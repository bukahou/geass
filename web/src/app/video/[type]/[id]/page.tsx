"use client";

/**
 * 视频作品页 /video/{type}/{id}。
 *
 * ⚠️ 路由参数是用户可控的输入: type 不在视频领域里、id 不是正整数 ⇒ 直接显示"找不到",
 *   ⛔ 不拿去打接口。推荐端点与标签去处取自 videoDomain (与首页 / 浏览页同一份配置)。
 */
import { useParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { SectionEmpty } from "@/components/desk";
import { sourceOf } from "@/components/browse/domain";
import { videoDomain } from "@/components/browse/domains";
import { WorkView } from "@/components/work/WorkView";

export default function Page() {
  const t = useTranslations("work");
  const params = useParams<{ type: string; id: string }>();
  const src = sourceOf(videoDomain, params.type);
  const id = Number(params.id);
  if (!src || !Number.isInteger(id) || id <= 0) {
    return <SectionEmpty title={t("notFound")} />;
  }
  return (
    <WorkView
      mediaType={src.mediaType}
      mediaId={id}
      loadRelated={src.related}
      tagHref={(tag) => videoDomain.browseHref(src.mediaType, { tag })}
      backHref={videoDomain.browseHref(src.mediaType)}
    />
  );
}
