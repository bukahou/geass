import { describe, expect, it } from "vitest";
import type { MediaCard } from "@/api/v2/generated/model";
import { cardSubtitleParts } from "./cardSubtitle";

const t = (key: string, values?: Record<string, string | number>) => (values ? `${key}(${Object.values(values)})` : key);
const text = (extra: Partial<MediaCard>) => cardSubtitleParts({ mediaType: "anime", mediaId: 1, title: "番", coverUrl: "", year: 2026, totalEpisodes: 12, ...extra }, t).map((p) => p.text);

describe("动画 / 剧集卡片的副文案", () => {
  it("只有后端明说没完结才写「连载中」; 不知道就不写", () => {
    expect(text({ isCompleted: false })).toEqual(["2026", "episodes.total(12)", "airing"]);
    expect(text({ isCompleted: true })).toEqual(["2026", "episodes.total(12)"]);
    expect(text({})).toEqual(["2026", "episodes.total(12)"]);
  });
});
