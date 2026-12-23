"use client";

/** 看完了多少: 每类一条分段条 (看完 / 过半 / 没过半), 悬停或键盘移上去看各段的数 */
import { useState } from "react";
import type { AdminCompletion, AdminWatchReportCompletion } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { adminTypeName, formatCount } from "../format";
import { Legend } from "../chart/ChartPanel";
import { ChartTip } from "../chart/ChartTip";
import { Panel } from "../Panel";
import s from "./CompletionPanel.module.css";

const STAGES: { key: Exclude<keyof AdminCompletion, "records">; name: string; color: string }[] = [
  { key: "completed", name: "看完", color: "var(--tx)" },
  { key: "aboveHalf", name: "过半", color: "var(--tx3)" },
  { key: "belowHalf", name: "没过半", color: "var(--c-mute)" },
];

export function CompletionPanel({ completion }: { completion: AdminWatchReportCompletion }) {
  const typeLabel = useMediaTypeLabel();
  const [tip, setTip] = useState<{ index: number; x: number; y: number } | null>(null);
  const active = tip ? completion.byType[tip.index] : undefined;
  return (
    <Panel title="看完了多少" sub="每条观看记录的进度">
      <Legend items={STAGES.map((st) => ({ name: `${st.name} ${formatCount(completion.total[st.key])}`, color: st.color }))} />
      <ul className={s.list}>
        {completion.byType.map((t, index) => {
          const name = adminTypeName(t.mediaType, typeLabel);
          return (
            <li key={t.mediaType}>
              <span>{name}</span>
              <div
                className={s.split}
                role="img"
                tabIndex={0}
                aria-label={`${name}：${STAGES.map((st) => `${st.name} ${t.completion[st.key]}`).join("，")}`}
                onPointerMove={(e) => setTip({ index, x: e.clientX, y: e.clientY })}
                onPointerLeave={(e) => e.pointerType === "mouse" && setTip(null)}
                onFocus={(e) => {
                  const box = e.currentTarget.getBoundingClientRect();
                  setTip({ index, x: box.left, y: box.top });
                }}
                onBlur={() => setTip(null)}
              >
                {STAGES.map((st) => t.completion[st.key] > 0 && <i key={st.key} style={{ flexGrow: t.completion[st.key], background: st.color }} />)}
              </div>
              <small>{formatCount(t.completion.records)}</small>
            </li>
          );
        })}
      </ul>
      {completion.byType.length === 0 && <p className={s.none}>还没有观看记录</p>}
      {tip && active && (
        <ChartTip
          x={tip.x}
          y={tip.y}
          content={{ title: adminTypeName(active.mediaType, typeLabel), rows: STAGES.map((st) => ({ color: st.color, label: st.name, value: formatCount(active.completion[st.key]) })) }}
        />
      )}
    </Panel>
  );
}
