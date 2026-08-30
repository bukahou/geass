"use client";
/** 加载中 / 错误 两个占位。错误文案来自 toErrorMessage (含 traceId)。 */
export function Loading() {
  return <div className="py-10 text-center text-sm" style={{ color: "var(--text-dim)" }}>加载中…</div>;
}
export function ErrorBox({ message }: { message: string }) {
  return (
    <div className="rounded-lg border px-4 py-3 text-sm"
      style={{ borderColor: "var(--bad)", color: "var(--bad)" }}>
      {message}
    </div>
  );
}
