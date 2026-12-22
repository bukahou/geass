"use client";

/**
 * 后台的外壳 —— 左边栏、顶栏、窄屏底栏, 由 app/admin/layout 放进来, 主站的那几件此时由 AppShell 收起。
 *
 * ⭐ 放在路由布局里而不是 AppShell 里: 这些代码只随后台的页面下载, 普通访客不下载。
 *   播放条、提示、登录门仍是 AppShell 的那一份, 所以从主站进来音乐不中断。
 * ⭐ 后台只有中文: 从这里往下固定用 zh 的文案 (复用的组件也跟着变), 不看界面语言。
 */
import type { ReactNode } from "react";
import { NextIntlClientProvider } from "next-intl";
import zh from "../../../../messages/zh.json";
import { AdminSideNav } from "./AdminSideNav";
import { AdminTabBar } from "./AdminTabBar";
import { AdminTopBar } from "./AdminTopBar";

export function AdminRoom({ children }: { children: ReactNode }) {
  return (
    <NextIntlClientProvider locale="zh" messages={zh} timeZone="Asia/Tokyo">
      <div lang="zh-CN">
        <AdminSideNav />
        <AdminTopBar />
        {children}
        <AdminTabBar />
      </div>
    </NextIntlClientProvider>
  );
}
