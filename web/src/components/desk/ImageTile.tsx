/**
 * 图块 —— 题材、工作室、导演: 一张压暗的图 + 名字 + 「类型 · N 部」, 整块是一个链接。
 *
 * ⭐ 图由后端给 (这个题材 / 这个人评分最高的那部); 没有图时是按名字取色的渐变 —— ⛔ 不在前端另挑一部来配。
 */
import Link from "next/link";
import type { CSSProperties, ReactNode } from "react";
import { hueOf } from "./DeskCover";
import { SIZES, imageAttrs } from "./image";
import { cn } from "./cn";
import s from "./ImageTile.module.css";

interface ImageTileProps {
  href: string;
  title: string;
  sub?: ReactNode;
  imageUrl?: string;
}

export function ImageTile({ href, title, sub, imageUrl }: ImageTileProps) {
  return (
    <Link href={href} className={s.tile} style={{ "--h": hueOf(title) } as CSSProperties}>
      {imageUrl && <img {...imageAttrs(imageUrl, SIZES.landscape)} alt="" loading="lazy" decoding="async" />}
      <span>
        <b>{title}</b>
        {sub && <small>{sub}</small>}
      </span>
    </Link>
  );
}

/** 图块的网格: 缺省一行五块, `four` 一行四块 (矮一点) */
export function ImageTileGrid({ four, children }: { four?: boolean; children: ReactNode }) {
  return <div className={cn(s.grid, four && s.four)}>{children}</div>;
}
