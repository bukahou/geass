import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/core/error";
import type { Collection } from "@/api/v2/generated/model";
import { createWorkCollections, rowCount, type ToggleOutcome } from "./workCollections";

const list = (id: number, name: string, itemCount: number, containsMedia: boolean, extra: Partial<Collection> = {}): Collection => ({ id, name, kind: "manual", itemCount, containsMedia, ...extra });
const AUTO: Collection = { id: -1, name: "在追", kind: "auto", autoKey: "following", itemCount: 3 };
const GONE = new ApiError({ code: "not_found", message: "片单不存在" });

/** 每个请求都停住, 由测试放行 */
function setup() {
  const sent: string[] = [];
  const gates: { ok: (v?: unknown) => Promise<void>; fail: (e?: unknown) => Promise<void> }[] = [];
  const settle = () => new Promise<void>((r) => setTimeout(r));
  const hold = <T>(what: string) =>
    new Promise<T>((ok, no) => {
      sent.push(what);
      gates.push({ ok: (v) => (ok(v as T), settle()), fail: (e = new Error("断网")) => (no(e), settle()) });
    });
  let t = 0;
  const model = createWorkCollections({ list: () => hold("取"), create: (name) => hold(`建 ${name}`), add: (id) => hold(`加 ${id}`), remove: (id) => hold(`移 ${id}`) }, () => t);
  const outcomes: ToggleOutcome[] = [];
  const view = () => model.get().rows.map((r) => `${r.name}${r.has ? "✓" : ""} ${rowCount(r)}`);
  return { model, sent, gates, outcomes, done: (o: ToggleOutcome) => outcomes.push(o), view, pass: (ms: number) => (t += ms) };
}

async function loaded() {
  const x = setup();
  void x.model.load();
  await x.gates[0].ok([AUTO, list(3, "周末看", 9, false), list(2, "科幻", 5, true)]);
  return x;
}

describe("作品在哪几张片单里", () => {
  it("只列手建的, 顺序照后端", async () => {
    const { model, view } = await loaded();
    expect(model.get().status).toBe("loaded");
    expect(view()).toEqual(["周末看 9", "科幻✓ 5"]);
  });

  it("点一行立刻变 (件数一起), 写完报一次", async () => {
    const { model, sent, gates, outcomes, done, view } = await loaded();
    model.toggle(3, done);
    model.toggle(2, done);
    expect(view()).toEqual(["周末看✓ 10", "科幻 4"]);
    await gates[1].ok();
    await gates[2].ok();
    expect(sent.slice(1)).toEqual(["加 3", "移 2"]);
    expect(outcomes).toEqual(["added", "removed"]);
  });

  it("没写成: 改回", async () => {
    const { model, gates, outcomes, done, view } = await loaded();
    model.toggle(3, done);
    await gates[1].fail();
    expect([view()[0], outcomes]).toEqual(["周末看 9", ["failed"]]);
  });

  it("片单已被别处删掉: 从列表里拿掉, 单独说明", async () => {
    const { model, gates, outcomes, done, view } = await loaded();
    model.toggle(3, done);
    await gates[1].fail(GONE);
    expect([view(), outcomes]).toEqual([["科幻✓ 5"], ["gone"]]);
  });

  it("同一行连点三下: 不同时发, 最后停在点的那个样子", async () => {
    const { model, sent, gates, outcomes, done, view } = await loaded();
    model.toggle(3, done);
    model.toggle(3, done);
    model.toggle(3, done);
    expect(sent).toEqual(["取", "加 3"]);
    await gates[1].ok();
    expect(sent).toEqual(["取", "加 3"]);
    expect([view()[0], outcomes]).toEqual(["周末看✓ 10", ["added"]]);
    model.toggle(3, done);
    model.toggle(3, done);
    await gates[2].ok();
    expect(sent).toEqual(["取", "加 3", "移 3", "加 3"]);
  });

  it("重取的途中点了一行: 晚回来的旧结果盖不掉它; 之后再取的算数", async () => {
    const { model, gates, done, view } = await loaded();
    void model.load();
    model.toggle(3, done);
    await gates[2].ok();
    await gates[1].ok([list(3, "周末看", 9, false), list(2, "科幻", 5, true)]);
    expect(view()).toEqual(["周末看✓ 10", "科幻✓ 5"]);
    void model.load();
    await gates[3].ok([list(3, "改了名", 11, true)]);
    expect(view()).toEqual(["改了名✓ 11"]);
  });

  it("取不到: 说取不到, 再取一次就好; 手里已有一份时接着用", async () => {
    const { model, gates, view } = setup();
    void model.load();
    await gates[0].fail();
    expect(model.get().status).toBe("failed");
    void model.load();
    expect(model.get().status).toBe("loading");
    await gates[1].ok([list(3, "周末看", 9, false)]);
    void model.load();
    await gates[2].fail();
    expect([model.get().status, view()]).toEqual(["loaded", ["周末看 9"]]);
  });

  it("打开面板: 30 秒内取过就不再取; 同时要两次只发一个", async () => {
    const { model, sent, pass } = await loaded();
    void model.refresh();
    expect(sent).toHaveLength(1);
    pass(30_001);
    void model.refresh();
    void model.refresh();
    expect(sent).toHaveLength(2);
  });
});

describe("当场新建并加入", () => {
  it("两步都成", async () => {
    const { model, sent, gates, view } = await loaded();
    const result = model.create("想重温的");
    await gates[1].ok(list(7, "想重温的", 0, false, { containsMedia: undefined }));
    await gates[2].ok();
    expect(await result).toBe("added");
    expect(sent.slice(1)).toEqual(["建 想重温的", "加 7"]);
    expect(view()[0]).toBe("想重温的✓ 1");
  });

  it("建好了但没加进去: 说清楚是哪一步, 片单留在列表里没打勾", async () => {
    const { model, gates, view } = await loaded();
    const result = model.create("想重温的");
    await gates[1].ok(list(7, "想重温的", 0, false));
    await gates[2].fail();
    expect(await result).toBe("createdOnly");
    expect(view()[0]).toBe("想重温的 0");
  });

  it("还没加完就去点那一行: 两边都有结果, 以最后点的为准", async () => {
    const { model, gates, outcomes, done, view } = await loaded();
    const made = model.create("新的");
    await gates[1].ok(list(9, "新的", 0, false));
    model.toggle(9, done); // 加入的请求还在路上, 又点成移出
    await gates[2].ok();
    await gates[3].ok();
    expect(await Promise.race([made, new Promise((r) => setTimeout(() => r("一直没有结果"), 50))])).toBe("createdOnly");
    expect(outcomes).toEqual(["removed"]);
    expect(view()[0]).toBe("新的 0");
  });

  it("没建成: 列表不变", async () => {
    const { model, sent, gates, view } = await loaded();
    const result = model.create("想重温的");
    await gates[1].fail();
    expect([await result, view().length, sent.length]).toEqual(["failed", 2, 2]);
  });

  it("取的途中建好的片单, 旧结果里没有也不丢", async () => {
    const { model, gates, view } = await loaded();
    void model.load();
    const result = model.create("想重温的");
    await gates[2].ok(list(7, "想重温的", 0, false));
    await gates[3].ok();
    await result;
    await gates[1].ok([list(3, "周末看", 9, false)]);
    expect(view()).toEqual(["想重温的✓ 1", "周末看 9"]);
  });
});
