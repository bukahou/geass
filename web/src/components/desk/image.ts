/**
 * 远程图片的缩放地址 —— 封面、剧照、头图都经 Next 的图片缩放 (/_next/image) 取合适宽度的那一档。
 *
 * ⭐ 为什么: 封面原图单张 130–660 KB, 横版剧照是 4K (约 1 MB); 一屏十几张时原图会让首屏明显变慢。
 *   这里按「这张图在页面上实际显示多宽」(sizes) 生成 srcset, 浏览器按屏幕密度挑一档。
 * ⭐ 只生成属性, 不包组件: 调用方仍用原生 <img> —— 封面要读图片的原始宽高判断要不要铺满 (见 DeskCover),
 *   next/image 组件会把这层细节藏起来。
 * ⚠️ 缩放在网页容器里做 (sharp), 结果缓存在容器的 .next/cache/images; 远程来源只认 next.config 的 remotePatterns。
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
  /** 作品页头部的横版封面 (AV 等, 宽屏 280–460px, 窄屏整行) */
  heroWide: "(max-width: 820px) 100vw, 460px",
} as const;

export function imageAttrs(url: string, sizes: string): ImgAttrs {
  if (!url) return { src: url };
  const { props } = getImageProps({ src: url, alt: "", fill: true, sizes });
  return { src: props.src, srcSet: props.srcSet, sizes: props.sizes };
}
