/**
 * 登录链路 (登录、注册、找回、设定密码、账号与安全、登出) —— 页面只从这里取, 不直接碰生成代码里的 auth 函数。
 *
 * ⭐ 为什么要这一层: 有几处特殊, 放任页面各写一遍一定会漏:
 *   ① 交密码、交验证码的请求要带凭据 (accountRequest), 否则「登录过的设备」存不下来。
 *   ② 凭据错误 (401) 不该触发 token 刷新 —— request.ts 对 /api/auth/* 的 401 直接以 ApiError 抛出;
 *      成功时仍要验"确实拿到了 token" (components/auth/startSession), 防止一个畸形的 200 被当成登录成功。
 *   ③ 第三方登录回调拿到 token 时还没写进 store, 取用户必须【显式带头】。
 */
import type { AxiosRequestConfig } from "axios";
import * as authApi from "@/api/v2/generated/auth/auth";
import * as meApi from "@/api/v2/generated/me/me";
import type { AuthUser, ChangePasswordInput, ConfirmEmailChangeInput, EmailChangeResult, ForgotPasswordInput, LoginInput, PasswordSetResult, ReauthInput, RegisterInput, ResetPasswordInput, SendRegisterCodeInput, SetupPasswordInput, StartEmailChangeInput } from "@/api/v2/generated/model";
import { apiConfig } from "@/api/core/config";
import { ApiError } from "@/api/core/error";
import { withCrossTabLock } from "@/api/core/renewal";
import { awaitPasswordChange, forgetPasswordChange } from "@/api/core/unansweredPasswordChange";
import type { Locale } from "@/i18n/config";

/** 信与通知用页面现在的语言, 不用浏览器的 */
const inLanguage = (locale: Locale): AxiosRequestConfig => ({ headers: { "Content-Type": "application/json", "Accept-Language": locale } });

/**
 * 交密码、交验证码的请求等多久。⛔ 不用全站缺省的 10 秒: 验证码与链接只能用一次, 我们先放弃、服务器却做完了的话,
 * 再交一次得到的是「用过了」。与网关自己的时限相同。
 */
export const ACCOUNT_TIMEOUT_MS = 30_000;

/**
 * 交密码、交验证码的请求共用的选项: 带凭据, 等得久一点, 信用页面现在的语言。
 *
 * ⭐ withCredentials: 接口在另一个域名, 不带它浏览器就不存、也不发「登录过的设备」那个 cookie。
 *   有了那个 cookie, 别人连着输错把账号锁住时, 这台设备照样登得进、找得回。
 * ⛔ 只加在这几个请求上, 不加到全局: 别的请求用不到它。
 */
export const accountRequest = (locale: Locale): AxiosRequestConfig => ({ ...inLanguage(locale), withCredentials: true, timeout: ACCOUNT_TIMEOUT_MS });

export const signInWithPassword = (input: LoginInput, locale: Locale) => authApi.login(input, accountRequest(locale));
export const sendRegistrationCode = (input: SendRegisterCodeInput, locale: Locale) => authApi.sendRegisterCode(input, inLanguage(locale));
export const completeRegistration = (input: RegisterInput, locale: Locale) => authApi.register(input, accountRequest(locale));
export const sendRecoveryMail = (input: ForgotPasswordInput, locale: Locale) => authApi.forgotPassword(input, accountRequest(locale));
export const completeRecovery = (input: ResetPasswordInput, locale: Locale) => authApi.resetPassword(input, accountRequest(locale));
export const acceptSetupCode = (input: SetupPasswordInput, locale: Locale) => authApi.setupPassword(input, accountRequest(locale));
export const loadAccountRules = () => authApi.getAccountRules();

export const loadMySignIn = () => meApi.getMySignIn();
export const reauthenticate = (input: ReauthInput, locale: Locale) => meApi.reauthenticate(input, accountRequest(locale));
export const sendPasswordChangeCode = (locale: Locale) => meApi.startMyPasswordChange(accountRequest(locale));
export const sendEmailChangeCode = (input: StartEmailChangeInput, locale: Locale) => meApi.startMyEmailChange(input, accountRequest(locale));

