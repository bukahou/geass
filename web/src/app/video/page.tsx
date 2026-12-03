"use client";

import { Suspense } from "react";
import { CategoryPage } from "@/components/video/category/CategoryPage";

/** 视频分类页 (/video?type=anime|movie|drama[&view=…]) */
export default function Page() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <CategoryPage />
    </Suspense>
  );
}
