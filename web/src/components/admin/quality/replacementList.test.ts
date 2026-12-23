import { describe, expect, it } from "vitest";
import type { AdminQualitySelectionItem } from "@/api/v2/generated/model";
import { replacementText, selectionOf } from "./replacementList";

const NAMES: Record<string, string> = { uraanime: "里番", voice: "音声" };
const name = (t: string) => NAMES[t] ?? t;

describe("换源清单", () => {
  it("一部一行, 制表符隔开: 类型、编号、标题、画面大小、码率", () => {
    const items: AdminQualitySelectionItem[] = [
      { mediaType: "uraanime", mediaId: 7, title: "标题 一", width: 1280, height: 720, bitrateK: 900 },
      { mediaType: "voice", mediaId: 8, title: "音声", bitrateK: 96 },
    ];
    expect(replacementText(items, name)).toBe("里番\t7\t标题 一\t1280×720\t900k\n音声\t8\t音声\t\t96k");
    expect(replacementText([], name)).toBe("");
  });

  it("标题里的换行与制表符换成空格: 不能把一部拆成两行、两格", () => {
    expect(replacementText([{ mediaType: "voice", mediaId: 1, title: " 上\n下\t部  完 ", bitrateK: 64 }], name)).toBe("音声\t1\t上 下 部 完\t\t64k");
  });

  it("列表里勾的一行带齐清单要的几项; 还没量的不能选", () => {
    const work = { mediaType: "uraanime", mediaId: 7, title: "标题", private: true, subtitle: "", coverUrl: "", missing: [], favorites: 0, watchedSeconds: 0 } as const;
    expect(selectionOf({ work: { ...work, missing: [] }, quality: { measured: true, mark: "none", notes: [], width: 1280, height: 720, bitrateK: 900 } })).toEqual({
      mediaType: "uraanime",
      mediaId: 7,
      title: "标题",
      width: 1280,
      height: 720,
      bitrateK: 900,
    });
    expect(selectionOf({ work: { ...work, missing: [] }, quality: { measured: false, mark: "none", notes: [] } })).toBeNull();
  });
});
