"use client";

/** 「有没保存的改动」: Esc = 继续改。 */
import { Button } from "@/components/desk";
import { Dialog } from "@/components/desk/Dialog";
import { discard, stay, useLeaveGuard } from "./leaveGuard";
import s from "./Edit.module.css";

export function LeaveDialog({ changes }: { changes: string }) {
  const asking = useLeaveGuard((st) => st.pending !== null);
  if (!asking) return null;
  return (
    <Dialog label="有没保存的改动" className={s.dialog} onClose={stay}>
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
    </Dialog>
  );
}
