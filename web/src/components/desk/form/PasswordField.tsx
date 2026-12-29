"use client";

/** 密码框: 右边一个「显示 / 藏起」。切换时不提交表单, 光标留在原来的位置。 */
import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { TextField, type TextFieldProps } from "./TextField";
import s from "./Form.module.css";

type PasswordFieldProps = Omit<TextFieldProps, "type" | "look" | "button" | "inputRef" | "autoComplete"> & {
  /** current = 现在的密码; new = 新设的 (密码管理器据此填旧的还是生成新的) */
  kind: "current" | "new";
};

export function PasswordField({ kind, ...field }: PasswordFieldProps) {
  const t = useTranslations("form");
  const [shown, setShown] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const selection = useRef<[number | null, number | null]>([null, null]);

  // ⚠️ 换 type 之后, 浏览器处理完这一次鼠标松开还会把光标挪到最前面: 换之前记下, 等它处理完 (下一帧) 再放回去。
  //   焦点不在框里时不动 (有的浏览器会因此把焦点拉过去)
  useEffect(() => {
    const [start, end] = selection.current;
    if (start === null) return;
    const frame = requestAnimationFrame(() => {
      if (document.activeElement === input.current) input.current?.setSelectionRange(start, end);
    });
    return () => cancelAnimationFrame(frame);
  }, [shown]);

  return (
    <TextField
      {...field}
      type={shown ? "text" : "password"}
      autoComplete={kind === "current" ? "current-password" : "new-password"}
      inputRef={input}
      button={
        <button
          type="button"
          className={s.reveal}
          aria-label={t(shown ? "hidePassword" : "showPassword")}
          // 按下时不抢焦点: 正在输的光标不丢, 手机上键盘也不收起
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => {
            const el = input.current;
            selection.current = [el?.selectionStart ?? null, el?.selectionEnd ?? null];
            setShown(!shown);
          }}
        >
          {t(shown ? "hide" : "show")}
        </button>
      }
    />
  );
}
