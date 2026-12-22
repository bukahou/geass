import type { Metadata } from "next";
import { MorePage } from "@/components/admin/shell/MorePage";

export const metadata: Metadata = { title: "更多" };

export default function Page() {
  return <MorePage />;
}
