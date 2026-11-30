"use client";

/**
 * 登录页 —— 只有「第三方账号登录」一个入口。
 *
 * ⭐ 2026-10-12 用户裁定: Web 不再提供密码登录 / 注册 / 找回密码 (参照 melete)。
 * ⚠️ 只是【前端不提供】—— 后端的密码登录等端点原样保留 (prod 也在), 给调试账号与自动化验证用,
 *   ⛔ 不要据此去删后端端点或网关公开路径。管理后台 cc 不受影响 (仍是密码登录)。
 * ⭐ 文案不出现 "akasha" 字样, 统一叫「第三方账号登录」—— 与 melete 一致。
 * ⭐ 先说清楚为什么要登录: 公开片库不用登录就能看、能听。
 */
import Link from "next/link";
import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { akashaLoginURL } from "@/api/auth";
import { buttonClass } from "@/components/desk";
import { safeNext } from "@/components/shell/safeNext";
import { Gate, Logo, gateStyles as s } from "@/components/auth/Gate";

export default function LoginPage() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <LoginEntry />
    </Suspense>
  );
}

function LoginEntry() {
  const t = useTranslations("auth");
  const next = safeNext(useSearchParams().get("next"));
  return (
    <Gate>
      <Logo />
      <h1>{t("title")}</h1>
      <p>{t("hint")}</p>
      {/* ⭐ <a href> 导航而不是按钮 + fetch: 要跟着 302 链走一圈 (见 akashaLoginURL) */}
      <a href={akashaLoginURL(next)} className={buttonClass({ variant: "pri", block: true })}>
        {t("akasha")}
      </a>
      <Link href={next} className={s.back}>
        {t("later")}
      </Link>
    </Gate>
  );
}
