"use client";
/** 媒体类型选择器 —— 值与 API 对齐, 展示中文。 */
import { mediaTypeNames } from "@/lib/format";

export function MediaTypeSelect({ value, onChange, types }: {
  value: string; onChange: (t: string) => void; types?: string[];
}) {
  const list = types ?? Object.keys(mediaTypeNames);
  return (
    <div className="flex flex-wrap gap-1.5">
      {list.map((t) => (
        <button key={t} onClick={() => onChange(t)}
          className="px-3 py-1 rounded-full text-xs transition-colors border"
          style={value === t
            ? { background: "var(--accent)", borderColor: "var(--accent)", color: "#fff" }
            : { borderColor: "var(--border)", color: "var(--text-dim)" }}>
          {mediaTypeNames[t] ?? t}
        </button>
      ))}
    </div>
  );
}
