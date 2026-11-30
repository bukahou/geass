"use client";

/**
 * 片单详情 /me/collections/{id}。
 * ⚠️ id 是用户可控的输入: 不是非零整数 ⇒ 直接显示"找不到"。别人的片单由后端按归属拒绝, 前端不判断。
 * ⚠️ 内置片单 (在追 / 我的收藏) 用【固定负 id】(-1 / -2, 契约), ⛔ 不能按「正整数」校验 —— 曾这样写, 内置片单点进去全是「找不到」。
 */
import { useParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { CollectionDetailPage } from "@/components/me/CollectionsPage";
import { SectionEmpty } from "@/components/desk";

export default function Page() {
  const t = useTranslations("me");
  const id = Number(useParams<{ id: string }>().id);
  if (!Number.isInteger(id) || id === 0) {
    return <SectionEmpty title={t("collectionNotFound")} />;
  }
  return <CollectionDetailPage id={id} />;
}
