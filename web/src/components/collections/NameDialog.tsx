"use client";

/**
 * 起名字的对话框 —— 「新建片单」与「改名」共用: 一个输入框、字数、取消 / 确定。
 * ⭐ 没成时原因写在框里, 名字留着可以再试; 正在存的时候关不掉, 免得不知道成没成。
 */
import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/desk";
import { Dialog } from "@/components/desk/Dialog";
import { COLLECTION_NAME_MAX, nameLength, nameProblem, trimName } from "./collectionName";
import n from "./NameField.module.css";
import s from "./Dialogs.module.css";

interface NameDialogProps {
  title: string;
  submitLabel: string;
  /** 现在的名字 (改名); 没改动时不能提交 */
  initial?: string;
  /** 存。没成时返回要显示的原因, 成了返回 null (框由调用方收起) */
  onSubmit: (name: string) => Promise<string | null>;
  onClose: () => void;
}

export function NameDialog({ title, submitLabel, initial = "", onSubmit, onClose }: NameDialogProps) {
  const t = useTranslations("collect");
  const [name, setName] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState("");
  const input = useRef<HTMLInputElement>(null);
  // 改名时先选中原来的名字, 直接打字就是换掉
  useEffect(() => input.current?.select(), []);
  const length = nameLength(trimName(name));
  const blocked = !!nameProblem(name) || trimName(name) === initial || busy;

  async function submit() {
    if (blocked) return;
    setBusy(true);
    setFailure("");
    const reason = await onSubmit(trimName(name));
    if (reason === null) return;
    setFailure(reason);
    setBusy(false);
  }

  return (
    <Dialog label={title} className={s.dialog} closeOutside onClose={() => !busy && onClose()}>
      <form
        className={s.box}
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <h2>{title}</h2>
        <div className={s.field}>
          <input ref={input} className={n.input} value={name} onChange={(e) => setName(e.target.value)} placeholder={t("nameExample")} aria-label={t("name")} aria-invalid={length > COLLECTION_NAME_MAX} />
          <small>
            <span>{t("name")}</span>
            <span className={length > COLLECTION_NAME_MAX ? s.over : undefined}>
              {length} / {COLLECTION_NAME_MAX}
            </span>
          </small>
        </div>
        {failure && (
          <p className={n.problem} role="alert">
            {failure}
          </p>
        )}
        <div className={n.buttons}>
          <Button size="sm" onClick={onClose} disabled={busy}>
            {t("cancel")}
          </Button>
          <Button size="sm" variant="pri" type="submit" disabled={blocked}>
            {submitLabel}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
