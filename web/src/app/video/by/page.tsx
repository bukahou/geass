"use client";

import { Suspense } from "react";
import { FacetResults } from "@/components/browse/FacetResults";
import { videoDomain } from "@/components/browse/domains";

/** 视频的维度结果页 (/video/by?type=&field=&value=&label=) */
export default function Page() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <FacetResults domain={videoDomain} />
    </Suspense>
  );
}
