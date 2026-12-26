import { describe, expect, it } from "vitest";
import type { MediaType, SearchGroup } from "@/api/v2/generated/model";
import { foundOf, mergeFound } from "./foundGroups";

const group = (mediaType: MediaType, id: number): SearchGroup => ({ mediaType, total: 1, items: [{ mediaType, mediaId: id, title: "T", coverUrl: "" }] });
const kinds = (gs: SearchGroup[]) => gs.map((g) => `${g.mediaType}${g.items[0].mediaId}`);

describe("补上没搜成的几类", () => {
  it("合计照后端给的, 没给就没有 (⛔ 不把各组相加)", () => {
    expect(foundOf("a", { groups: [group("anime", 1)], total: 9 }).total).toBe(9);
    expect(foundOf("a", { groups: [group("anime", 1)], missing: [{ kind: "mediaType", mediaType: "drama" }] }).total).toBeUndefined();
  });

  it("补上之后用重搜那次的合计; 上次列出来而这次没搜成的留着, 不提示", () => {
    const found = foundOf("a", { groups: [group("anime", 1)], missing: [{ kind: "mediaType", mediaType: "drama" }] });
    expect(mergeFound(found, foundOf("a", { groups: [group("anime", 1), group("drama", 3)], total: 2 })).total).toBe(2);
    const partly = mergeFound(found, foundOf("a", { groups: [group("drama", 3)], missing: [{ kind: "mediaType", mediaType: "anime" }] }));
    expect(kinds(partly.groups)).toEqual(["drama3", "anime1"]);
    expect([partly.missing, partly.total]).toEqual([undefined, undefined]);
  });

  it("新的组排在最前, 已有的组就地换; 搜成了但没命中的那类也不再提示", () => {
    const found = foundOf("a", { groups: [group("anime", 1), group("album", 2)], missing: [{ kind: "mediaType", mediaType: "drama" }, { kind: "mediaType", mediaType: "song" }] });
    const next = mergeFound(found, foundOf("a", { groups: [group("drama", 3)] }));
    expect(kinds(next.groups)).toEqual(["drama3", "anime1", "album2"]);
    expect(next.missing).toBeUndefined();
  });

  it("还没搜成的留着; 只缺主演时那一类就地换", () => {
    const found = foundOf("a", { groups: [group("av", 1), group("clip", 2)], missing: [{ kind: "actresses" }] });
    const still = mergeFound(found, foundOf("a", { groups: [group("av", 1)], missing: [{ kind: "actresses" }] }));
    expect(still.missing).toEqual([{ kind: "actresses" }]);
    const ok = mergeFound(found, foundOf("a", { groups: [group("av", 7)], actresses: [{ name: "甲", count: 1 }] }));
    expect(kinds(ok.groups)).toEqual(["av7", "clip2"]);
    expect(ok.actresses).toHaveLength(1);
    expect(ok.missing).toBeUndefined();
  });
});
