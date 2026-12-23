/**
 * 画质标记 —— 后台任何一处标了 (列表、批量条、侧板), 别处显示的数都跟着更新。
 * version 每标成功一次加 1: 画质页、总览、左边栏、侧板把它放进取数的 key 里, 就会重取。
 */
import { create } from "zustand";
import { setAdminQualityMarks } from "@/api/v2/generated/admin/admin";
import type { AdminQualityMark, AdminWorkRef } from "@/api/v2/generated/model";
import { toast } from "@/store/toastStore";
import { formatCount } from "../format";
import { isRefusal, orRefusal } from "../refusal";

export const MARK_NAME: Record<Exclude<AdminQualityMark, "none">, string> = { replace: "要换源", accepted: "就这样" };

const DONE: Record<AdminQualityMark, string> = { replace: "已收进换源清单", accepted: "以后不再列出来", none: "已撤销" };

interface QualityMarks {
  version: number;
  /** 正在标: 别处的按钮也先停用, 免得同一部连点两下 */
  busy: boolean;
  /** 标记一批; 没标上时返回原因 (已经提示过), 标上了是 null */
  mark: (mark: AdminQualityMark, works: AdminWorkRef[]) => Promise<string | null>;
}

export const useQualityMarks = create<QualityMarks>()((set, get) => ({
  version: 0,
  busy: false,
  mark: async (mark, works) => {
    if (get().busy) return "上一次还没标完";
    set({ busy: true });
    // 只带编号: 传进来的可能是列表里的一整行
    const refs = works.map(({ mediaType, mediaId }) => ({ mediaType, mediaId }));
    const failure = await orRefusal(setAdminQualityMarks({ mark, works: refs })).then(
      (result) => (isRefusal(result) ? result.message : null),
      () => "没有标上，请再试一次",
    );
    set((st) => ({ busy: false, version: failure ? st.version : st.version + 1 }));
    toast(failure ?? (works.length > 1 ? batchDone(mark, works.length) : DONE[mark]));
    return failure;
  },
}));

const batchDone = (mark: AdminQualityMark, n: number) => (mark === "none" ? `${formatCount(n)} 部已撤销` : `${formatCount(n)} 部已标为${MARK_NAME[mark]}`);
