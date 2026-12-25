import { describe, expect, it } from "vitest";
import { createWorkToggle } from "./workToggle";

/** 可以控制先后的假服务器: 请求发出后停在路上, 由测试决定什么时候到、成不成 */
function setup(initial: boolean) {
  const sent: string[] = [];
  const waiting: { value: boolean; ok: () => void; fail: () => void }[] = [];
  let server = initial;
  const seen = { shown: [] as boolean[], turnedOn: 0, failed: 0 };
  const request = (value: boolean) => () => {
    sent.push(value ? "开" : "关");
    return new Promise<void>((resolve, reject) => waiting.push({ value, ok: () => ((server = value), resolve()), fail: () => reject(new Error("断网")) }));
  };
  const toggle = createWorkToggle(
    initial,
    { turnOn: request(true), turnOff: request(false) },
    { show: (on) => seen.shown.push(on), turnedOn: () => seen.turnedOn++, failed: () => seen.failed++ },
  );
  const settle = async (how: "ok" | "fail" = "ok") => {
    waiting.shift()?.[how]();
    for (let i = 0; i < 6; i++) await Promise.resolve();
  };
  return { toggle, sent, waiting, seen, settle, server: () => server };
}

describe("收藏 / 追番的开关", () => {
  it("点一下: 立刻变, 存好后说一声; 取消时不说", async () => {
    const f = setup(false);
    f.toggle.flip();
    expect(f.seen).toMatchObject({ shown: [true], turnedOn: 0 });
    await f.settle();
    expect(f.seen).toMatchObject({ turnedOn: 1, failed: 0 });
    f.toggle.flip();
    await f.settle();
    expect(f.server()).toBe(false);
    expect(f.seen).toMatchObject({ shown: [true, false], turnedOn: 1 });
  });

  it("连点五下: 同一时刻只有一个请求在路上, 服务器上留下的与按钮一致", async () => {
    const f = setup(false);
    for (let i = 0; i < 5; i++) f.toggle.flip();
    expect(f.waiting).toHaveLength(1);
    expect(f.seen.shown.at(-1)).toBe(true);
    await f.settle();
    expect(f.waiting).toHaveLength(0);
    expect(f.server()).toBe(true);
    expect(f.sent).toEqual(["开"]);
  });

  it("连点两下: 先打开再取消, 按顺序发, 不提示已加入", async () => {
    const f = setup(false);
    f.toggle.flip();
    f.toggle.flip();
    await f.settle();
    await f.settle();
    expect(f.sent).toEqual(["开", "关"]);
    expect(f.server()).toBe(false);
    expect(f.seen).toMatchObject({ turnedOn: 0, failed: 0 });
    expect(f.seen.shown.at(-1)).toBe(false);
  });

  it("没存成: 改回来并提示, 之后还能再点", async () => {
    const f = setup(true);
    f.toggle.flip();
    await f.settle("fail");
    expect(f.seen).toMatchObject({ shown: [false, true], failed: 1, turnedOn: 0 });
    f.toggle.flip();
    await f.settle();
    expect(f.server()).toBe(false);
    expect(f.seen.shown.at(-1)).toBe(false);
  });

  it("换了账号就不再发后面的", async () => {
    const f = setup(false);
    f.toggle.flip();
    f.toggle.flip();
    f.toggle.stop();
    await f.settle();
    expect(f.sent).toEqual(["开"]);
    expect(f.seen).toMatchObject({ turnedOn: 0, failed: 0 });
  });
});
