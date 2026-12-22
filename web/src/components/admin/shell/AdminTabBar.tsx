"use client";

/** 窄屏 (≤820) 的底栏: 各页 + 更多 (外观、回主站、环境在那里) */
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Ellipsis } from "lucide-react";
import { ADMIN_NAV } from "./adminNav";
import s from "./AdminShell.module.css";

export function AdminTabBar() {
  const pathname = usePathname();
  return (
    <nav className={s.tabbar} aria-label="后台导航">
      {[...ADMIN_NAV, { href: "/admin/more", label: "更多", icon: Ellipsis }].map(({ href, label, icon: Icon }) => (
        <Link key={href} href={href} aria-current={pathname === href ? "page" : undefined}>
          <Icon aria-hidden />
          {label}
        </Link>
      ))}
    </nav>
  );
}
