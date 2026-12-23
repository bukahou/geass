import type { Metadata } from "next";
import { UsersPage } from "@/components/admin/users/UsersPage";

export const metadata: Metadata = { title: "用户" };

export default function Page() {
  return <UsersPage />;
}
