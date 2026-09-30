"use client";

/**
 * 顶栏右上角的头像菜单 —— 个人入口 (历史 / 收藏 / 在追 / 片单 / 日记 / 设置 / 用户管理) + 退出。
 *
 * ⭐ 个人的东西不占顶层: 顶层留给内容领域 (视频 / 音乐 / 私密), "我的"收在这里。
 * ⚠️ 需要权限的入口 (用户管理) 没权限就【不显示】, 而不是显示了再 403。
 * ⚠️ 关闭时机: 点外面 / 按 Esc / 跳转之后 —— 少一个都会出现"菜单关不掉"或"跳走了菜单还开着"。
 */
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { revokeSession } from "@/api/auth";
import { useAuthStore } from "@/store/authStore";
import { cn } from "@/components/desk/cn";
import { ME_LINKS } from "./routes";
import { usePermissions } from "./usePermissions";

export function AccountMenu() {
  const t = useTranslations("me");
  const nav = useTranslations("nav");
  const router = useRouter();
  const pathname = usePathname();
  const user = useAuthStore((s) => s.user);
  const refreshToken = useAuthStore((s) => s.refreshToken);
  const logout = useAuthStore((s) => s.logout);
  const can = usePermissions();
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
    router.replace("/login");
  }

  const name = user?.name || user?.username || "";
  return (
    <div ref={root} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={nav("me")}
        className={cn(
          "flex size-8 items-center justify-center rounded-full bg-sunken text-caption font-semibold text-ink",
          "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent",
          (open || pathname.startsWith("/me")) && "ring-2 ring-accent",
        )}
      >
        {(name || "?").slice(0, 1).toUpperCase()}
      </button>
      {open && (
        <div
          role="menu"
          className="absolute right-0 top-10 z-30 w-56 overflow-hidden rounded-panel border-[0.5px] border-line bg-raised py-1 shadow-lg"
        >
          <div className="border-b-[0.5px] border-line px-3 py-2">
            <p className="truncate text-row-title font-semibold text-ink">{name}</p>
            <p className="truncate font-mono text-numeric text-faint">@{user?.username}</p>
          </div>
          {ME_LINKS.filter((l) => !l.requires || can(l.requires)).map((l) => (
            <Link
              key={l.key}
              href={l.href}
              role="menuitem"
              className="block px-3 py-2 text-caption text-ink hover:bg-sunken"
            >
              {t(`links.${l.key}`)}
            </Link>
          ))}
          <button
            type="button"
            role="menuitem"
            onClick={onLogout}
            className="block w-full border-t-[0.5px] border-line px-3 py-2 text-left text-caption text-warn hover:bg-sunken"
          >
            {t("logout")}
          </button>
        </div>
      )}
    </div>
  );
}
