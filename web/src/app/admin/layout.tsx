/**
 * 后台的外层: 权限判断 + 后台自己的外壳, 对 /admin 下所有页面生效。
 *
 * ⭐ 没有权限的人看到的是主站的外壳 + 「没有权限」页 (AppShell 只在有权限时收起主站的外壳)。
 * ⚠️ 都是【渲染层】的: 门禁在网关 (/api/v2/admin 前缀) 与 admin 服务, 没有权限拿不到任何数据。
 */
import type { Metadata } from "next";
import type { ReactNode } from "react";
import { AdminRoom } from "@/components/admin/shell/AdminRoom";
import { RequirePermission } from "@/components/shell/RequirePermission";
import { PERM_USER_MANAGE } from "@/components/shell/routes";
import "@/styles/admin.css";

export const metadata: Metadata = { title: { default: "Geass 后台", template: "%s · Geass 后台" } };

export default function AdminLayout({ children }: { children: ReactNode }) {
  return (
    <RequirePermission perm={PERM_USER_MANAGE}>
      <AdminRoom>{children}</AdminRoom>
    </RequirePermission>
  );
}
