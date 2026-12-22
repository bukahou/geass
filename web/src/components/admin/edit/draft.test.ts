import { describe, expect, it } from "vitest";
import type { AdminWorkForm } from "@/api/v2/generated/model";
import { changedLabels, chooseCurrent, keepMine, openDraft, putValue, takeConflicts, toEdit, toggleTag, unresolved } from "./draft";

const field = (key: string, label: string) => ({ key, label, kind: "text" as const, required: false, wide: false });
const form = {
  fields: [
    { field: field("title", "标题"), value: "旧标题 ", missing: false },
    { field: field("studio", "制作公司"), value: "", missing: true },
    { field: field("director", "导演"), value: "某导", missing: false },
  ],
  tags: [],
  tagIds: [3, 1],
} as unknown as AdminWorkForm;

describe("改资料的草稿", () => {
  it("刚打开没有改动; 改回原样也不算改", () => {
    let d = openDraft(form);
    expect(changedLabels(form, d)).toEqual([]);
    d = putValue(d, "studio", "新社");
    d = toggleTag(d, 1);
    expect(changedLabels(form, d)).toEqual(["制作公司", "标签"]);
    d = toggleTag(putValue(d, "studio", ""), 1);
    expect(changedLabels(form, d)).toEqual([]);
  });

  it("只带改了的字段, 每个带看到的原值 (首尾空白原样); 标签带要加的与要去掉的", () => {
    let d = putValue(putValue(openDraft(form), "title", "新标题"), "director", "");
    d = toggleTag(toggleTag(d, 5), 3);
    expect(toEdit(form, d)).toEqual({
      changes: [
        { key: "title", from: "旧标题 ", to: "新标题" },
        { key: "director", from: "某导", to: "" },
      ],
      addTagIds: [5],
      removeTagIds: [3],
    });
  });

  it("被别人改过: 自己填的留着, 选完之前不能存; 选哪个都以现在的值为原值再存", () => {
    let d = putValue(putValue(openDraft(form), "title", "我的标题"), "director", "我的导演");
    d = takeConflicts(d, [
      { key: "title", label: "标题", current: "别人的标题", currentText: "别人的标题" },
      { key: "director", label: "导演", current: "", currentText: "" },
    ]);
    expect(d.values).toMatchObject({ title: "我的标题", director: "我的导演" });
    expect(unresolved(d)).toBe(2);
    d = keepMine(d, "title");
    d = chooseCurrent(d, "director");
    expect(unresolved(d)).toBe(0);
    expect(toEdit(form, d).changes).toEqual([{ key: "title", from: "别人的标题", to: "我的标题" }]);
    expect(changedLabels(form, d)).toEqual(["标题"]);
  });

  it("冲突的那一项又动手改了: 就当选了自己的", () => {
    let d = takeConflicts(putValue(openDraft(form), "title", "我的"), [{ key: "title", label: "标题", current: "别人的", currentText: "别人的" }]);
    d = putValue(d, "title", "我又改了");
    expect(unresolved(d)).toBe(0);
    expect(toEdit(form, d).changes).toEqual([{ key: "title", from: "别人的", to: "我又改了" }]);
  });
});
