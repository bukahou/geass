import { describe, expect, it } from "vitest";
import ja from "../../../messages/ja.json";
import zh from "../../../messages/zh.json";
import { MediaType } from "@/api/v2/generated/model/mediaType";
import { privateDomain, videoDomain } from "./domains";

// 契约里加了一类作品: 它在哪个空间要定下来 (「我的」里能不能筛由后端说)。
describe("每一类作品都有去处与叫法", () => {
  const music: MediaType[] = ["album", "song"];
  const publicTypes = videoDomain.types.map((t) => t.mediaType);
  const privateTypes = privateDomain.types.map((t) => t.mediaType);
  const sorted = (types: MediaType[]) => [...types].sort();

  it("公开影视、私密、音乐三者恰好分完", () => {
    expect(sorted([...publicTypes, ...privateTypes, ...music])).toEqual(sorted(Object.values(MediaType)));
  });

  it("中日文都有叫法", () => {
    for (const [lang, names] of Object.entries({ zh: zh.mediaType, ja: ja.mediaType })) {
      expect(Object.keys(names).sort(), lang).toEqual(sorted(Object.values(MediaType)));
    }
  });
});
