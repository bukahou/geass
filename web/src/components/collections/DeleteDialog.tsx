"use client";

/** 删除片单前再问一次: 写明只删片单、里面的作品不受影响。焦点先在「取消」上。 */
import { useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/desk";
import { Dialog } from "@/components/desk/Dialog";
import n from "./NameField.module.css";
import s from "./Dialogs.module.css";

interface DeleteDialogProps {
  name: string;
  /** 里面现在有几部 */
  count: number;
  /** 删。没成时返回要显示的原因, 成了返回 null (框由调用方收起) */
  onConfirm: () => Promise<string | null>;
  onClose: () => void;
}

export function DeleteDialog({ name, count, onConfirm, onClose }: DeleteDialogProps) {
  const t = useTranslations("collect");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState("");
  const title = t("deleteTitle", { name });

  async function confirm() {
    if (busy) return;
    setBusy(true);
    setFailure("");
    const reason = await onConfirm();
    if (reason === null) return;
    setFailure(reason);
    setBusy(false);
  }

  return (
    <Dialog label={title} className={s.dialog} closeOutside onClose={() => !busy && onClose()}>
      <div className={s.box}>
        <h2>{title}</h2>
        <p>{t("deleteText", { n: count })}</p>
        {failure && (
          <p className={n.problem} role="alert">
            {failure}
          </p>
        )}
        <div className={n.buttons}>
          <Button size="sm" onClick={onClose} disabled={busy}>
            {t("cancel")}
          </Button>
          <Button size="sm" variant="danger" onClick={() => void confirm()} disabled={busy}>
            {t("delete")}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
