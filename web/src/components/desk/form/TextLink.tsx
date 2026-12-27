/** 带下划线的文字链接: 给 href 就是链接, 给 onClick 就是按钮 (样子一样)。external = 离开本站的导航, 不经过站内路由 */
import Link from "next/link";
import type { ReactNode } from "react";
import s from "./Form.module.css";

type TextLinkProps = { children: ReactNode } & ({ href: string; external?: boolean; onClick?: never } | { onClick: () => void; href?: never; external?: never });

export function TextLink({ href, external, onClick, children }: TextLinkProps) {
  if (href === undefined)
    return (
      <button type="button" className={s.link} onClick={onClick}>
        {children}
      </button>
    );
  if (external)
    return (
      <a href={href} className={s.link}>
        {children}
      </a>
    );
  return (
    <Link href={href} className={s.link}>
      {children}
    </Link>
  );
}
