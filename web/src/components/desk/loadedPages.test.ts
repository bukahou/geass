import { describe, expect, it } from "vitest";
import type { MissingPart } from "@/api/v2/generated/model";
import { gapsOf, replacePage, type LoadedPage } from "./loadedPages";

type Work = { mediaType: string; mediaId: number };
const works = (...ids: number[]): Work[] => ids.map((mediaId) => ({ mediaType: "anime", mediaId }));
const missing: MissingPart[] = [{ kind: "items", mediaType: "drama", count: 1 }];

const pages: LoadedPage<Work>[] = [
  { items: works(1, 2) },
  { cursor: "b", items: works(3), missing },
  { cursor: "c", items: works(4, 5) },
];

describe("滚动加载的各页", () => {
  it("提示落在缺了作品的那一页的第一项之前; 都取到时没有", () => {
    expect(gapsOf(pages)).toEqual([{ page: 1, at: 2, missing }]);
    expect(gapsOf(pages.map((p) => ({ ...p, missing: undefined })))).toEqual([]);
  });

  it("只换那一页, 别的页原样 (同一个对象)", () => {
    const next = replacePage(pages, 1, { cursor: "b", items: works(3, 9) });
    expect(next[1]).toEqual({ cursor: "b", items: works(3, 9) });
    expect(gapsOf(next)).toEqual([]);
    expect([next[0], next[2]]).toEqual([pages[0], pages[2]]);
    expect(next[0]).toBe(pages[0]);
  });

  it("重取期间列表变过: 已经在别的页里的不重复放; 同号不同类是两部", () => {
    const next = replacePage(pages, 1, { cursor: "b", items: [...works(2, 3), { mediaType: "movie", mediaId: 4 }] });
    expect(next[1].items).toEqual([...works(3), { mediaType: "movie", mediaId: 4 }]);
  });
});
