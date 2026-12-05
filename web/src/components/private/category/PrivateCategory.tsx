"use client";

/**
 * 私密分类页 (/private?type=): 头部 (代表作的一张横版图 + 类名 + 数量 + 视图页签) + 当前视图的内容。
 * 视图清单见 views.ts; 「推荐」各类排什么见 Recommend.tsx; 卡长什么样、列表从哪取见领域配置 (browse/domains.ts)。
 *
 * ⭐ 每个视图画什么查表 (墙 / 目录 / 推荐), ⛔ 不写 if (type === …); 音声 (没有封面) 走自己的一页 (领域配置 homeAs="rows")。
 * ⚠️ 网址里没有合法的 type (手改的 / 过时的) → 回私密首页, ⛔ 不猜一个默认类型。
 */
import { useEffect, type ReactNode } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { parseTag, patchHref } from "@/components/browse/Filters";
import { TypeWall, type WallOrder } from "@/components/browse/TypeWall";
import { sourceOf, type TypeSource } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import b from "@/components/browse/Browse.module.css";
import { useCrumbs } from "@/components/shell/chrome";
import { FacetDirectory, type FacetLook } from "../sections/FacetRail";
import { VoiceCategory } from "../voice/VoiceCategory";
import { CategoryHead } from "./CategoryHead";
import { Recommend } from "./Recommend";
import { resolveView, type PrivateView, type WallView } from "./views";

/** 墙视图按什么顺序列 */
const WALL_ORDER: Record<WallView, WallOrder> = { released: "released", recent: "latest", all: "latest" };
/** 目录视图用哪种图块 */
const DIRECTORY_LOOK: Partial<Record<PrivateView, FacetLook>> = { actress: "people", series: "series", maker: "tiles", studio: "tiles" };

export function PrivateCategory() {
  const params = useSearchParams();
  const router = useRouter();
  const src = sourceOf(privateDomain, params.get("type"));
  useEffect(() => {
    if (!src) router.replace(privateDomain.homeHref);
  }, [src, router]);
  if (!src) return null;
  // ⭐ key: 换类型时整页重建 —— 筛选状态与已加载的卡片一并清空, 旧类型的东西不会闪一下
  if (src.homeAs === "rows") return <VoiceCategory key={src.mediaType} src={src} />;
  return <TypePage key={src.mediaType} src={src} params={params} />;
}

function TypePage({ src, params }: { src: TypeSource; params: URLSearchParams }) {
  const tp = useTranslations("private");
  const typeLabel = useMediaTypeLabel();
  const type: MediaType = src.mediaType;
  const view = resolveView(type, params);
  useCrumbs([{ label: tp("title"), href: privateDomain.homeHref }, { label: typeLabel(type) }]);

  let body: ReactNode;
  const look = DIRECTORY_LOOK[view];
  if (view === "home") body = <Recommend src={src} />;
  else if (look) body = <FacetDirectory key={`${type}:${view}`} mediaType={type} field={view as Exclude<PrivateView, "home" | WallView>} look={look} />;
  else {
    const facetValue = src.facet ? params.get(src.facet.field) || null : null;
    const tag = parseTag(params.get("tag"));
    body = (
      <TypeWall
        src={src}
        order={WALL_ORDER[view as WallView]}
        tag={tag}
        facetValue={tag === null ? facetValue : null}
        href={patchHref(privateDomain.homeHref, params)}
        tagPatch={view === "all" ? undefined : { view }}
      />
    );
  }
  return (
    <>
      <CategoryHead src={src} view={view} />
      <div className={b.wide}>{view === "home" ? body : <div className={b.body}>{body}</div>}</div>
    </>
  );
}
