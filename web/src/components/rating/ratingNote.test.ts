import { createTranslator } from "next-intl";
import { describe, expect, it } from "vitest";
import ja from "../../../messages/ja.json";
import zh from "../../../messages/zh.json";
import type { RatingLevel } from "@/api/v2/generated/model";
import { ratingNote } from "./ratingNote";

const zhT = createTranslator({ locale: "zh", messages: zh, namespace: "rating" });
const jaT = createTranslator({ locale: "ja", messages: ja, namespace: "rating" });
const NOTE = "以后不再推荐这一集";
const low: RatingLevel = { stars: 1, notRecommended: true, note: NOTE };

describe("选到这一星时的说明", () => {
  it("中文: 音声一集一集地数, 喊麦一首一首地数", () => {
    expect(ratingNote(zhT, low, "audio_drama")).toBe("以后不再推荐这一集");
    expect(ratingNote(zhT, low, "hanmai")).toBe("以后不再推荐这一首");
    expect(ratingNote(zhT, low, undefined)).toBe("以后不再推荐这一集");
  });

  it("日文: 用日文的说明, 不出现后端给的中文", () => {
    for (const kind of ["audio_drama", "hanmai", undefined] as const) {
      const text = ratingNote(jaT, low, kind);
      expect(text).toBe("今後はおすすめに出なくなります");
    }
  });

  it("照常推荐的那几星、还没选星: 没有说明", () => {
    expect(ratingNote(zhT, { stars: 3, notRecommended: false }, "audio_drama")).toBeUndefined();
    expect(ratingNote(zhT, undefined, "audio_drama")).toBeUndefined();
  });

  it("旧版网关不给 notRecommended: 照用它给的那句, 不缺字", () => {
    expect(ratingNote(jaT, { stars: 1, note: NOTE }, "audio_drama")).toBe(NOTE);
    expect(ratingNote(jaT, { stars: 5 }, "audio_drama")).toBeUndefined();
  });
});
