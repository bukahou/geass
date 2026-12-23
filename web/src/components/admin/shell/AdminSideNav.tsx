"use client";

/** 后台的左边栏 (≥821 宽): 站名 + 「后台」→「‹ 回主站」→ 各页 (作品、用户带总数, 画质带还没处理的) → 最下面环境标识 + 外观 + 账号。样式沿用主站左边栏。 */
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Fragment } from "react";
import { ChevronLeft } from "lucide-react";
import { SideBottom } from "@/components/shell/SideBar";
import side from "@/components/shell/SideBar.module.css";
import { formatCount } from "../format";
import { ADMIN_NAV_GROUPS } from "./adminNav";
import { useConsoleShell } from "./consoleShell";
import { EnvBox } from "./EnvBox";
import s from "./AdminShell.module.css";

export function AdminSideNav() {
  const pathname = usePathname();
  const shell = useConsoleShell();
  return (
    <aside className={side.side} aria-label="后台导航">
      <Link href="/admin" className={`${side.logo} ${s.logo}`} aria-label="Geass 后台">
        <span>geass</span>
        <i aria-hidden />
        <small>后台</small>
      </Link>
      <Link href="/" className={s.back} title="回主站">
        <ChevronLeft aria-hidden />
        <span>回主站</span>
      </Link>
      {ADMIN_NAV_GROUPS.map(({ label: group, items }) => (
        <Fragment key={group ?? "main"}>
          {group && (
            <div className={side.label} aria-hidden>
              {group}
            </div>
          )}
          <nav className={side.nav} aria-label={group ?? "后台导航"}>
            {items.map(({ href, label, icon: Icon, count }) => (
              <Link key={href} href={href} title={label} aria-current={pathname === href ? "page" : undefined}>
                <Icon aria-hidden />
                <span>{label}</span>
                {count && shell && <small>{formatCount(shell[count])}</small>}
              </Link>
            ))}
          </nav>
        </Fragment>
      ))}
      <SideBottom before={<EnvBox />} />
    </aside>
  );
}
