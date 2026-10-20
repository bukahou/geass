"use client";

/**
 * 登录用户的资料 (含权限) 与服务端对齐 —— 打开网站时一次, 之后切回这个标签页时再取 (至少隔 5 分钟)。
 *
 * ⭐ 为什么需要: 资料是登录那一刻存进浏览器的, 之后再没更新过。管理员给人开了私密权限,
 *   对方看不到「私密」入口; 撤了权限, 入口还在、点进去全是加载失败 —— 都要等重新登录 (最长 30 天)。
 * ⚠️ 这只是让【界面】跟上: 后端每个请求都实时查权限, 所以过期的界面从来不会越权。
 * ⚠️ 只合并到【同一个用户】身上 (id 相同): 请求在途时用户登出或换了账号, 迟到的响应不能把旧资料写回去。
 */
import { useEffect } from "react";
import { getMyProfile } from "@/api/v2/generated/me/me";
import type { AuthUser } from "@/api/v2/generated/model";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";

const MIN_INTERVAL_MS = 5 * 60 * 1000;

/** 把新取到的资料合并进当前登录用户 (换了人就丢弃)。「我的」页取到资料时也走这里。 */
export function applyProfile(profile: AuthUser) {
  const { user, updateUser } = useAuthStore.getState();
  if (user && user.id === profile.id) updateUser(profile);
}

export function useProfileSync() {
  const hydrated = useAuthHydrated();
  const authed = useAuthStore((s) => s.isAuthenticated);

  useEffect(() => {
    if (!hydrated || !authed) return;
    let last = 0;
    const sync = () => {
      if (Date.now() - last < MIN_INTERVAL_MS) return;
      last = Date.now();
      // 失败不管: 401 由请求层走续期 / 登出, 其余失败下次切回来再取
      getMyProfile().then(applyProfile, () => {});
    };
    sync();
    const onVisible = () => document.visibilityState === "visible" && sync();
    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, [hydrated, authed]);
}
