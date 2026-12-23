import type { Metadata } from "next";
import { OpsPage } from "@/components/admin/ops/OpsPage";

export const metadata: Metadata = { title: "运维" };

export default function Page() {
  return <OpsPage />;
}
