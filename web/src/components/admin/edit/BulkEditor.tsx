"use client";

/**
 * 批量改同一类的一批作品 (作品页勾选之后): 加标签、去标签、填一个字段, 一次存完, 有一部不成立就整批不改。
 * ⭐ 「只填空着的」默认开; 关掉时写清会盖掉几部已有的。那个数随请求带回去, 这期间有人改过就要重新确认。
 */
import { useRef, useState, type ReactNode } from "react";
import { getAdminBulkForm, saveAdminWorks } from "@/api/v2/generated/admin/admin";
import type { AdminBulkForm, AdminWorkRef } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, useMediaTypeLabel } from "@/components/desk";
import { toast } from "@/store/toastStore";
import { bumpAdminVersion } from "../adminVersion";
import { adminTypeName, formatCount } from "../format";
import { isRefusal, orRefusal } from "../refusal";
import { SheetFrame } from "../sheet/SheetFrame";
import { SheetFailure, SheetMessage } from "../sheet/SheetMessage";
import { useReport } from "../useReport";
import { useHidden } from "../workName";
import { bulkSummary, emptyBulkDraft, fillTally, toBulkEdit, type BulkDraft } from "./bulkDraft";
import { ChoicePicker } from "./ChoicePicker";
import { EditHead, RevealFirst, SaveBar } from "./EditParts";
import { FieldHint, FieldInput } from "./FieldInput";
import { focusIncompleteInput } from "./incompleteInput";
import { leave, settled, useUnsaved } from "./leaveGuard";
import { LeaveDialog } from "./LeaveDialog";
import { saveOutcome, savedText } from "./saveOutcome";
import s from "./Edit.module.css";

/** 打开批量表单的那个按钮的记号: 关上后焦点回到它 */
export const BULK_OPENER = "bulk";

interface Props {
  works: AdminWorkRef[];
  onClose: () => void;
  /** 存上了: 清掉勾选并关上 */
  onSaved: () => void;
}

export function BulkEditor({ works, onClose, onSaved }: Props) {
  return (
    <SheetFrame label="批量改标签和字段" opener={BULK_OPENER} onClose={() => leave(onClose)}>
      {works.length === 0 ? <SheetMessage title="没有选中作品">回到列表勾几部再来。</SheetMessage> : <LoadedBulk works={works} onClose={onClose} onSaved={onSaved} />}
    </SheetFrame>
  );
}

function LoadedBulk({ works, onClose, onSaved }: Props) {
  const mediaType = works[0].mediaType;
  const { data, loading, failed, reload } = useReport(() => orRefusal(getAdminBulkForm({ mediaType, mediaIds: works.map((w) => w.mediaId) })));
  const isHidden = useHidden();
  if (failed) return <SheetFailure onRetry={reload} />;
  if (!data) return <BlockSkeleton height={420} />;
  if (isRefusal(data)) return <SheetMessage title="没法一起改这几部">{data.message}。</SheetMessage>;
  if (isHidden(data.private)) return <RevealFirst />;
  return <Editor form={data} works={works} reloading={loading} onReload={reload} onClose={onClose} onSaved={onSaved} />;
}

