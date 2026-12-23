"use client";

/**
 * 作品的封面 (列表里的小图与侧板头部共用)。三种没有图的情况各自看得出来: 私密作品隐藏着 (锁)、这一类本来没有封面 (音声)、缺封面 (虚线框)。
 * ⚠️ 隐藏时不渲染 <img>: 图片地址也不出现在页面里。
 */
import { ImageOff, Lock, Mic } from "lucide-react";
import type { MediaType } from "@/api/v2/generated/model";
import { SIZES, coverAspect, imageAttrs } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import s from "./WorkThumb.module.css";

/** 列表里的格子 48×48 */
const LIST_BOX = { width: 48, height: 48 };

interface Props {
  mediaType: MediaType;
  coverUrl: string;
  hidden: boolean;
  /** 最多占多大, 按这一类的封面比例在里面取最大。缺省是列表里的格子 */
  box?: { width: number; height: number };
  className?: string;
}

export function WorkThumb({ mediaType, coverUrl, hidden, box = LIST_BOX, className }: Props) {
  const aspect = coverAspect(mediaType);
  const width = Math.min(box.width, box.height * aspect);
  const size = { width: Math.round(width), height: Math.round(width / aspect) };
  const body = hidden ? <Lock /> : coverUrl ? <img {...imageAttrs(coverUrl, SIZES.thumb)} alt="" loading="lazy" decoding="async" /> : mediaType === "voice" ? <Mic /> : <ImageOff />;
  const kind = hidden ? s.hidden : !coverUrl && (mediaType === "voice" ? s.plain : s.missing);
  return (
    <span className={cn(s.slot, className)} style={box === LIST_BOX ? { width: box.width } : undefined} aria-hidden>
      <span className={cn(s.thumb, kind)} style={size}>
        {body}
      </span>
    </span>
  );
}
