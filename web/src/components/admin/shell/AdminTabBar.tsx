"use client";

/** 窄屏 (≤820) 的底栏: 常用的几页 + 更多 (放不下的页、外观、回主站、环境在那里) */
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Ellipsis } from "lucide-react";
import { ADMIN_NAV, MORE_NAV } from "./adminNav";
import s from "./AdminShell.module.css";

export function AdminTabBar() {
  const pathname = usePathname();
  // 开着「更多」里的一页时, 底栏亮的是「更多」
  const current = MORE_NAV.some((it) => it.href === pathname) ? "/admin/more" : pathname;
  return (
    <nav className={s.tabbar} aria-label="后台导航">
      {[...ADMIN_NAV.filter((it) => it.onPhone === "bar"), { href: "/admin/more", label: "更多", icon: Ellipsis }].map(({ href, label, icon: Icon }) => (
        <Link key={href} href={href} aria-current={current === href ? "page" : undefined}>
          <Icon aria-hidden />
          {label}
        </Link>
      ))}
    </nav>
  );
}
