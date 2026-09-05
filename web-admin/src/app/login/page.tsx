"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { login } from "@/api/admin";
import { toErrorMessage } from "@/api/client";
import { saveSession, hasPermission, PERM_USER_MANAGE } from "@/lib/auth";
import { GeassMark } from "@/components/GeassMark";

export default function LoginPage() {
  const router = useRouter();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      const r = await login(username.trim(), password);
      if (!r.accessToken || !r.user) {
        setError("登录失败");
        return;
      }
      if (!hasPermission(r.user, PERM_USER_MANAGE)) {
        // 软提示。就算改掉这行, gateway 的 admin 门禁也会把每个请求打回 403。
        setError("该账号不是管理员");
        return;
      }
      saveSession(r.accessToken, r.user);
      router.replace("/");
    } catch (err) {
      setError(toErrorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const inputStyle = {
    background: "var(--panel-2)", borderColor: "var(--border)", color: "var(--text)",
  } as const;

  return (
    <div className="min-h-screen flex items-center justify-center">
      <form onSubmit={submit} className="w-80 rounded-2xl border p-8 space-y-4"
        style={{ background: "var(--panel)", borderColor: "var(--border)" }}>
        <div className="flex flex-col items-center gap-3 pb-1"
          style={{ color: "var(--accent)" }}>
          <GeassMark size={44} />
          <h1 className="text-lg font-bold">Geass 管理后台</h1>
        </div>
        <input className="w-full rounded-lg border px-3 py-2 text-sm outline-none" style={inputStyle}
          placeholder="用户名" value={username} autoComplete="username"
          onChange={(e) => setUsername(e.target.value)} />
        <input className="w-full rounded-lg border px-3 py-2 text-sm outline-none" style={inputStyle}
          placeholder="密码" type="password" value={password} autoComplete="current-password"
          onChange={(e) => setPassword(e.target.value)} />
        {error && <p className="text-xs" style={{ color: "var(--bad)" }}>{error}</p>}
        <button disabled={busy || !username || !password}
          className="w-full rounded-lg py-2 text-sm font-medium disabled:opacity-50"
          style={{ background: "var(--accent)", color: "#fff" }}>
          {busy ? "登录中…" : "登录"}
        </button>
      </form>
    </div>
  );
}
