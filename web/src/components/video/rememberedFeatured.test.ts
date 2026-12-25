import { beforeEach, describe, expect, it, vi } from "vitest";
import { FEATURED_TODAY_KEY, clearAccountStorage } from "@/api/core/accountStorage";
import type { FeaturedItem, MediaCard } from "@/api/v2/generated/model";
import { recallFeatured, rememberFeatured } from "./rememberedFeatured";

const stored = new Map<string, string>();
const storage = { getItem: (k: string) => stored.get(k) ?? null, setItem: (k: string, v: string) => void stored.set(k, v), removeItem: (k: string) => void stored.delete(k) };
beforeEach(() => {
  stored.clear();
  vi.stubGlobal("window", {});
  vi.stubGlobal("localStorage", storage);
});

const card = (extra: Partial<MediaCard> = {}): MediaCard => ({ mediaType: "movie", mediaId: 7, title: "主打的电影", coverUrl: "https://cdn.example.com/7.jpg", ...extra });
const items: FeaturedItem[] = [
  { kind: "today", card: card({ backdropUrl: "https://cdn.example.com/7w.jpg", rating: 8.1, year: 2020, durationSeconds: 6000, description: "简介" }) },
  { kind: "recent", card: card({ mediaType: "anime", mediaId: 8, title: "第二部", totalEpisodes: 12, isCompleted: false }) },
];
// 东京时间 12 月 25 日 23:59 与 26 日 00:00
const LATE = new Date("2026-12-25T14:59:00Z");
const MIDNIGHT = new Date("2026-12-25T15:00:00Z");

describe("本机记住今天自己那一份主打位", () => {
  it("同一个账号、同一天: 原样读回", () => {
    rememberFeatured("a", items, LATE);
    expect(recallFeatured("a", LATE)).toEqual(items);
  });

  it("换了账号、过了东京时间零点: 当没有", () => {
    rememberFeatured("a", items, LATE);
    expect(recallFeatured("b", LATE)).toBeNull();
    expect(recallFeatured("a", MIDNIGHT)).toBeNull();
  });

  it("只记主打位画得到的资料: 我的进度、番号这类不进去", () => {
    rememberFeatured("a", [{ kind: "today", card: card({ code: "X-1", artist: "谁", myProgress: { isCompleted: true } as MediaCard["myProgress"] }) }], LATE);
    expect(stored.get(FEATURED_TODAY_KEY)).not.toMatch(/X-1|谁|myProgress/);
    expect(recallFeatured("a", LATE)?.[0].card.title).toBe("主打的电影");
  });

  it("混进私密类型: 不记; 存着的里面有也不认", () => {
    rememberFeatured("a", items, LATE);
    rememberFeatured("a", [...items, { kind: "recent", card: card({ mediaType: "av" }) }], LATE);
    expect(stored.has(FEATURED_TODAY_KEY)).toBe(false);
    rememberFeatured("a", items, LATE);
    stored.set(FEATURED_TODAY_KEY, stored.get(FEATURED_TODAY_KEY)!.replace('"anime"', '"av"'));
    expect(recallFeatured("a", LATE)).toBeNull();
  });

  it("存的东西坏了、缺了、是旧格式: 当没有, 不报错", () => {
    rememberFeatured("a", items, LATE);
    const good = stored.get(FEATURED_TODAY_KEY)!;
    const parsed = JSON.parse(good);
    const broken = [
      "", "{", "null", "1", "[]", "{}",
      JSON.stringify({ ...parsed, version: 0 }),
      JSON.stringify({ ...parsed, items: [] }),
      JSON.stringify({ ...parsed, items: "x" }),
      JSON.stringify({ ...parsed, items: [null] }),
      JSON.stringify({ ...parsed, items: [{ kind: "today" }] }),
      JSON.stringify({ ...parsed, items: [{ kind: "别的", card: card() }] }),
      JSON.stringify({ ...parsed, items: [{ kind: "today", card: { ...card(), title: "" } }] }),
      JSON.stringify({ ...parsed, items: [{ kind: "today", card: { ...card(), mediaId: "7" } }] }),
      JSON.stringify({ ...parsed, items: [{ kind: "today", card: { ...card(), rating: "8" } }] }),
      JSON.stringify({ ...parsed, items: [{ kind: "today", card: { ...card(), coverUrl: undefined } }] }),
    ];
    for (const value of broken) {
      stored.set(FEATURED_TODAY_KEY, value);
      expect(recallFeatured("a", LATE), value).toBeNull();
    }
    // 对照: 没动过的那份读得出来
    stored.set(FEATURED_TODAY_KEY, good);
    expect(recallFeatured("a", LATE)).not.toBeNull();
  });

  it("取到空的阵容: 把旧的也去掉", () => {
    rememberFeatured("a", items, LATE);
    rememberFeatured("a", [], LATE);
    expect(stored.size).toBe(0);
  });

  it("退出登录: 清掉; 存储被禁用时都不报错", () => {
    rememberFeatured("a", items, LATE);
    clearAccountStorage();
    expect(recallFeatured("a", LATE)).toBeNull();
    const blocked = () => {
      throw new Error("存储被禁用");
    };
    vi.stubGlobal("localStorage", { getItem: blocked, setItem: blocked, removeItem: blocked });
    expect(() => (rememberFeatured("a", items, LATE), clearAccountStorage())).not.toThrow();
    expect(recallFeatured("a", LATE)).toBeNull();
  });
});
