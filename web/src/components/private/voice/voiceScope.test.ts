import { describe, expect, it } from "vitest";
import { readVoiceScope, voiceScopeHref, voiceScopeKey, voiceScopeParams, voiceScopePatch } from "./voiceScope";

const read = (q: string) => readVoiceScope(new URLSearchParams(q));

describe("音声分类页的出品方 / 季筛选 (网址)", () => {
  it("读: 出品方 / 出品方 + 季 / 其他; 不合法的季当作没给, 季只在选了出品方时有效", () => {
    expect(read("type=voice")).toEqual({});
    expect(read("studio=步非烟")).toEqual({ studio: "步非烟" });
    expect(read("studio=步非烟&season=2")).toEqual({ studio: "步非烟", seasonNo: 2 });
    expect(read("studio=步非烟&season=0")).toEqual({ studio: "步非烟" });
    expect(read("studio=步非烟&season=x")).toEqual({ studio: "步非烟" });
    expect(read("season=2")).toEqual({});
    expect(read("nostudio=1&studio=步非烟")).toEqual({ noStudio: true });
  });

  it("写: 换出品方时清掉季, 「其他」不带出品方; 读写往返一致", () => {
    expect(voiceScopePatch({ studio: "步非烟" })).toEqual({ studio: "步非烟", season: null, nostudio: null });
    expect(voiceScopePatch({ noStudio: true })).toEqual({ studio: null, season: null, nostudio: "1" });
    expect(voiceScopePatch({})).toEqual({ studio: null, season: null, nostudio: null });
    for (const sc of [{ studio: "步非烟", seasonNo: 3 }, { noStudio: true }, { studio: "小苮儿" }]) {
      const href = voiceScopeHref(sc);
      expect(href.startsWith("/private?type=voice")).toBe(true);
      expect(readVoiceScope(new URLSearchParams(href.split("?")[1]))).toEqual(sc);
    }
    expect(voiceScopeHref({})).toBe("/private?type=voice");
  });

  it("接口参数与 key", () => {
    expect(voiceScopeParams({ noStudio: true })).toEqual({ studio: undefined, seasonNo: undefined, noStudio: true });
    expect(voiceScopeParams({ studio: "步非烟", seasonNo: 2 })).toEqual({ studio: "步非烟", seasonNo: 2, noStudio: undefined });
    expect(new Set([voiceScopeKey({}), voiceScopeKey({ studio: "步非烟" }), voiceScopeKey({ studio: "步非烟", seasonNo: 2 }), voiceScopeKey({ noStudio: true })]).size).toBe(4);
  });
});
