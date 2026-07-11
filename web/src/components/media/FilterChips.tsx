"use client";

/**
 * 筛选胶囊横滑行 (iOS FilterChipRow / tagPills 移植)。
 * 首项"全部" + 选项胶囊; 选中态紫色填充+描边。
 */
export interface ChipOption {
  value: string;
  label: string;
}

interface FilterChipsProps {
  /** 行首标签 (如 "标签" / "年份" / "主演"); 空则不显示 */
  title?: string;
  options: ChipOption[];
  /** 当前选中 value (null = 全部) */
  selected: string | null;
  onSelect: (value: string | null) => void;
  /** "全部"胶囊文案 */
  allLabel: string;
}

export function FilterChips({ title, options, selected, onSelect, allLabel }: FilterChipsProps) {
  if (options.length === 0) return null;

  return (
    <div className="flex items-center gap-3">
      {title && (
        <span className="shrink-0 text-xs text-neutral-500 w-8">{title}</span>
      )}
      <div className="flex gap-2 overflow-x-auto scrollbar-none py-1">
        <Chip label={allLabel} active={selected === null} onClick={() => onSelect(null)} />
        {options.map((opt) => (
          <Chip
            key={opt.value}
            label={opt.label}
            active={selected === opt.value}
            onClick={() => onSelect(selected === opt.value ? null : opt.value)}
          />
        ))}
      </div>
    </div>
  );
}

function Chip({ label, active, onClick }: { label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className={`shrink-0 px-3.5 h-9 lg:h-8 rounded-full text-sm transition-all duration-200 border
        ${
          active
            ? "bg-violet-600/35 border-violet-500 text-white"
            : "bg-transparent border-white/20 text-white/75 hover:border-violet-400/60 hover:text-white"
        }`}
    >
      {label}
    </button>
  );
}
