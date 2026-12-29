"use client";

/**
 * 账号与安全 (/me/security), 只给本站账号: 密码 [改密码] · 邮箱 [换邮箱] · 登录设备 [查看], 改的时候在那一行下面展开表单, 同时只展开一个。
 *
 * ⭐ 用第三方登录的账号没有这一页: 密码与邮箱都在那边。入口不出现 (useMeLinks), 直接打开地址的送去「个人信息」。
 *   是哪种账号由接口说 (AuthUser.authType), ⛔ 前端不猜; 存着的登录里没有的 (更早登录的) 当场取一次资料。
 * ⭐ 能改哪几样由接口说 (GET /me/sign-in), ⛔ 前端不自己判断。
 */
import { useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Monitor } from "lucide-react";
import { useTranslations } from "next-intl";
import { loadMySignIn } from "@/api/auth";
import { getMyProfile } from "@/api/v2/generated/me/me";
import { AuthType, type MySignIn } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, SectionFailure, useSection } from "@/components/desk";
import { applyProfile } from "@/components/shell/useProfileSync";
import { useAuthStore } from "@/store/authStore";
import { EmailRow } from "./EmailRow";
import { PasswordRow } from "./PasswordRow";
import { SecurityRow } from "./SecurityRow";
import s from "./Security.module.css";

type Editing = "password" | "email" | null;

export function SecurityPage() {
  const router = useRouter();
  const authType = useAuthStore((st) => st.user?.authType);
  useEffect(() => {
    if (authType === AuthType.federated) router.replace("/me/profile");
  }, [authType, router]);
  return <div className={s.page}>{authType === undefined ? <UnknownAccount /> : authType === AuthType.password ? <Rows /> : <Placeholder />}</div>;
}

const Placeholder = () => <BlockSkeleton height={220} />;

/** 还不知道是哪种账号: 取到资料就存进登录态, 外面随之换成那一种的样子 */
function UnknownAccount() {
  const { state, reload } = useSection(async () => {
    const profile = await getMyProfile();
    if (!profile.authType) throw new Error("资料里没有说是哪种账号");
    applyProfile(profile);
  });
  return state.status === "failed" ? <SectionFailure onRetry={reload} /> : <Placeholder />;
}

function Rows() {
  const { state, reload, refill } = useSection(loadMySignIn);
  if (state.status === "loading") return <Placeholder />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  // 邮箱换好 (验证好) 之后能改的可能变多: 重取一次, 期间内容不动; 没取到就只换上邮箱
  const emailChanged = (email: string) => refill((current) => loadMySignIn().catch(() => ({ ...current, email, emailVerified: true })));
  return <RowList signIn={state.data} onEmailChanged={emailChanged} />;
}

function RowList({ signIn, onEmailChanged }: { signIn: MySignIn; onEmailChanged: (email: string) => Promise<unknown> }) {
  const t = useTranslations("me");
  const username = useAuthStore((st) => st.user?.username) ?? "";
  const asked = useSearchParams().get("open");
  const [editing, setEditing] = useState<Editing>(asked === "password" && signIn.canChangePassword ? "password" : null);
  const email = signIn.email ? { address: signIn.email, verified: signIn.emailVerified === true } : null;
  return (
    <ul className={s.list}>
      <PasswordRow
        username={username}
        email={email}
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
        onChanged={onEmailChanged}
      />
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
    </ul>
  );
}
