"use client";

/**
 * 片单详情 /me/collections/{id}。
 * ⚠️ id 是用户可控的输入: 不是非零整数 ⇒ 直接显示整屏的 404。别人的片单由后端按归属拒绝, 前端不判断。
 * ⚠️ 内置片单 (在追 / 我的收藏) 用【固定负 id】(-1 / -2, 契约), ⛔ 不能按「正整数」校验 —— 曾这样写, 内置片单点进去全是「找不到」。
 */
import { useParams } from "next/navigation";
import { NotFoundView } from "@/components/auth/NotFoundView";
import { CollectionDetailPage } from "@/components/me/CollectionDetail";
import { useMeHero } from "@/components/me/meHero";

export default function Page() {
  const id = Number(useParams<{ id: string }>().id);
  if (!Number.isInteger(id) || id === 0) return <Missing />;
  return <CollectionDetailPage id={id} />;
}

function Missing() {
  useMeHero({ hidden: true });
  return <NotFoundView />;
}
