import type { Metadata } from "next";
import { LocaleClientProvider } from "@/i18n/LocaleClientProvider";
import { Layout } from "@/components/layout";
import { defaultLocale } from "@/i18n/config";
import "@/styles/globals.css";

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
