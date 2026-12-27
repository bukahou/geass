import type { ReactNode } from "react";
import { cn } from "@/components/desk/cn";
import s from "./Security.module.css";

interface SecurityRowProps {
  icon: ReactNode;
  /** 图标是别家的标 (底要是白的) */
  brand?: boolean;
  title: ReactNode;
  hint: string;
  /** 右边的按钮; 展开着的时候没有 */
  action?: ReactNode;
  /** 展开在下面的表单 */
  children?: ReactNode;
}

/** 一行: 图标、名字、一句说明、按钮; 有 children 时在下面展开 */
export function SecurityRow({ icon, brand, title, hint, action, children }: SecurityRowProps) {
  return (
    <li className={cn(s.row, !!children && s.open)}>
      <div className={s.item}>
        <span className={cn(s.icon, brand && s.brand)}>{icon}</span>
        <span>
          <b>{title}</b>
          <small>{hint}</small>
        </span>
        {!children && action}
      </div>
      {children && <div className={s.below}>{children}</div>}
    </li>
  );
}
