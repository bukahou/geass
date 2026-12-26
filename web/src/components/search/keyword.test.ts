import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { KEYWORD_MAX, keywordOf } from "./keyword";

const contract = readFileSync(new URL("../../../../api/openapi/gateway-v2.yaml", import.meta.url), "utf8");

describe("搜索词", () => {
  it("上限与契约一致", () => {
    const search = contract.split("operationId: searchAll\n")[1]?.split("operationId:")[0] ?? "";
    expect(Number(search.match(/name: q,.*maxLength: (\d+)/)?.[1])).toBe(KEYWORD_MAX);
  });
  it("去掉首尾空白, 超出的截掉", () => {
    expect(keywordOf("  夏目 友人帐 ")).toBe("夏目 友人帐");
    expect(keywordOf(null)).toBe("");
    expect(keywordOf("字".repeat(KEYWORD_MAX + 5))).toHaveLength(KEYWORD_MAX);
  });
});
