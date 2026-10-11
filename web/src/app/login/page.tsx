"use client";

/**
 * 登录页 —— 密码登录 + 第三方登录 (akasha); 下方是注册与找回密码的入口。
 * ⭐ 从注册页过来时带着 ?u=用户名, 预填好, 用户只需输入密码。
 */
import Link from "next/link";
import { Suspense, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { akashaLoginURL, loginWithPassword } from "@/api/auth";
import { toUserMessage } from "@/api/core/error";
import { useAuthStore } from "@/store/authStore";
import { safeNext } from "@/components/shell/safeNext";
import { AuthCard, Field, FormError, SubmitButton } from "@/components/auth/AuthCard";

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
  const params = useSearchParams();
  const next = safeNext(params.get("next"));
  const login = useAuthStore((s) => s.login);
  const [username, setUsername] = useState(params.get("u") ?? "");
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
    <AuthCard
      title={t("title")}
      footer={
        <>
          <Link href="/register" className="hover:text-ink hover:underline">
            {t("toRegister")}
          </Link>
          <Link href="/forgot-password" className="hover:text-ink hover:underline">
            {t("toForgot")}
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} className="flex flex-col gap-3">
        <Field label={t("username")} value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" required />
        <Field
          label={t("password")}
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoComplete="current-password"
          autoFocus={!!params.get("u")}
          required
        />
        <FormError message={error} />
        <SubmitButton busy={submitting}>{submitting ? t("submitting") : t("submit")}</SubmitButton>
      </form>

      <div className="my-5 flex items-center gap-3 text-card-sub text-faint">
        <span className="h-px flex-1 bg-line" />
        {t("or")}
        <span className="h-px flex-1 bg-line" />
      </div>

      {/* ⭐ <a href> 导航而不是按钮 + fetch: 要跟着 302 链走一圈 (见 akashaLoginURL) */}
      <a href={akashaLoginURL(next)} className="block rounded-full border-[0.5px] border-line py-2.5 text-center text-ink hover:bg-sunken">
        {t("akasha")}
      </a>
    </AuthCard>
  );
}
