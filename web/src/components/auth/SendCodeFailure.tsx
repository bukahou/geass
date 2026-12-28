"use client";

/**
 * 验证码没发成时, 表单最上面的提示。
 *
 * ⭐ 「太频繁」多半是刚发过一封: 发完刷新了页面, 或切去看邮件时手机浏览器重新载入了这一页。那封里的码还能用, 给一条直接去填的路。
 */
import { useTranslations } from "next-intl";
import { Notice, TextLink } from "@/components/desk/form";
import type { AccountFailure } from "./failure";

interface SendCodeFailureProps {
  /** 没成的原因 (useAccountForm 的 alert); null = 没有要说的 */
  alert: string | null;
  failure: AccountFailure | null;
  onHaveCode: () => void;
}

export function SendCodeFailure({ alert, failure, onHaveCode }: SendCodeFailureProps) {
  const t = useTranslations("auth.resend");
  if (!alert) return null;
  return <Notice title={alert}>{failure?.reason === "throttled" && t.rich("haveCode", { go: (words) => <TextLink onClick={onHaveCode}>{words}</TextLink> })}</Notice>;
}
