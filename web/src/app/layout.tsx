import type { Metadata } from "next";
import { ThemeProvider } from "@/theme/context";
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
  return (
    <html lang={defaultLocale} suppressHydrationWarning>
      <body>
        <ThemeProvider>
          <LocaleClientProvider>
            <Layout>{children}</Layout>
          </LocaleClientProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
