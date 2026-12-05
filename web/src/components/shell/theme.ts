"use client";

/**
 * 明暗: 跟随系统 / 浅 / 深 —— 选择记在本机 (localStorage), 写到 <html data-theme>。
 *
 * ⭐ 默认深色: 没选过时首帧脚本写 data-theme="dark"。
 * ⭐ 「跟随系统」= 存 auto、不写 data-theme, 只靠 CSS 的 prefers-color-scheme (globals.css)。
 * ⚠️ localStorage 可能不可用 (隐私模式 / 被禁用): 读写都兜住, 读不到就当默认深色。
 */
import { useEffect, useState } from "react";
import { THEME_KEY as KEY } from "./themeBoot";

export type ThemeChoice = "auto" | "light" | "dark";

const ORDER: ThemeChoice[] = ["auto", "light", "dark"];

/** 没选过 = 深色 (默认, 与首帧脚本同一条规则); 「跟随系统」要显式存成 auto */
function read(): ThemeChoice {
  try {
    const v = localStorage.getItem(KEY);
    return v === "light" || v === "auto" ? v : "dark";
  } catch {
    return "dark";
  }
}

/**
 * 地址栏 / 系统 UI 底色 (<meta name="theme-color">): layout 里按系统明暗写了两条;
 * 手动选了浅 / 深时两条都改成当前 --bg, 回到「跟随系统」时恢复原值。
 */
function syncThemeColor(choice: ThemeChoice) {
  const bg = getComputedStyle(document.documentElement).getPropertyValue("--bg").trim();
  for (const m of document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
    m.dataset.original ??= m.content;
    m.content = choice === "auto" || !bg ? m.dataset.original : bg;
  }
}

function apply(choice: ThemeChoice) {
  const root = document.documentElement;
  if (choice === "auto") root.removeAttribute("data-theme");
  else root.setAttribute("data-theme", choice);
  syncThemeColor(choice);
  try {
    localStorage.setItem(KEY, choice);
  } catch {
    /* 存不了就只在这次打开里生效 */
  }
}

export const THEME_CHOICES = ORDER;

/** 当前选择 + 「切到下一个」(跟随 → 浅 → 深 → 跟随) + 直接选一个 */
export function useTheme(): { choice: ThemeChoice; cycle: () => void; choose: (c: ThemeChoice) => void } {
  const [choice, setChoice] = useState<ThemeChoice>("dark");
  useEffect(() => {
    const stored = read();
    setChoice(stored);
    syncThemeColor(stored);
  }, []);
  const choose = (next: ThemeChoice) => {
    apply(next);
    setChoice(next);
  };
  const cycle = () => choose(ORDER[(ORDER.indexOf(choice) + 1) % ORDER.length]);
  return { choice, cycle, choose };
}
