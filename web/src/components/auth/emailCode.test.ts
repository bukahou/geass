import { describe, expect, it } from "vitest";
import type { AccountRules } from "@/api/v2/generated/model";
import { emailCodeProblem, readEmailCode } from "./emailCode";

const rules = { code: { length: 6, ttlSeconds: 600 } } as AccountRules;

describe("邮箱验证码", () => {
  it.each(["482913", " 482 913 ", "482-913", "482\u00a0913", "４８２９１３", "482913\n"])("%j 读成 482913", (typed) => {
    expect(readEmailCode(typed)).toBe("482913");
    expect(emailCodeProblem(readEmailCode(typed), rules)).toBeNull();
  });

  it("位数不对不交, 几位由规则说了算; 规则取不到就交给后端", () => {
    expect(emailCodeProblem("48291", rules)).toEqual({ field: "code", lines: [{ key: "failures.code_length", values: { length: 6 } }] });
    expect(emailCodeProblem("482913", { ...rules, code: { length: 8, ttlSeconds: 600 } })).not.toBeNull();
    expect(emailCodeProblem("48291", null)).toBeNull();
  });
});
