"use client";

import { useTranslations, useLocale } from "next-intl";

interface EpisodeSelectorProps {
  totalEpisodes: number;
  selectedEpisode: number;
  onSelect: (episode: number) => void;
  isAlbum?: boolean; // 音乐使用"曲"而不是"集"
}

export function EpisodeSelector({
  totalEpisodes,
  selectedEpisode,
  onSelect,
  isAlbum = false,
}: EpisodeSelectorProps) {
  const t = useTranslations("detail");
  const locale = useLocale();

  if (totalEpisodes <= 1) return null;

  // 生成集数数组
  const episodes = Array.from({ length: totalEpisodes }, (_, i) => i + 1);

  return (
    <div className="space-y-3">
      <h4 className="text-sm font-medium text-gray-700 dark:text-gray-300">
        {t("selectEpisode")}
      </h4>
      <div className="flex flex-wrap gap-2 max-h-32 overflow-y-auto scrollbar-thin">
        {episodes.map((ep) => {
          const isSelected = ep === selectedEpisode;
          const label = String(ep).padStart(2, "0");

          return (
            <button
              key={ep}
              onClick={() => onSelect(ep)}
              className={`
                min-w-[48px] px-3 py-2 rounded-lg text-sm font-medium
                transition-all duration-200
                ${
                  isSelected
                    ? "bg-gradient-to-r from-purple-500 to-red-500 text-white shadow-md"
                    : "bg-gray-100 dark:bg-gray-700 text-gray-700 dark:text-gray-300 hover:bg-gray-200 dark:hover:bg-gray-600"
                }
              `}
              title={
                isAlbum
                  ? t("track", { num: ep })
                  : t("episode", { num: ep })
              }
            >
              {label}
            </button>
          );
        })}
      </div>
    </div>
  );
}

export default EpisodeSelector;
