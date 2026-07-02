"use client";

import { ReactNode } from "react";

interface MediaGridProps {
  children: ReactNode;
  /** poster 竖版多列 (默认) / landscape 横版少列 (16:9 卡片) */
  layout?: "poster" | "landscape";
}

export function MediaGrid({ children, layout = "poster" }: MediaGridProps) {
  const cols =
    layout === "landscape"
      ? "grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
      : "grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6";
  return <div className={`grid ${cols} gap-4`}>{children}</div>;
}
