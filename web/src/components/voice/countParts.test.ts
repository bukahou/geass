import { describe, expect, it } from "vitest";
import { createTranslator } from "next-intl";
import zh from "../../../messages/zh.json";
import ja from "../../../messages/ja.json";
import { countPartsText, episodeText } from "./countParts";

// 跨库计数拆开显示: 段的先后与量词照后端给的拼, 日文换成話 / 曲; 单库只有一段; 没有段 → undefined (调用方回落)。
describe("countPartsText", () => {
  const zhT = createTranslator({ locale: "zh", messages: zh, namespace: "voice" });
  const jaT = createTranslator({ locale: "ja", messages: ja, namespace: "voice" });
  const cross = [
    { voiceType: "audio_drama" as const, count: 9, measureWord: "集" },
    { voiceType: "hanmai" as const, count: 127, measureWord: "首" },
  ];
  it("跨库: 两段按后端的顺序连起来", () => {
    expect(countPartsText(zhT, cross)).toBe("9 集 · 127 首");
    expect(countPartsText(jaT, cross)).toBe("9 話 · 127 曲");
  });
  it("单库: 一段", () => {
    expect(countPartsText(zhT, [{ voiceType: "hanmai", count: 2, measureWord: "首" }])).toBe("2 首");
  });
  it("没有段: undefined", () => {
    expect(countPartsText(zhT, [])).toBeUndefined();
    expect(countPartsText(zhT, undefined)).toBeUndefined();
  });
});

// 集号: 「第 N + 后端的量词」, 日文按量词换成話 / 曲。
describe("voice.episodeNoOf / episodeOfWord", () => {
  const zhT = createTranslator({ locale: "zh", messages: zh, namespace: "voice" });
  const jaT = createTranslator({ locale: "ja", messages: ja, namespace: "voice" });
  it("喊麦「首」, 音声「集」", () => {
    expect(zhT("episodeNoOf", { n: 3, word: "首" })).toBe("第 3 首");
    expect(zhT("episodeOfWord", { n: 2, total: 5, word: "首" })).toBe("第 2 首 / 共 5 首");
    expect(zhT("episodeOfWord", { n: 2, total: 3, word: "集" })).toBe("第 2 集 / 共 3 集");
    expect(jaT("episodeNoOf", { n: 3, word: "首" })).toBe("第 3 曲");
    expect(jaT("episodeOfWord", { n: 2, total: 5, word: "首" })).toBe("第 2 曲 / 全 5 曲");
    expect(jaT("episodeOfWord", { n: 2, total: 3, word: "集" })).toBe("第 2 話 / 全 3 話");
  });
});

// 卡片的集号: 有量词按量词写, 旧版网关没给量词时沿用「集」, 没有集号不写。
describe("episodeText", () => {
  const zhT = createTranslator({ locale: "zh", messages: zh, namespace: "voice" });
  it("按后端的量词, 有系列总数时带「共 M」", () => {
    expect(episodeText(zhT, 3, "首")).toBe("第 3 首");
    expect(episodeText(zhT, 2, "首", 5)).toBe("第 2 首 / 共 5 首");
    expect(episodeText(zhT, 2, undefined, 3)).toBe("第 2 集 / 共 3 集");
    expect(episodeText(zhT, undefined, "首")).toBeNull();
  });
});
