"use client";

/**
 * 专辑页 /music/album/{id}。
 * ⚠️ id 是用户可控的输入: 不是正整数 ⇒ 直接显示"找不到", ⛔ 不拿去打接口。
 */
import { useParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { AlbumView } from "@/components/music/AlbumView";

export default function Page() {
  const t = useTranslations("music.album");
  const id = Number(useParams<{ id: string }>().id);
  if (!Number.isInteger(id) || id <= 0) {
    return <p className="px-6 py-24 text-center text-row-title text-muted">{t("notFound")}</p>;
  }
  return <AlbumView albumId={id} />;
}
