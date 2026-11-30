"use client";

import { useTranslations } from "next-intl";
import { Button } from "@/components/desk";
import { Gate, gateStyles as s } from "@/components/auth/Gate";

/** 找不到页面: 说清楚是地址不对, 给一条回首页的路 */
export default function NotFound() {
  const t = useTranslations("notFound");
  return (
    <Gate>
      <span className={s.big}>404</span>
      <h1>{t("title")}</h1>
      <p>{t("hint")}</p>
      <Button variant="pri" href="/">
        {t("home")}
      </Button>
    </Gate>
  );
}
