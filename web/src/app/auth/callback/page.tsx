"use client";

/**
 * akasha 第三方登录的落地页。
 *
 * 网关完成换票后把浏览器送到这里, token 放在 URL fragment 里:
 *
 *     /auth/callback#access_token=...&refresh_token=...&expires_in=3600&next=/anime/1
 *
 * 为什么是 fragment 而不是 query: fragment【永远不会发给服务器】——
 * 不进 access log、不进 Referer、不进任何反向代理的记录。query 三样全占。
 *
 * 它的代价是会留在浏览器历史里。这个代价可以接受, 因为 geass 的 token 本来
 * 就存在 localStorage —— 能读 location.hash 的代码, 恰好也是能读 localStorage
 * 的同一批代码。这里没有引入新的攻击面, 只是沿用既有边界。
 *
 * 本页会在存好 token 之后【立刻清掉 hash】, 缩短它留在地址栏里的时间。
 */

import { useEffect, useRef, useState } from "react";
import { toUserMessage } from "@/api/core/error";
import { useRouter } from "next/navigation";

import { getUserInfoWithToken } from "@/api/auth";
import { useAuthStore } from "@/store/authStore";

/** 失败原因码 → 给人看的文案。 */
const ERROR_MESSAGE: Record<string, string> = {
  cancelled: "登录已取消",
  state: "登录会话已失效或超时，请重新登录",
  upstream: "第三方登录服务暂时不可用，请稍后重试",
  application: "登录处理失败，请稍后重试",
};

/**
 * 只认白名单里的原因码。
 *
 * 不直接回显 query 参数 —— 否则任何人都能构造
 * /auth/callback?oidc_error=<任意文案>，借可信域名伪造提示
 * （例如「账号异常，请致电 XXX 解锁」）。
 */
function messageFor(code: string | null): string {
  if (!code) return "登录未完成";
  return ERROR_MESSAGE[code] ?? "登录未完成";
}

/** next 只放行本站绝对路径，挡开放重定向。 */
function safeNext(next: string | null): string {
  if (!next || !next.startsWith("/")) return "/";
  // "//evil.com" 以 / 开头却是【协议相对 URL】，浏览器会当成绝对地址
  if (next.startsWith("//") || next.startsWith("/\\")) return "/";
  return next;
}

export default function OIDCCallbackPage() {
  const router = useRouter();
  const login = useAuthStore((s) => s.login);
  const [error, setError] = useState<string | null>(null);
  // React 18 StrictMode 在开发环境会把 effect 跑两次；
  // 第二次时 hash 已被清空，会误判成失败。用 ref 保证只处理一次。
  const handled = useRef(false);

  useEffect(() => {
    if (handled.current) return;
    handled.current = true;

    // 失败路径：网关把原因码放在 query 里
    const query = new URLSearchParams(window.location.search);
    const errCode = query.get("oidc_error");
    if (errCode) {
      setError(messageFor(errCode));
      return;
    }

    const frag = new URLSearchParams(window.location.hash.slice(1));
    const accessToken = frag.get("access_token");
    const refreshToken = frag.get("refresh_token");
    if (!accessToken || !refreshToken) {
      setError(messageFor(null));
      return;
    }

    // ⚠️ 【故意不读 expires_in】
    //
    // fragment 里的 expires_in 是 access token 的有效期 (1 小时), 而 store 的
    // login() 第 4 参表示的是【会话何时终结】—— 两者语义不同。
    // 曾经把它传进去, 结果 OIDC 用户 1 小时后刷新页面就被 checkTokenExpiry 登出,
    // 而此时 refresh token 还有 30 天有效, 连触发续期的机会都没有。
    //
    // 现在与密码登录一致: 不传, 走 store 的默认会话窗口。
    // access token 过期由 request.ts 的 401 单飞刷新透明续上。
    const next = safeNext(frag.get("next"));

    // 存好就立刻清掉 hash，缩短它留在地址栏与历史里的时间。
    // replaceState 不新增历史条目 —— 用 pushState 会让"后退"回到带 token 的 URL。
    window.history.replaceState(null, "", window.location.pathname);

    (async () => {
      try {
        // ⚠️ 拿到用户【之前】绝不碰 store。
        //
        // 曾经先塞一个空对象占位以便请求带上 token，结果 isAuthenticated 立刻
        // 变 true 而 user 还是空 —— TopBar 拿 user.name 去 charAt 直接崩。
        // 而且 zustand persist 的写入不保证同步，拦截器未必读得到那个 token。
        //
        // 现在显式把 token 传给请求，成功之后【一次性】写 store：
        // 任何一个中间状态都不会被组件看到。
        const user = await getUserInfoWithToken(accessToken);
        login(user, accessToken, refreshToken);
        router.replace(next);
      } catch (e) {
        setError(toUserMessage(e, "登录成功但获取用户信息失败，请刷新重试"));
      }
    })();
  }, [login, router]);

  if (error) {
    return (
      <div className="flex min-h-[60vh] flex-col items-center justify-center gap-4 px-6 text-center">
        <p className="text-lg text-white/90">{error}</p>
        <button
          onClick={() => router.replace("/")}
          className="rounded-lg bg-white/10 px-5 py-2 text-sm text-white/80 transition hover:bg-white/20"
        >
          返回首页
        </button>
      </div>
    );
  }

  return (
    <div className="flex min-h-[60vh] items-center justify-center px-6">
      <p className="text-white/70">正在完成登录…</p>
    </div>
  );
}
