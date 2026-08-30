"use client";
/** 通用面板容器: 标题 + 内容, 卡片风格统一走这里。 */
export function Panel({ title, actions, children }: {
  title: string; actions?: React.ReactNode; children: React.ReactNode;
}) {
  return (
    <section className="rounded-xl border"
      style={{ background: "var(--panel)", borderColor: "var(--border)" }}>
      <header className="flex items-center justify-between px-4 py-3 border-b"
        style={{ borderColor: "var(--border)" }}>
        <h2 className="text-sm font-semibold">{title}</h2>
        {actions}
      </header>
      <div className="p-4">{children}</div>
    </section>
  );
}
