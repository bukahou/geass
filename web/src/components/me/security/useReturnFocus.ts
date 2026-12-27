import { useEffect, useRef } from "react";

/** 展开的表单收起之后, 焦点回到打开它的那个按钮 (按钮在展开时不在页面上, 收起才又画出来) */
export function useReturnFocus(open: boolean) {
  const opener = useRef<HTMLButtonElement>(null);
  const was = useRef(open);
  useEffect(() => {
    if (was.current && !open) opener.current?.focus();
    was.current = open;
  }, [open]);
  return opener;
}
