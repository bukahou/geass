import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { COLLECTION_NAME_MAX, nameLength, nameProblem, trimName } from "./collectionName";

const contract = readFileSync(new URL("../../../../api/openapi/gateway-v2.yaml", import.meta.url), "utf8");

/** 契约里某个操作的请求体给 name 定的上限 */
function maxLengthOf(operationId: string): number {
  const body = contract.split(`operationId: ${operationId}\n`)[1]?.split("operationId:")[0] ?? "";
  return Number(body.match(/name: \{ type: string, minLength: 1, maxLength: (\d+) \}/)?.[1]);
}

describe("片单名", () => {
  it("上限与契约一致 (新建、改名两处)", () => {
    expect([maxLengthOf("createCollection"), maxLengthOf("updateCollection")]).toEqual([COLLECTION_NAME_MAX, COLLECTION_NAME_MAX]);
  });
  it("按字数不按字节、也不按 UTF-16 数: 中文与表情都算 1 个", () => {
    expect(nameLength("周末看")).toBe(3);
    expect(nameLength("周末🎬")).toBe(3);
    // 组合表情由几个码位拼成, 与后端数法相同
    expect(nameLength("👨‍👩‍👧")).toBe(5);
    expect(nameProblem("🎬".repeat(64))).toBeNull();
    expect(nameProblem("🎬".repeat(65))).toBe("tooLong");
  });
  it("首尾空白不算 (含全角空格与 U+0085), 只有空白 = 空", () => {
    expect(trimName(" \u3000周末 看\u0085\n")).toBe("周末 看");
    expect(nameProblem(" \u3000\u0085\t")).toBe("empty");
    expect(nameProblem(`  ${"片".repeat(64)}  `)).toBeNull();
  });
});
