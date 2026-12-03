"use client";

/**
 * 私密的分类页 (/private?type=) —— 筛选 + 横版封面卡的墙 (音声是行列表)。
 * 头部 (类名、数量、各分区页签) 在私密区外层 (PrivateHero), 这里只有内容。
 *
 * 网址就是状态 (可分享、后退回到上一个):
 *   ?type=av                      最新发布 (配了 released 的类型的缺省) / &sort=added 最新入库
 *   ?type=x&tag=12                某个题材         ?type=av&actress=名  某位主演
 *   ?type=voice&sub=hanmai        音声的子分类
 * ⚠️ 网址里没有合法的 type (手改的 / 过时的) → 回领域首页, ⛔ 不猜一个默认类型。
 */
import { useEffect } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { useMediaTypeLabel } from "@/components/desk";
import { useCrumbs } from "@/components/shell/chrome";
import { parseTag, patchHref } from "./Filters";
import { TypeWall } from "./TypeWall";
import { sourceOf, type Domain, type TypeSource } from "./domain";
import s from "./Browse.module.css";

export function DomainBrowse({ domain }: { domain: Domain }) {
  const params = useSearchParams();
  const router = useRouter();
  const src = sourceOf(domain, params.get("type"));
  useEffect(() => {
    if (!src) router.replace(domain.homeHref);
  }, [src, router, domain.homeHref]);
  if (!src) return null;
  // ⭐ key: 换类型时整页重建 —— 筛选状态与已加载的卡片一并清空, 旧类型的东西不会闪一下
  return <TypeBrowse key={src.mediaType} domain={domain} src={src} params={params} />;
}

/** 这一类按什么顺序列: 配了「最新发布」的类型缺省按发布日, &sort=added 换成入库 */
export function domainOrder(src: TypeSource, params: URLSearchParams): "released" | "latest" {
  return src.released && params.get("sort") !== "added" ? "released" : "latest";
}

function TypeBrowse({ domain, src, params }: { domain: Domain; src: TypeSource; params: URLSearchParams }) {
  const t = useTranslations("browse");
  const tp = useTranslations("private");
  const typeLabel = useMediaTypeLabel();
  useCrumbs([{ label: tp("title"), href: domain.homeHref }, { label: typeLabel(src.mediaType) }]);
  const href = patchHref(domain.homeHref, params);
  const sub = src.subFilters?.find((f) => f.value === params.get("sub"))?.value ?? null;
  const tag = parseTag(params.get("tag"));
  const facetValue = tag === null && src.facet ? params.get(src.facet.key) || null : null;
  const order = domainOrder(src, params);
  return (
    <div className={s.wide}>
      <div className={s.body}>
        <TypeWall
          src={src}
          order={order}
          tag={tag}
          facetValue={facetValue}
          sub={sub}
          href={href}
          sort={
            src.released
              ? {
                  value: order === "released" ? "released" : "added",
                  items: [
                    { key: "released", label: t("sort.released"), href: href({ sort: null }) },
                    { key: "added", label: t("sort.added"), href: href({ sort: "added" }) },
                  ],
                }
              : undefined
          }
        />
      </div>
    </div>
  );
}
