"use client";

/**
 * 片单详情 /me/collections/{id}。
 * ⚠️ id 是用户可控的输入: 不是正整数 ⇒ 直接显示"找不到"。别人的片单由后端按归属拒绝, 前端不判断。
 */
import { useParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { CollectionDetailPage } from "@/components/me/CollectionsPage";

export default function Page() {
  const t = useTranslations("me");
  const id = Number(useParams<{ id: string }>().id);
  if (!Number.isInteger(id) || id <= 0) {
    return <p className="px-6 py-24 text-center text-row-title text-muted">{t("collectionNotFound")}</p>;
  }
  return <CollectionDetailPage id={id} />;
}
