import { describe, expect, it } from "vitest";
import { placePanel } from "./placePanel";

const button = (left: number, top: number) => ({ left, top, right: left + 150, bottom: top + 50 });
const PANEL = { width: 348, height: 400 };

describe("面板放哪", () => {
  it("下面放得下: 在按钮下面, 左边对齐", () => {
    expect(placePanel(button(300, 200), PANEL, { width: 1440, bottom: 900 })).toEqual({ left: 300, top: 260 });
  });
  it("下面放不下: 在按钮右边, 底边对齐", () => {
    expect(placePanel(button(300, 700), PANEL, { width: 1440, bottom: 900 })).toEqual({ left: 460, top: 350 });
  });
  it("有播放条: 可用的底边上移, 原来放得下的改到右边", () => {
    expect(placePanel(button(300, 400), PANEL, { width: 1440, bottom: 900 })).toEqual({ left: 300, top: 460 });
    expect(placePanel(button(300, 400), PANEL, { width: 1440, bottom: 810 })).toEqual({ left: 460, top: 50 });
  });
  it("右边也不够: 在上面", () => {
    expect(placePanel(button(700, 600), PANEL, { width: 1100, bottom: 800 })).toEqual({ left: 700, top: 190 });
  });
  it("哪边都不够: 收进屏幕, 不压到播放条, 不出左右", () => {
    expect(placePanel(button(900, 300), PANEL, { width: 1100, bottom: 600 })).toEqual({ left: 740, top: 12 });
    const low = placePanel(button(300, 760), PANEL, { width: 1440, bottom: 760 });
    expect(low.top + PANEL.height).toBeLessThanOrEqual(760 - 12);
  });
});
