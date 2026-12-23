import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/core/error";
import { savedText, saveOutcome } from "./saveOutcome";

describe("保存的结果", () => {
  it("被别人改过: 交出是哪几项; 批量没有明细也认得", async () => {
    const conflicts = [{ key: "studio", label: "制作公司", current: "x", currentText: "x" }];
    const body = { code: "edit_conflict", message: "有 1 项刚被改过：制作公司", conflicts };
    expect(await saveOutcome(Promise.reject(new ApiError(body)))).toEqual({ kind: "conflict", message: body.message, conflicts });
    expect(await saveOutcome(Promise.reject(new ApiError({ code: "edit_conflict", message: "有人改过" })))).toEqual({ kind: "conflict", message: "有人改过", conflicts: [] });
  });

  it("后端说得出原因的原样显示, 说不出的给一句重试", async () => {
    for (const code of ["invalid_argument", "already_exists", "failed_precondition", "not_found"]) {
      expect(await saveOutcome(Promise.reject(new ApiError({ code, message: "原因" })))).toEqual({ kind: "failed", message: "原因" });
    }
    expect(await saveOutcome(Promise.reject(new ApiError({ code: "internal", message: "服务器内部错误" })))).toEqual({ kind: "failed", message: "没有存上，请再试一次" });
    expect(await saveOutcome(Promise.reject(new Error("断网")))).toEqual({ kind: "failed", message: "没有存上，请再试一次" });
  });

  it("存上了: 说清主站什么时候看得到", async () => {
    expect(await saveOutcome(Promise.resolve({ changed: 1, unchanged: 0 }))).toEqual({ kind: "saved", result: { changed: 1, unchanged: 0 } });
    expect(savedText({ changed: 1, unchanged: 0 })).toBe("已保存，主站刷新就能看到");
    expect(savedText({ changed: 0, unchanged: 1 })).toBe("内容没有变化");
    expect(savedText({ changed: 1, unchanged: 0, staleSeconds: 43200 })).toBe("已保存，主站的筛选选项最多 12 小时后更新");
    expect(savedText({ changed: 1, unchanged: 0, staleSeconds: 90 })).toBe("已保存，主站的筛选选项最多 2 分钟后更新");
    expect(savedText({ changed: 3, unchanged: 2 }, 5)).toBe("3 部已保存，2 部本来就是这样，主站刷新就能看到");
    expect(savedText({ changed: 5, unchanged: 0, staleSeconds: 3600 }, 5)).toBe("5 部已保存，主站的筛选选项最多 1 小时后更新");
  });
});