function Editor({ form, works, reloading, onReload, onClose, onSaved }: Props & { form: AdminBulkForm; reloading: boolean; onReload: () => void }) {
  const typeLabel = useMediaTypeLabel();
  const [draft, setDraft] = useState<BulkDraft>(emptyBulkDraft);
  const [saving, setSaving] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const root = useRef<HTMLFormElement>(null);
  const sending = useRef(false); // saving 要等下一次渲染才变, 挡不住同一刻的连点
  const todo = bulkSummary(form, draft);
  useUnsaved(todo.length > 0);

  const change = (over: Partial<BulkDraft>) => {
    setDraft({ ...draft, ...over });
    setProblem(null);
  };
  const apply = async () => {
    if (sending.current || reloading || todo.length === 0) return;
    const half = focusIncompleteInput(root.current);
    if (half) return setProblem(`${half}没有写完整`);
    sending.current = true;
    setSaving(true);
    const outcome = await saveOutcome(saveAdminWorks(toBulkEdit(form, works.map((w) => w.mediaId), draft)));
    sending.current = false;
    setSaving(false);
    if (outcome.kind !== "saved") {
      setProblem(outcome.kind === "conflict" ? `没有保存：${outcome.message}` : outcome.message);
      if (outcome.kind === "conflict") onReload(); // 数变了, 重取一份再确认
      return;
    }
    settled();
    if (outcome.result.changed > 0) bumpAdminVersion();
    toast(savedText(outcome.result, form.count));
    onSaved();
  };

  const { tags, samples } = form;
  const inUse = tags?.filter((t) => t.selectedWorks > 0) ?? [];
  const toggled = (ids: number[], id: number) => (ids.includes(id) ? ids.filter((t) => t !== id) : [...ids, id]);
  const type = adminTypeName(form.mediaType, typeLabel);
  return (
    <form
      ref={root}
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        void apply();
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) void apply();
        else if (e.key === "Enter" && (e.target as HTMLElement).tagName === "INPUT") e.preventDefault();
      }}
    >
      <EditHead cover={samples[0]} title={`批量改 ${formatCount(form.count)} 部${type}`} sub={samples.map((w) => w.title).join("、") + (form.count > samples.length ? " 等" : "")} />
      <div className={s.form}>
        {tags && (
          <Block label="加上标签" id="bulk-add">
            <ChoicePicker id="bulk-add" what="标签" choices={tags.map((t) => ({ key: t.id, name: t.name, count: t.works }))} picked={draft.add} onToggle={(id) => change({ add: toggled(draft.add, id), remove: draft.remove.filter((t) => t !== id) })} />
          </Block>
        )}
        {inUse.length > 0 && (
          <Block label="去掉标签" id="bulk-remove">
            <ChoicePicker id="bulk-remove" what="标签" choices={inUse.map((t) => ({ key: t.id, name: t.name, count: t.selectedWorks }))} picked={draft.remove} onToggle={(id) => change({ remove: toggled(draft.remove, id), add: draft.add.filter((t) => t !== id) })} />
          </Block>
        )}
        <Fill form={form} draft={draft} onChange={change} type={type} />
      </div>
      <SaveBar status={todo.length > 0 ? todo.join("；") : "还没有选要改什么"} problem={problem}>
        <Button size="sm" disabled={saving} onClick={() => leave(onClose)}>
          取消
        </Button>
        <Button size="sm" variant="pri" type="submit" disabled={saving || reloading || todo.length === 0}>
          {saving ? "正在保存…" : `应用到 ${formatCount(form.count)} 部`}
        </Button>
      </SaveBar>
      <LeaveDialog changes={todo.join("；")} />
    </form>
  );
}

const Block = ({ label, id, children }: { label: string; id: string; children: ReactNode }) => (
  <div className={`${s.field} ${s.wide}`}>
    <label htmlFor={id}>{label}</label>
    {children}
  </div>
);

/** 填一个字段: 选哪个 → 写什么 → 只填空着的还是连已有的一起盖 */
function Fill({ form, draft, onChange, type }: { form: AdminBulkForm; draft: BulkDraft; onChange: (over: Partial<BulkDraft>) => void; type: string }) {
  const field = form.fields.find((f) => f.field.key === draft.fieldKey)?.field;
  const { empty, filled } = fillTally(form, draft);
  if (form.count > form.fillLimit) {
    return (
      <p className={`${s.note} ${s.wide}`}>
        {type}一次最多给 {formatCount(form.fillLimit)} 部填字段，现在选了 {formatCount(form.count)} 部。加去标签不受限制。
      </p>
    );
  }
  return (
    <>
      <div className={s.field}>
        <label htmlFor="bulk-field">填一个字段</label>
        <select id="bulk-field" className={s.input} value={draft.fieldKey} onChange={(e) => onChange({ fieldKey: e.target.value, value: "" })}>
          <option value="">不填</option>
          {form.fields.map(({ field: f }) => (
            <option key={f.key} value={f.key}>
              {f.label}
            </option>
          ))}
        </select>
      </div>
      {field && (
        <>
          <div className={field.kind === "optionList" ? `${s.field} ${s.wide}` : s.field}>
            <label htmlFor="bulk-value">{field.label}</label>
            {/* 换字段时重建: 日期框与文字框不共用一个输入框 */}
            <FieldInput key={field.key} id="bulk-value" field={field} value={draft.value} onChange={(value) => onChange({ value })} />
            <FieldHint field={field} value={draft.value} />
          </div>
          <div className={`${s.field} ${s.wide}`}>
            <label className={s.checkLine}>
              <input type="checkbox" checked={draft.onlyEmpty} onChange={(e) => onChange({ onlyEmpty: e.target.checked })} />
              只填空着的 {formatCount(empty)} 部，已经有内容的不动
            </label>
            {!draft.onlyEmpty && filled > 0 && <span className={s.warn}>会盖掉 {formatCount(filled)} 部已经填了的{field.label}。</span>}
            {draft.onlyEmpty && empty === 0 && <span className={s.hint}>这几部都填过了，没有可填的。</span>}
          </div>
        </>
      )}
    </>
  );
}
