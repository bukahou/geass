import { describe, expect, it } from "vitest";
import ja from "../../../../messages/ja.json";
import zh from "../../../../messages/zh.json";
import { FAILURE_REASONS, failureReasonOf } from "./failureReason";

describe("第三方登录的失败原因", () => {
  it("名单里的原样认, 之外的一律按未知, 不回显", () => {
    for (const code of FAILURE_REASONS) expect(failureReasonOf(code)).toBe(code);
    for (const code of ["", "Banned", "账号异常，请致电解锁", "<b>x</b>", "unknown", "profile"]) {
      expect(failureReasonOf(code)).toBe("unknown");
    }
  });

  it("每一种在两种语言里都有自己的说法", () => {
    for (const messages of [zh, ja]) {
      const errors: Record<string, string> = messages.auth.callback.errors;
      const texts = [...FAILURE_REASONS, "unknown"].map((code) => errors[code]);
      expect(texts.every(Boolean)).toBe(true);
      expect(new Set(texts).size).toBe(texts.length);
    }
  });
});
