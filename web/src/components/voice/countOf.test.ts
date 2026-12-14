import { describe, expect, it } from "vitest";
import { createTranslator } from "next-intl";
import zh from "../../../messages/zh.json";
import ja from "../../../messages/ja.json";

// 「N + 量词」: 量词是后端给的 measureWord (音声「集」、喊麦「首」), 文案只做本地化:
// 中文原样拼, 日文换成日文的量词 (集 → 話、首 → 曲), 认不得的量词原样拼。
describe("voice.countOf", () => {
  const zhT = createTranslator({ locale: "zh", messages: zh, namespace: "voice" });
  const jaT = createTranslator({ locale: "ja", messages: ja, namespace: "voice" });
  it("中文: 数 + 后端的量词", () => {
    expect(zhT("countOf", { n: 12, word: "首" })).toBe("12 首");
    expect(zhT("countOf", { n: 3, word: "集" })).toBe("3 集");
  });
  it("日文: 换成日文量词, 认不得的原样拼", () => {
    expect(jaT("countOf", { n: 12, word: "首" })).toBe("12 曲");
    expect(jaT("countOf", { n: 3, word: "集" })).toBe("3 話");
    expect(jaT("countOf", { n: 2, word: "部" })).toBe("2 部");
  });
});
