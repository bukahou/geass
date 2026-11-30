"use client";

/**
 * 「我的」外框: 头像 + 名字 + 一排页签 (历史 / 追番 / 收藏 / 片单 / 日记 / 设备 / 个人信息 / 人员管理)。
 *
 * ⭐ 先是作品, 再是账号 —— 「我的」也以内容为主。页签与头像菜单同一份清单 (routes.ts 的 ME_LINKS)。
 * ⭐ 当前页签按路径判断: 片单详情 (/me/collections/{id}) 也算在「片单」下。
 */
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";
import { Seg } from "@/components/desk";
import { Wrap } from "@/components/shell/PageHeader";
import { useAuthStore } from "@/store/authStore";
import { useMeLinks } from "./useMeLinks";
import s from "./Me.module.css";

export function MeLayout({ children }: { children: ReactNode }) {
  const t = useTranslations("me");
  const pathname = usePathname();
  const user = useAuthStore((st) => st.user);
  const links = useMeLinks();
  const name = user?.name || user?.username || "";
  const current = links.find((l) => pathname === l.href || pathname.startsWith(`${l.href}/`))?.key ?? null;
  return (
    <Wrap>
      <div className={s.who}>
        <span className={s.av} aria-hidden>
          {user?.avatarUrl ? <img src={user.avatarUrl} alt="" /> : [...(name || "?")][0]?.toUpperCase()}
        </span>
        <div>
          <h1>{name}</h1>
          <p>@{user?.username}</p>
        </div>
      </div>
      <div className={s.tabs}>
        <Seg label={t("mine")} value={current} items={links.map((l) => ({ key: l.key, label: t(`links.${l.key}`), href: l.href }))} />
      </div>
      {children}
    </Wrap>
  );
}
