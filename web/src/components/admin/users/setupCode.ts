/** 设定码怎么写给人看 */
import type { AdminSetupCode } from "@/api/v2/generated/model";

const GROUP = 5;

/** 五个字一组, 好照着敲; 剩下不够五个的并进最后一组。与信里的分法相同 */
export const groupedCode = (code: string): string => code.replace(new RegExp(`(.{${GROUP}})(?=.{${GROUP}})`, "g"), "$1 ");

/** 还能用几个小时, 四舍五入 (刚发的差几秒, 不写成少一个小时) */
export const validHours = (expiresAt: string, now: number): number => Math.max(1, Math.round((Date.parse(expiresAt) - now) / 3_600_000));

/** 复制出去的三行 */
export const handoverText = ({ username, code }: Pick<AdminSetupCode, "username" | "code">, page: string): string => `登录名：${username}\n设定码：${groupedCode(code)}\n在哪设：${page}`;
