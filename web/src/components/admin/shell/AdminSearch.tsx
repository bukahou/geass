"use client";

/**
 * 搜作品或人: 回车时, 与某个账号的名字或用户名完全相同就打开那个人, 否则去作品页 (范围是全部, 其他筛选不带过去);
 * 清空再回车回到没有筛选的作品页。
 * ⭐ 两处各放一个, 按屏宽只显示一个: 顶栏里的 (inTopBar, 按 "/" 聚焦) 给宽屏, 作品页里的给窄屏 (那时顶栏放不下)。
 */
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, type FormEvent } from "react";
import { Search } from "lucide-react";
import { findAdminAccount } from "@/api/v2/generated/admin/admin";
import { cn } from "@/components/desk/cn";
import { userHref, worksHref } from "../adminPath";
import { useConsoleShell } from "./consoleShell";
import s from "./AdminShell.module.css";

export function AdminSearch({ inTopBar = false }: { inTopBar?: boolean }) {
  const router = useRouter();
  const keyword = useSearchParams().get("q") ?? "";
  const maxLength = useConsoleShell()?.keywordMaxLength;
  const ref = useRef<HTMLInputElement>(null);

  // 地址里的搜索词变了 (后退、清除) 就跟着换; 不重建输入框, 免得回车以后焦点丢了
  useEffect(() => {
    if (ref.current) ref.current.value = keyword;
  }, [keyword]);

  // 正在输入、或有对话框开着 (焦点关在里面) 时不抢
  useEffect(() => {
    if (!inTopBar) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const el = e.target as HTMLElement | null;
      if (el && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName))) return;
      if (document.querySelector('[aria-modal="true"]')) return;
      e.preventDefault();
      ref.current?.focus();
      ref.current?.select();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [inTopBar]);

  const latest = useRef(0);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const q = ref.current?.value.trim();
    const mine = ++latest.current;
    if (!q) return router.push(worksHref({}));
    // 找人没找成 (网络不好) 时照旧搜作品
    const { userId } = await findAdminAccount({ name: q }).catch(() => ({ userId: undefined }));
    if (mine !== latest.current) return; // 等的时候又按了一次回车: 以后一次为准
    router.push(userId ? userHref(userId) : worksHref({ scope: "all", q }));
  };

  return (
    <form role="search" className={cn(s.search, inTopBar ? s.wideOnly : s.narrowOnly)} onSubmit={submit}>
      <Search aria-hidden />
      <input ref={ref} type="search" enterKeyHint="search" defaultValue={keyword} maxLength={maxLength} placeholder="搜作品、用户" aria-label="搜作品、用户" autoComplete="off" />
      {inTopBar && <kbd aria-hidden>/</kbd>}
    </form>
  );
}
