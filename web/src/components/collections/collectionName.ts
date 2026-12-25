/** 片单名的规则: 去掉首尾空格后 1–64 个字 —— 新建 (片单页、作品页的面板) 与改名都从这里取。 */

/** 与契约里片单名的 maxLength 一致 (collectionName.test.ts 逐处核对) */
export const COLLECTION_NAME_MAX = 64;

/** 去掉首尾空白。⚠️ 比 trim() 多认一个 U+0085: 后端把它也算空白, 不去掉的话这里当成有字、后端当成空的 */
export const trimName = (raw: string): string => raw.replace(/^[\s\u0085]+|[\s\u0085]+$/g, "");

/** 几个字: 按 Unicode 码位数, 与后端一致 (一个普通表情算 1 个, 肤色、家庭这类组合表情算好几个)。⛔ 不用 .length, 它把表情算成 2 */
export const nameLength = (name: string): number => [...name].length;

export type NameProblem = "empty" | "tooLong";

export function nameProblem(raw: string): NameProblem | null {
  const n = nameLength(trimName(raw));
  return n === 0 ? "empty" : n > COLLECTION_NAME_MAX ? "tooLong" : null;
}
