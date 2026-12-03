"use client";

import { Suspense } from "react";
import { FacetResults } from "@/components/browse/FacetResults";
import { privateDomain } from "@/components/browse/domains";

/**
 * 私密的维度结果页 (/private/by?…) —— 落在 /private 下, 自动套上私密的权限门、头部与隐私遮罩 (private/layout.tsx);
 * 头部在遮罩外面, 所以这里不再出头部 (hero=false)。
 */
export default function Page() {
  return (
    <Suspense>
      <FacetResults domain={privateDomain} hero={false} />
    </Suspense>
  );
}
