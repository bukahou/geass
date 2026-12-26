import { describe, expect, it } from "vitest";
import type { LibrarySection } from "@/api/v2/generated/model";
import { typesWith } from "./typeRules";

const sections: LibrarySection[] = [
  { mediaType: "anime", count: 1, domain: "public", canFavorite: true, canFollow: true, recordsHistory: true },
  { mediaType: "movie", count: 1, domain: "public", canFavorite: true, canFollow: false, recordsHistory: true },
  { mediaType: "album", count: 1, domain: "public", canFavorite: false, canFollow: false, recordsHistory: false },
  { mediaType: "av", count: 1, domain: "private", canFavorite: true, canFollow: false, recordsHistory: true },
];

describe("哪些类型能筛由后端说", () => {
  it("只给这个领域里符合的, 顺序照后端给的", () => {
    expect(typesWith(sections, "canFavorite", "public")).toEqual(["anime", "movie"]);
    expect(typesWith(sections, "canFollow", "public")).toEqual(["anime"]);
    expect(typesWith(sections, "recordsHistory", "private")).toEqual(["av"]);
  });

  it("答了「一类都不能」是空, 没答上来是 null", () => {
    expect(typesWith(sections, "canFollow", "private")).toEqual([]);
    expect(typesWith(sections.map((x) => ({ ...x, canFavorite: undefined })), "canFavorite", "public")).toBeNull();
    // 旧版后端: 各段没有这些字段
    expect(typesWith([{ mediaType: "anime", count: 1 }], "canFavorite", "public")).toBeNull();
    expect(typesWith([], "canFavorite", "public")).toBeNull();
  });
});
