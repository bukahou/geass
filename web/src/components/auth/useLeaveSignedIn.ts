"use client";

/**
 * 登录、注册这两页只给没登录的人: 已经登录着的 (打开时就是, 或刚在另一个标签页登录好) 直接送去 next。
 *
 * ⚠️ 「就在这一页刚登录好」不算: 那时由页面自己走, 而且可能还有话要说 (密码在别处泄露过) —— 用 staying 说明。
 * ⭐ 读回登录态之前的首帧由样式管: 网页对每个人是同一份, 带着表单, 登录过的先藏起来 (GatePage 的 guestsOnly)。
 * ⭐ 存着的登录其实已经失效的也照送: 到那一页取数被拒就会退出, 之后这里认得出是没登录的, 不会来回跳。
 */
import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useAuthStore } from "@/store/authStore";

/**
 * @param staying 正在这一页登录 (注册), 或做完了还停在这里说话
 * @returns true = 就要离开了, 表单不用画
 */
export function useLeaveSignedIn(next: string, staying: boolean): boolean {
  const router = useRouter();
  const leaving = useAuthStore((st) => st.isAuthenticated) && !staying;
  useEffect(() => {
    if (leaving) router.replace(next);
  }, [leaving, next, router]);
  return leaving;
}
