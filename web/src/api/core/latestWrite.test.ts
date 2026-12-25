import { describe, expect, it } from "vitest";
import { latestWrite } from "./latestWrite";

/** 每个请求都停住, 由测试决定什么时候成、什么时候败 */
function controlled<T>(initial: T) {
  const calls: { value: T; ok: () => Promise<void>; fail: (e?: unknown) => Promise<void> }[] = [];
  const events: string[] = [];
  const settle = () => new Promise<void>((r) => setTimeout(r));
  const write = latestWrite<T>(
    initial,
    (value) =>
      new Promise<void>((ok, no) => {
        calls.push({ value, ok: () => (ok(), settle()), fail: (e = new Error("断网")) => (no(e), settle()) });
      }),
    { saved: (v) => events.push(`存了 ${v}`), failed: (back) => events.push(`改回 ${back}`) },
  );
  return { write, calls, events, sent: () => calls.map((c) => c.value) };
}

describe("连着改几次, 最后一次说了算", () => {
  it("同一时刻只有一个请求, 中间的跳过", async () => {
    const { write, calls, events, sent } = controlled(0);
    write.want(3);
    write.want(4);
    write.want(5);
    expect(sent()).toEqual([3]);
    await calls[0].ok();
    expect(sent()).toEqual([3, 5]);
    expect(events).toEqual([]);
    await calls[1].ok();
    expect(events).toEqual(["存了 5"]);
    expect(write.busy()).toBe(false);
  });

  it("第一个还没回来就改回原样: 仍要再发一次, 否则服务器停在第一个", async () => {
    const { write, calls, events, sent } = controlled(3);
    write.want(5);
    write.want(3);
    await calls[0].ok();
    expect(sent()).toEqual([5, 3]);
    await calls[1].ok();
    expect(events).toEqual(["存了 3"]);
  });

  it("失败改回上一次存住的, 只报一次", async () => {
    const { write, calls, events } = controlled(3);
    write.want(5);
    await calls[0].fail();
    expect(events).toEqual(["改回 3"]);
    write.want(5);
    expect(calls).toHaveLength(2);
  });

  it("前一个失败但后面又改过: 不改回, 接着发新的", async () => {
    const { write, calls, events, sent } = controlled(3);
    write.want(4);
    write.want(5);
    await calls[0].fail();
    expect(events).toEqual([]);
    expect(sent()).toEqual([4, 5]);
    await calls[1].ok();
    expect(events).toEqual(["存了 5"]);
  });

  it("失败时已改回原来的值: 说不准服务器收没收到, 也要再发一次", async () => {
    const { write, calls, sent } = controlled(3);
    write.want(5);
    write.want(3);
    await calls[0].fail();
    expect(sent()).toEqual([5, 3]);
  });

  it("改成现在的值: 不发", () => {
    const { write, calls } = controlled(3);
    write.want(3);
    expect(calls).toHaveLength(0);
  });

  it("停了之后不再发后面的, 也不再回调", async () => {
    const { write, calls, events } = controlled(3);
    write.want(4);
    write.want(5);
    write.stop();
    await calls[0].ok();
    expect(calls).toHaveLength(1);
    expect(events).toEqual([]);
  });
});
