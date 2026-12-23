"use client";

/** 勾了作品之后浮在底部的一条: 选了几部 · 选中全部 · 能做的事 (children) · 取消。报错也写在这条里 (提示层会压在它上面)。 */
import { useState, type ReactNode } from "react";
import { Button } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { usePlayerStore } from "@/store/playerStore";
import { formatCount } from "../format";
import s from "./Selection.module.css";

interface Props {
  count: number;
  /** 符合条件的一共能选几部, 一次最多几部 */
  selectable: number;
  limit: number;
  /** 选中符合条件的全部; 取不到时抛出 */
  onSelectAll: () => Promise<void>;
  onClear: () => void;
  note?: ReactNode;
  children?: ReactNode;
}

export function SelectionBar({ count, selectable, limit, onSelectAll, onClear, note, children }: Props) {
  const playerOn = usePlayerStore((st) => st.queue.length > 0);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const selectAll = async () => {
    setLoading(true);
    setFailed(await onSelectAll().then(() => false, () => true));
    setLoading(false);
  };
  return (
    <div className={cn(s.bar, playerOn && s.aboveDock)} role="region" aria-label="批量操作">
      <b>已选 {formatCount(count)} 部</b>
      {count < Math.min(selectable, limit) && (
        <Button size="sm" variant="glass" disabled={loading} onClick={selectAll}>
          {selectable > limit ? `选前 ${formatCount(limit)} 部` : `选中全部 ${formatCount(selectable)} 部`}
        </Button>
      )}
      <span role="status">{failed ? "没有取到，请再试一次" : note}</span>
      {children}
      <Button size="sm" variant="glass" onClick={onClear}>
        取消选择
      </Button>
    </div>
  );
}
