import type { Metadata, Viewport } from "next";
import { LocaleClientProvider } from "@/i18n/LocaleClientProvider";
import { AppShell } from "@/components/shell/AppShell";
import { defaultLocale } from "@/i18n/config";
import { BOOT_MARKS_SCRIPT } from "@/components/shell/bootMarksScript";
import { THEME_BOOT_SCRIPT } from "@/components/shell/themeBoot";
import { fontVariables } from "./fonts";
import "@/styles/globals.css";

// 显式 viewport。⚠️ 不开 viewport-fit=cover: 默认 auto 下 env(safe-area-inset-*) = 0,
// 外壳里的 env() padding 自动成为无害兜底 (将来做 PWA standalone 再切 cover, 布局已就位)。
export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  // 浏览器地址栏与系统 UI 的底色跟着明暗走 —— 与 globals.css 的 --bg 同值
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#f5f6f8" },
    { media: "(prefers-color-scheme: dark)", color: "#0a0b0e" },
  ],
};

export const metadata: Metadata = {
  title: "Geass",
  description: "Geass —— 我的片库",
  // 不让搜索引擎收录: 与响应头 X-Robots-Tag (next.config.ts) 同一个意思, 给只读页面源码的爬虫
  robots: { index: false, follow: false },
  // 标签页 / 主屏幕图标走 Next.js 文件约定: app/icon1.svg + icon2.png + apple-icon.png (⚠️ 同名 icon.svg + icon.png 会撞: /icon.svg 返回 PNG, 所以用数字后缀)
  // (由 config 仓 branding/generate.py 生成), ⛔ 不在这里另指一份
  // 构建 commit → <meta name="build" content="<sha7>">: 线上核对「跑的是哪个版本」用 (CI 经 Dockerfile ARG 传入; 本地 build 为 "dev")
  other: { build: process.env.NEXT_PUBLIC_BUILD_SHA ?? "dev" },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  // ⭐ 明暗: 默认跟随系统; 手动选过的写在本机, 由下面的内联脚本在【首帧之前】写到 <html data-theme>,
  //   ⛔ 不在 React 里设 —— 那样手动选了深色的人每次打开都会先闪一下浅色。
  // ⭐ 脚本接手之前样式还要知道的事 (登录过没有、图先不先下) 同理, 见 bootMarks。
  // ⚠️ suppressHydrationWarning: data-theme / data-member / data-booting / data-domain / lang 由脚本与外壳在浏览器里改, 与服务端渲染不同是预期内的。
  return (
    <html lang={defaultLocale} className={fontVariables} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: THEME_BOOT_SCRIPT + ";" + BOOT_MARKS_SCRIPT }} />
      </head>
      <body>
        <LocaleClientProvider>
          <AppShell>{children}</AppShell>
        </LocaleClientProvider>
      </body>
    </html>
  );
}
