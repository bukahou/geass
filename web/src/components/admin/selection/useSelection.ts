"use client";

/** 列表的勾选 (作品页、画质页): 跨页保留, 条件 (filter) 变了就清空 —— 看不见的那一批不该还挂在批量条上。 */
import { useState } from "react";
import type { AdminWorkRef } from "@/api/v2/generated/model";
import { workKey } from "../adminPath";

export interface Selection<T extends AdminWorkRef> {
  items: T[];
  has: (work: AdminWorkRef) => boolean;
  /** 勾上或去掉这几部 */
  select: (items: T[], on: boolean) => void;
  clear: () => void;
}

export function useSelection<T extends AdminWorkRef>(filter: string): Selection<T> {
  const [state, setState] = useState({ filter, selected: new Map<string, T>() });
  const selected = state.filter === filter ? state.selected : new Map<string, T>();
  return {
    items: [...selected.values()],
    has: (w) => selected.has(workKey(w.mediaType, w.mediaId)),
    select: (items, on) => {
      const next = new Map(selected);
      for (const it of items) {
        const key = workKey(it.mediaType, it.mediaId);
        if (on) next.set(key, it);
        else next.delete(key);
      }
      setState({ filter, selected: next });
    },
    clear: () => setState({ filter, selected: new Map() }),
  };
}
