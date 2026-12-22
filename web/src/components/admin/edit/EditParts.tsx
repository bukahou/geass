"use client";

/** 单部与批量共用的几件: 改的是哪一部、一个字段、先显示私密作品、底部的保存条 */
import type { ReactNode } from "react";
import type { AdminEditField, AdminFieldConflict, AdminWork } from "@/api/v2/generated/model";
import { Button, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { adminTypeName } from "../format";
import { usePrivateDisplay } from "../shell/privateDisplay";
import tag from "../TypeTag.module.css";
import { WorkThumb } from "../WorkThumb";
import { FieldHint, FieldInput } from "./FieldInput";
import s from "./Edit.module.css";

const COVER_BOX = { width: 96, height: 74 };

export function EditHead({ cover, title, sub }: { cover?: AdminWork; title: string; sub: string }) {
  return (
    <div className={s.who}>
      {cover && <WorkThumb mediaType={cover.mediaType} coverUrl={cover.coverUrl} hidden={false} box={COVER_BOX} />}
      <div>
        <h2>{title}</h2>
        <p>{sub}</p>
      </div>
    </div>
  );
}

/** 「动画 · 某社 · 2020」 */
export function useWorkSub() {
  const typeLabel = useMediaTypeLabel();
  return (w: AdminWork) => [adminTypeName(w.mediaType, typeLabel), w.subtitle].filter(Boolean).join(" · ");
}

interface FieldProps {
  field: AdminEditField;
  value: string;
  onChange: (value: string) => void;
  missing?: boolean;
  /** 被别人改过、还没选用哪个 */
  conflict?: { with: AdminFieldConflict; onMine: () => void; onCurrent: () => void };
}

export function FieldRow({ field, value, onChange, missing = false, conflict }: FieldProps) {
  const id = `edit-${field.key}`;
  return (
    <div className={cn(s.field, (field.wide || conflict) && s.wide)}>
      <label htmlFor={id}>
        {field.label}
        {missing && <MissingMark />}
      </label>
      {conflict && (
        <div className={s.conflict} role="alert">
          <p>{conflict.with.currentText ? `刚被改成了「${conflict.with.currentText}」` : "刚被清空了"}，下面是你填的。</p>
          <Button size="sm" onClick={conflict.onCurrent}>
            用现在的
          </Button>
          <Button size="sm" onClick={conflict.onMine}>
            用我填的
          </Button>
        </div>
      )}
      <FieldInput id={id} field={field} value={value} onChange={onChange} />
      <FieldHint field={field} value={value} />
    </div>
  );
}

export const MissingMark = () => <span className={`${tag.tag} ${tag.warn}`}>缺</span>;

/** 表单会带出标题与标签: 私密作品藏着的时候先请人打开显示, 不直接画出来 */
export function RevealFirst() {
  const toggle = usePrivateDisplay((st) => st.toggle);
  return (
    <div className={s.who}>
      <div>
        <h2>先显示私密作品再改</h2>
        <p>表单里有标题、简介和标签，现在是藏着的。</p>
        <div className={s.links}>
          <Button size="sm" variant="pri" onClick={toggle}>
            显示私密作品
          </Button>
        </div>
      </div>
    </div>
  );
}

/** problem = 没存上的原因; 没有时写 status */
export function SaveBar({ status, problem, children }: { status: string; problem?: string | null; children: ReactNode }) {
  return (
    <div className={s.saveBar}>
      <span role="status" className={problem ? s.problem : undefined}>
        {problem ?? status}
      </span>
      {children}
    </div>
  );
}
