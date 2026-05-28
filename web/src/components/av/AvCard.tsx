"use client";

import Image from "next/image";
import { Play, Heart } from "lucide-react";
import { useLocale } from "next-intl";
import type { Av } from "@/api/av"; // 已迁新 BFF, 用生成类型
import { buildCoverUrl } from "@/utils/media-url";

interface AvCardProps {
  item: Av;
  onClick?: () => void;
}

export function AvCard({ item, onClick }: AvCardProps) {
  const locale = useLocale();

  const formatNumber = (num: number) => {
    if (num >= 10000) {
      return `${(num / 10000).toFixed(1)}万`;
    }
    return num.toLocaleString();
  };

  const coverUrl = buildCoverUrl(item.coverUrl, "av");

  return (
    <div
      className="bg-white dark:bg-gray-800 rounded-lg overflow-hidden border border-gray-200 dark:border-gray-700 cursor-pointer group hover:shadow-lg hover:border-red-400 dark:hover:border-red-500 transition-all duration-300"
      onClick={onClick}
    >
      {/* Image container - 使用更适合 AV 封面的比例 */}
      <div className="relative aspect-[2/3] overflow-hidden bg-gray-100 dark:bg-gray-900">
        <Image
          src={coverUrl}
          alt={item.code}
          fill
          className="object-cover transition-transform duration-500 group-hover:scale-105"
          sizes="(max-width: 640px) 33vw, (max-width: 1024px) 20vw, 16vw"
        />

        {/* Overlay on hover */}
        <div className="absolute inset-0 bg-gradient-to-t from-black/80 via-black/20 to-transparent
                        opacity-0 group-hover:opacity-100 transition-opacity duration-300">
          <div className="absolute inset-0 flex items-center justify-center">
            <button className="w-12 h-12 rounded-full bg-white/20 backdrop-blur-sm
                              flex items-center justify-center
                              transform scale-75 opacity-0 group-hover:scale-100 group-hover:opacity-100
                              transition-all duration-300">
              <Play className="w-5 h-5 text-white fill-white" />
            </button>
          </div>
        </div>

        {/* 番号标签 */}
        <div className="absolute top-2 left-2 px-2 py-0.5 bg-black/60 backdrop-blur-sm rounded text-xs text-white font-medium">
          {item.code}
        </div>
      </div>

      {/* Info section */}
      <div className="p-2.5">
        {/* 女优名 */}
        <h3 className="font-medium text-sm text-gray-800 dark:text-gray-200 truncate mb-1
                       group-hover:text-red-600 dark:group-hover:text-red-400 transition-colors">
          {item.actress}
        </h3>

        {/* 标题 */}
        {item.title && (
          <p className="text-xs text-gray-500 dark:text-gray-400 line-clamp-1 mb-1.5">
            {item.title}
          </p>
        )}

        {/* 统计 */}
        <div className="flex items-center gap-3 text-xs text-gray-400 dark:text-gray-500">
          <span className="flex items-center gap-1">
            <Play className="w-3 h-3" />
            {formatNumber(item.viewCount ?? 0)}
          </span>
          <span className="flex items-center gap-1">
            <Heart className="w-3 h-3" />
            {formatNumber(item.favoriteCount ?? 0)}
          </span>
        </div>
      </div>
    </div>
  );
}

export default AvCard;
