"use client";

/**
 * 登录页 —— 密码登录 + 第三方登录 (akasha)。
 *
 * ⚠️ 注册 / 忘记密码【不在这一阶段】: 它们属于"我"那一页的账号功能, 第七阶段做。
 *   dev 未完成前不上 prod (2026-09-30 用户确认), 所以这段时间里没有注册入口是可以接受的。
 */
import { Suspense, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { akashaLoginURL, loginWithPassword } from "@/api/auth";
import { toUserMessage } from "@/api/core/error";
import { useAuthStore } from "@/store/authStore";
import { safeNext } from "@/components/shell/safeNext";

export default function LoginPage() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <LoginForm />
    </Suspense>
  );
}

function LoginForm() {
  const t = useTranslations("auth");
  const router = useRouter();
  const next = safeNext(useSearchParams().get("next"));
  const login = useAuthStore((s) => s.login);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    try {
      const r = await loginWithPassword(username.trim(), password);
      login(r.user, r.accessToken, r.refreshToken);
      router.replace(next);
    } catch (err) {
      setError(toUserMessage(err, t("failed")));
      setSubmitting(false);
    }
  }

  return (
    <main className="flex min-h-dvh items-center justify-center bg-surface px-4">
      <div className="w-full max-w-sm rounded-card border-[0.5px] border-line bg-raised p-6">
        <div className="mb-6 flex flex-col items-center gap-2">
          <img src="/logo-512.png" alt="" className="size-12" />
          <h1 className="font-serif text-page font-black text-ink">Geass</h1>
        </div>

        <form onSubmit={onSubmit} className="flex flex-col gap-3">
          <label className="flex flex-col gap-1">
            <span className="text-caption text-muted">{t("username")}</span>
            <input
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoComplete="username"
              required
              className="rounded-panel border-[0.5px] border-line bg-surface px-3 py-2 text-ink outline-none focus:border-ink"
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="text-caption text-muted">{t("password")}</span>
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
              required
              className="rounded-panel border-[0.5px] border-line bg-surface px-3 py-2 text-ink outline-none focus:border-ink"
            />
          </label>
          {error && (
            <p role="alert" className="text-caption text-warn">
              {error}
            </p>
          )}
          <button
            type="submit"
            disabled={submitting}
            className="mt-2 rounded-full bg-cta-fill py-2.5 text-cta-ink transition-opacity disabled:opacity-60"
          >
            {submitting ? t("submitting") : t("submit")}
          </button>
        </form>

        <div className="my-5 flex items-center gap-3 text-card-sub text-faint">
          <span className="h-px flex-1 bg-line" />
          {t("or")}
          <span className="h-px flex-1 bg-line" />
        </div>

        {/* ⭐ <a href> 导航而不是按钮 + fetch: 要跟着 302 链走一圈 (见 akashaLoginURL) */}
        <a
          href={akashaLoginURL(next)}
          className="block rounded-full border-[0.5px] border-line py-2.5 text-center text-ink hover:bg-sunken"
        >
          {t("akasha")}
        </a>
      </div>
    </main>
  );
}
