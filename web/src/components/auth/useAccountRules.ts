"use client";

import { loadAccountRules } from "@/api/auth";
import type { AccountRules } from "@/api/v2/generated/model";
import { useSection } from "@/components/desk";

/**
 * 注册、设密码要守的规则 (几位、能用哪些字符、开不开放注册), 由后端定。
 * null = 还没取到, 或取不到: 页面少几句提示, 表单照样能用, 提交时由后端说明。
 */
export function useAccountRules(): AccountRules | null {
  const { state } = useSection(loadAccountRules);
  return state.status === "loaded" ? (state.data ?? null) : null;
}

/** 文案里写得出来的那一种用户名规则。后端换了规则, 就只说长度, 不说错 */
const DESCRIBED_USERNAME_PATTERN = "^[A-Za-z0-9_.-]+$";

export const usernameTipKey = (rules: AccountRules) => (rules.username.pattern === DESCRIBED_USERNAME_PATTERN ? "tips.username" : "tips.usernameLength");
