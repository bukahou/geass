"use client";

/**
 * 找回密码 (/forgot-password) —— 两步: ① 邮箱 → 发验证码; ② 验证码 + 新密码 → 重置。
 *
 * ⭐⭐ 防枚举: 后端对不存在的邮箱也返回成功 (204)。
 *   ⇒ 界面只能说"如果这个邮箱已注册, 验证码已发送", ⛔ 不能说"已发送到 xxx" 或"该邮箱未注册" ——
 *   那等于替后端把"这个邮箱有没有账号"告诉了任何人。
 * ⚠️ 重置成功后旧会话会被吊销 (后端), 所以回到登录页用新密码重新登录。
 */
import Link from "next/link";
import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { forgotPassword, resetPassword } from "@/api/v2/generated/auth/auth";
import { toUserMessage } from "@/api/core/error";
import { AuthCard, Field, FormError, SubmitButton } from "./AuthCard";
import { useCooldown } from "./useCooldown";

export function ResetForm() {
  const t = useTranslations("auth.reset");
  const router = useRouter();
  const [step, setStep] = useState<"email" | "reset" | "done">("email");
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const cooldown = useCooldown();

  async function send(e?: FormEvent) {
    e?.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await forgotPassword({ email: email.trim() });
      cooldown.start();
      setStep("reset");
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
      await resetPassword({ email: email.trim(), code: code.trim(), newPassword: password });
      setStep("done");
    } catch (err) {
      setError(toUserMessage(err, t("failed")));
    } finally {
      setBusy(false);
    }
  }

  const footer = (
    <Link href="/login" className="hover:text-ink hover:underline">
      {t("backToLogin")}
    </Link>
  );

  if (step === "done") {
    return (
      <AuthCard title={t("doneTitle")} footer={footer}>
        <div className="flex flex-col gap-4">
          <p className="text-row-title text-ink">{t("done")}</p>
          <button type="button" onClick={() => router.replace("/login")} className="rounded-full bg-cta-fill py-2.5 text-cta-ink">
            {t("toLogin")}
          </button>
        </div>
      </AuthCard>
    );
  }

  return (
    <AuthCard title={t("title")} footer={footer}>
      {step === "email" ? (
        <form onSubmit={send} className="flex flex-col gap-3">
          <Field label={t("email")} type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
          <FormError message={error} />
          <SubmitButton busy={busy}>{busy ? t("sending") : t("sendCode")}</SubmitButton>
        </form>
      ) : (
        <form onSubmit={submit} className="flex flex-col gap-3">
          {/* ⛔ 措辞是"如果已注册" —— 见文件头的防枚举说明 */}
          <p className="text-caption text-muted">{t("codeSentIfExists")}</p>
          <Field label={t("code")} value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" autoComplete="one-time-code" maxLength={6} required />
          <Field label={t("newPassword")} type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required />
          <FormError message={error} />
          <SubmitButton busy={busy}>{busy ? t("submitting") : t("submit")}</SubmitButton>
          <div className="flex justify-between text-caption">
            <button type="button" onClick={() => setStep("email")} className="text-muted hover:text-ink">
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
