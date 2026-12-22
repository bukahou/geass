"use client";

/**
 * 顶栏右上角的头像菜单。
 *
 *   宽屏 (有左边栏):  个人信息 · 登录设备 · 人员管理 · 管理后台 (后两项有权限才有) · 退出登录
 *   ≤820 (没有左边栏): 最上面再多「我的」作品一组 (观看历史 / 在追 / 收藏 / 片单 / 日记) 与私密
 *
 * ⭐ 条目取自 routes.ts 的 ME_LINKS (与「我的」页签同一份); 作品一组在宽屏由样式藏起 —— 左边栏已经有了。
 * ⚠️ 关闭时机: 点外面 / 按 Esc / 跳转之后 —— 少一个都会出现"菜单关不掉"或"跳走了菜单还开着"。
 */
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { revokeSession } from "@/api/auth";
import { useAuthStore } from "@/store/authStore";
import { useMeLinks } from "@/components/me/useMeLinks";
import { PERM_ADULT, PERM_USER_MANAGE } from "./routes";
import { usePermissions } from "./usePermissions";
import s from "./AccountMenu.module.css";

/** 头像: 有图用图, 没有用名字首字 */
export function Avatar({ className, size }: { className?: string; size?: number }) {
  const user = useAuthStore((st) => st.user);
  const name = user?.name || user?.username || "?";
  return (
    <span className={className ?? s.avatar} style={size ? { width: size, height: size, fontSize: size * 0.4 } : undefined} aria-hidden>
      {user?.avatarUrl ? <img src={user.avatarUrl} alt="" /> : [...name][0]?.toUpperCase()}
    </span>
  );
}

export function AccountMenu() {
  const t = useTranslations("me");
  const nav = useTranslations("nav");
  const links = useMeLinks();
  const can = usePermissions();
  const router = useRouter();
  const pathname = usePathname();
  const user = useAuthStore((st) => st.user);
  const refreshToken = useAuthStore((st) => st.refreshToken);
  const logout = useAuthStore((st) => st.logout);
  // 记下在哪个地址打开的: 跳转之后地址变了, 菜单自然就收起
  const [openedAt, setOpenedAt] = useState<string | null>(null);
  const open = openedAt === pathname;
  const setOpen = (v: boolean) => setOpenedAt(v ? pathname : null);
  const root = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onPointer = (e: PointerEvent) => {
      if (root.current && !root.current.contains(e.target as Node)) setOpenedAt(null);
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpenedAt(null);
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  async function onLogout() {
    await revokeSession(refreshToken);
    logout();
    router.replace("/");
  }

  const name = user?.name || user?.username || "";
  const item = (href: string, label: string, className?: string) => (
    <Link key={href} href={href} role="menuitem" className={className ? `${s.item} ${className}` : s.item} aria-current={pathname === href ? "page" : undefined}>
      {label}
    </Link>
  );
  return (
    <div ref={root} className={s.acct}>
      <button type="button" className={s.avatar} onClick={() => setOpen(!open)} aria-haspopup="menu" aria-expanded={open} aria-label={nav("me")}>
        {user?.avatarUrl ? <img src={user.avatarUrl} alt="" /> : [...(name || "?")][0]?.toUpperCase()}
      </button>
      {open && (
        <div role="menu" className={s.menu}>
          <div className={s.hd}>
            <Avatar />
            <div>
              <b>{name}</b>
              <span>@{user?.username}</span>
            </div>
          </div>
          <div className={s.works}>
            {links.filter((l) => l.group === "works").map((l) => item(l.href, t(`links.${l.key}`)))}
            {can(PERM_ADULT) && item("/private", nav("private"), s.priv)}
            <hr className={s.sep} />
          </div>
          {links.filter((l) => l.group === "account").map((l) => item(l.href, t(`links.${l.key}`)))}
          {can(PERM_USER_MANAGE) && item("/admin", nav("admin"), s.admin)}
          <hr className={s.sep} />
          <button type="button" role="menuitem" className={`${s.item} ${s.out}`} onClick={onLogout}>
            {t("logout")}
          </button>
        </div>
      )}
    </div>
  );
}
