/**
 * 封面 —— 所有卡片共用的那一块图。
 *
 * # ⭐ 为什么是「完整显示 + 模糊背衬」而不是裁切
 * 里番等封面天生混合横竖 (实测 84% 横版、16% 竖版, 且那 16% 是永久状态)。
 * ⛔ 裁切 (object-cover) 在混合集合上没有正确答案: 取哪个比例都要切掉另一批的内容。
 * ⇒ 正片完整显示, 背后垫一张放大模糊的同一张图补满画框。比例一致时背衬【完全不可见】。
 * ⚠️ 两个 <img> 指向同一个 URL, 浏览器命中缓存, ⛔ 不会请求两次。
 * ⚠️ 用原生 <img> 而不是 next/image: 本站 images.unoptimized=true, next/image 在这里不做任何优化。
 *
 * # 没有封面 (url 为空串 = 这一类没有封面, 如部分单曲)
 * 按标题算一个色相画渐变 + 标题首字 —— 同一部作品在各处同色。⛔ 不要拿它当"加载中"的占位。
 */
import type { CSSProperties } from "react";
import { cn } from "./cn";
import s from "./Cover.module.css";

interface DeskCoverProps {
  /** 后端拼好的完整 URL。⭐ 空串 = 没有封面, ⛔ 不是数据缺失 */
  url: string;
  /** 宽 / 高 —— 由 coverAspect(mediaType) 给, ⛔ 不要在调用处自己写数字 */
  aspect: number;
  /** 作品名: 读屏用, 也决定无封面时的颜色与首字 */
  alt?: string;
  className?: string;
}

/** 标题 → 色相 (0–359), 确定性: 同一个标题永远同色 */
export function hueOf(text: string): number {
  let h = 7;
  for (const ch of text) h = (h * 31 + (ch.codePointAt(0) ?? 0)) % 360;
  return h;
}

export function DeskCover({ url, aspect, alt = "", className }: DeskCoverProps) {
  if (url === "") {
    const first = [...alt][0] ?? "";
    return (
      <div className={cn(s.cover, s.none, className)} style={{ aspectRatio: aspect, "--h": hueOf(alt) } as CSSProperties} role="img" aria-label={alt}>
        <b aria-hidden>{first}</b>
      </div>
    );
  }
  return (
    <div className={cn(s.cover, className)} style={{ aspectRatio: aspect }}>
      <img src={url} alt="" aria-hidden loading="lazy" decoding="async" className={s.backing} />
      <img src={url} alt={alt} loading="lazy" decoding="async" className={s.img} />
    </div>
  );
}
