"use client";

/**
 * 私密首页 / 分类页 (/private 与 /private?type=)。头部在私密区外层 (PrivateHero), 这里只有内容。
 *   首页  每一类一排横版封面卡 + 音声列表 (DomainHome)
 *   分类  筛选 + 横版封面卡的墙 (DomainBrowse)
 */
import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { DomainBrowse } from "@/components/browse/DomainBrowse";
import { DomainHome } from "@/components/browse/DomainHome";
import { privateDomain } from "@/components/browse/domains";

export default function Page() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <PrivateContent />
    </Suspense>
  );
}

function PrivateContent() {
  return useSearchParams().get("type") ? <DomainBrowse domain={privateDomain} /> : <DomainHome domain={privateDomain} />;
}
