/** 账号的几样东西怎么写: 用户页的表与侧板共用 */
import type { AdminAccount, UserStatus } from "@/api/v2/generated/model";

export const STATUS_NAME: Record<UserStatus, string> = { active: "正常", banned: "已封禁", inactive: "已停用" };

export function loginMethodText({ hasPassword, hasThirdParty }: Pick<AdminAccount, "hasPassword" | "hasThirdParty">): string {
  const methods = [hasPassword && "密码", hasThirdParty && "第三方"].filter(Boolean);
  return methods.length > 0 ? methods.join("、") : "没有";
}

export const UNKNOWN_DEVICE = "认不出的设备";

/** 退出一台设备之后说什么: 它续不了期, 但手里的凭证还能用一会儿 */
export const deviceLeavingText = (device: string, minutes: number) => `${device || UNKNOWN_DEVICE} 最多 ${minutes} 分钟后退出`;

/** 封禁、全部退出多久生效 */
export const takesEffect = (atOnce: boolean, minutes: number) => (atOnce ? "立刻" : `最多 ${minutes} 分钟后`);
