import { NextIntlClientProvider } from "next-intl";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import zh from "../../../messages/zh.json";
import type { Episode } from "@/api/v2/generated/model";
import { EpisodeGrid } from "./EpisodeGrid";
import { EpisodePanel } from "./EpisodePanel";
import type { Playback } from "./usePlayback";

const seen = { isCompleted: true, watchedSeconds: 1400, progressPercent: 98 };
const half = { isCompleted: false, watchedSeconds: 300, progressPercent: 20 };
// 直接跳到第 5 集看完、第 2 集看了一点: 第 1、3、4 集没看过
const episodes: Episode[] = [1, 2, 3, 4, 5].map((num) => ({ num, title: `第${num}话`, url: "x", myProgress: num === 5 ? seen : num === 2 ? half : undefined }));
const pb = { playing: false, multi: true, play: () => {}, stop: () => {}, target: null, saved: new Map(), onSaved: () => {} } as Playback;

const draw = (node: React.ReactNode) =>
  renderToStaticMarkup(
    <NextIntlClientProvider locale="zh" messages={zh}>
      {node}
    </NextIntlClientProvider>,
  );
/** 写着「看过」的是第几集 */
const marked = (html: string, item: string) => html.split(item).slice(1).flatMap((part, i) => (part.includes(zh.work.seen) ? [i + 1] : []));

describe("「看过」按每一集自己的记录, 不按集号往前推", () => {
  it("作品页的选集", () => {
    expect(marked(draw(<EpisodeGrid id="eps" episodes={episodes} pb={pb} summary="" />), "<li")).toEqual([5]);
  });
  it("播放器旁边的选集", () => {
    expect(marked(draw(<EpisodePanel episodes={episodes} current={1} onPick={() => {}} />), "<button")).toEqual([5]);
  });
  it("这次看完的也算: 后端刚答了看完", () => {
    const saved = new Map([[1, { progressPercent: 99, isCompleted: true, resumeSeconds: 0 }]]);
    expect(marked(draw(<EpisodePanel episodes={episodes} saved={saved} current={2} onPick={() => {}} />), "<button")).toEqual([1, 5]);
  });
  it("看到一半的写到几分几秒", () => {
    const part = [{ num: 1, title: "一", url: "x" }, { num: 2, title: "二", url: "x", myProgress: { isCompleted: false, watchedSeconds: 300, progressPercent: 20, resumeSeconds: 300 } }];
    expect(draw(<EpisodePanel episodes={part} onPick={() => {}} />)).toContain("5:00");
    expect(draw(<EpisodeGrid id="eps" episodes={part} pb={pb} summary="" />)).toContain("5:00");
  });
});
