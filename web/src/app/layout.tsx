import type { Metadata, Viewport } from "next";
import { LocaleClientProvider } from "@/i18n/LocaleClientProvider";
import { AppShell } from "@/components/shell/AppShell";
import { defaultLocale } from "@/i18n/config";
import "@/styles/globals.css";

// 显式 viewport。⚠️ 不开 viewport-fit=cover: 默认 auto 下 env(safe-area-inset-*) = 0,
// 外壳里的 env() padding 自动成为无害兜底 (将来做 PWA standalone 再切 cover, 布局已就位)。
export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  // 浏览器地址栏与系统 UI 的底色跟着明暗走 —— 与 globals.css 的 --surface 同值
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#d5e1d8" },
    { media: "(prefers-color-scheme: dark)", color: "#141917" },
  ],
};

export const metadata: Metadata = {
  title: "Geass",
  description: "Geass —— 我的片库",
  // 标签页 / 主屏幕图标走 Next.js 文件约定: app/icon1.svg + icon2.png + apple-icon.png (⚠️ 同名 icon.svg + icon.png 会撞: /icon.svg 返回 PNG, 所以用数字后缀)
  // (由 config 仓 branding/generate.py 生成, 配方见 components/brand/GeassMark.tsx), ⛔ 不在这里另指一份
  // 构建 commit → <meta name="build" content="<sha7>">: 线上核对「跑的是哪个版本」用 (CI 经 Dockerfile ARG 传入; 本地 build 为 "dev")
  other: { build: process.env.NEXT_PUBLIC_BUILD_SHA ?? "dev" },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  // ⭐ 明暗跟随系统 (globals.css 的 prefers-color-scheme), ⛔ 不在这里挂 class="dark"
  return (
    <html lang={defaultLocale}>
      <body>
        <LocaleClientProvider>
          <AppShell>{children}</AppShell>
        </LocaleClientProvider>
      </body>
    </html>
  );
}
