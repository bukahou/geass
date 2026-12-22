import { describe, expect, it } from "vitest";
import { queuePlace } from "./workQueue";

describe("逐个补的次序", () => {
  const items = ["anime:3", "anime:1", "voice:1"];
  it("按开始时的次序, 说得出第几部、下一部是谁", () => {
    expect(queuePlace(items, "anime:3")).toEqual({ position: 1, total: 3, next: "anime:1" });
    expect(queuePlace(items, "voice:1")).toEqual({ position: 3, total: 3, next: null });
  });
  it("不在这一批里 (直接打开的、清单没了) 就不算逐个补", () => {
    expect(queuePlace(items, "anime:9")).toBeNull();
    expect(queuePlace([], "anime:3")).toBeNull();
  });
});
