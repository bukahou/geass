/**
 * 登录、注册、找回、设定密码没成功时, 该说什么、说在哪一格下面。
 *
 * ⭐ 只看回答里的 reason 与 problems (稳定的码), 文字在 messages 的 auth.failures / auth.passwordProblems 里, 中日各一份。
 *   ⛔ 不比较、也不直接显示后端的 message: 它只有中文。
 * ⭐ 不认识的码 (后端以后会加) 与服务端故障一律给通用的一句。
 * ⭐ 「账号与安全」、后台建号用的是同一套码, 也从这里取。
 */
import { isAxiosError, isCancel } from "axios";
import { ApiError } from "@/api/core/error";
import type { PasswordProblem } from "@/api/v2/generated/model";

/** 表单里的一格; 值就是那一格输入框的 name */
export type FieldName = "identifier" | "username" | "email" | "code" | "currentPassword" | "password" | "name";

/** 出错的是哪一件事: 同一个码在不同的事上说法不同 */
export type AccountFlow = "signIn" | "register" | "recovery" | "setup" | "changePassword" | "changeEmail" | "reauth" | "createAccount";

/** 一句话: messages 里的键 (相对 auth) 与要填进去的数 */
export interface FailureLine {
  key: string;
  values?: Record<string, number>;
}

export interface AccountFailure {
  /** 说在哪一格下面; 没有 = 说在表单最上面 */
  field?: FieldName;
  lines: FailureLine[];
  /** 原因码, 页面要另外处理时用 (如链接用过了换一个画面); 没连上、不认识的回答没有 */
  reason?: string;
}

interface Rule {
  text: string;
  field?: FieldName;
}

const GENERIC: Rule = { text: "generic" };

/** 后端会给的全部原因码。⚠️ 契约加了新的, failure.test.ts 会失败, 直到这里也定下它怎么说 */
export const REASONS: Record<string, Rule> = {
  invalid_credentials: { text: "invalid_credentials" },
  throttled: { text: "throttled" },
  account_disabled: { text: "account_disabled" },
  admission_denied: { text: "registration_closed" },
  method_not_allowed: { text: "method_not_allowed" },
  username_taken: { text: "username_taken", field: "username" },
  invalid_username: { text: "invalid_username", field: "username" },
  email_taken: { text: "email_taken", field: "email" },
  invalid_email: { text: "invalid_email", field: "email" },
  invalid_code: { text: "invalid_code", field: "code" },
  password_rejected: { text: "generic", field: "password" }, // 逐条说, 见 PASSWORD_PROBLEMS
  invalid_request: { text: "invalid_request" },
  flow_expired: { text: "flow_expired" },
  delivery_unavailable: { text: "delivery_unavailable" },
  delivery_failed: { text: "delivery_unavailable" },
  // 要先再认证一次: 弹小窗问, 不当作没成 (见 useReauth)。其余几个不该在这几页出现, 或只说明服务端出了问题
  reauth_required: GENERIC,
  user_not_found: GENERIC,
  challenge_failed: GENERIC,
  action_required: GENERIC,
  second_factor_required: GENERIC,
  lookup_unavailable: GENERIC,
  misconfigured: GENERIC,
};

/** 个别事上另有说法 */
const BY_FLOW: Partial<Record<AccountFlow, Record<string, Rule>>> = {
  register: { method_not_allowed: { text: "registration_closed" } },
  // 设定码不对时分不出是登录名还是码不对, 所以不说在某一格下面
  setup: { invalid_code: { text: "invalid_setup_code" } },
  changePassword: { invalid_credentials: { text: "wrong_current_password", field: "currentPassword" } },
  reauth: { invalid_credentials: { text: "wrong_password", field: "password" } },
};

/** 新密码的问题 → 要用到的数 (没给就换成通用的一句, 免得说出「至少 位」) */
export const PASSWORD_PROBLEMS: Record<string, "min" | "max" | null> = {
  too_short: "min",
  too_long: "max",
  common: null,
  same_as_identifier: null,
  invalid_characters: null,
  same_as_current: null,
  breached: null,
};

const UNKNOWN_PROBLEM: FailureLine = { key: "passwordProblems.unknown" };

function problemLine({ problem, params }: PasswordProblem): FailureLine {
  const needs = Object.hasOwn(PASSWORD_PROBLEMS, problem) ? PASSWORD_PROBLEMS[problem] : undefined;
  const value = needs ? params?.[needs] : undefined;
  if (needs === undefined || (needs && value === undefined)) return UNKNOWN_PROBLEM;
  return { key: `passwordProblems.${problem}`, values: needs && value !== undefined ? { [needs]: value } : undefined };
}

/** 还要等多久: 不到一小时说分钟, 再长说小时, 都往上取整 */
export function waitLine(seconds: number | undefined): FailureLine {
  if (!seconds) return { key: "failures.throttled" };
  const minutes = Math.ceil(seconds / 60);
  return minutes < 60 ? { key: "failures.throttledMinutes", values: { minutes } } : { key: "failures.throttledHours", values: { hours: Math.ceil(minutes / 60) } };
}

export function explainFailure(error: unknown, flow: AccountFlow): AccountFailure {
  if (!(error instanceof ApiError)) {
    const offline = isAxiosError(error) && !isCancel(error) && !error.response;
    return { lines: [{ key: offline ? "failures.offline" : "failures.generic" }] };
  }
  const { reason, problems } = error.body;
  if (!reason) return { lines: [{ key: "failures.generic" }] };
  const rule = BY_FLOW[flow]?.[reason] ?? (Object.hasOwn(REASONS, reason) ? REASONS[reason] : GENERIC);
  if (reason === "throttled") return { reason, lines: [waitLine(error.retryAfterSeconds)] };
  if (reason === "password_rejected") return { reason, field: rule.field, lines: problems?.length ? problems.map(problemLine) : [UNKNOWN_PROBLEM] };
  return { reason, field: rule.field, lines: [{ key: `failures.${rule.text}` }] };
}

/** 没填的那一格 */
export const emptyField = (field: FieldName): AccountFailure => ({ field, lines: [{ key: "failures.empty" }] });
