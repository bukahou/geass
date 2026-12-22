import type { Metadata } from "next";
import { WorksPage } from "@/components/admin/works/WorksPage";

export const metadata: Metadata = { title: "作品" };

export default function Page() {
  return <WorksPage />;
}
