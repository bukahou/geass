"use client";

/**
 * 侧板里改一部作品 (?open=类型:编号&edit=1), 或逐个补一批 (&edit=queue)。
 * ⭐ 能改哪些字段、怎么填、哪些算缺都是后端给的; 保存只带改了的, 每个带着看到的原值 —— 被别人改过时整个不存, 选完用哪个再存。
 * ⭐ 没存上时草稿一直留着; 有没保存的改动时, 怎么离开都先问 (leaveGuard)。
 */
import { useEffect, useRef, useState } from "react";
import { ExternalLink } from "lucide-react";
import { getAdminWorkForm, saveAdminWork } from "@/api/v2/generated/admin/admin";
import type { AdminWorkForm, MediaType } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, buttonClass } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { toast } from "@/store/toastStore";
import { bumpAdminVersion } from "../adminVersion";
import { workKey } from "../adminPath";
import { formatCount } from "../format";
import { RefusedWork, SheetFailure } from "../sheet/SheetMessage";
import { isRefusal, orRefusal } from "../refusal";
import { useReport } from "../useReport";
import { useHidden } from "../workName";
import { changedLabels, chooseCurrent, keepMine, openDraft, putValue, takeConflicts, toEdit, toggleTag, unresolved } from "./draft";
import { ChoicePicker } from "./ChoicePicker";
import { EditHead, FieldRow, MissingMark, RevealFirst, SaveBar, useWorkSub } from "./EditParts";
import { focusIncompleteInput } from "./incompleteInput";
import { leave, settled, useUnsaved } from "./leaveGuard";
import { LeaveDialog } from "./LeaveDialog";
import { saveOutcome, savedText } from "./saveOutcome";
import { queuePlace, useWorkQueue } from "./workQueue";
import s from "./Edit.module.css";

interface Props {
  mediaType: MediaType;
  mediaId: number;
  /** 逐个补: 存完自动换下一部 */
  inQueue: boolean;
  /** 不改了, 回到详情 */
  onBack: () => void;
  /** 换到另一部 (逐个补); null = 这一批过完了 */
  onNext: (key: string | null) => void;
}

export function WorkEditor(props: Props) {
  const { mediaType, mediaId } = props;
  const { data, failed, reload } = useReport(() => orRefusal(getAdminWorkForm(mediaType, mediaId)));
  const isHidden = useHidden();
  if (failed) return <SheetFailure onRetry={reload} />;
  if (!data) return <BlockSkeleton height={420} />;
  if (isRefusal(data)) return <RefusedWork refusal={data} mediaId={mediaId} />;
  if (isHidden(data.work.private)) return <RevealFirst />;
  return <Editor {...props} form={data} />;
}

