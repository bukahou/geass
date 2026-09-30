/**
 * 私密区的外层: 权限判断 + 隐私遮罩, 对 /private 下所有页面 (首页 / 浏览 / 作品页) 生效。
 *
 * ⭐ 放在路由布局而不是每页各写一次: 新加一个私密页面时不可能"忘了套遮罩"。
 * ⚠️ 两者都是【渲染层】的: 门禁在网关 (成人前缀 + handler 内的判断), 没有 content:adult 拿不到任何数据。
 */
import type { ReactNode } from "react";
import { RequirePermission } from "@/components/shell/RequirePermission";
import { PERM_ADULT } from "@/components/shell/routes";
import { PrivacyVeil } from "@/components/private/PrivacyVeil";

export default function PrivateLayout({ children }: { children: ReactNode }) {
  return (
    <RequirePermission perm={PERM_ADULT}>
      <PrivacyVeil>{children}</PrivacyVeil>
    </RequirePermission>
  );
}
