/**
 * next-intl Configuration
 */

export type Locale = "zh" | "ja";

export const locales: Locale[] = ["zh", "ja"];
export const defaultLocale: Locale = "zh";

export const localeNames: Record<Locale, string> = {
  zh: "中文",
  ja: "日本語",
};
