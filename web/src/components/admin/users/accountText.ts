/** 账号的几样东西怎么写: 用户页的表与侧板共用 */
import type { AdminAccount, UserStatus } from "@/api/v2/generated/model";

export const STATUS_NAME: Record<UserStatus, string> = { active: "正常", banned: "已封禁", inactive: "已停用" };

type SignInWay = Pick<AdminAccount, "passwordSet" | "providerName">;

/** 用什么登录: 上游的名字由后端给 */
export const loginMethodText = ({ passwordSet, providerName }: SignInWay): string => providerName ?? (passwordSet ? "密码" : NO_PASSWORD_YET);

/** 侧板头部的那一截 */
export const signInLine = (account: SignInWay): string => (account.providerName || account.passwordSet ? `${latin(loginMethodText(account))}登录` : NO_PASSWORD_YET);

const NO_PASSWORD_YET = "还没设密码";

/** 西文后面接中文时空一格 */
const latin = (word: string) => (/[A-Za-z0-9]$/.test(word) ? `${word} ` : word);

export const UNKNOWN_DEVICE = "认不出的设备";

/** 退出一台设备之后说什么: 它续不了期, 但手里的凭证还能用一会儿 */
export const deviceLeavingText = (device: string, minutes: number) => `${device || UNKNOWN_DEVICE} 最多 ${minutes} 分钟后退出`;

/** 封禁、全部退出多久生效 */
export const takesEffect = (atOnce: boolean, minutes: number) => (atOnce ? "立刻" : `最多 ${minutes} 分钟后`);
