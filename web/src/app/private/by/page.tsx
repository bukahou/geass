"use client";

import { Suspense } from "react";
import { FacetResults } from "@/components/browse/FacetResults";
import { privateDomain } from "@/components/browse/domains";

/** 私密的维度结果页 (/private/by?…) —— 落在 /private 下, 自动套上私密的权限门与隐私遮罩 (private/layout.tsx) */
export default function Page() {
  return (
    <Suspense>
      <FacetResults domain={privateDomain} />
    </Suspense>
  );
}
