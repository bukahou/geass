"use client";

/** 画质页的批量条: 一起标 · 复制清单。结果与报错写在条里。 */
import { useState } from "react";
import type { AdminQualityMark, AdminQualityPage, AdminQualitySelectionItem, MediaType } from "@/api/v2/generated/model";
import { Button, useMediaTypeLabel } from "@/components/desk";
import { adminTypeName, formatCount } from "../format";
import type { Selection } from "../selection/useSelection";
import { SelectionBar } from "../selection/SelectionBar";
import { MARK_NAME, useQualityMarks } from "./qualityMarks";
import { copyText, replacementText } from "./replacementList";

interface Props {
  page: AdminQualityPage;
  selection: Selection<AdminQualitySelectionItem>;
  onSelectAll: () => Promise<void>;
}

export function BulkBar({ page, selection: { items, clear }, onSelectAll }: Props) {
  const typeLabel = useMediaTypeLabel();
  const { busy, mark } = useQualityMarks();
  const [note, setNote] = useState<string | null>(null);
  const { selectable, markLimit, state } = page;
  // 「没处理」「少了一截」里列的都没标过, 没有可撤销的
  const marked = state === "replace" || state === "accepted" || state === "all";

  const markAll = (to: AdminQualityMark) => async () => {
    const failure = await mark(to, items);
    if (failure) setNote(failure);
    else clear();
  };
  const copy = async () => {
    const name = (t: MediaType) => adminTypeName(t, typeLabel);
    setNote(await copyText(Promise.resolve(replacementText(items, name))).then(() => `已复制 ${formatCount(items.length)} 部（带真实标题）`, () => "浏览器不让复制"));
  };
  return (
    <SelectionBar count={items.length} selectable={selectable} limit={markLimit} onSelectAll={onSelectAll} onClear={clear} note={note}>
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
    </SelectionBar>
  );
}
