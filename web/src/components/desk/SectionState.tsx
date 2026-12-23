"use client";

/**
 * 区块的三种非正常状态。
 *
 * ⭐ 失败只重试【这一段】, ⛔ 不整页报错 —— 一块挂了不该拖垮别的块。
 * ⭐ 加载用骨架而不是转圈: 骨架预告了"这里会出现什么形状"; 尺寸与真卡一致, 内容到来时不跳版。
 * ⭐ 空要说清为什么空 —— 调用方传具体原因, ⛔ 不只写"暂无数据"。
 */
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { Button } from "./Button";
import { Shelf } from "./Shelf";
import { coverAspect } from "./mediaType";
import s from "./State.module.css";

/** 一张卡的骨架 (封面 + 两行字) */
export function CardSkeleton({ mediaType = "anime" }: { mediaType?: MediaType }) {
  return (
    <div aria-hidden>
      <i className={s.sk} style={{ aspectRatio: coverAspect(mediaType) }} />
      <i className={`${s.sk} ${s.line}`} style={{ width: "80%" }} />
      <i className={`${s.sk} ${s.line}`} style={{ width: "46%" }} />
    </div>
  );
}

/** 货架骨架 */
export function SectionSkeleton({ mediaType = "anime", count = 7 }: { mediaType?: MediaType; count?: number }) {
  return (
    <div aria-busy="true">
      <Shelf items={Array.from({ length: count }, (_, i) => i)} mediaType={mediaType} itemKey={(i) => i} renderItem={() => <CardSkeleton mediaType={mediaType} />} />
    </div>
  );
}

/** 一块矩形骨架 (面板 / 播放器等非卡片的东西) */
export function BlockSkeleton({ height, className }: { height: number | string; className?: string }) {
  return <i className={`${s.sk} ${className ?? ""}`} style={{ height }} aria-busy="true" />;
}

export function SectionEmpty({ children, title }: { children?: React.ReactNode; title?: string }) {
  if (!title) return <p className={s.plain}>{children}</p>;
  return (
    <div className={s.state}>
      <b>{title}</b>
      {children && <span>{children}</span>}
    </div>
  );
}

export function SectionFailure({ onRetry, title, hint }: { onRetry: () => void; title?: string; hint?: string }) {
  const t = useTranslations("state");
  return (
    <div className={s.state} role="alert">
      <b>{title ?? t("failed")}</b>
      <span>{hint ?? t("failedHint")}</span>
      <Button size="sm" onClick={onRetry}>
        {t("retry")}
      </Button>
    </div>
  );
}
