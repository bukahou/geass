import { describe, expect, it } from "vitest";
import { deviceLeavingText, loginMethodText, signInLine, takesEffect } from "./accountText";

describe("账号的几句话", () => {
  it("登录方式", () => {
    const [password, google, unset] = [{ passwordSet: true }, { passwordSet: false, providerName: "Google" }, { passwordSet: false }];
    expect([password, google, unset].map(loginMethodText)).toEqual(["密码", "Google", "还没设密码"]);
    expect([password, google, unset].map(signInLine)).toEqual(["密码登录", "Google 登录", "还没设密码"]);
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
