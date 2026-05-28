"use client";

import { NextIntlClientProvider } from "next-intl";
import { createContext, useContext, useEffect, useState } from "react";
import { defaultLocale, type Locale } from "./config";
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

  const setLocaleAndPersist = (newLocale: Locale) => {
    document.cookie = `NEXT_LOCALE=${newLocale};path=/;max-age=31536000`;
    setLocale(newLocale);
  };

  return (
    <SetLocaleContext.Provider value={setLocaleAndPersist}>
      <NextIntlClientProvider locale={locale} messages={messagesMap[locale]}>
        {children}
      </NextIntlClientProvider>
    </SetLocaleContext.Provider>
  );
}
