/**
 * 登录 / 注册 / 找回密码共用的外框与表单控件 —— 三页同一个样子, ⛔ 不各写一份。
 */
import type { InputHTMLAttributes, ReactNode } from "react";

export function AuthCard({ title, children, footer }: { title: string; children: ReactNode; footer?: ReactNode }) {
  return (
    <main className="flex min-h-dvh items-center justify-center bg-surface px-4 py-10">
      <div className="w-full max-w-sm">
        <div className="rounded-card border-[0.5px] border-line bg-raised p-6">
          <div className="mb-6 flex flex-col items-center gap-2">
            <img src="/logo-512.png" alt="" className="size-12" />
            <h1 className="font-serif text-page font-black text-ink">{title}</h1>
          </div>
          {children}
        </div>
        {footer && <div className="mt-4 flex justify-center gap-4 text-caption text-muted">{footer}</div>}
      </div>
    </main>
  );
}

export function Field({ label, hint, ...input }: { label: string; hint?: string } & InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className="flex flex-col gap-1">
      <span className="text-caption text-muted">{label}</span>
      <input
        {...input}
        className="rounded-panel border-[0.5px] border-line bg-surface px-3 py-2 text-ink outline-none focus:border-ink disabled:opacity-60"
      />
      {hint && <span className="text-card-sub text-faint">{hint}</span>}
    </label>
  );
}

export function SubmitButton({ busy, children }: { busy: boolean; children: ReactNode }) {
  return (
    <button
      type="submit"
      disabled={busy}
      className="mt-2 rounded-full bg-cta-fill py-2.5 text-cta-ink transition-opacity disabled:opacity-60"
    >
      {children}
    </button>
  );
}

export function FormError({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <p role="alert" className="text-caption text-warn">
      {message}
    </p>
  );
}
