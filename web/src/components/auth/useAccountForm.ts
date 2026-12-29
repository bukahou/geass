"use client";

/**
 * 登录、注册、找回、设定密码、账号与安全、后台建号的表单共用的一套: 取值 → 有没有漏填 → 提交一次 → 没成时说在哪、焦点去哪。
 *
 * ⭐ 提交中再按不会发第二次 (连按、连敲回车)。
 * ⭐ 没成之后焦点到出错的那一格; 说不出是哪一格的, 由调用方指定 (focusOn), 否则留在提交按钮上。
 */
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { emptyField, explainFailure, type AccountFailure, type AccountFlow, type FieldName } from "./failure";

export type FormValues = Record<FieldName, string>;

/** true = 就要离开这一页了, 按钮保持「提交中」直到页面换走 */
type Outcome = boolean | void;

interface AccountFormOptions {
  /** 说在表单最上面的那几种, 焦点改去哪一格 (按原因码) */
  focusOn?: Record<string, FieldName>;
}

export function useAccountForm(flow: AccountFlow, { focusOn }: AccountFormOptions = {}) {
  const t = useTranslations("auth");
  const form = useRef<HTMLFormElement>(null);
  const running = useRef(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<AccountFailure | null>(null);

  const focusField = failure ? (failure.field ?? focusOn?.[failure.reason ?? ""]) : undefined;
  useEffect(() => {
    if (!failure) return;
    const el = focusField && form.current?.elements.namedItem(focusField);
    if (el instanceof HTMLInputElement) {
      el.focus();
      if (el.type === "password") el.select();
    } else if (!form.current?.contains(document.activeElement)) {
      // 提交中按钮是关着的, 焦点会掉到页面上
      form.current?.querySelector<HTMLButtonElement>("button[type=submit]")?.focus();
    }
  }, [failure, focusField]);

  /** 跑一次; 正在跑的时候什么都不做 */
  async function run(send: () => Promise<Outcome>) {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setFailure(null);
    let leaving: Outcome = false;
    try {
      leaving = await send();
    } catch (error) {
      setFailure(explainFailure(error, flow));
    }
    if (leaving) return;
    running.current = false;
    setBusy(false);
  }

  /** 取值; 正在跑、或有没填的 (第一个会被指出来) 就是 null。required 按画面上的先后列 */
  function filled(required: FieldName[]): FormValues | null {
    if (running.current || !form.current) return null;
    const data = new FormData(form.current);
    const read = (field: FieldName) => String(data.get(field) ?? "");
    const values: FormValues = {
      identifier: read("identifier").trim(),
      username: read("username").trim(),
      email: read("email").trim(),
      code: read("code").trim(),
      name: read("name").trim(),
      password: read("password"), // 前后的空格也是密码的一部分
    };
    const missing = required.find((field) => !values[field]);
    if (missing) setFailure(emptyField(missing));
    return missing ? null : values;
  }

  /** 表单的 onSubmit */
  const submit = (required: FieldName[], send: (values: FormValues) => Promise<Outcome>) => (e: FormEvent) => {
    e.preventDefault();
    const values = filled(required);
    if (values) void run(() => send(values));
  };

  /** 不问后端、直接往下走的按钮: 该填的填了才走, 原来的提示收起来 */
  const proceed = (required: FieldName[], next: (values: FormValues) => void) => () => {
    const values = filled(required);
    if (!values) return;
    setFailure(null);
    next(values);
  };

  const lines = failure?.lines.map((line) => t(line.key, line.values)) ?? [];
  return {
    form,
    busy,
    failure,
    run,
    submit,
    proceed,
    /** 直接说哪里不对 (不用问后端就知道的) */
    fail: setFailure,
    /** 说在某一格下面的 */
    errorsOf: (field: FieldName): string[] | undefined => (failure?.field === field ? lines : undefined),
    /** 说在表单最上面的 */
    alert: failure && !failure.field ? lines.join(" ") : null,
  };
}
