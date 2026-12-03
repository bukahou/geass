"use client";

/**
 * 私密区的头部: 小标签 + 特大标题 (+ 数量) + 一句说明 + 分区页签 (首页 · AV · 里番 · 3D · 短剧 · 音声 · 我的私密)。
 *
 * ⭐ 挂在私密区外层、隐私遮罩外面 (private/layout.tsx): 它只有分区名与数量, 不是内容 ——
 *   遮着的时候也能换分区。按路径决定画什么, 页面不用各写一遍:
 *     /private              大头部「私密空间」
 *     /private?type=av      矮头部「AV 214 部」+ 这一类按什么顺序
 *     /private/by?…         矮头部「主演 · AV」+ 名字
 *     作品页 / 音声页 / 搜索 / 我的私密   不出 (各有自己的头部, 在遮罩里)
 * ⭐ 没有底图: 近黑 + 强调色 (紫) 的一点光。类型清单取自私密领域配置 (domains.ts), ⛔ 不在这里另列一份。
 */
import { usePathname, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { domainOrder } from "@/components/browse/DomainBrowse";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { PageHero, type HeroTab } from "@/components/shell/PageHero";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";

/** 私密区的分区页签 (首页 · 各类 · 我的私密) —— 私密区各页的头部共用这一份 */
export function usePrivateTabs(): HeroTab[] {
  const t = useTranslations("private");
  const typeLabel = useMediaTypeLabel();
  return [
    { key: "home", label: t("home"), href: privateDomain.homeHref },
    ...privateDomain.types.map((x) => ({ key: x.mediaType, label: typeLabel(x.mediaType), href: privateDomain.browseHref(x.mediaType) })),
    { key: "me", label: t("mine"), href: "/private/me/history" },
  ];
}

export function PrivateHero() {
  const t = useTranslations("private");
  const tb = useTranslations("browse");
  const w = useTranslations("work");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const pathname = usePathname();
  const params = useSearchParams();
  const seg = pathname.split("/")[2];
  const src = sourceOf(privateDomain, params.get("type"));

  const tabs = usePrivateTabs();
  const count = (mt: MediaType) => (counts?.get(mt) !== undefined ? tb("worksN", { n: counts.get(mt) ?? 0 }) : undefined);

  if (pathname === "/private" && !src) return <PageHero eyebrow={t("onlyYou")} title={t("title")} sub={t("homeSub")} tabs={tabs} tab="home" />;
  if (pathname === "/private" && src) {
    const sub = src.released ? tb(`sortHint.${domainOrder(src, params) === "released" ? "released" : "added"}`) : undefined;
    return <PageHero small eyebrow={t("title")} title={typeLabel(src.mediaType)} count={count(src.mediaType)} sub={sub} tabs={tabs} tab={src.mediaType} />;
  }
  if (seg === "by" && src) {
    const field = params.get("field") ?? "";
    const fieldName = params.get("label") || (w.has(`facet.${field}`) ? w(`facet.${field}`) : field);
    return <PageHero small eyebrow={`${fieldName} · ${typeLabel(src.mediaType)}`} title={params.get("value") ?? ""} tabs={tabs} tab={src.mediaType} />;
  }
  return null;
}
