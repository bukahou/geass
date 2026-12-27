/**
 * API 错误的统一表示与【面向用户的文案转换】。
 *
 * ## 为什么需要这一层
 *
 * 修复前各处都是 `setError(e instanceof Error ? e.message : t("networkError"))`。
 * 这行有两个问题:
 *
 * 1. **网络层错误会把英文技术文案显示给用户** —— axios 抛出的 Error 其 message
 *    是 "Network Error" / "Request failed with status code 502" 之类,
 *    `e instanceof Error` 成立, 于是这段英文直接进了中日双语界面的错误框。
 *
 * 2. **traceId 被丢弃** —— 后端在 5xx 时会返回 traceId (见 api/openapi/gateway.yaml
 *    的 Error schema)。它存在的意义就是让用户报障时能一句话定位到具体调用链;
 *    在这里丢掉, 后端那半边的设计就白做了。
 *
 * ## 分工
 *
 * 后端负责"不泄漏"(5xx 一律固定文案, 见 internal/gateway/error_response.go),
 * 前端负责"不越权解释" —— 只展示后端明确给出的 message, 其余一律回落到本地化文案。
 * 两边都不猜。
 */

import { isAxiosError, isCancel, type AxiosResponse } from "axios";
import type { PasswordProblem } from "@/api/v2/generated/model";

/** 后端统一错误响应体, 对应 OpenAPI 的 Error schema。 */
export interface ApiErrorBody {
  code: string;
  message: string;
  /** 仅 5xx 返回。用户报障时凭它定位调用链。 */
  traceId?: string;
  /** 更细的原因码, 只有登录、注册、找回、账号与安全这些接口有; 文案在 components/auth/failure */
  reason?: string;
  /** 新密码不合要求时, 逐条说明 */
  problems?: PasswordProblem[];
  /** 要先再认证一次才能做时 (reason = reauth_required): 怎么认证 */
  reauthMethod?: string;
}

/** 携带业务错误码与 traceId 的错误。业务层用它替代裸 Error。 */
export class ApiError extends Error {
  readonly code: string;
  readonly traceId?: string;
  /** HTTP 状态码 */
  readonly status?: number;
  /** 整个响应体: 个别错误码另带明细 (如「被别人改过」的是哪几项), 由认得它的调用方取 */
  readonly body: ApiErrorBody;
  /** 过几秒可以再试 (429 的 Retry-After); 没给就是 undefined */
  readonly retryAfterSeconds?: number;

  constructor(body: ApiErrorBody, status?: number, retryAfterSeconds?: number) {
    super(body.message);
    this.name = "ApiError";
    this.code = body.code;
    this.traceId = body.traceId;
    this.status = status;
    this.body = body;
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

/** 后端给了统一错误体的回答 → ApiError; 不是那个形状 (网关之外的错误页等) 返回 null, 由调用方抛原来的错误 */
export function apiErrorOf(response: Pick<AxiosResponse, "data" | "status" | "headers"> | undefined): ApiError | null {
  if (!response || !isApiErrorBody(response.data)) return null;
  const seconds = Number(response.headers?.["retry-after"]);
  return new ApiError(response.data, response.status, seconds > 0 ? seconds : undefined);
}

/** 后端说「没有这样东西」(404)。它是稳定的错误码, ⛔ 不比对报错文案。 */
export function isNotFound(error: unknown): boolean {
  return error instanceof ApiError && error.code === "not_found";
}

/** 后端说「太频繁, 过会儿再试」(429)。⛔ 收到它不要自动重试, 那只会一直被拦。 */
export function isTooManyRequests(error: unknown): boolean {
  return error instanceof ApiError && error.code === "too_many_requests";
}

/** 后端说「要先再认证一次」(登录太久了): 弹小窗问, 认证完把原来那件事再做一次, 见 components/auth/useReauth。 */
export function needsReauth(error: unknown): boolean {
  return error instanceof ApiError && error.body.reason === "reauth_required";
}

/** 过一会儿再发一次可能就好的失败: 没连上 (断网、超时) 或服务端出错 (5xx)。4xx 是这个请求本身不行, 再发也一样。 */
export function isTransient(error: unknown): boolean {
  if (error instanceof ApiError) return (error.status ?? 0) >= 500;
  if (!isAxiosError(error) || isCancel(error)) return false;
  return error.response ? error.response.status >= 500 : true;
}

/** 判断一个值是否是后端返回的错误体 —— 拦截器据此把错误响应包成 ApiError 抛出。 */
export function isApiErrorBody(value: unknown): value is ApiErrorBody {
  return (
    typeof value === "object" &&
    value !== null &&
    "message" in value &&
    typeof (value as ApiErrorBody).message === "string"
  );
}

/**
 * 把捕获到的任意异常转换成【可以直接显示给用户】的文案。
 *
 * @param error    catch 到的值 (可能是 ApiError / Error / 任意值)
 * @param fallback 本地化的兜底文案, 通常是 t("networkError")
 * @param traceLabel 本地化的"问题编号"标签; 省略则不展示 traceId
 *
 * ⚠️ 刻意【不】回落到 `error.message`:
 * 那正是把 "Request failed with status code 502" 送到用户眼前的路径。
 * 只有确实来自后端契约的 message 才展示 —— 后端已保证它面向用户且不含内部细节。
 */
export function toUserMessage(error: unknown, fallback: string, traceLabel?: string): string {
  if (error instanceof ApiError) {
    // traceId 只在 5xx 出现, 所以这段"难看的 32 位十六进制"平时不会露面,
    // 一旦露面就正是需要它的时候。
    if (error.traceId && traceLabel) {
      return `${error.message}（${traceLabel}: ${error.traceId}）`;
    }
    return error.message;
  }
  if (isApiErrorBody(error)) {
    return error.message;
  }
  return fallback;
}
