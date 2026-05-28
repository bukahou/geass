"use client";

import { useState, useCallback, useRef, useEffect, KeyboardEvent } from "react";
import { useRouter } from "next/navigation";
import { Search, X, Loader2 } from "lucide-react";
import { useTranslations } from "next-intl";

interface SearchBoxProps {
  /** Compact mode for navbar */
  compact?: boolean;
  /** Placeholder text override */
  placeholder?: string;
  /** Called when search is submitted */
  onSearch?: (keyword: string) => void;
  /** Auto focus on mount */
  autoFocus?: boolean;
  /** Initial value */
  defaultValue?: string;
  /** Show loading state */
  isLoading?: boolean;
  /** Custom class */
  className?: string;
}

export function SearchBox({
  compact = false,
  placeholder,
  onSearch,
  autoFocus = false,
  defaultValue = "",
  isLoading = false,
  className = "",
}: SearchBoxProps) {
  const router = useRouter();
  const t = useTranslations("search");
  const tCommon = useTranslations("common");
  const inputRef = useRef<HTMLInputElement>(null);

  const [value, setValue] = useState(defaultValue);
  const [isFocused, setIsFocused] = useState(false);
  const [isExpanded, setIsExpanded] = useState(!compact || !!defaultValue);

  // Auto focus
  useEffect(() => {
    if (autoFocus && inputRef.current) {
      inputRef.current.focus();
    }
  }, [autoFocus]);

  // Update value when defaultValue changes
  useEffect(() => {
    setValue(defaultValue);
  }, [defaultValue]);

  const handleSubmit = useCallback(() => {
    const trimmedValue = value.trim();
    if (!trimmedValue) return;

    if (onSearch) {
      onSearch(trimmedValue);
    } else {
      // Default behavior: navigate to search page
      router.push(`/search?q=${encodeURIComponent(trimmedValue)}`);
    }

    // Collapse in compact mode after search
    if (compact) {
      setIsExpanded(false);
      inputRef.current?.blur();
    }
  }, [value, onSearch, router, compact]);

  const handleKeyDown = useCallback(
    (e: KeyboardEvent<HTMLInputElement>) => {
      if (e.key === "Enter") {
        handleSubmit();
      } else if (e.key === "Escape") {
        setValue("");
        if (compact) {
          setIsExpanded(false);
        }
        inputRef.current?.blur();
      }
    },
    [handleSubmit, compact]
  );

  const handleClear = useCallback(() => {
    setValue("");
    inputRef.current?.focus();
  }, []);

  const handleExpandClick = useCallback(() => {
    setIsExpanded(true);
    setTimeout(() => inputRef.current?.focus(), 100);
  }, []);

  // Compact mode: show icon only when not expanded
  if (compact && !isExpanded && !isFocused) {
    return (
      <button
        onClick={handleExpandClick}
        className={`p-2 rounded-lg hover:bg-gray-100 dark:hover:bg-gray-800
                   transition-colors ${className}`}
        title={tCommon("search")}
      >
        <Search className="w-5 h-5 text-gray-600 dark:text-gray-400" />
      </button>
    );
  }

  return (
    <div
      className={`relative flex items-center ${className}`}
      onBlur={(e) => {
        // Only collapse if clicking outside the container
        if (!e.currentTarget.contains(e.relatedTarget as Node)) {
          setIsFocused(false);
          if (compact && !value) {
            setIsExpanded(false);
          }
        }
      }}
    >
      <div
        className={`flex items-center gap-2 px-3 py-2 rounded-lg border
                   transition-all duration-200
                   ${
                     isFocused
                       ? "border-purple-500 dark:border-purple-400 ring-2 ring-purple-500/20"
                       : "border-gray-200 dark:border-gray-700"
                   }
                   bg-white dark:bg-gray-800
                   ${compact ? "w-48 sm:w-56" : "w-full"}`}
      >
        {isLoading ? (
          <Loader2 className="w-4 h-4 text-gray-400 animate-spin flex-shrink-0" />
        ) : (
          <Search className="w-4 h-4 text-gray-400 flex-shrink-0" />
        )}

        <input
          ref={inputRef}
          type="text"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          onFocus={() => setIsFocused(true)}
          onKeyDown={handleKeyDown}
          placeholder={placeholder || tCommon("searchPlaceholder")}
          className="flex-1 bg-transparent outline-none text-sm
                     text-gray-800 dark:text-gray-200
                     placeholder-gray-400 dark:placeholder-gray-500
                     min-w-0"
        />

        {value && (
          <button
            onClick={handleClear}
            className="p-0.5 rounded hover:bg-gray-100 dark:hover:bg-gray-700
                       transition-colors flex-shrink-0"
          >
            <X className="w-4 h-4 text-gray-400" />
          </button>
        )}
      </div>
    </div>
  );
}

export default SearchBox;
