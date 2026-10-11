/** 小徽章: 账号状态 / 权限 / 「这台」 (语义色 ok / warn 与强调色分开) */
export function Badge({ tone, children }: { tone?: "ok" | "warn" | "accent"; children: React.ReactNode }) {
  const cls =
    tone === "ok"
      ? "bg-[color-mix(in_srgb,var(--ok)_16%,transparent)] text-[var(--ok)]"
      : tone === "warn"
        ? "bg-[color-mix(in_srgb,var(--warn)_14%,transparent)] text-warn"
        : tone === "accent"
          ? "bg-accent-soft text-accent-text"
          : "bg-sunken text-muted";
  return <span className={`inline-flex items-center whitespace-nowrap rounded-full px-2 py-px align-middle text-[11.5px] ${cls}`}>{children}</span>;
}
