import type { ReactNode } from "react";
import { MeLayout } from "@/components/me/MeLayout";

export default function Layout({ children }: { children: ReactNode }) {
  return <MeLayout>{children}</MeLayout>;
}
