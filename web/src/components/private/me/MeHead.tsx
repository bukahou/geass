"use client";

/**
 * 「我的私密」的头部: 小标签「我的私密」+ 页名 + 数量 + 一句, 三个页签; 底图取这一页最靠前的那部 (横版图贴右, 没有就是封面正面)。
 */
import { useTranslations } from "next-intl";
import type { MeHeroInfo } from "@/components/me/meHero";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { PrivateHead } from "../heads/PrivateHead";
import { PRIVATE_ME } from "../shell/privateNav";

export function MeHead({ current, info }: { current: string; info: MeHeroInfo }) {
  const t = useTranslations("me");
  const tp = useTranslations("private");
  const f = info.feature;
  const jacket = f && sourceOf(privateDomain, f.mediaType)?.card === "jacket";
  const still = f ? (f.backdropUrl ?? (jacket ? undefined : f.coverUrl)) : undefined;
  return (
    <PrivateHead
      small
      eyebrow={tp("mine")}
      title={t(`links.${current}`)}
      count={info.count}
      sub={info.sub ?? t("privateMineSub")}
      images={still ? [still] : undefined}
      posters={!still && f?.coverUrl ? [f.coverUrl] : undefined}
      tabs={PRIVATE_ME.map((x) => ({ key: x.key, label: t(`links.${x.key}`), href: x.href }))}
      tab={current}
    />
  );
}
