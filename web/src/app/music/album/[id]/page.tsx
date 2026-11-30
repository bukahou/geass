"use client";

/**
 * 专辑页 /music/album/{id}。
 * ⚠️ id 是用户可控的输入: 不是正整数 ⇒ 直接显示"找不到", ⛔ 不拿去打接口。
 */
import { useParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { AlbumView } from "@/components/music/AlbumView";
import { SectionEmpty } from "@/components/desk";

export default function Page() {
  const t = useTranslations("music.album");
  const id = Number(useParams<{ id: string }>().id);
  if (!Number.isInteger(id) || id <= 0) {
    return <SectionEmpty title={t("notFound")} />;
  }
  return <AlbumView albumId={id} />;
}
