"use client";

/**
 * 封面 —— 所有卡片共用的那一块图。
 *
 * # ⭐ 为什么是「完整显示 + 模糊背衬」而不是裁切
 * 里番等封面天生混合横竖 (实测 84% 横版、16% 竖版, 且那 16% 是永久状态)。
 * ⛔ 裁切 (object-cover) 在混合集合上没有正确答案: 取哪个比例都要切掉另一批的内容。
 * ⇒ 正片完整显示, 背后垫一张放大模糊的同一张图补满画框。
 * ⭐ 但真实海报的比例常常只差一点点 (如 2:3 的框里放 0.7 的图): 那样上下各露一条糊边, 比裁掉几个像素更难看。
 *   ⇒ 图片加载后比较原始比例与画框比例, 差在 FILL_TOLERANCE 以内就铺满画框 (裁掉的只是边缘), 背衬隐藏;
 *   差得多 (横版图放进竖版框) 才保留「完整显示 + 背衬」。这是纯展示判断。
 * ⚠️ 两个 <img> 用同一组 srcset / sizes, 浏览器挑中的是同一档, 命中缓存, ⛔ 不会请求两次。
 * ⭐ 图片经 Next 的缩放取合适宽度 (见 image.ts); 仍用原生 <img> —— 要读原始宽高判断铺不铺满。
 *
 * # 没有封面 (url 为空串 = 这一类没有封面, 如部分单曲)
 * 按标题算一个色相画渐变 + 标题首字 —— 同一部作品在各处同色。⛔ 不要拿它当"加载中"的占位。
 */
import { useCallback, useState, type CSSProperties } from "react";
import { cn } from "./cn";
import { SIZES, imageAttrs } from "./image";
import s from "./Cover.module.css";

interface DeskCoverProps {
  /** 后端拼好的完整 URL。⭐ 空串 = 没有封面, ⛔ 不是数据缺失 */
  url: string;
  /** 宽 / 高 —— 由 coverAspect(mediaType) 给, ⛔ 不要在调用处自己写数字 */
  aspect: number;
  /** 作品名: 读屏用, 也决定无封面时的颜色与首字 */
  alt?: string;
  className?: string;
  /** 这张图在页面上显示多宽 (见 image.ts 的 SIZES); 缺省按片架里的竖版卡 */
  sizes?: string;
}

/** 原始比例与画框比例相差多少以内就铺满 (相对差): 12% 以内裁掉的只是边缘 */
const FILL_TOLERANCE = 0.12;

/** 标题 → 色相 (0–359), 确定性: 同一个标题永远同色 */
export function hueOf(text: string): number {
  let h = 7;
  for (const ch of text) h = (h * 31 + (ch.codePointAt(0) ?? 0)) % 360;
  return h;
}

export function DeskCover({ url, aspect, alt = "", className, sizes = SIZES.poster }: DeskCoverProps) {
  const [fill, setFill] = useState(false);
  const check = useCallback(
    (img: HTMLImageElement | null) => {
      if (!img || !img.naturalWidth || !img.naturalHeight) return;
      setFill(Math.abs(img.naturalWidth / img.naturalHeight / aspect - 1) <= FILL_TOLERANCE);
    },
    [aspect],
  );
  if (url === "") {
    const first = [...alt][0] ?? "";
    return (
      <div className={cn(s.cover, s.none, className)} style={{ aspectRatio: aspect, "--h": hueOf(alt) } as CSSProperties} role="img" aria-label={alt}>
        <b aria-hidden>{first}</b>
      </div>
    );
  }
  const attrs = imageAttrs(url, sizes);
  return (
    <div className={cn(s.cover, fill && s.fill, className)} style={{ aspectRatio: aspect }}>
      <img {...attrs} alt="" aria-hidden loading="lazy" decoding="async" className={s.backing} />
      {/* ref: 已在缓存里的图可能在挂上 onLoad 之前就加载完了, 挂载时也查一次 */}
      <img {...attrs} alt={alt} loading="lazy" decoding="async" className={s.img} ref={check} onLoad={(e) => check(e.currentTarget)} />
    </div>
  );
}
