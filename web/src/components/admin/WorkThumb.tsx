"use client";

/**
 * 列表里的小封面。三种没有图的情况各自看得出来: 私密作品隐藏着 (锁)、这一类本来没有封面 (音声)、缺封面 (虚线框)。
 * ⚠️ 隐藏时不渲染 <img>: 图片地址也不出现在页面里。
 */
import { ImageOff, Lock, Mic } from "lucide-react";
import type { MediaType } from "@/api/v2/generated/model";
import { SIZES, coverAspect, imageAttrs } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import s from "./WorkThumb.module.css";

/** 小封面放在 48×48 的格子里, 按这一类的比例取最大 */
const BOX = 48;

export function WorkThumb({ mediaType, coverUrl, hidden }: { mediaType: MediaType; coverUrl: string; hidden: boolean }) {
  const aspect = coverAspect(mediaType);
  const size = aspect >= 1 ? { width: BOX, height: Math.round(BOX / aspect) } : { width: Math.round(BOX * aspect), height: BOX };
  const body = hidden ? <Lock /> : coverUrl ? <img {...imageAttrs(coverUrl, SIZES.thumb)} alt="" loading="lazy" decoding="async" /> : mediaType === "voice" ? <Mic /> : <ImageOff />;
  const kind = hidden ? s.hidden : !coverUrl && (mediaType === "voice" ? s.plain : s.missing);
  return (
    <span className={s.slot} aria-hidden>
      <span className={cn(s.thumb, kind)} style={size}>
        {body}
      </span>
    </span>
  );
}
