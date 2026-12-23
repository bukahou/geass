"use client";

/** 「有没保存的改动」—— 浏览器自带的 <dialog>: 焦点关在里面、底下点不到, Esc = 继续改。 */
import { useEffect, useRef } from "react";
import { Button } from "@/components/desk";
import { discard, stay, useLeaveGuard } from "./leaveGuard";
import s from "./Edit.module.css";

export function LeaveDialog({ changes }: { changes: string }) {
  const asking = useLeaveGuard((st) => st.pending !== null);
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (!asking) return;
    const el = dialog.current;
    el?.showModal();
    return () => el?.close();
  }, [asking]);
  if (!asking) return null;
  return (
    <dialog ref={dialog} className={s.dialog} aria-label="有没保存的改动" onCancel={stay}>
      <b>有没保存的改动</b>
      <p>{changes}，现在离开就没了。</p>
      <div>
        <Button size="sm" onClick={discard}>
          不保存，离开
        </Button>
        <Button size="sm" variant="pri" onClick={stay} autoFocus>
          继续改
        </Button>
      </div>
    </dialog>
  );
}
