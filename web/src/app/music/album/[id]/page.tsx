"use client";

/**
 * 专辑页 /music/album/{id}。
 * ⚠️ id 是用户可控的输入: 不是正整数 ⇒ 直接显示「找不到」, ⛔ 不拿去打接口。
 */
import { useParams } from "next/navigation";
import { NotFoundView } from "@/components/auth/NotFoundView";
import { AlbumView } from "@/components/music/AlbumView";

export default function Page() {
  const id = Number(useParams<{ id: string }>().id);
  if (!Number.isInteger(id) || id <= 0) return <NotFoundView />;
  return <AlbumView key={id} albumId={id} />;
}
