import { describe, expect, it } from "vitest";
import { groupedCode, handoverText, validHours } from "./setupCode";

const CODE = "K7QMR4TZXA2WNJ5HDC63YBVPSE";

describe("设定码", () => {
  it("五个字一组, 不丢字", () => {
    expect(groupedCode(CODE)).toBe("K7QMR 4TZXA 2WNJ5 HDC63 YBVPSE");
    for (let n = 1; n <= 40; n++) {
      const code = "ABCDEFGHIJ".repeat(4).slice(0, n);
      const groups = groupedCode(code).split(" ");
      expect(groups.join(""), String(n)).toBe(code);
      if (n >= 5) expect(Math.min(...groups.map((g) => g.length)), String(n)).toBeGreaterThanOrEqual(5);
    }
  });
  it("刚发的写足小时数", () => {
    expect(validHours("2031-03-02T10:00:00+09:00", Date.parse("2031-03-01T10:00:03+09:00"))).toBe(24);
    expect(validHours("2031-03-01T10:00:00+09:00", Date.parse("2031-03-01T10:00:00+09:00"))).toBe(1);
  });
  it("复制的三行", () => {
    expect(handoverText({ username: "aoi.k", code: CODE }, "https://site.example.test/setup")).toBe("登录名：aoi.k\n设定码：K7QMR 4TZXA 2WNJ5 HDC63 YBVPSE\n在哪设：https://site.example.test/setup");
  });
});
