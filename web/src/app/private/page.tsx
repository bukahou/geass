"use client";

/**
 * 私密首页 / 单类浏览 (/private 与 /private?type=)。
 * ⭐ 与视频领域用同一套通用组件, 差别只在 privateDomain 配置 (类型、取数、音声的子筛选)。
 */
import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { DomainBrowse } from "@/components/browse/DomainBrowse";
import { DomainHome } from "@/components/browse/DomainHome";
import { privateDomain } from "@/components/browse/domains";
import { ChannelArea } from "@/components/shell/ChannelArea";

export default function Page() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <PrivateContent />
    </Suspense>
  );
}

function PrivateContent() {
  return useSearchParams().get("type") ? <DomainBrowse domain={privateDomain} /> : (
    <>
      <ChannelArea domain="private" />
      <DomainHome domain={privateDomain} />
    </>
  );
}
