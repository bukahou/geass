import type { Metadata } from "next";
import { OverviewPage } from "@/components/admin/overview/OverviewPage";

// 布局的标题模板只作用于下级路由, 与布局同级的这一页要写全
export const metadata: Metadata = { title: { absolute: "总览 · Geass 后台" } };

export default function Page() {
  return <OverviewPage />;
}