function Editor({ mediaType, mediaId, inQueue, onBack, onNext, form }: Props & { form: AdminWorkForm }) {
  const { work, tags } = form;
  const [draft, setDraft] = useState(() => openDraft(form));
  const [saving, setSaving] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const items = useWorkQueue((st) => st.items);
  const place = inQueue ? queuePlace(items, workKey(mediaType, mediaId)) : null;
  const sub = useWorkSub();
  const root = useRef<HTMLFormElement>(null);
  const sending = useRef(false); // saving 要等下一次渲染才变, 挡不住同一刻的连点
  useStartAtTop(root);

  const changed = changedLabels(form, draft);
  const waiting = unresolved(draft);
  useUnsaved(changed.length > 0);
  const edit = (next: typeof draft) => {
    setDraft(next);
    setProblem(null);
  };

  const save = async () => {
    if (sending.current || changed.length === 0 || waiting > 0) return;
    const half = focusIncompleteInput(root.current);
    if (half) return setProblem(`${half}没有写完整`);
    sending.current = true;
    setSaving(true);
    const outcome = await saveOutcome(saveAdminWork(mediaType, mediaId, toEdit(form, draft)));
    sending.current = false;
    setSaving(false);
    if (outcome.kind === "conflict") {
      setDraft(takeConflicts(draft, outcome.conflicts));
      return setProblem(`没有保存：${outcome.message}。选好用哪个再存`);
    }
    if (outcome.kind === "failed") return setProblem(outcome.message);
    settled();
    if (outcome.result.changed > 0) bumpAdminVersion();
    toast(savedText(outcome.result));
    if (place) onNext(place.next);
    else onBack();
  };

  const missing = form.fields.filter((f) => f.missing);
  const rest = form.fields.filter((f) => !f.missing);
  const tagsMissing = work.missing.includes("tags");
  const rows = (fields: typeof form.fields) =>
    fields.map(({ field, missing: lacks }) => (
      <FieldRow
        key={field.key}
        field={field}
        missing={lacks}
        value={draft.values[field.key]}
        onChange={(value) => edit(putValue(draft, field.key, value))}
        conflict={draft.conflicts[field.key] && { with: draft.conflicts[field.key], onMine: () => edit(keepMine(draft, field.key)), onCurrent: () => edit(chooseCurrent(draft, field.key)) }}
      />
    ));
  const tagBox = tags && (
    <div className={`${s.field} ${s.wide}`}>
      <label htmlFor="edit-tags">
        标签
        {tagsMissing && <MissingMark />}
      </label>
      <ChoicePicker id="edit-tags" what="标签" choices={tags.map((t) => ({ key: t.id, name: t.name, count: t.works }))} picked={draft.tagIds} onToggle={(id) => edit(toggleTag(draft, id))} />
    </div>
  );
  return (
    <form
      ref={root}
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) void save();
        // 单行输入框里的回车不提交: 填着填着就存走了
        else if (e.key === "Enter" && (e.target as HTMLElement).tagName === "INPUT") e.preventDefault();
      }}
    >
      {place && (
        <div className={s.queue}>
          <b>逐个补资料</b>
          <span>
            第 {formatCount(place.position)} 部，共 {formatCount(place.total)} 部
          </span>
          <i style={{ "--done": `${(place.position / place.total) * 100}%` } as React.CSSProperties} aria-hidden />
        </div>
      )}
      <EditHead cover={work} title={work.title} sub={sub(work)} />
      <div className={s.links}>
        <a href={workHref(mediaType, mediaId)} target="_blank" rel="noreferrer" className={buttonClass({ size: "sm" })}>
          <ExternalLink aria-hidden />
          {mediaType === "voice" ? "去主站听" : "去主站看"}
        </a>
      </div>
      <div className={s.form}>
        {(missing.length > 0 || tagsMissing) && (
          <>
            <h3>缺的</h3>
            {rows(missing)}
            {tagsMissing && tagBox}
            <h3>其他</h3>
          </>
        )}
        {rows(rest)}
        {!tagsMissing && tagBox}
        <p className={`${s.note} ${s.wide}`}>
          {form.note}
          {work.missing.includes("cover") && "封面也还要走脚本。"}
        </p>
      </div>
      <SaveBar status={waiting > 0 ? `还有 ${waiting} 项没选用哪个` : changed.length > 0 ? `改了${changed.join("、")}` : "还没有改动"} problem={problem}>
        {place ? (
          <Button size="sm" disabled={saving} onClick={() => leave(() => onNext(place.next))}>
            跳过
          </Button>
        ) : (
          <Button size="sm" disabled={saving} onClick={() => leave(onBack)}>
            取消
          </Button>
        )}
        <Button size="sm" variant="pri" type="submit" disabled={saving || changed.length === 0 || waiting > 0}>
          {saving ? "正在保存…" : !place ? "保存" : place.next ? "保存，下一部" : "保存，完成"}
        </Button>
      </SaveBar>
      <LeaveDialog changes={`改了${changed.join("、")}`} />
    </form>
  );
}

/** 换到这一部时侧板回到顶上, 用键盘的人直接从第一个输入框开始; 触屏不聚焦, 免得一打开就弹出键盘 */
function useStartAtTop(root: React.RefObject<HTMLFormElement | null>) {
  useEffect(() => {
    root.current?.closest('[role="dialog"]')?.scrollTo({ top: 0 });
    if (window.matchMedia("(pointer: fine)").matches) root.current?.querySelector<HTMLElement>("input, textarea, select")?.focus({ preventScroll: true });
  }, [root]);
}
