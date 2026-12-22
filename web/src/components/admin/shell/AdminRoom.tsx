"use client";

/**
 * 后台的外壳 —— 左边栏、顶栏、窄屏底栏、作品详情侧板, 由 app/admin/layout 放进来, 主站的那几件此时由 AppShell 收起。
 *
 * ⭐ 放在路由布局里而不是 AppShell 里: 这些代码只随后台的页面下载, 普通访客不下载。
 *   播放条、提示、登录门仍是 AppShell 的那一份, 所以从主站进来音乐不中断。
 * ⭐ 后台只有中文: 从这里往下固定用 zh 的文案 (复用的组件也跟着变), 不看界面语言。
 * ⭐ 侧板挂在外壳上: 开着哪一部写在地址里 (?open=), 后台任何一页都能打开。
 * ⚠️ 顶栏、侧板与各页都读地址里的参数, 静态预渲染要包 Suspense。
 */
import { Suspense, type ReactNode } from "react";
import { NextIntlClientProvider } from "next-intl";
import { getAdminShell } from "@/api/v2/generated/admin/admin";
import zh from "../../../../messages/zh.json";
import { useQualityMarks } from "../quality/qualityMarks";
import { WorkSheet } from "../sheet/WorkSheet";
import { useReport } from "../useReport";
import { AdminSideNav } from "./AdminSideNav";
import { AdminTabBar } from "./AdminTabBar";
import { AdminTopBar } from "./AdminTopBar";
import { ConsoleShellContext } from "./consoleShell";

export function AdminRoom({ children }: { children: ReactNode }) {
  // 标过画质之后重取: 左边栏的待处理数要跟着变
  const { data } = useReport(() => getAdminShell(), useQualityMarks((st) => st.version));
  return (
    <NextIntlClientProvider locale="zh" messages={zh} timeZone="Asia/Tokyo">
      <ConsoleShellContext value={data}>
        <div lang="zh-CN">
          <AdminSideNav />
          <Suspense>
            <AdminTopBar />
            {children}
            <WorkSheet />
          </Suspense>
          <AdminTabBar />
        </div>
      </ConsoleShellContext>
    </NextIntlClientProvider>
  );
}
