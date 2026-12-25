/**
 * 盖在页面上的一层 (侧板、面板) 开着时的键盘: Esc 关, Tab 只在里面转。
 *
 * ⚠️ 挂在 document 上: 里面的按钮点完可能就消失了, 焦点落到页面上时 Esc 与 Tab 也要管用。
 * ⭐ 整屏的对话框用浏览器自带的 <dialog> (见 Dialog), 不用这个。
 */
import { useEffect, type RefObject } from "react";

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex="0"]';

export function useOverlayKeys(panel: RefObject<HTMLElement | null>, onClose: () => void) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // 上面还压着一个对话框: 按键归它
      if (document.querySelector("dialog[open]")) return;
      if (e.key === "Escape") {
        // 不拦的话, 浏览器会接着用这一下 Esc 关掉 onClose 刚打开的对话框
        e.preventDefault();
        return onClose();
      }
      if (e.key !== "Tab" || !panel.current) return;
      const items = [...panel.current.querySelectorAll<HTMLElement>(FOCUSABLE)];
      const edge = e.shiftKey ? items[0] : items.at(-1);
      const from = document.activeElement;
      if (from !== edge && from !== panel.current && panel.current.contains(from)) return;
      e.preventDefault();
      (e.shiftKey ? items.at(-1) : items[0])?.focus();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [panel, onClose]);
}
