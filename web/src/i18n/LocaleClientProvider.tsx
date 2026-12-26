"use client";

import { NextIntlClientProvider } from "next-intl";
import { createContext, useContext, useEffect, useState } from "react";
import { defaultLocale, type Locale } from "./config";
import { SITE_TIME_ZONE } from "./siteTimeZone";
import zh from "../../messages/zh.json";
import ja from "../../messages/ja.json";

const messagesMap = { zh, ja } as const satisfies Record<Locale, unknown>;

const SetLocaleContext = createContext<((locale: Locale) => void) | null>(null);

export function useSetLocale() {
  const setter = useContext(SetLocaleContext);
  if (!setter) throw new Error("useSetLocale must be used inside <LocaleClientProvider>");
  return setter;
}

export function LocaleClientProvider({ children }: { children: React.ReactNode }) {
  const [locale, setLocale] = useState<Locale>(defaultLocale);

  useEffect(() => {
    const match = document.cookie.match(/NEXT_LOCALE=(\w+)/);
    const cookie = match?.[1];
    if (cookie === "zh" || cookie === "ja") setLocale(cookie);
  }, []);

  // ⭐ <html lang> 跟着界面语言走: 读屏按它选发音, 日语界面的标题字体也按它换 (globals.css 的 :lang(ja))
  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);

  const setLocaleAndPersist = (newLocale: Locale) => {
    document.cookie = `NEXT_LOCALE=${newLocale};path=/;max-age=31536000`;
    setLocale(newLocale);
  };

  return (
    <SetLocaleContext.Provider value={setLocaleAndPersist}>
      {/*
        ⭐ 时区钉在 JST —— 全站时间语义都是东京时间 (后端日记按 JST 切日)。
        ⚠️ 不配的话 next-intl 报 ENVIRONMENT_FALLBACK: 服务端预渲染与浏览器时区不同, 日期会对不上。
      */}
      <NextIntlClientProvider locale={locale} messages={messagesMap[locale]} timeZone={SITE_TIME_ZONE}>
        {children}
      </NextIntlClientProvider>
    </SetLocaleContext.Provider>
  );
}
