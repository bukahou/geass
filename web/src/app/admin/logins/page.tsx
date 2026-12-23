import type { Metadata } from "next";
import { LoginsPage } from "@/components/admin/logins/LoginsPage";

export const metadata: Metadata = { title: "登录记录" };

export default function Page() {
  return <LoginsPage />;
}
