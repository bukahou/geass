/**
 * 私密区的外层: 权限判断 + 头部 (分区页签) + 隐私遮罩, 对 /private 下所有页面 (首页 / 分类 / 作品页 / 搜索 / 我的私密) 生效。
 *
 * ⭐ 放在路由布局而不是每页各写一次: 新加一个私密页面时不可能"忘了套遮罩"。
 * ⭐ 头部在遮罩外面: 它只有分区名与数量, 不是内容 —— 遮着的时候也能换分区。作品页不出这个头部 (见 PrivateHero)。
 * ⚠️ 两者都是【渲染层】的: 门禁在网关 (成人前缀 + handler 内的判断), 没有 content:adult 拿不到任何数据。
 */
import { Suspense, type ReactNode } from "react";
import { RequirePermission } from "@/components/shell/RequirePermission";
import { PERM_ADULT } from "@/components/shell/routes";
import { PrivacyVeil } from "@/components/private/PrivacyVeil";
import { PrivateHero } from "@/components/private/PrivateHero";

export default function PrivateLayout({ children }: { children: ReactNode }) {
  return (
    <RequirePermission perm={PERM_ADULT}>
      <Suspense>
        <PrivateHero />
      </Suspense>
      <PrivacyVeil>{children}</PrivacyVeil>
    </RequirePermission>
  );
}
