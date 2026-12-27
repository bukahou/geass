"use client";

/**
 * 表单里的一格: 名字、输入框、下面的说明; 出错时原因在输入框下面, 框变红。
 *
 * ⭐ 值留在输入框自己手里 (不受控), 提交时用 FormData 取: 密码管理器填进来的、浏览器记住的都算数。
 * ⭐ 原因与说明都挂在输入框的描述上 (aria-describedby), 焦点到这一格时读屏会读出来。
 */
import { useId, type HTMLInputAutoCompleteAttribute, type ReactNode, type Ref } from "react";
import { cn } from "@/components/desk/cn";
import s from "./Form.module.css";

export interface TextFieldProps {
  name: string;
  label: string;
  /** 必填: 密码管理器与手机的验证码填充都靠它认 */
  autoComplete: HTMLInputAutoCompleteAttribute;
  type?: "text" | "email" | "password";
  /** digits = 大字的数字验证码; setupCode = 长串的字母数字 */
  look?: "digits" | "setupCode";
  defaultValue?: string;
  /** 出错的原因, 一条一行 */
  errors?: string[];
  tip?: ReactNode;
  autoFocus?: boolean;
  inputRef?: Ref<HTMLInputElement>;
  /** 框里右边的按钮 */
  button?: ReactNode;
}

export function TextField({ name, label, autoComplete, type = "text", look, defaultValue, errors, tip, autoFocus, inputRef, button }: TextFieldProps) {
  const id = useId();
  const failed = !!errors?.length;
  return (
    <div className={s.field}>
      <label className={s.label} htmlFor={id}>
        {label}
      </label>
      <span className={s.box}>
        <input
          ref={inputRef}
          id={id}
          name={name}
          type={type}
          className={cn(s.input, !!button && s.withButton, look && s[look])}
          autoComplete={autoComplete}
          inputMode={look === "digits" ? "numeric" : undefined}
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          defaultValue={defaultValue}
          autoFocus={autoFocus}
          aria-invalid={failed}
          aria-describedby={cn(failed && `${id}-error`, !!tip && `${id}-tip`) || undefined}
        />
        {button}
      </span>
      {failed && (
        <span id={`${id}-error`} className={s.error}>
          {errors.map((line, i) => (
            <span key={i}>{line}</span>
          ))}
        </span>
      )}
      {tip && (
        <span id={`${id}-tip`} className={s.tip}>
          {tip}
        </span>
      )}
    </div>
  );
}
