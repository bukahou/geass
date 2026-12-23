import type { Metadata } from "next";
import { Suspense } from "react";
import { WatchPage } from "@/components/admin/watch/WatchPage";

export const metadata: Metadata = { title: "观看" };

export default function Page() {
  // 读了网址参数, 静态预渲染要包 Suspense
  return (
    <Suspense>
      <WatchPage />
    </Suspense>
  );
}
