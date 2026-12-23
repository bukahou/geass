"use client";

/** 侧板里的「画质」一段: 量到的数 · 要留意的几句 · 标记 */
import type { AdminWork, AdminWorkQuality } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { durationText } from "../format";
import sheet from "../sheet/Sheet.module.css";
import { bitrateText, MarkButtons, sizeText } from "./QualityBits";
import s from "./Quality.module.css";

export function QualitySection({ work, quality: q }: { work: AdminWork; quality: AdminWorkQuality }) {
  const size = sizeText(q);
  return (
    <>
      <h3>画质</h3>
      {q.measured ? (
        <dl className={cn(sheet.stats, s.sheetStats)}>
          <Stat label="清晰度" value={q.clarity} />
          <Stat label={size ? "码率" : "片源码率"} value={q.bitrateK !== undefined && bitrateText(q.bitrateK)} low={q.lowReason === "bitrate" || q.lowReason === "audio"} />
          {size && <Stat label="画面" value={size} />}
          <Stat label={(q.episodes ?? 1) > 1 ? "一集" : "时长"} value={q.seconds ? durationText(q.seconds) : "—"} />
        </dl>
      ) : (
        <p className={sheet.note}>还没量过。入库时会记下来，也可以事后补量。</p>
      )}
      {q.notes.length > 0 && <p className={s.warning}>{q.notes.join("")}</p>}
      <div className={s.sheetMarks}>
        <MarkButtons work={work} quality={q} />
        {q.mark === "replace" && <span className={sheet.note}>已收进换源清单。</span>}
      </div>
    </>
  );
}

const Stat = ({ label, value, low }: { label: string; value: React.ReactNode; low?: boolean }) => (
  <div>
    <dt>{label}</dt>
    <dd className={low ? s.lowNumber : undefined}>{value}</dd>
  </div>
);
