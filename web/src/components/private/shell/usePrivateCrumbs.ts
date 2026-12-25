"use client";

/**
 * 私密区顶栏的「私密空间 / 类型 / 名字」。
 * ⭐ 内容遮着时只到类型为止: 顶栏在遮罩外面, 作品 / 主演 / 系列的名字不能露在那里。
 */
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { privateDomain } from "@/components/browse/domains";
import { useMediaTypeLabel } from "@/components/desk";
import { useCrumbs } from "@/components/shell/chrome";
import { useVeiled } from "../veil";

/** name: 这一页自己的名字 (还没取到时不给) */
export function usePrivateCrumbs(type: MediaType, name?: string) {
  const t = useTranslations("private");
  const typeLabel = useMediaTypeLabel();
  const veiled = useVeiled();
  useCrumbs([{ label: t("title"), href: privateDomain.homeHref }, { label: typeLabel(type), href: privateDomain.browseHref(type) }, ...(name && !veiled ? [{ label: name }] : [])]);
}
