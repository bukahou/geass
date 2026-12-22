/**
 * 改一部作品的草稿 —— 纯函数, 不碰界面与网络。
 * ⭐ base 是「我看到的原值」: 保存时每个改了的字段都带着它, 后端发现与库里现在的不同就整个拒绝, 告诉我是哪几项。
 * ⭐ 被拒绝以后自己填的不丢: 那几项的原值换成现在的, 选完用哪个才能再存。
 */
import type { AdminFieldConflict, AdminWorkEdit, AdminWorkForm } from "@/api/v2/generated/model";

type Values = Record<string, string>;

export interface Draft {
  base: Values;
  values: Values;
  tagIds: number[];
  /** 被别人改过、还没选用哪个的字段 */
  conflicts: Record<string, AdminFieldConflict>;
}

export function openDraft(form: AdminWorkForm): Draft {
  const values = Object.fromEntries(form.fields.map((f) => [f.field.key, f.value]));
  return { base: values, values, tagIds: form.tagIds, conflicts: {} };
}

const without = (conflicts: Draft["conflicts"], key: string) => Object.fromEntries(Object.entries(conflicts).filter(([k]) => k !== key));

/** 改一个字段。冲突着的那一项又动手改了, 就当选了自己的 */
export const putValue = (d: Draft, key: string, value: string): Draft => ({ ...d, values: { ...d.values, [key]: value }, conflicts: without(d.conflicts, key) });

export const toggleTag = (d: Draft, id: number): Draft => ({ ...d, tagIds: d.tagIds.includes(id) ? d.tagIds.filter((t) => t !== id) : [...d.tagIds, id] });

export function takeConflicts(d: Draft, conflicts: AdminFieldConflict[]): Draft {
  return {
    ...d,
    base: { ...d.base, ...Object.fromEntries(conflicts.map((c) => [c.key, c.current])) },
    conflicts: { ...d.conflicts, ...Object.fromEntries(conflicts.map((c) => [c.key, c])) },
  };
}

export const keepMine = (d: Draft, key: string): Draft => ({ ...d, conflicts: without(d.conflicts, key) });

export const chooseCurrent = (d: Draft, key: string): Draft => ({ ...putValue(d, key, d.base[key]) });

export const unresolved = (d: Draft) => Object.keys(d.conflicts).length;

const changedFields = (form: AdminWorkForm, d: Draft) => form.fields.map((f) => f.field).filter(({ key }) => d.values[key] !== d.base[key]);
const addedTags = (form: AdminWorkForm, d: Draft) => d.tagIds.filter((id) => !form.tagIds.includes(id));
const removedTags = (form: AdminWorkForm, d: Draft) => form.tagIds.filter((id) => !d.tagIds.includes(id));

/** 改了哪几项 (叫法); 空 = 没有改动 */
export function changedLabels(form: AdminWorkForm, d: Draft): string[] {
  const labels = changedFields(form, d).map((f) => f.label);
  if (addedTags(form, d).length + removedTags(form, d).length > 0) labels.push("标签");
  return labels;
}

export const toEdit = (form: AdminWorkForm, d: Draft): AdminWorkEdit => ({
  changes: changedFields(form, d).map(({ key }) => ({ key, from: d.base[key], to: d.values[key] })),
  addTagIds: addedTags(form, d),
  removeTagIds: removedTags(form, d),
});
