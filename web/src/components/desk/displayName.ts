/**
 * 地区码 / 语言码 → 当前界面语言的叫法 (浏览器自带的 Intl.DisplayNames) —— 纯展示, 全站只此一份。
 * ⚠️ 代码不合法时它会抛 RangeError; 浏览器不认识时返回 undefined —— 两种都原样显示代码, ⛔ 不让一行坏数据弄坏整页。
 */
export function displayName(code: string, type: "region" | "language", locale: string): string {
  try {
    return new Intl.DisplayNames([locale], { type }).of(code) ?? code;
  } catch {
    return code;
  }
}
