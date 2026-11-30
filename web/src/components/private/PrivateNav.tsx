"use client";

/**
 * 私密区的分区切换: 首页 · AV · 里番 · 3D · 短剧 · 音声 · 我的私密 · 搜索。
 * ⭐ 类型清单取自私密领域配置 (domains.ts), ⛔ 不在这里另列一份。
 * ⭐ 放在遮罩外面: 只是几个分区名, 不是内容。
 */
import { usePathname, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { Badge, Seg, useMediaTypeLabel } from "@/components/desk";
import { privateDomain } from "@/components/browse/domains";
import s from "./Private.module.css";

export function PrivateNav() {
  const t = useTranslations("private");
  const typeLabel = useMediaTypeLabel();
  const pathname = usePathname();
  const type = useSearchParams().get("type");
  const seg = pathname.split("/")[2];
  const current = pathname === "/private" ? (type ?? "home") : seg === "me" ? "me" : seg === "search" ? "search" : seg === "by" ? (type ?? "") : seg;
  return (
    <div className={s.nav}>
      <h1>{t("title")}</h1>
      <Badge tone="soft">{t("label")}</Badge>
      <Seg
        label={t("title")}
        value={current}
        items={[
          { key: "home", label: t("home"), href: "/private" },
          ...privateDomain.types.map((x) => ({ key: x.mediaType, label: typeLabel(x.mediaType), href: privateDomain.browseHref(x.mediaType) })),
          { key: "me", label: t("mine"), href: "/private/me/history" },
          { key: "search", label: t("search"), href: "/private/search" },
        ]}
      />
    </div>
  );
}
