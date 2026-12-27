"use client";

/**
 * 账号与安全 (/me/security)。
 *
 *   密码账号: 密码 [改密码] · 邮箱 [换邮箱] · 登录设备 [查看], 改的时候在那一行下面展开表单, 同时只展开一个
 *   第三方账号: 用哪家登录 [去那家管理] · 登录设备 [查看], 加一句「密码在那边改」
 *
 * ⭐ 能改哪几样由接口说 (GET /me/sign-in), ⛔ 前端不自己判断。
 * ⭐ 改好之后之前的登录全部作废, 这台换上回答里新的; 没拿到新的就请人重新登录。
 */
import { useState } from "react";
import { useSearchParams } from "next/navigation";
import { Key, Monitor } from "lucide-react";
import { useTranslations } from "next-intl";
import { loadMySignIn } from "@/api/auth";
import type { MySignIn } from "@/api/v2/generated/model";
import { GoogleMark } from "@/components/auth/GoogleMark";
import { BlockSkeleton, Button, SectionFailure, useSection } from "@/components/desk";
import { useAuthStore } from "@/store/authStore";
import { EmailRow, type MyEmail } from "./EmailRow";
import { PasswordRow } from "./PasswordRow";
import { SecurityRow } from "./SecurityRow";
import s from "./Security.module.css";

type Editing = "password" | "email" | null;

export function SecurityPage() {
  const { state, reload } = useSection(loadMySignIn);
  return (
    <div className={s.page}>
      {state.status === "loading" && <BlockSkeleton height={220} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && <Rows signIn={state.data} />}
    </div>
  );
}

function Rows({ signIn }: { signIn: MySignIn }) {
  const t = useTranslations("me");
  const username = useAuthStore((st) => st.user?.username) ?? "";
  const asked = useSearchParams().get("open");
  const [editing, setEditing] = useState<Editing>(asked === "password" && signIn.canChangePassword ? "password" : null);
  // 换过之后就地换上, 不整页重取。发布时网页可能比接口先换好, 那时没有 emailVerified: 只有明说没验证的才算没验证
  const [email, setEmail] = useState<MyEmail | null>(signIn.email ? { address: signIn.email, verified: signIn.emailVerified !== false } : null);

  const devices = (
    <SecurityRow
      icon={<Monitor />}
      title={t("links.sessions")}
      hint={t("security.devices.hint")}
      action={
        <Button href="/me/sessions" size="sm">
          {t("security.devices.view")}
        </Button>
      }
    />
  );

  if (signIn.authType !== "password") {
    const name = signIn.providerName ?? "";
    const manage = signIn.provider && ACCOUNT_PAGES[signIn.provider];
    return (
      <>
        <ul className={s.list}>
          <SecurityRow
            icon={signIn.provider === "google" ? <GoogleMark /> : <Key />}
            brand={signIn.provider === "google"}
            title={t("security.provider.title", { name })}
            hint={signIn.email ? t("security.provider.hint", { email: signIn.email }) : t("security.provider.hintNoEmail")}
            action={
              manage && (
                <Button href={manage} size="sm">
                  {t("security.provider.manage", { name })}
                </Button>
              )
            }
          />
          {devices}
        </ul>
        <p className={s.fine}>{t("security.provider.note", { name })}</p>
      </>
    );
  }
  return (
    <ul className={s.list}>
      <PasswordRow
        username={username}
        signInByEmail={!!email?.verified}
        allowed={signIn.canChangePassword}
        open={editing === "password"}
        onOpen={() => setEditing("password")}
        onClose={() => setEditing(null)}
      />
      <EmailRow
        email={email}
        signIn={signIn}
        open={editing === "email"}
        onOpen={() => setEditing("email")}
        onClose={() => setEditing(null)}
        onChanged={(address) => setEmail({ address, verified: true })}
      />
      {devices}
    </ul>
  );
}

/** 第三方账号自己的安全设置在哪一页; 没列的不给按钮 */
const ACCOUNT_PAGES: Record<string, string> = { google: "https://myaccount.google.com/security" };
