"use client";

/**
 * 注册 (/register) —— 两步: ① 用户名 + 邮箱 → 发验证码; ② 验证码 + 密码 (+ 昵称) → 注册。
 *
 * ⭐ 第一步后端会先查用户名 / 邮箱是否已被占用 (fail-fast), 占用时直接报错, 不发码。
 * ⭐ 注册成功【不自动登录】(契约: 只返回用户, 不返回 token) —— 成功后去登录页, 用户名预填。
 * ⭐ 注册结果带回口令泄露评估 (警告放行): 命中已知泄露时提示用户, 但不拦注册。
 *   ⚠️ breachChecked=false 有两种成因 (未启用 / 查询失败), ⛔ 不得显示成"密码安全" ——
 *   "没有警告"不等于"安全", 那种情况下什么都不说。
 */
import Link from "next/link";
import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { register, sendRegisterCode } from "@/api/v2/generated/auth/auth";
import type { RegistrationResult } from "@/api/v2/generated/model";
import { toUserMessage } from "@/api/core/error";
import { AuthCard, Field, FormError, SubmitButton } from "./AuthCard";
import { useCooldown } from "./useCooldown";

export function RegisterForm() {
  const t = useTranslations("auth.register");
  const ta = useTranslations("auth");
  const router = useRouter();
  const [step, setStep] = useState<"identity" | "verify" | "done">("identity");
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<RegistrationResult | null>(null);
  const cooldown = useCooldown();

  async function send(e?: FormEvent) {
    e?.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await sendRegisterCode({ username: username.trim(), email: email.trim() });
      cooldown.start();
      setStep("verify");
    } catch (err) {
      setError(toUserMessage(err, t("sendFailed")));
    } finally {
      setBusy(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const r = await register({
        username: username.trim(),
        email: email.trim(),
        code: code.trim(),
        password,
        nickname: nickname.trim() || undefined,
      });
      setResult(r);
      setStep("done");
    } catch (err) {
      setError(toUserMessage(err, t("failed")));
    } finally {
      setBusy(false);
    }
  }

  const footer = (
    <Link href="/login" className="hover:text-ink hover:underline">
      {t("haveAccount")}
    </Link>
  );

  if (step === "done" && result) {
    return (
      <AuthCard title={t("doneTitle")} footer={footer}>
        <div className="flex flex-col gap-4">
          <p className="text-row-title text-ink">{t("done", { name: result.user.username })}</p>
          {result.passwordBreached && (
            <p role="alert" className="rounded-panel bg-accent-soft p-3 text-caption text-accent-text">
              {result.breachCount ? t("breachedN", { n: result.breachCount }) : t("breached")}
            </p>
          )}
          <button
            type="button"
            onClick={() => router.replace(`/login?u=${encodeURIComponent(result.user.username)}`)}
            className="rounded-full bg-cta-fill py-2.5 text-cta-ink"
          >
            {t("toLogin")}
          </button>
        </div>
      </AuthCard>
    );
  }

  return (
    <AuthCard title={t("title")} footer={footer}>
      {step === "identity" ? (
        <form onSubmit={send} className="flex flex-col gap-3">
          <Field label={ta("username")} value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" required />
          <Field label={t("email")} type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
          <FormError message={error} />
          <SubmitButton busy={busy}>{busy ? t("sending") : t("sendCode")}</SubmitButton>
        </form>
      ) : (
        <form onSubmit={submit} className="flex flex-col gap-3">
          <p className="text-caption text-muted">{t("codeSent", { email })}</p>
          <Field label={t("code")} value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" autoComplete="one-time-code" maxLength={6} required />
          <Field label={ta("password")} type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required />
          <Field label={t("nickname")} hint={t("nicknameHint")} value={nickname} onChange={(e) => setNickname(e.target.value)} />
          <FormError message={error} />
          <SubmitButton busy={busy}>{busy ? t("submitting") : t("submit")}</SubmitButton>
          <div className="flex justify-between text-caption">
            <button type="button" onClick={() => setStep("identity")} className="text-muted hover:text-ink">
              {t("back")}
            </button>
            <button type="button" onClick={() => send()} disabled={cooldown.left > 0 || busy} className="text-accent-text disabled:text-faint">
              {cooldown.left > 0 ? t("resendIn", { n: cooldown.left }) : t("resend")}
            </button>
          </div>
        </form>
      )}
    </AuthCard>
  );
}
