/**
 * 登录后要回到的路径 —— 只放行本站路径, 挡开放重定向。
 *
 * ⚠️ 登录页与第三方登录回调页【共用这一个】: next 来自 URL, 是用户可控的输入,
 *   两处各写一个判断, 迟早有一处漏掉某种写法。
 *
 * ⭐ 先按浏览器同样的规则解析成 URL 再判断, ⛔ 不比字符串前缀:
 *   浏览器解析时会去掉制表符 / 换行、把 "\" 当 "/", 于是 "/\t/evil.com" 这类写法
 *   前缀看着是本站路径, 实际跳到 //evil.com。解析后 origin 不变才算本站。
 */

/** 只用于解析的占位源 (保留域名, 不会被访问)。 */
const PARSE_BASE = "https://geass.invalid";

export function safeNext(next: string | null): string {
  // 只接受以 "/" 开头的路径: 拒绝绝对地址、javascript: 与相对路径
  if (!next || !next.startsWith("/")) return "/";
  let url: URL;
  try {
    url = new URL(next, PARSE_BASE);
  } catch {
    return "/";
  }
  // 协议相对地址 ("//x"、"/\x"、"/\t/x" …) 解析后会换成别的源
  if (url.origin !== PARSE_BASE) return "/";
  // ⛔ 不回到登录相关页面本身, 否则登录成功后又落在登录页
  if (url.pathname === "/login" || url.pathname.startsWith("/login/") || url.pathname.startsWith("/auth/")) return "/";
  // 返回规范化后的路径, 不原样回吐输入
  return url.pathname + url.search + url.hash;
}
