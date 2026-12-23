import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/core/error";
import { isRefusal, orRefusal } from "./refusal";

describe("后端拒绝与没取到分开", () => {
  it("条件不成立、没有这部作品、数据库不让写: 变成结果, 带后端说的原因", async () => {
    for (const [code, refused] of [["invalid_argument", "invalid"], ["not_found", "notFound"], ["failed_precondition", "invalid"]] as const) {
      const result = await orRefusal<object>(Promise.reject(new ApiError({ code, message: "原因" })));
      expect(result).toEqual({ refused, message: "原因" });
      expect(isRefusal(result)).toBe(true);
    }
  });

  it("其余错误照样抛出; 成功原样返回", async () => {
    await expect(orRefusal(Promise.reject(new ApiError({ code: "internal", message: "x" })))).rejects.toThrow("x");
    await expect(orRefusal(Promise.reject(new Error("断网")))).rejects.toThrow("断网");
    const page = { total: 0 };
    expect(await orRefusal(Promise.resolve(page))).toBe(page);
    expect(isRefusal(page)).toBe(false);
  });
});
