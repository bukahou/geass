/**
 * 第三方登录没成功的原因码 (契约 startOidcLogin 的 oidc_error)。文案在 messages 的 auth.callback.errors 里, 一码一条。
 *
 * ⛔ 只认这张名单, 不直接回显 query 参数 —— 否则任何人都能构造 /auth/callback?oidc_error=<任意文案>,
 *   借可信域名伪造提示 (例如「账号异常，请致电 XXX 解锁」)。
 */
export const FAILURE_REASONS = ["cancelled", "state", "upstream", "banned", "not_admitted", "application"] as const;

export type FailureReason = (typeof FAILURE_REASONS)[number];

/** 名单之外的一律按 unknown (「登录未完成」)。 */
export function failureReasonOf(code: string): FailureReason | "unknown" {
  return (FAILURE_REASONS as readonly string[]).includes(code) ? (code as FailureReason) : "unknown";
}
