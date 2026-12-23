/** 账号的头像; 没有图时用名字的第一个字 */
import { cn } from "@/components/desk/cn";
import s from "./Avatar.module.css";

export function Avatar({ name, url, large = false }: { name: string; url?: string; large?: boolean }) {
  return (
    <i className={cn(s.avatar, large && s.large)} aria-hidden>
      {url ? <img src={url} alt="" /> : [...name][0]?.toUpperCase()}
    </i>
  );
}
