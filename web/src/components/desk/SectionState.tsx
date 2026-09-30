"use client";

/**
 * 区块的三种非正常状态。真理源: iOS `DeskSectionPlaceholder / Empty / Failure`。
 *
 * ⭐ 失败只重试【这一段】, ⛔ 不整页报错 —— 首页五块各自取数, 一块挂了不该拖垮另外四块。
 * ⭐ 加载用骨架而不是转圈: 骨架预告了"这里会出现什么形状", 转圈只说"等着"。
 */
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { coverAspect, shelfCardWidth } from "./mediaType";

/** 骨架: 按真实卡片的尺寸画几块, 内容到来时不跳版 */
export function SectionSkeleton({ mediaType = "anime", count = 6 }: { mediaType?: MediaType; count?: number }) {
  const width = shelfCardWidth(mediaType);
  return (
    <div className="flex gap-2.5 overflow-hidden" aria-busy="true">
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className="shrink-0" style={{ width }}>
          <div className="desk-skeleton rounded-desk-cover" style={{ aspectRatio: coverAspect(mediaType) }} />
          <div className="desk-skeleton mt-1.5 h-3 w-3/4 rounded" />
        </div>
      ))}
    </div>
  );
}

/** 空: 一句话说清楚为什么空。⛔ 不要只写"暂无数据" —— 调用方传具体原因 */
export function SectionEmpty({ children }: { children: React.ReactNode }) {
  return <p className="py-6 text-center text-desk-caption text-desk-muted">{children}</p>;
}

/** 失败: 说明 + 只重试这一段 */
export function SectionFailure({ onRetry }: { onRetry: () => void }) {
  const t = useTranslations("desk.state");
  return (
    <div className="flex flex-col items-center gap-2 py-6">
      <p className="text-desk-caption text-desk-muted">{t("failed")}</p>
      <button
        type="button"
        onClick={onRetry}
        className="rounded-full border-[0.5px] border-desk-line px-3 py-1 text-desk-caption text-desk-ink hover:bg-desk-sunken"
      >
        {t("retry")}
      </button>
    </div>
  );
}
