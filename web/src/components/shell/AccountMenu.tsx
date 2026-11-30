"use client";

/**
 * 顶栏右上角的头像菜单 —— 所有个人入口 (先是作品, 再是账号) + 退出。
 *
 * ⭐ 个人的东西不占主导航: 主导航留给内容。
 * ⚠️ 关闭时机: 点外面 / 按 Esc / 跳转之后 —— 少一个都会出现"菜单关不掉"或"跳走了菜单还开着"。
 */
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Fragment, useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { revokeSession } from "@/api/auth";
import { useAuthStore } from "@/store/authStore";
import { useMeLinks } from "@/components/me/useMeLinks";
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
  const router = useRouter();
  const pathname = usePathname();
  const user = useAuthStore((st) => st.user);
  const refreshToken = useAuthStore((st) => st.refreshToken);
  const logout = useAuthStore((st) => st.logout);
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);

  // 跳转之后收起
  useEffect(() => setOpen(false), [pathname]);

  useEffect(() => {
    if (!open) return;
    const onPointer = (e: PointerEvent) => {
      if (root.current && !root.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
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
  return (
    <div ref={root} className={s.acct}>
      <button type="button" className={s.avatar} onClick={() => setOpen((v) => !v)} aria-haspopup="menu" aria-expanded={open} aria-label={nav("me")}>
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
          {links.map((l, i) => (
            <Fragment key={l.key}>
              {i > 0 && links[i - 1].group !== l.group && <hr className={s.sep} />}
              <Link href={l.href} role="menuitem" className={s.item} aria-current={pathname === l.href ? "page" : undefined}>
                {t(`links.${l.key}`)}
              </Link>
            </Fragment>
          ))}
          <hr className={s.sep} />
          <button type="button" role="menuitem" className={`${s.item} ${s.out}`} onClick={onLogout}>
            {t("logout")}
          </button>
        </div>
      )}
    </div>
  );
}
