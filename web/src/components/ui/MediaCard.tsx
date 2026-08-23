"use client";

import Image from "next/image";
import { Play, Heart } from "lucide-react";
import { useLocale } from "next-intl";
import type { BaseMediaInfo } from "@/types/media";

export type CardLayout = "poster" | "landscape" | "wide" | "square";

/** 布局 → 封面容器宽高比 class (MediaCard 与历史页的自绘卡片共用, 避免两处各写一套三元) */
export function cardAspectClass(layout: CardLayout): string {
  switch (layout) {
    case "landscape": return "aspect-video";   // 16:9 (3D / 短剧)
    case "wide":      return "aspect-[3/2]";   // 3:2  (av, DMM 封套 800×538)
    case "square":    return "aspect-square";  // 1:1  (专辑)
    default:          return "aspect-[3/4]";   // 竖版海报
  }
}

interface MediaCardProps {
  item: BaseMediaInfo;
  onClick?: () => void;
  /** 卡片布局: poster 竖版 3:4 (默认) / landscape 16:9 / wide 3:2 / square 1:1 */
  layout?: CardLayout;
}

export function MediaCard({ item, onClick, layout = "poster" }: MediaCardProps) {
  const locale = useLocale();

  const formatNumber = (num: number) => {
    if (num >= 10000) {
      return `${(num / 10000).toFixed(1)}${locale === "zh" ? "万" : "万"}`;
    }
    return num.toLocaleString();
  };

  return (
    <div
      className="media-card cursor-pointer group"
      onClick={onClick}
    >
      {/* Image container */}
      <div className={`relative overflow-hidden ${cardAspectClass(layout)}`}>
        <Image
          src={item.imageURL || "/placeholder.png"}
          alt={locale === "zh" ? item.cnName : item.jpName}
          fill
          className="object-cover transition-transform duration-500 group-hover:scale-110"
          sizes="(max-width: 640px) 50vw, (max-width: 1024px) 33vw, 25vw"
        />

        {/* 评分角标 (仅 anime / movie 有此数据; 其他资源 rating 为空即不渲染) */}
        {item.rating != null && item.rating > 0 && (
          <span className="absolute top-2 right-2 z-10 px-1.5 py-0.5 rounded-md
                           bg-black/65 backdrop-blur-sm text-amber-400 text-xs font-bold
                           tabular-nums">
            {item.rating.toFixed(1)}
          </span>
        )}

        {/* 集数/片长角标 (对齐 iOS MediaCard 右下角胶囊; 无数据即不渲染) */}
        {item.badge && (
          <span className="absolute bottom-2 right-2 z-10 px-1.5 py-0.5 rounded-full
                           bg-black/60 backdrop-blur-sm text-white/90 text-[10px] font-semibold
                           tabular-nums">
            {item.badge}
          </span>
        )}

        {/* Overlay on hover */}
        <div className="absolute inset-0 bg-gradient-to-t from-black/80 via-black/20 to-transparent
                        opacity-0 group-hover:opacity-100 transition-opacity duration-300">
          <div className="absolute inset-0 flex items-center justify-center">
            <button className="w-14 h-14 rounded-full bg-white/20 backdrop-blur-sm
                              flex items-center justify-center
                              transform scale-75 opacity-0 group-hover:scale-100 group-hover:opacity-100
                              transition-all duration-300">
              <Play className="w-6 h-6 text-white fill-white" />
            </button>
          </div>
        </div>
      </div>

      {/* Info section */}
      <div className="p-3">
        <h3 className="font-medium text-sm text-gray-800 dark:text-gray-200 line-clamp-2 mb-2
                       group-hover:text-purple-600 dark:group-hover:text-purple-400 transition-colors">
          {locale === "zh" ? item.cnName : item.jpName}
        </h3>

        <div className="flex items-center gap-3 text-xs text-gray-500 dark:text-gray-400">
          <span className="flex items-center gap-1">
            <Play className="w-3 h-3" />
            {formatNumber(item.viewCount)}
          </span>
          <span className="flex items-center gap-1">
            <Heart className="w-3 h-3" />
            {formatNumber(item.favoriteCount)}
          </span>
        </div>
      </div>
    </div>
  );
}
