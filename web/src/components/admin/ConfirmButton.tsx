"use client";

/** 要点第二下才做的按钮: 点一下变成「确定…」, 焦点离开就变回来 */
import { useState, type ReactNode } from "react";
import { Button } from "@/components/desk";

interface Props {
  children: ReactNode;
  /** 点过一下之后的字 */
  confirm: string;
  onConfirm: () => void;
  disabled?: boolean;
}

export function ConfirmButton({ children, confirm, onConfirm, disabled }: Props) {
  const [armed, setArmed] = useState(false);
  if (!armed)
    return (
      <Button size="sm" disabled={disabled} onClick={() => setArmed(true)}>
        {children}
      </Button>
    );
  return (
    <Button
      size="sm"
      variant="danger"
      autoFocus
      onBlur={() => setArmed(false)}
      onClick={() => {
        setArmed(false);
        onConfirm();
      }}
    >
      {confirm}
    </Button>
  );
}
