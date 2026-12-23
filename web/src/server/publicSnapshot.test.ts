// 网页里带的公开数据: 真的起一个小服务、走真的请求层 —— 取不到、挂住、残缺、混进私密内容时各带什么。
import { createServer, type IncomingMessage, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import type { MediaCardPage } from "@/api/v2/generated/model";

const card = (mediaType: string, title: string) => ({ mediaType, mediaId: 1, title, coverUrl: "" });
const page = (mediaType: string, title: string, extra = {}) => ({ items: [card(mediaType, title)], ...extra });

type Reply = { status?: number; body?: unknown; hang?: boolean };
const replies = new Map<string, Reply>();
const seen: { path: string; headers: IncomingMessage["headers"] }[] = [];
let server: Server;

type SnapshotModule = typeof import("./publicSnapshot");
type BrowseModule = typeof import("@/api/v2/generated/browse/browse");
let takeSnapshot: SnapshotModule["takeSnapshot"];
let unfitReason: SnapshotModule["unfitReason"];
let listRecentByType: BrowseModule["listRecentByType"];

beforeAll(async () => {
  server = createServer((req, res) => {
    const path = (req.url ?? "").split("?")[0];
    seen.push({ path, headers: req.headers });
    const reply = replies.get(path) ?? { status: 404, body: { code: "not_found", message: "没有" } };
    if (reply.hang) return;
    res.writeHead(reply.status ?? 200, { "content-type": "application/json" });
    res.end(JSON.stringify(reply.body));
  });
  await new Promise<void>((ready) => server.listen(0, "127.0.0.1", ready));
  vi.stubEnv("NEXT_PUBLIC_API_URL", `http://127.0.0.1:${(server.address() as AddressInfo).port}`);
  ({ takeSnapshot, unfitReason } = await import("./publicSnapshot"));
  ({ listRecentByType } = await import("@/api/v2/generated/browse/browse"));
});
afterAll(() => {
  server.closeAllConnections();
  server.close();
});

beforeEach(() => {
  vi.spyOn(console, "warn").mockImplementation(() => {});
  seen.length = 0;
  replies.clear();
  replies.set("/api/v2/browse/movie/recent", { body: page("movie", "一部电影") });
  replies.set("/api/v2/browse/drama/recent", { body: page("drama", "一部剧集") });
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
});

// 每个用例是不同的页面: 「上一次取到的」按页面记, 不串
let nthPage = 0;
beforeEach(() => void nthPage++);
const twoBlocks = () =>
  takeSnapshot<{ movies: MediaCardPage; dramas: MediaCardPage }>(`测试页 ${nthPage}`, {
    movies: (options) => listRecentByType("movie", undefined, options),
    dramas: (options) => listRecentByType("drama", undefined, options),
  });

describe("网页里带的公开数据", () => {
  it("各块都取到时全带上, 且请求里没有任何登录信息", async () => {
    const before = Date.now();
    const snapshot = await twoBlocks();
    expect(snapshot?.movies?.data.items[0].title).toBe("一部电影");
    expect(snapshot?.dramas?.data.items[0].title).toBe("一部剧集");
    expect(snapshot?.movies?.takenAt).toBeGreaterThanOrEqual(before);
    expect(seen).toHaveLength(2);
    for (const { headers } of seen) {
      expect(headers.authorization).toBeUndefined();
      expect(headers.cookie).toBeUndefined();
    }
  });

  it("构建阶段一条请求都不发, 也不带数据", async () => {
    vi.stubEnv("NEXT_PHASE", "phase-production-build");
    expect(await twoBlocks()).toBeNull();
    expect(seen).toHaveLength(0);
  });

  it("有一块失败 (也从没取到过): 只缺那一块", async () => {
    replies.set("/api/v2/browse/movie/recent", { status: 500, body: { code: "internal", message: "坏了" } });
    const snapshot = await twoBlocks();
    expect(snapshot?.movies).toBeUndefined();
    expect(snapshot?.dramas?.data.items).toHaveLength(1);
  });

  it("有一块挂住: 到时限就不等了, 其余照带", async () => {
    replies.set("/api/v2/browse/movie/recent", { hang: true });
    const real = AbortSignal.timeout.bind(AbortSignal);
    const limit = vi.spyOn(AbortSignal, "timeout").mockImplementation(() => real(80));
    const snapshot = await twoBlocks();
    expect(limit.mock.calls.every(([ms]) => ms <= 5000)).toBe(true);
    expect(snapshot?.movies).toBeUndefined();
    expect(snapshot?.dramas?.data.items).toHaveLength(1);
  });

  it("后端说有一部分没取到: 这一块不带, 不把残缺的给所有人看", async () => {
    replies.set("/api/v2/browse/movie/recent", { body: page("movie", "一部电影", { missing: [{ kind: "items", count: 2 }] }) });
    const snapshot = await twoBlocks();
    expect(snapshot?.movies).toBeUndefined();
    expect(snapshot?.dramas).toBeDefined();
  });

  it("这次没取到、上次取到过的: 用上次的, 时刻也还是上次的 (页面据此知道要不要在后台换)", async () => {
    const first = await twoBlocks();
    replies.set("/api/v2/browse/drama/recent", { status: 500, body: {} });
    replies.set("/api/v2/browse/movie/recent", { body: page("movie", "新的电影") });
    await new Promise((later) => setTimeout(later, 5));
    const second = await twoBlocks();
    expect(second?.dramas).toEqual(first?.dramas);
    expect(second?.movies?.data.items[0].title).toBe("新的电影");
    expect(second!.movies!.takenAt).toBeGreaterThan(first!.movies!.takenAt);
  });

  it("一块都没取到: 抛出 (Next 继续用上一份), 不返回一份空的", async () => {
    replies.set("/api/v2/browse/movie/recent", { status: 503, body: {} });
    replies.set("/api/v2/browse/drama/recent", { status: 503, body: {} });
    await expect(twoBlocks()).rejects.toThrow("一块都没取到");
  });

  it("本地 next dev 没有上一份可用: 不抛, 退回骨架", async () => {
    vi.stubEnv("NODE_ENV", "development");
    replies.clear();
    expect(await twoBlocks()).toBeNull();
  });

  it("混进私密类型的那一块整块不带", async () => {
    replies.set("/api/v2/browse/movie/recent", { body: { items: [card("movie", "一部电影"), card("av", "不该出现")] } });
    const snapshot = await twoBlocks();
    expect(JSON.stringify(snapshot)).not.toContain("不该出现");
    expect(snapshot?.movies).toBeUndefined();
    expect(snapshot?.dramas).toBeDefined();
  });
});

describe("能不能放进公开网页", () => {
  it("公开类型、空的 missing 都能放", () => {
    for (const type of ["anime", "movie", "drama", "album", "song"]) expect(unfitReason({ a: [{ card: card(type, "x") }] }), type).toBeNull();
    expect(unfitReason({ sections: [], missing: [] })).toBeNull();
    expect(unfitReason(null)).toBeNull();
  });

  it("私密类型藏在多深都认得出, 包括图表的类型清单", () => {
    for (const type of ["av", "uraanime", "threed", "clip", "voice"]) {
      expect(unfitReason({ a: [{ card: card(type, "x") }] }), type).toContain("私密");
      expect(unfitReason({ chart: { mediaTypes: ["anime", type], columns: [] } }), type).toContain("私密");
    }
  });
});
