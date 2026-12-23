/** 批量改的草稿 —— 纯函数: 要做什么、说清会改到几部、组成请求 */
import type { AdminBulkEdit, AdminBulkForm } from "@/api/v2/generated/model";
import { formatCount } from "../format";

export interface BulkDraft {
  add: number[];
  remove: number[];
  /** 要填的字段; 空 = 不填 */
  fieldKey: string;
  value: string;
  onlyEmpty: boolean;
}

export const emptyBulkDraft: BulkDraft = { add: [], remove: [], fieldKey: "", value: "", onlyEmpty: true };

const fieldOf = (form: AdminBulkForm, d: BulkDraft) => form.fields.find((f) => f.field.key === d.fieldKey);

/** 选中的里这个字段空着的、已经填了的各有几部 */
export function fillTally(form: AdminBulkForm, d: BulkDraft): { empty: number; filled: number } {
  const filled = fieldOf(form, d)?.filled ?? 0;
  return { empty: form.count - filled, filled };
}

/** 真的有东西要填: 选了字段、写了值, 而且有地方可填 */
function fills(form: AdminBulkForm, d: BulkDraft): boolean {
  return !!fieldOf(form, d) && d.value.trim() !== "" && (!d.onlyEmpty || fillTally(form, d).empty > 0);
}

/** 要做的几件事; 空 = 没有可做的 */
export function bulkSummary(form: AdminBulkForm, d: BulkDraft): string[] {
  const names = (ids: number[]) => ids.map((id) => form.tags?.find((t) => t.id === id)?.name).join("、");
  const out: string[] = [];
  if (d.add.length > 0) out.push(`加 ${names(d.add)}`);
  if (d.remove.length > 0) out.push(`去掉 ${names(d.remove)}`);
  if (fills(form, d)) {
    const { empty, filled } = fillTally(form, d);
    const label = fieldOf(form, d)?.field.label;
    if (d.onlyEmpty) out.push(`给 ${formatCount(empty)} 部填${label}`);
    else out.push(`给 ${formatCount(form.count)} 部填${label}${filled > 0 ? `，盖掉 ${formatCount(filled)} 部已有的` : ""}`);
  }
  return out;
}

export function toBulkEdit(form: AdminBulkForm, mediaIds: number[], d: BulkDraft): AdminBulkEdit {
  const edit: AdminBulkEdit = { mediaType: form.mediaType, mediaIds, addTagIds: d.add, removeTagIds: d.remove };
  if (!fills(form, d)) return edit;
  const fill = { key: d.fieldKey, value: d.value };
  return { ...edit, fill: d.onlyEmpty ? { ...fill, overwrite: false } : { ...fill, overwrite: true, filled: fillTally(form, d).filled } };
}
