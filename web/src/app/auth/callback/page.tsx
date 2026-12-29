"use client";

/**
 * 第三方登录的落地页 (成功与失败都到这里)。
 *
 * 登录完成后浏览器被送到这里, token 放在 URL fragment 里:
 *
 *     /auth/callback#access_token=...&refresh_token=...&expires_in=3600&next=/
 *
 * 为什么是 fragment 而不是 query: fragment【永远不会发给服务器】——
 * 不进 access log、不进 Referer、不进任何反向代理的记录。
 * 代价是会留在浏览器历史里; 本页存好 token 后【立刻清掉 hash】缩短它停留的时间。
 * (geass 的 token 本来就在 localStorage, 能读 location.hash 的代码恰好也能读它,
 *  没有引入新的攻击面。)
 */
import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { GateWall, Logo, gateStyles as g } from "@/components/auth/GateWall";
import { cn } from "@/components/desk/cn";
import { nextAfterTrip, takeReauthTrip, type ReauthTrip } from "@/components/auth/reauthTrip";
import { fetchProfileWithToken, revokeSession } from "@/api/auth";
import { toUserMessage } from "@/api/core/error";
import { useAuthStore } from "@/store/authStore";
import { safeNext } from "@/components/shell/safeNext";
import { failureReasonOf, type FailureReason } from "./failureReason";

export default function OIDCCallbackPage() {
  const t = useTranslations("auth.callback");
  const router = useRouter();
  const login = useAuthStore((s) => s.login);
  // ⚠️ 存原因码, 渲染时再取文案: 界面语言在首次渲染之后才切过来, 这时就取好的文案会停在默认语言上
  const [trip, setTrip] = useState<ReauthTrip | null>(null);
  const [failure, setFailure] = useState<{ reason: FailureReason | "unknown" | "profile" } | { message: string } | null>(null);
  // ⚠️ React StrictMode 在开发环境把 effect 跑两次; 第二次时 hash 已被清空会误判失败
  const handled = useRef(false);

  useEffect(() => {
    if (handled.current) return;
    handled.current = true;
    // 是不是从站里去「再认证一次」的; 没成的话, 按钮回到原来的地方而不是登录页 (原来的登录还在)
    const trip = takeReauthTrip();
    setTrip(trip);

    const errCode = new URLSearchParams(window.location.search).get("oidc_error");
    if (errCode) {
      // ⚠️ 停在这一页, 不自动跳走: 发起方可能是 App 的登录窗口, 它要靠用户自己关掉
      setFailure({ reason: failureReasonOf(errCode) });
      return;
    }

    const frag = new URLSearchParams(window.location.hash.slice(1));
    const accessToken = frag.get("access_token");
    const refreshToken = frag.get("refresh_token");
    if (!accessToken || !refreshToken) {
      setFailure({ reason: "unknown" });
      return;
    }
    const next = safeNext(frag.get("next"));
    // replaceState 不新增历史条目 —— pushState 会让"后退"回到带 token 的 URL
    window.history.replaceState(null, "", window.location.pathname);

    (async () => {
      try {
        // ⚠️ 拿到用户【之前】绝不碰 store —— 否则 isAuthenticated=true 而 user 为空,
        // 依赖 user 的组件立刻渲染并崩掉。成功之后【一次性】写入。
        const user = await fetchProfileWithToken(accessToken);
        const before = useAuthStore.getState();
        login(user, accessToken, refreshToken);
        // 同一个人在这个浏览器里原来那条登录用不到了, 退掉它, 免得「登录设备」里越积越多。先存好新的再退, 退不掉也没关系
        if (before.user?.id === user.id && before.refreshToken !== refreshToken) void revokeSession(before.refreshToken);
        router.replace(nextAfterTrip(trip, user.id, next));
      } catch (e) {
        const message = toUserMessage(e, "");
        setFailure(message ? { message } : { reason: "profile" });
      }
    })();
  }, [login, router]);

  // ⭐ 与登录页同一个整屏版式; 回调页在外壳之外 (AppShell 的 BARE_PATHS), 所以不抵消主区留白
  return (
    <GateWall standalone>
      <Logo />
      {failure ? (
        <>
          <h1>{t("failedTitle")}</h1>
          <p>{"reason" in failure ? t(`errors.${failure.reason}`) : failure.message}</p>
          <div className={g.acts}>
            <button type="button" className={cn(g.btn, g.pri)} onClick={() => router.replace(trip ? safeNext(trip.next) : "/login")}>
              {t(trip ? "backToPage" : "backToLogin")}
            </button>
          </div>
        </>
      ) : (
        <>
          <h1 aria-live="polite">{t("working")}</h1>
          <p>{t("workingHint")}</p>
        </>
      )}
    </GateWall>
  );
}
