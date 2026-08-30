import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Geass 管理后台",
  robots: { index: false, follow: false }, // 管理台不进搜索引擎
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN">
      <body>{children}</body>
    </html>
  );
}
