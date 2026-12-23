import { describe, expect, it } from "vitest";
import { deviceLeavingText, loginMethodText, takesEffect } from "./accountText";

describe("账号的几句话", () => {
  it("登录方式", () => {
    expect(loginMethodText({ hasPassword: true, hasThirdParty: false })).toBe("密码");
    expect(loginMethodText({ hasPassword: true, hasThirdParty: true })).toBe("密码、第三方");
    expect(loginMethodText({ hasPassword: false, hasThirdParty: false })).toBe("没有");
  });
  it("退出单台不说成已经退出", () => {
    expect(deviceLeavingText("Chrome · macOS", 15)).toBe("Chrome · macOS 最多 15 分钟后退出");
    expect(deviceLeavingText("", 15)).toBe("认不出的设备 最多 15 分钟后退出");
  });
  it("立刻生效与否照后端说的写", () => {
    expect(takesEffect(true, 15)).toBe("立刻");
    expect(takesEffect(false, 15)).toBe("最多 15 分钟后");
  });
});
