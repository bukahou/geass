/**
 * 按钮 —— 全站只这一种。
 *
 *   pri    主操作: 单色 (浅色黑底、深色白底)。⭐ 不用强调色: 强调色只给"还在进行"的事
 *   glass  次操作: 半透明, 压在封面氛围光上也看得清
 *   on     已开启的开关 (在追 / 已收藏): 强调色淡底
 *   danger 会丢东西的确认 (退出设备 / 封禁)
 *
 * 给 href 渲染成链接, 否则是 <button>。
 */
import Link from "next/link";
import type { ReactNode, Ref } from "react";
import { cn } from "./cn";
import s from "./Button.module.css";

type Variant = "pri" | "glass" | "on" | "danger";

interface Common {
  variant?: Variant;
  /** lg = 表单里撑满一行的提交按钮, 与输入框同高 */
  size?: "md" | "sm" | "lg";
  /** 只有图标的圆按钮 (须给 label 作读屏名) */
  round?: boolean;
  /** 撑满一行 */
  block?: boolean;
  className?: string;
  children?: ReactNode;
  label?: string;
}

type ButtonProps = Common &
  (
    | { href: string; onClick?: never; type?: never; disabled?: never; pressed?: never; popupOpen?: never; elementRef?: never; autoFocus?: never; onBlur?: never }
    | {
        href?: undefined;
        onClick?: () => void;
        type?: "button" | "submit";
        disabled?: boolean;
        pressed?: boolean;
        /** 点开一层面板的按钮: 面板现在开着没有 */
        popupOpen?: boolean;
        /** 要拿到按钮本身时 (面板贴着它放、关上后焦点还给它) */
        elementRef?: Ref<HTMLButtonElement>;
        /** 两步确认的第二步: 出现即取得焦点, 点别处 (onBlur) 就取消 */
        autoFocus?: boolean;
        onBlur?: () => void;
      }
  );

export function buttonClass({ variant = "glass", size = "md", round, block, className }: Common): string {
  return cn(s.btn, s[variant], size !== "md" && s[size], round && s.round, block && s.block, className);
}

export function Button(props: ButtonProps) {
  const cls = buttonClass(props);
  if (props.href !== undefined) {
    return (
      <Link href={props.href} className={cls} aria-label={props.label}>
        {props.children}
      </Link>
    );
  }
  const { elementRef } = props;
  return (
    <button
      ref={elementRef}
      type={props.type ?? "button"}
      className={cls}
      onClick={props.onClick}
      onBlur={props.onBlur}
      autoFocus={props.autoFocus}
      disabled={props.disabled}
      aria-pressed={props.pressed}
      aria-haspopup={props.popupOpen === undefined ? undefined : "dialog"}
      aria-expanded={props.popupOpen}
      aria-label={props.label}
    >
      {props.children}
    </button>
  );
}
