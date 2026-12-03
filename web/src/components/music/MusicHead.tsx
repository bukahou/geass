"use client";

/**
 * 专辑页 / 歌手页的深色头部: 封面的氛围色铺底, 顶到屏幕上沿与左右两边 (顶栏透明地压在上面)。
 *   [封面 / 圆头像]  类别 · 特大标题 · 署名 · 资料 · 简介 · 按钮 (children; 样式类在 MusicHead.module.css)
 * ⚠️ 始终是深色的 (浅色外观下也一样), 底边渐隐到 --bbfade; 里面的字与按钮用固定的浅色, ⛔ 不跟外观变量。
 */
import type { ReactNode } from "react";
import { DeskCover, SIZES, imageAttrs } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import s from "./MusicHead.module.css";

export function MusicHead({ coverUrl, alt, round, children }: { coverUrl: string; alt: string; round?: boolean; children: ReactNode }) {
  return (
    <section className={cn(s.head, round && s.round)}>
      {coverUrl && <img {...imageAttrs(coverUrl, SIZES.thumb)} alt="" aria-hidden className={s.amb} />}
      <div className={s.inner}>
        <div className={s.cover}>
          <DeskCover url={coverUrl} aspect={1} alt={alt} sizes={HEAD_SIZES} />
        </div>
        <div className={s.text}>{children}</div>
      </div>
    </section>
  );
}

/** 头部封面的显示宽度 (见 MusicHead.module.css 的列宽) */
const HEAD_SIZES = "(max-width: 820px) 200px, 320px";

/** 头部里的小类别 (「专辑」「歌手 · 中国」) */
export function HeadKind({ children }: { children: ReactNode }) {
  return <span className={s.kind}>{children}</span>;
}

/** 头部里的一行资料, 各段之间是小圆点 */
export function HeadMeta({ parts }: { parts: ReactNode[] }) {
  if (!parts.length) return null;
  return (
    <div className={s.meta}>
      {parts.map((p, i) => (
        <span key={i}>
          {i > 0 && <i aria-hidden />}
          {p}
        </span>
      ))}
    </div>
  );
}
