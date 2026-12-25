"use client";

/**
 * 对话框的壳 —— 浏览器自带的 <dialog>: 焦点关在里面、底下点不到、Esc 关, 关上后焦点回到原来的地方。
 *
 * ⭐ 挂上就是开着, 卸下就是关 (要不要开由调用方决定)。样子由调用方给 (className)。
 * ⚠️ 它在浏览器的最上层, 轻提示 (toast) 会被它的底色盖住: 没成的原因写在对话框里面。
 */
import { useLayoutEffect, useRef, type ReactNode } from "react";

interface DialogProps {
  label: string;
  /** Esc, 以及 (closeOutside 时) 点外面 */
  onClose: () => void;
  className?: string;
  /** 点外面也关。⚠️ 内容要铺满 <dialog> (它自己不留内边距), 否则点在边上也算外面 */
  closeOutside?: boolean;
  children: ReactNode;
}

export function Dialog({ label, onClose, className, closeOutside, children }: DialogProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const pressedOutside = useRef(false);
  const mounted = useRef(false);
  // ⚠️ 用 layout effect: 卸下之前关, 浏览器才会把焦点还回去
  useLayoutEffect(() => {
    const el = dialog.current;
    const overflow = document.body.style.overflow;
    el?.showModal();
    mounted.current = true;
    document.body.style.overflow = "hidden";
    return () => {
      mounted.current = false;
      document.body.style.overflow = overflow;
      el?.close();
    };
  }, []);
  return (
    <dialog
      ref={dialog}
      className={className}
      aria-label={label}
      onCancel={(e) => {
        e.preventDefault(); // 开关只由调用方决定
        onClose();
      }}
      // ⚠️ 连按两次 Esc 时, 第二次浏览器不许拦, 会自己关掉。调用方没让关 (正在存) 就再打开,
      //   否则页面以为它还开着: 没成的原因看不见, 底下也滚不动
      onClose={() => mounted.current && dialog.current?.showModal()}
      // 按下与松开都在外面才算点外面: 在输入框里拖着选字、松手时出了对话框的不算
      onPointerDown={(e) => (pressedOutside.current = e.target === e.currentTarget)}
      onClick={(e) => closeOutside && pressedOutside.current && e.target === e.currentTarget && onClose()}
    >
      {children}
    </dialog>
  );
}
