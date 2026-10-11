"use client";

/**
 * 视频单类网格 (/video?type=anime&tag=12) —— 由通用的 DomainBrowse 按 videoDomain 配置完成。
 */
import { Suspense } from "react";
import { DomainBrowse } from "@/components/browse/DomainBrowse";
import { videoDomain } from "@/components/browse/domains";

export function VideoBrowse() {
  // ⚠️ DomainBrowse 用了 useSearchParams, 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <DomainBrowse domain={videoDomain} />
    </Suspense>
  );
}
