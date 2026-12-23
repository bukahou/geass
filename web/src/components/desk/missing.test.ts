import { describe, expect, it } from "vitest";
import type { MissingPart } from "@/api/v2/generated/model";
import { countWithMissing, missingPhrases } from "./missing";

const say = (key: string, values?: Record<string, string | number>) => [key, ...Object.values(values ?? {})].join(" ");
const phrases = (parts: MissingPart[]) => missingPhrases(parts, (mt) => mt.toUpperCase(), say);

describe("没取到的是哪几块", () => {
  it("同一种合成一句, 几类用顿号连, 几部相加", () => {
    expect(
      phrases([
        { kind: "mediaType", mediaType: "anime" },
        { kind: "mediaType", mediaType: "movie" },
        { kind: "items", mediaType: "drama", count: 2 },
        { kind: "items", mediaType: "movie", count: 3 },
        { kind: "actresses" },
        { kind: "collections", count: 1 },
        { kind: "unspecified" },
      ]),
    ).toEqual(["types ANIME、MOVIE", "items 5", "actresses", "collections 1", "unspecified"]);
  });

  it("不认识的种类按「有一部分没取到」说, 只说一次", () => {
    const later = { kind: "somethingNew" } as unknown as MissingPart;
    expect(phrases([later, later])).toEqual(["unspecified"]);
    expect(phrases([])).toEqual([]);
  });

  it("一共几部: 加上没取到的; 有一块说不出几个时不给数", () => {
    expect(countWithMissing(3, undefined)).toBe(3);
    expect(countWithMissing(1, [{ kind: "items", mediaType: "drama", count: 2 }])).toBe(3);
    expect(countWithMissing(1, [{ kind: "items", mediaType: "drama", count: 2 }, { kind: "mediaType", mediaType: "anime" }])).toBeUndefined();
  });
});
