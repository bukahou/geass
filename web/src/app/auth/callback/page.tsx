"use client";

/**
 * akasha 第三方登录的落地页。
 *
 * 网关完成换票后把浏览器送到这里, token 放在 URL fragment 里:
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
import { fetchProfileWithToken } from "@/api/auth";
import { toUserMessage } from "@/api/core/error";
import { useAuthStore } from "@/store/authStore";
import { safeNext } from "@/components/shell/safeNext";

/**
 * 只认白名单里的失败原因码。
 * ⛔ 不直接回显 query 参数 —— 否则任何人都能构造 /auth/callback?oidc_error=<任意文案>,
 *   借可信域名伪造提示 (例如「账号异常，请致电 XXX 解锁」)。
 */
const KNOWN_ERRORS = ["cancelled", "state", "upstream", "application"] as const;

export default function OIDCCallbackPage() {
  const t = useTranslations("auth.callback");
  const router = useRouter();
  const login = useAuthStore((s) => s.login);
  const [error, setError] = useState<string | null>(null);
  // ⚠️ React StrictMode 在开发环境把 effect 跑两次; 第二次时 hash 已被清空会误判失败
  const handled = useRef(false);

  useEffect(() => {
    if (handled.current) return;
    handled.current = true;

    const errCode = new URLSearchParams(window.location.search).get("oidc_error");
    if (errCode) {
      setError(
        (KNOWN_ERRORS as readonly string[]).includes(errCode) ? t(`errors.${errCode}`) : t("errors.unknown"),
      );
      return;
    }

    const frag = new URLSearchParams(window.location.hash.slice(1));
    const accessToken = frag.get("access_token");
    const refreshToken = frag.get("refresh_token");
    if (!accessToken || !refreshToken) {
      setError(t("errors.unknown"));
      return;
    }
    // ⚠️ 【故意不读 expires_in】: 那是 access token 的有效期 (1 小时), 而 store 的 login()
    // 第 4 参表示【会话何时终结】。曾经传进去, 结果 OIDC 用户 1 小时后刷新页面就被登出,
    // 而 refresh token 还有 30 天有效。access 过期由 request.ts 的 401 刷新透明续上。
    const next = safeNext(frag.get("next"));
    // replaceState 不新增历史条目 —— pushState 会让"后退"回到带 token 的 URL
    window.history.replaceState(null, "", window.location.pathname);

    (async () => {
      try {
        // ⚠️ 拿到用户【之前】绝不碰 store —— 否则 isAuthenticated=true 而 user 为空,
        // 依赖 user 的组件立刻渲染并崩掉。成功之后【一次性】写入。
        const user = await fetchProfileWithToken(accessToken);
        login(user, accessToken, refreshToken);
        router.replace(next);
      } catch (e) {
        setError(toUserMessage(e, t("errors.profile")));
      }
    })();
  }, [login, router, t]);

  // ⭐ 与登录页同一个整屏版式; 回调页在外壳之外 (AppShell 的 BARE_PATHS), 所以不抵消主区留白
  return (
    <GateWall standalone>
      <Logo />
      {error ? (
        <>
          <h1>{t("failedTitle")}</h1>
          <p>{error}</p>
          <div className={g.acts}>
            <button type="button" className={cn(g.btn, g.pri)} onClick={() => router.replace("/login")}>
              {t("backToLogin")}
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