/**
 * 改密、换邮箱: 做成之后这个浏览器手里的令牌全部作废。
 * settle 把本机的登录换成新的 (换邮箱) 或退出 (改密); 到它做完为止, 别的标签页不续期 (见 withCrossTabLock), 之后跟着用新的、跟着退出。
 */
const endingLogin = <T, R>(send: (options: AxiosRequestConfig) => Promise<T>, locale: Locale, settle: (result: T) => R): Promise<R> =>
  withCrossTabLock(async () => settle(await send({ ...accountRequest(locale), holdsRenewalLock: true })));

/** 改没改成说得清: 4xx 是没改; 401 只说明登录失效, 5xx 与没有回答的都可能已经改好 */
const knownUnchanged = (error: unknown) => error instanceof ApiError && error.status !== undefined && error.status < 500 && error.status !== 401;

export const changePassword = <R>(input: ChangePasswordInput, locale: Locale, settle: (result: PasswordSetResult) => R) =>
  endingLogin(
    async (options) => {
      awaitPasswordChange();
      try {
        const result = await meApi.changeMyPassword(input, options);
        forgetPasswordChange();
        return result;
      } catch (error) {
        if (knownUnchanged(error)) forgetPasswordChange();
        throw error;
      }
    },
    locale,
    settle,
  );
export const confirmEmailChange = <R>(input: ConfirmEmailChangeInput, locale: Locale, settle: (result: EmailChangeResult) => R) => endingLogin((options) => meApi.confirmMyEmailChange(input, options), locale, settle);

/**
 * 用【显式传入的 token】取当前用户 (GET /api/v2/me/profile)。
 *
 * ⚠️ 为什么绕开 axios 拦截器: 拦截器从 localStorage 读 token, 而那是 zustand persist
 * 写进去的, 写入【不保证同步】。第三方登录回调正卡在这个时序上 —— 刚从 URL fragment
 * 拿到 token, 还没进 store。先写 store 再请求会踩两个坑:
 *   ① persist 尚未落盘 → 拦截器读不到 token → 401
 *   ② 为了带上 token 提前置 isAuthenticated=true, 而 user 还是空 → 依赖 user 的组件崩
 * ⇒ 这里显式带头, 拿到用户之后再【一次性】写 store。
 */
export async function fetchProfileWithToken(accessToken: string): Promise<AuthUser> {
  const res = await fetch(`${apiConfig.baseURL}/api/v2/me/profile`, {
    headers: { Authorization: `Bearer ${accessToken}` },
  });
  if (!res.ok) {
    // ⛔ 不抛带固定中文文案的 ApiError: toUserMessage 会原样显示它, 日语界面也看到中文。
    //   抛普通 Error ⇒ 调用方回落到本地化的兜底文案; HTTP 状态码只进日志不进界面。
    throw new Error(`获取用户信息失败: HTTP ${res.status}`);
  }
  return (await res.json()) as AuthUser;
}

/**
 * 用 Google 登录的起点。地址里不写上游的名字: 走哪个上游由服务端定, 这个地址不变。
 *
 * ⭐ 用 <a href> 导航而不是 fetch: 要跟着 302 去 Google 转一圈才回来 —— XHR 跟不了这条链, 而且中途要种 cookie。
 */
export function googleLoginURL(next: string): string {
  return `${apiConfig.baseURL}/api/auth/oidc/start?next=${encodeURIComponent(next)}`;
}

/**
 * 登出: 让服务端吊销这一个 refresh token。
 * ⚠️ 失败也不拦着本地登出 —— 用户按了"退出", 本机就必须退出;
 *   服务端那边最坏是这个 refresh 自然过期。
 */
export async function revokeSession(refreshToken: string | null): Promise<void> {
  if (!refreshToken) return;
  try {
    await authApi.logout({ refreshToken });
  } catch {
    /* 见上: 不因服务端失败而让用户退不出去 */
  }
}
