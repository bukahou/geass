/**
 * 远程图片的出图地址 —— 封面、剧照、头图都从这里取, 全站只此一处。
 *
 * ⭐ 现在给的是媒体 CDN 的原图 (next.config 的 images.unoptimized): getImageProps 原样返回 src, 不生成 srcset。
 * ⭐ 调用方照旧传 sizes (这张图在页面上实际显示多宽): 以后接入缩放 (CDN 边缘缩放或预生成小图) 时,
 *   按它挑尺寸, 调用处不用改。
 * ⭐ 只生成属性, 不包组件: 调用方仍用原生 <img> —— 封面要读图片的原始宽高判断要不要铺满 (见 DeskCover),
 *   next/image 组件会把这层细节藏起来。
 * ⚠️ 空串 (这一类没有封面) 原样返回, 调用方自己画占位。
 */
import { getImageProps } from "next/image";

export interface ImgAttrs {
  src: string;
  srcSet?: string;
  sizes?: string;
}

/** 常用的显示宽度 —— 与各部件的布局对应, ⛔ 不要在调用处随手写一个 */
export const SIZES = {
  /** 片架 / 网格里的竖版卡 */
  poster: "(max-width: 820px) 40vw, (max-width: 1180px) 22vw, 240px",
  /** 横版卡 */
  landscape: "(max-width: 820px) 70vw, (max-width: 1180px) 40vw, 420px",
  /** 小缩略图 (历史行、榜单、搜索) */
  thumb: "160px",
  /** 整屏宽的头图 / 主打位 */
  full: "100vw",
  /** 半屏 (头部右侧放大的封面、题材图块) */
  half: "(max-width: 820px) 100vw, 50vw",
  /** 作品页 / 专辑页头部的竖版封面 (宽屏 190–270px, 窄屏 108px) */
  heroPoster: "(max-width: 820px) 108px, 270px",
  /** 私密作品页头部的横版封面 (3D / 短剧, 宽屏 300–480px, 窄屏整行) */
  heroWide: "(max-width: 820px) 100vw, 460px",
} as const;

export function imageAttrs(url: string, sizes: string): ImgAttrs {
  if (!url) return { src: url };
  const { props } = getImageProps({ src: url, alt: "", fill: true, sizes });
  return { src: props.src, srcSet: props.srcSet, sizes: props.sizes };
}
