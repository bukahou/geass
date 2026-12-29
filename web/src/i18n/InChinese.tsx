"use client";

/** 里面一律用中文: 后台只有中文, 而它用到的共用零件 (表单、确认本人的小窗) 会跟着界面语言走 */
import type { ReactNode } from "react";
import { NextIntlClientProvider } from "next-intl";
import zh from "../../messages/zh.json";
import { SITE_TIME_ZONE } from "./siteTimeZone";

export const InChinese = ({ children }: { children: ReactNode }) => (
  <NextIntlClientProvider locale="zh" messages={zh} timeZone={SITE_TIME_ZONE}>
    {children}
  </NextIntlClientProvider>
);
