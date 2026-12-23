import type { Metadata } from "next";
import { QualityPage } from "@/components/admin/quality/QualityPage";

export const metadata: Metadata = { title: "画质" };

export default function Page() {
  return <QualityPage />;
}
