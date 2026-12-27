/**
 * 「使用 Google 账号登录」—— 照 Google 的品牌规范 (https://developers.google.com/identity/branding-guidelines) 的浅色款:
 * 白底、1px 灰边、深灰字、四色的 G 标。深浅两种外观都是这个样子。
 * ⛔ 标不改色、不变形, 与字隔 10px。
 */
import { cn } from "@/components/desk/cn";
import { GoogleMark } from "./GoogleMark";
import s from "./GoogleButton.module.css";

export function GoogleButton({ href, children, className, onClick }: { href: string; children: string; className?: string; /** 离开之前要做的 */ onClick?: () => void }) {
  // ⭐ <a href> 导航而不是按钮 + fetch: 要跟着 302 链走一圈 (见 api/auth 的 googleLoginURL)
  return (
    <a href={href} className={cn(s.google, className)} onClick={onClick}>
      <GoogleMark />
      {children}
    </a>
  );
}
