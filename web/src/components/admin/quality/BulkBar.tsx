"use client";

/** 勾了作品之后浮在底部的一条: 选了几部 · 选中全部 · 一起标 · 复制清单 · 取消。结果与报错都写在这条里 (提示层会压在它上面)。 */
import { useState } from "react";
import type { AdminQualityMark, AdminQualityPage, AdminQualitySelectionItem, MediaType } from "@/api/v2/generated/model";
import { Button, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { usePlayerStore } from "@/store/playerStore";
import { adminTypeName, formatCount } from "../format";
import { MARK_NAME, useQualityMarks } from "./qualityMarks";
import { copyText, replacementText } from "./replacementList";
import s from "./Quality.module.css";

interface Props {
  page: AdminQualityPage;
  selected: AdminQualitySelectionItem[];
  /** 选中符合条件的全部; 取不到时抛出 */
  onSelectAll: () => Promise<void>;
  onClear: () => void;
}

export function BulkBar({ page, selected, onSelectAll, onClear }: Props) {
  const typeLabel = useMediaTypeLabel();
  const playerOn = usePlayerStore((st) => st.queue.length > 0);
  const { busy, mark } = useQualityMarks();
  const [note, setNote] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const { selectable, markLimit, state } = page;
  // 「没处理」「少了一截」里列的都没标过, 没有可撤销的
  const marked = state === "replace" || state === "accepted" || state === "all";

  const markAll = (to: AdminQualityMark) => async () => {
    const failure = await mark(to, selected);
    if (failure) setNote(failure);
    else onClear();
  };
  const selectAll = async () => {
    setLoading(true);
    setNote(await onSelectAll().then(() => null, () => "没有取到，请再试一次"));
    setLoading(false);
  };
  const copy = async () => {
    const name = (t: MediaType) => adminTypeName(t, typeLabel);
    setNote(await copyText(Promise.resolve(replacementText(selected, name))).then(() => `已复制 ${formatCount(selected.length)} 部（带真实标题）`, () => "浏览器不让复制"));
  };
  return (
    <div className={cn(s.bulk, playerOn && s.aboveDock)} role="region" aria-label="批量操作">
      <b>已选 {formatCount(selected.length)} 部</b>
      {selected.length < Math.min(selectable, markLimit) && (
        <Button size="sm" variant="glass" disabled={loading} onClick={selectAll}>
          {selectable > markLimit ? `选前 ${formatCount(markLimit)} 部` : `选中全部 ${formatCount(selectable)} 部`}
        </Button>
      )}
      <span role="status">{note}</span>
      <Button size="sm" variant="glass" disabled={busy} onClick={markAll("replace")}>
        {MARK_NAME.replace}
      </Button>
      <Button size="sm" variant="glass" disabled={busy} onClick={markAll("accepted")}>
        {MARK_NAME.accepted}
      </Button>
      {marked && (
        <Button size="sm" variant="glass" disabled={busy} onClick={markAll("none")}>
          撤销标记
        </Button>
      )}
      <Button size="sm" variant="glass" onClick={copy}>
        复制清单
      </Button>
      <Button size="sm" variant="glass" onClick={onClear}>
        取消选择
      </Button>
    </div>
  );
}
