/**
 * 登录后要回到的路径 —— 只放行本站绝对路径, 挡开放重定向。
 *
 * ⚠️ 登录页与第三方登录回调页【共用这一个】: next 来自 URL, 是用户可控的输入,
 *   两处各写一个判断, 迟早有一处漏掉 "//evil.com" 这种写法。
 */
export function safeNext(next: string | null): string {
  if (!next || !next.startsWith("/")) return "/";
  // "//evil.com" 以 / 开头却是【协议相对 URL】, 浏览器会当成绝对地址; "/\" 同理
  if (next.startsWith("//") || next.startsWith("/\\")) return "/";
  // ⛔ 不回到登录相关页面本身, 否则登录成功后又落在登录页
  if (["/login", "/register", "/forgot-password", "/auth/"].some((p) => next.startsWith(p))) return "/";
  return next;
}
