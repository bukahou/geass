import { describe, expect, it } from "vitest";
import { ApiError, isTooManyRequests } from "./error";

describe("isTooManyRequests", () => {
  it("只看错误码, 不看文案", () => {
    expect(isTooManyRequests(new ApiError({ code: "too_many_requests", message: "随便什么话" }))).toBe(true);
    expect(isTooManyRequests(new ApiError({ code: "internal", message: "搜得太快了, 过几秒再试" }))).toBe(false);
  });
  it("断网这类没有错误码的不算", () => {
    expect(isTooManyRequests(new Error("Request failed with status code 429"))).toBe(false);
    expect(isTooManyRequests(undefined)).toBe(false);
  });
});
