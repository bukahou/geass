import type { Metadata, Viewport } from "next";
import { LocaleClientProvider } from "@/i18n/LocaleClientProvider";
import { Layout } from "@/components/layout";
import { defaultLocale } from "@/i18n/config";
import "@/styles/globals.css";

// 显式 viewport (Next 默认等价, 落档防漂移)。不开 viewport-fit=cover:
// cover 会让页面顶进刘海区, 顶栏/FullBleed 的 4rem 常量全要跟着补偿, 收益不成比例;
// 默认 auto 下 env(safe-area-inset-*) = 0, 布局里的 env() padding 自动成为无害兜底
// (未来若做 PWA standalone 再切 cover, 布局已就位)。
export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
};

export const metadata: Metadata = {
  title: "Geass - Media Platform",
  description: "Geass Media Platform - Your personal media library",
  icons: {
    icon: "/favicon.png",
    apple: "/apple-touch-icon.png",
  },
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  // 主题定死深色 (影音基调, 已放弃 light/system 切换)
  return (
    <html lang={defaultLocale} className="dark">
      <body>
        <LocaleClientProvider>
          <Layout>{children}</Layout>
        </LocaleClientProvider>
      </body>
    </html>
  );
}
