"use client";

import { useState, useCallback } from "react";
import { Search, ChevronDown } from "lucide-react";
import { useTranslations } from "next-intl";

type SearchType = "album" | "artist" | "track";

interface MusicSearchBarProps {
  onSearch: (keyword: string, type: SearchType) => void;
}

export function MusicSearchBar({ onSearch }: MusicSearchBarProps) {
  const t = useTranslations("music");
  const [keyword, setKeyword] = useState("");
  const [searchType, setSearchType] = useState<SearchType>("track");

  const handleSubmit = useCallback(
    (e: React.FormEvent) => {
      e.preventDefault();
      if (keyword.trim()) {
        onSearch(keyword.trim(), searchType);
      }
    },
    [keyword, searchType, onSearch]
  );

  const typeLabels: Record<SearchType, string> = {
    album: t("searchByAlbum"),
    artist: t("searchByArtist"),
    track: t("searchByTrack"),
  };

  return (
    <form onSubmit={handleSubmit} className="w-full">
      <div className="flex items-center rounded-xl overflow-hidden border border-gray-200 dark:border-gray-700 bg-white dark:bg-gray-800/80 shadow-sm focus-within:ring-2 focus-within:ring-fuchsia-400/30 focus-within:border-fuchsia-400/50 transition-all">
        {/* Type Dropdown */}
        <div className="relative">
          <select
            value={searchType}
            onChange={(e) => setSearchType(e.target.value as SearchType)}
            className="appearance-none h-full px-3 py-2.5 pr-8 bg-gradient-to-r from-fuchsia-400 to-violet-500 text-white text-sm font-medium cursor-pointer focus:outline-none"
          >
            <option value="track">{typeLabels.track}</option>
            <option value="artist">{typeLabels.artist}</option>
            <option value="album">{typeLabels.album}</option>
          </select>
          <ChevronDown className="absolute right-2 top-1/2 -translate-y-1/2 w-4 h-4 text-white/80 pointer-events-none" />
        </div>

        {/* Search Input */}
        <div className="flex-1 flex items-center">
          <Search className="ml-3 w-4 h-4 text-gray-400 flex-shrink-0" />
          <input
            type="text"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder={t("searchPlaceholder")}
            className="flex-1 px-3 py-2.5 bg-transparent text-sm
                       text-gray-700 dark:text-gray-100
                       placeholder-gray-400 dark:placeholder-gray-500
                       outline-none focus:outline-none focus-visible:outline-none focus:ring-0 border-none"
          />
        </div>

        {/* Search Button */}
        <button
          type="submit"
          className="px-4 py-2.5 bg-gradient-to-r from-violet-500 to-fuchsia-400 hover:from-violet-400 hover:to-fuchsia-300 text-white text-sm font-medium transition-all"
        >
          {t("search")}
        </button>
      </div>
    </form>
  );
}

export default MusicSearchBar;
