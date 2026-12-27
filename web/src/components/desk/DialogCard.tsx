"use client";

/**
 * 小窗的一种样子: 标题、一句说明、内容, 最下面靠右一排按钮 (DialogActions)。
 * ⭐ 点外面不关: 里面有填到一半的东西。关法只有「取消」与 Esc; busy 时关不掉, 免得不知道成没成。
 */
import type { ReactNode } from "react";
import { Dialog } from "./Dialog";
import s from "./DialogCard.module.css";

export function DialogCard({ title, text, busy, onClose, children }: { title: string; text?: ReactNode; busy?: boolean; onClose: () => void; children: ReactNode }) {
  return (
    <Dialog label={title} className={s.dialog} onClose={() => !busy && onClose()}>
      <h2>{title}</h2>
      {text && <p>{text}</p>}
      {children}
    </Dialog>
  );
}

export const DialogActions = ({ children }: { children: ReactNode }) => <div className={s.actions}>{children}</div>;
