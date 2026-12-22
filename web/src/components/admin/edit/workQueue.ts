/**
 * 逐个补资料的这一批 —— 点「逐个补」时把筛出来的作品按当时的次序记下来, 之后一部一部过。
 * ⭐ 是一份快照: 补完一部它就从筛选里消失, 照着列表走次序会乱。
 * ⭐ 记在当前标签页里 (sessionStorage), 刷新还接着上次的那一部 (开着哪一部在地址里)。
 */
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import type { AdminWorkRef } from "@/api/v2/generated/model";
import { workKey } from "../adminPath";

interface WorkQueue {
  /** 「类型:编号」 */
  items: string[];
  start: (works: AdminWorkRef[]) => string[];
}

export const useWorkQueue = create<WorkQueue>()(
  persist(
    (set) => ({
      items: [],
      start: (works) => {
        const items = works.map((w) => workKey(w.mediaType, w.mediaId));
        set({ items });
        return items;
      },
    }),
    { name: "geass-admin-queue", storage: createJSONStorage(() => sessionStorage), partialize: (st) => ({ items: st.items }) },
  ),
);

/** 这一部是第几部、下一部是谁; 不在这一批里是 null */
export function queuePlace(items: string[], current: string): { position: number; total: number; next: string | null } | null {
  const at = items.indexOf(current);
  return at < 0 ? null : { position: at + 1, total: items.length, next: items[at + 1] ?? null };
}
