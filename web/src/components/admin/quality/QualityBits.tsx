"use client";

/** 画质的几件小东西: 清晰度的标 (越差越醒目)、码率、标记与它的按钮 —— 列表与侧板共用。 */
import type { AdminLowReason, AdminWorkQuality, AdminWorkRef } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { formatCount } from "../format";
import tag from "../TypeTag.module.css";
import { MARK_NAME, useQualityMarks } from "./qualityMarks";
import s from "./Quality.module.css";

export const bitrateText = (k: number) => `${formatCount(k)} k`;
export const sizeText = (q: AdminWorkQuality) => (q.width ? `${q.width}×${q.height}` : null);

const TONE: Record<AdminLowReason, string> = { sd: s.bad, hd: tag.warn, bitrate: tag.warn, audio: tag.warn };

export function ClarityTag({ quality }: { quality: AdminWorkQuality }) {
  if (!quality.measured) return <span className={cn(tag.tag, s.unmeasured)}>还没量</span>;
  return <span className={cn(tag.tag, quality.lowReason && TONE[quality.lowReason])}>{quality.clarity}</span>;
}

/** 还没量的不能标, 但已经有的标记可以撤销 */
export function MarkButtons({ work, quality, onMarked }: { work: AdminWorkRef; quality: AdminWorkQuality; onMarked?: () => void }) {
  const { busy, mark } = useQualityMarks();
  const set = (to: "none" | "replace" | "accepted") => async () => {
    if ((await mark(to, [work])) === null) onMarked?.();
  };
  if (quality.mark !== "none") {
    return (
      <span className={s.marks}>
        <span className={cn(tag.tag, quality.mark === "replace" && tag.warn)}>{MARK_NAME[quality.mark]}</span>
        <Button size="sm" variant="glass" disabled={busy} onClick={set("none")}>
          撤销
        </Button>
      </span>
    );
  }
  if (!quality.measured) return null;
  return (
    <span className={s.marks}>
      <Button size="sm" variant="glass" disabled={busy} onClick={set("replace")}>
        {MARK_NAME.replace}
      </Button>
      <Button size="sm" variant="glass" disabled={busy} onClick={set("accepted")}>
        {MARK_NAME.accepted}
      </Button>
    </span>
  );
}
