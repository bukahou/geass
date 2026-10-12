/**
 * 登录页与第三方登录回调页共用的外框。
 * ⭐ 设计稿: 卡片上方一行品牌 (与顶栏同一个 brand-mark), 卡片里是页名。
 */
import type { ReactNode } from "react";
import { GeassMark } from "@/components/brand/GeassMark";

export function AuthCard({ title, children, footer }: { title: string; children: ReactNode; footer?: ReactNode }) {
  return (
    <main className="flex min-h-dvh items-center justify-center bg-surface px-4 py-10">
      <div className="flex w-full max-w-sm flex-col items-center gap-4">
        <span className="brand">
          <GeassMark />
          <span>Geass</span>
        </span>
        <div className="lift w-full rounded-card border-[0.5px] border-line bg-raised p-6">
          <h1 className="mb-5 text-center font-serif text-page font-black text-ink">{title}</h1>
          {children}
        </div>
        {footer && <div className="flex justify-center gap-4 text-caption text-muted">{footer}</div>}
      </div>
    </main>
  );
}
