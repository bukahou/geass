import type { AccountRules } from "@/api/v2/generated/model";
import type { AccountFailure } from "./failure";

/** 邮箱验证码: 只留数字。粘贴来的常带空格或连字符, 日文输入法打出来的是全角数字 */
export const readEmailCode = (typed: string): string => typed.normalize("NFKC").replace(/\D/g, "");

/** 位数不对就不用交了: 一个码只能错几次 */
export function emailCodeProblem(code: string, rules: AccountRules | null): AccountFailure | null {
  if (!rules || code.length === rules.code.length) return null;
  return { field: "code", lines: [{ key: "failures.code_length", values: { length: rules.code.length } }] };
}
