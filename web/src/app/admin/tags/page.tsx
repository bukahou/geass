import type { Metadata } from "next";
import { TagsPage } from "@/components/admin/tags/TagsPage";

export const metadata: Metadata = { title: "标签" };

export default function Page() {
  return <TagsPage />;
}
