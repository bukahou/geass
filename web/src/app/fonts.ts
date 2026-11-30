/**
 * 全站字体 —— 经 next/font 在【构建期】下载并随站点自托管 (运行时不连 Google), ⛔ 不加 npm 依赖。
 *
 * ⭐ 各自只给一个 CSS 变量, 由 globals.css 的 --f / --f-head / --f-disp / --f-mono 组合使用。
 * ⭐ 中文标题: 思源黑体只取最重一档 (900), 只给标题用 —— 系统黑体最重只到中粗 (用户 2026-11-30 裁定加载)。
 *   ⚠️ preload: false: 中文字体按字切成上百片, 浏览器只下载页面上用到的那几片; 预加载会把首屏拖慢。
 * ⭐ 英文与数字 Geist / 时间码 Geist Mono / 站名与大数字 Bricolage Grotesque。
 */
import { Bricolage_Grotesque, Geist, Geist_Mono, Noto_Sans_SC } from "next/font/google";

export const geist = Geist({ subsets: ["latin"], variable: "--font-geist", display: "swap" });
export const geistMono = Geist_Mono({ subsets: ["latin"], variable: "--font-geist-mono", display: "swap" });
export const bricolage = Bricolage_Grotesque({ subsets: ["latin"], variable: "--font-bricolage", display: "swap" });
export const notoSansSC = Noto_Sans_SC({
  subsets: ["latin"],
  weight: "900",
  variable: "--font-noto-sc",
  display: "swap",
  preload: false,
});

export const fontVariables = [geist.variable, geistMono.variable, bricolage.variable, notoSansSC.variable].join(" ");
