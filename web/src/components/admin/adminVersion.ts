/**
 * 后台写过几次 —— 任何一处改了资料、标了画质, 别处显示的数和标题都跟着更新:
 * 各页把它放进取数的 key 里, 它一变就重取。
 */
import { create } from "zustand";

const useVersion = create<{ version: number }>()(() => ({ version: 0 }));

export const useAdminVersion = () => useVersion((st) => st.version);

export const bumpAdminVersion = () => useVersion.setState((st) => ({ version: st.version + 1 }));

/** 组件外 (测试) 用 */
export const adminVersion = () => useVersion.getState().version;
