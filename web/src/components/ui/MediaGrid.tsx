"use client";

import { ReactNode } from "react";

interface MediaGridProps {
  children: ReactNode;
  /** poster 竖版多列 (默认) / landscape・wide 横版少列 (16:9 / 3:2 卡片, 列数相同) */
  layout?: "poster" | "landscape" | "wide";
}

export function MediaGrid({ children, layout = "poster" }: MediaGridProps) {
  const cols =
    layout === "landscape" || layout === "wide"
      ? "grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
      : "grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6";
  // 横版手机也排 2 列 (1 列一屏只见 3 张内容太少), 间距随档位收紧
  return <div className={`grid ${cols} gap-3 lg:gap-4`}>{children}</div>;
}
