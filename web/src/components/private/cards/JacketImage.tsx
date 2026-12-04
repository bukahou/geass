"use client";

/**
 * 封套只露正面 —— 竖版海报卡、人像图块、系列的一叠、作品页与主打位的海报都用它, 裁法只在这一处。
 *
 * ⭐ AV / 里番的封套是「背面 + 书脊 + 正面」连成的横图 (约 800×538 ≈ 1.49): 靠右裁, 正好露出右边的正面。
 *   其它横图 (4:3 / 16:9 的老封面) 主体在中间 ⇒ 居中偏上裁; 竖图照常铺满。
 * ⭐ 按图片的【原始宽高】判断 (与 desk/DeskCover 同一个做法: 挂载时查一次 + onLoad 再查), ⛔ 不按类型猜。
 */
import { useCallback, useState, type CSSProperties } from "react";
import { hueOf } from "@/components/desk";
import { SIZES, imageAttrs } from "@/components/desk/image";
import { cn } from "@/components/desk/cn";
import s from "./Cards.module.css";

/** 宽高比落在这个区间 = 封套 (靠右裁) */
const SLEEVE = { min: 1.4, max: 1.6 };
/** 宽高比大于它才算横图 */
const LANDSCAPE = 1.05;

export function JacketImage({ url, alt = "", sizes = SIZES.poster, eager }: { url: string; alt?: string; sizes?: string; eager?: boolean }) {
  const [center, setCenter] = useState(false);
  const check = useCallback((img: HTMLImageElement | null) => {
    if (!img?.naturalWidth || !img.naturalHeight) return;
    const r = img.naturalWidth / img.naturalHeight;
    setCenter(r > LANDSCAPE && (r < SLEEVE.min || r > SLEEVE.max));
  }, []);
  if (!url)
    return (
      <span className={s.jnone} style={{ "--h": hueOf(alt) } as CSSProperties} aria-hidden>
        {[...alt][0]}
      </span>
    );
  return (
    <img
      {...imageAttrs(url, sizes)}
      alt={alt}
      loading={eager ? undefined : "lazy"}
      decoding="async"
      className={cn(s.jimg, center && s.center)}
      ref={check}
      onLoad={(e) => check(e.currentTarget)}
    />
  );
}
