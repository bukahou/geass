"use client";

/**
 * 从右边滑出的侧板 (窄屏从底部): 遮罩、关闭、焦点。内容由调用方给。
 * ⭐ 打开时焦点到「关闭」, Tab 只在侧板里转; Esc / 点外面 / 关闭按钮 / 浏览器后退都能关。
 * ⭐ 关上后焦点回到打开它的那个链接 (按 data-work 找: 点整行打开的、或从地址直接进来的也找得到)。
 */
import { useEffect, useRef, type ReactNode } from "react";
import { X } from "lucide-react";
import s from "./Sheet.module.css";

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex="0"]';

export function SheetFrame({ label, opener, onClose, children }: { label: string; /** 打开它的链接的 data-work */ opener: string; onClose: () => void; children: ReactNode }) {
  const panel = useRef<HTMLElement>(null);
  const close = useRef<HTMLButtonElement>(null);
  const pressedOutside = useRef(false);

  useEffect(() => {
    close.current?.focus({ preventScroll: true });
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = "";
      document.querySelector<HTMLElement>(`[data-work="${CSS.escape(opener)}"]`)?.focus({ preventScroll: true });
    };
  }, [opener]);

  // 挂在 document 上: 侧板里的按钮点完可能就消失了 (如「显示私密作品」), 焦点落到页面上时 Esc 与 Tab 也要管用
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // 上面还压着一个对话框 (「有没保存的改动」): 按键归它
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
  }, [onClose]);

  return (
    // 按下与松开都在外面才算点外面: 在输入框里拖着选字、松手时出了侧板的不算
    <div className={s.scrim} onPointerDown={(e) => (pressedOutside.current = e.target === e.currentTarget)} onClick={(e) => e.target === e.currentTarget && pressedOutside.current && onClose()}>
      {/* tabIndex -1: 点在侧板的空白处, 焦点仍留在里面 */}
      <section ref={panel} className={s.sheet} role="dialog" aria-modal="true" aria-label={label} tabIndex={-1}>
        <button ref={close} type="button" className={s.close} onClick={onClose} aria-label="关闭">
          <X aria-hidden />
        </button>
        {children}
      </section>
    </div>
  );
}
