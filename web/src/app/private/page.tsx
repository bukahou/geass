"use client";

/**
 * 私密首页 / 分类页 (/private 与 /private?type=)。
 *   首页  主打位 + 一排排 (private/home)
 *   分类  头部 + 当前视图 (private/category; 音声是自己的一页)
 */
import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { PrivateCategory } from "@/components/private/category/PrivateCategory";
import { PrivateHome } from "@/components/private/home/PrivateHome";

export default function Page() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <PrivateContent />
    </Suspense>
  );
}

function PrivateContent() {
  return useSearchParams().get("type") ? <PrivateCategory /> : <PrivateHome />;
}
