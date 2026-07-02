export type Theme = "light" | "dark" | "system";

// 深色为默认 (影音消费产品基调, 对齐 iOS dark-only 风格); 用户可经 ThemeSwitcher 切换
export const defaultTheme: Theme = "dark";

export const themeNames: Record<Theme, { zh: string; ja: string }> = {
  light: {
    zh: "浅色",
    ja: "ライト",
  },
  dark: {
    zh: "深色",
    ja: "ダーク",
  },
  system: {
    zh: "跟随系统",
    ja: "システム",
  },
};

export const themes: Theme[] = ["light", "dark", "system"];
