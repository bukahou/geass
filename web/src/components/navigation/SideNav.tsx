"use client";

/**
 * 左侧透明导航栏 (腾讯视频式)。
 * 桌面 lg+ 固定左侧浮层: 无实底, 左缘竖向渐变保证浮在 Hero 大图上可读;
 * 移动端由 TopBar 的抽屉复用 <NavItemList /> 渲染同一份导航项。
 * 导航项清单在 config/siteNav.ts (与首页横滑架共用同一来源)。
 */
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useLocale } from "next-intl";
import { useHasPermission } from "@/store/authStore";
import { visibleNavEntries } from "@/config/siteNav";

/** 导航项列表 (SideNav 桌面 + TopBar 移动抽屉共用) */
export function NavItemList({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  const locale = useLocale();
  const zh = locale === "zh";
  const hasAdultAccess = useHasPermission("content:adult");

  return (
    <nav className="flex flex-col gap-1">
      {visibleNavEntries(hasAdultAccess).map((entry) => {
        const Icon = entry.icon;
        const isActive = pathname === entry.href;
        return (
          <Link
            key={entry.href}
            href={entry.href}
            onClick={onNavigate}
            className={`flex items-center gap-3 px-4 py-2.5 rounded-lg text-sm transition-all duration-200
              ${
                isActive
                  ? "bg-violet-600/30 text-white font-medium"
                  : "text-white/65 hover:text-white hover:bg-white/5"
              }`}
          >
            <Icon className={`w-[18px] h-[18px] ${isActive ? "text-violet-300" : ""}`} />
            {zh ? entry.labelZh : entry.labelJa}
          </Link>
        );
      })}
    </nav>
  );
}

/** 桌面左侧固定透明导航 (lg+ 显示) */
export function SideNav() {
  return (
    <aside
      className="hidden lg:flex fixed left-0 top-0 bottom-0 w-44 z-40 flex-col pt-20 px-2
                 bg-gradient-to-r from-black/75 via-black/35 to-transparent pointer-events-none"
    >
      <div className="pointer-events-auto">
        <NavItemList />
      </div>
    </aside>
  );
}
