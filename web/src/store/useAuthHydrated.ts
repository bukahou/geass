"use client";

/**
 * 登录态是否已经从 localStorage 读回来。
 *
 * ⚠️ 为什么需要它: 服务端渲染与客户端首帧时 store 还是空的 (isAuthenticated=false)。
 * 若据此立刻判"未登录"去跳登录页, 已登录的用户每次打开都会被踢去登录页再弹回来。
 * ⇒ 读回完成之前, 什么都不判。
 */
import { useEffect, useState } from "react";
import { useAuthStore } from "./authStore";

export function useAuthHydrated(): boolean {
  const [hydrated, setHydrated] = useState(false);
  useEffect(() => {
    // ⚠️ 先订阅再查: 反过来的话, 查完到订阅之间完成的那次读回会被漏掉, 永远停在 false
    const unsubscribe = useAuthStore.persist.onFinishHydration(() => setHydrated(true));
    if (useAuthStore.persist.hasHydrated()) setHydrated(true);
    return unsubscribe;
  }, []);
  return hydrated;
}
