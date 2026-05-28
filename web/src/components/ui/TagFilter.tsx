"use client";

import { useState, useEffect } from "react";
import { X, ChevronDown, ChevronUp, Tag as TagIcon } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import type { Tag } from "@/types/media";

interface TagFilterProps {
  tags: Tag[];
  selectedTags: number[];
  onTagChange: (tagIds: number[]) => void;
  isLoading?: boolean;
  groupByType?: boolean;
}

/**
 * Group tags by their type
 */
function groupTagsByType(tags: Tag[]): Record<string, Tag[]> {
  return tags.reduce((acc, tag) => {
    const type = tag.tagType || "other";
    if (!acc[type]) {
      acc[type] = [];
    }
    acc[type].push(tag);
    return acc;
  }, {} as Record<string, Tag[]>);
}

/**
 * TagFilter Component
 * Displays filterable tag chips, optionally grouped by type
 */
export function TagFilter({
  tags,
  selectedTags,
  onTagChange,
  isLoading = false,
  groupByType = true,
}: TagFilterProps) {
  const locale = useLocale();
  const t = useTranslations("filter");
  const [expandedGroups, setExpandedGroups] = useState<Set<string>>(new Set());

  // Get tag display name based on locale
  const getTagName = (tag: Tag): string => {
    if (locale === "ja" && tag.nameJp) return tag.nameJp;
    if (locale === "en" && tag.nameEn) return tag.nameEn;
    return tag.nameCn;
  };

  // Get type display name
  const getTypeName = (type: string): string => {
    const typeMap: Record<string, string> = {
      genre: locale === "zh" ? "类型" : "ジャンル",
      theme: locale === "zh" ? "主题" : "テーマ",
      audience: locale === "zh" ? "受众" : "対象",
      status: locale === "zh" ? "状态" : "状態",
      av_genre: locale === "zh" ? "AV类型" : "AVジャンル",
      av_play: locale === "zh" ? "AV玩法" : "AVプレイ",
      ura_genre: locale === "zh" ? "里番类型" : "裏ジャンル",
      ura_play: locale === "zh" ? "里番玩法" : "裏プレイ",
      other: locale === "zh" ? "其他" : "その他",
    };
    return typeMap[type] || type;
  };

  // Toggle tag selection
  const toggleTag = (tagId: number) => {
    if (selectedTags.includes(tagId)) {
      onTagChange(selectedTags.filter((id) => id !== tagId));
    } else {
      onTagChange([...selectedTags, tagId]);
    }
  };

  // Toggle group expansion
  const toggleGroup = (type: string) => {
    const newExpanded = new Set(expandedGroups);
    if (newExpanded.has(type)) {
      newExpanded.delete(type);
    } else {
      newExpanded.add(type);
    }
    setExpandedGroups(newExpanded);
  };

  // Clear all selected tags
  const clearAll = () => {
    onTagChange([]);
  };

  // Auto-expand first 2 groups on mount
  useEffect(() => {
    if (groupByType && tags.length > 0) {
      const groups = Object.keys(groupTagsByType(tags));
      setExpandedGroups(new Set(groups.slice(0, 2)));
    }
  }, [tags, groupByType]);

  if (isLoading) {
    return (
      <div className="animate-pulse">
        <div className="flex gap-2 flex-wrap">
          {[1, 2, 3, 4, 5].map((i) => (
            <div
              key={i}
              className="h-8 w-20 bg-gray-200 dark:bg-gray-700 rounded-full"
            />
          ))}
        </div>
      </div>
    );
  }

  if (tags.length === 0) {
    return null;
  }

  const groupedTags = groupByType ? groupTagsByType(tags) : { all: tags };

  return (
    <div className="space-y-3">
      {/* Header with clear button */}
      {selectedTags.length > 0 && (
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500 dark:text-gray-400">
            {t("selectedCount", { count: selectedTags.length })}
          </span>
          <button
            onClick={clearAll}
            className="text-sm text-purple-600 dark:text-purple-400 hover:underline flex items-center gap-1"
          >
            <X className="w-3 h-3" />
            {t("clearAll")}
          </button>
        </div>
      )}

      {/* Tag groups */}
      {Object.entries(groupedTags).map(([type, typeTags]) => (
        <div key={type} className="space-y-2">
          {/* Group header (if groupByType) */}
          {groupByType && (
            <button
              onClick={() => toggleGroup(type)}
              className="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300 hover:text-purple-600 dark:hover:text-purple-400 transition-colors"
            >
              <TagIcon className="w-4 h-4" />
              {getTypeName(type)}
              <span className="text-gray-400 dark:text-gray-500">({typeTags.length})</span>
              {expandedGroups.has(type) ? (
                <ChevronUp className="w-4 h-4" />
              ) : (
                <ChevronDown className="w-4 h-4" />
              )}
            </button>
          )}

          {/* Tag chips */}
          {(!groupByType || expandedGroups.has(type)) && (
            <div className="flex flex-wrap gap-2">
              {typeTags.map((tag) => {
                const isSelected = selectedTags.includes(tag.id);
                return (
                  <button
                    key={tag.id}
                    onClick={() => toggleTag(tag.id)}
                    className={`px-3 py-1.5 rounded-full text-sm font-medium transition-all duration-200
                      ${isSelected
                        ? "bg-purple-600 text-white shadow-md"
                        : "bg-gray-100 dark:bg-gray-800 text-gray-700 dark:text-gray-300 hover:bg-purple-100 dark:hover:bg-purple-900/30"
                      }`}
                    style={
                      tag.color && !isSelected
                        ? { borderColor: tag.color, borderWidth: 1 }
                        : undefined
                    }
                  >
                    {getTagName(tag)}
                  </button>
                );
              })}
            </div>
          )}
        </div>
      ))}
    </div>
  );
}
