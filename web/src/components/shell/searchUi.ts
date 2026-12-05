/**
 * 搜索面板开没开 —— 顶栏的搜索框、按 "/"、任何地方的「搜索」都只是把它打开。
 */
import { create } from "zustand";

export const useSearchUi = create<{ open: boolean; setOpen: (open: boolean) => void }>((set) => ({
  open: false,
  setOpen: (open) => set({ open }),
}));
