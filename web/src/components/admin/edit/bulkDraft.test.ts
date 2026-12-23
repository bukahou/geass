import { describe, expect, it } from "vitest";
import type { AdminBulkForm } from "@/api/v2/generated/model";
import { bulkSummary, emptyBulkDraft, fillTally, toBulkEdit } from "./bulkDraft";

const form = {
  mediaType: "clip",
  count: 5,
  fillLimit: 500,
  fields: [{ field: { key: "maker", label: "出品", kind: "text", required: false, wide: false }, filled: 2 }],
  tags: [
    { id: 1, name: "甲", works: 3, selectedWorks: 2 },
    { id: 2, name: "乙", works: 1, selectedWorks: 0 },
  ],
} as unknown as AdminBulkForm;

describe("批量改", () => {
  it("什么都没选就没有可做的", () => {
    expect(bulkSummary(form, emptyBulkDraft)).toEqual([]);
    expect(bulkSummary(form, { ...emptyBulkDraft, fieldKey: "maker", value: "  " })).toEqual([]);
  });

  it("说清要做什么, 只填空着的时不带已填的部数", () => {
    const d = { ...emptyBulkDraft, add: [2], remove: [1], fieldKey: "maker", value: "新" };
    expect(bulkSummary(form, d)).toEqual(["加 乙", "去掉 甲", "给 3 部填出品"]);
    expect(toBulkEdit(form, [9, 8], d)).toEqual({
      mediaType: "clip",
      mediaIds: [9, 8],
      addTagIds: [2],
      removeTagIds: [1],
      fill: { key: "maker", value: "新", overwrite: false },
    });
  });

  it("连已有的一起盖: 带上表单里写的已填部数", () => {
    const d = { ...emptyBulkDraft, fieldKey: "maker", value: "新", onlyEmpty: false };
    expect(fillTally(form, d)).toEqual({ empty: 3, filled: 2 });
    expect(bulkSummary(form, d)).toEqual(["给 5 部填出品，盖掉 2 部已有的"]);
    expect(toBulkEdit(form, [9], d).fill).toEqual({ key: "maker", value: "新", overwrite: true, filled: 2 });
  });

  it("都填过了、又只填空着的: 没有可做的", () => {
    const full = { ...form, fields: [{ ...form.fields[0], filled: 5 }] };
    expect(bulkSummary(full, { ...emptyBulkDraft, fieldKey: "maker", value: "新" })).toEqual([]);
    expect(toBulkEdit(full, [9], { ...emptyBulkDraft, add: [2], fieldKey: "maker", value: "新" }).fill).toBeUndefined();
  });
});
