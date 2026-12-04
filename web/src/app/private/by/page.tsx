"use client";

import { Suspense } from "react";
import { PrivateFacetPage } from "@/components/private/facet/FacetPage";

/** 私密的维度页 (/private/by?…) —— 落在 /private 下, 自动套上私密的权限门与隐私遮罩 (private/layout.tsx) */
export default function Page() {
  return (
    <Suspense>
      <PrivateFacetPage />
    </Suspense>
  );
}
