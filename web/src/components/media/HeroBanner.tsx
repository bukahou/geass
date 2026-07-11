"use client";

/**
 * Hero 轮播 Banner (iOS MediaGridView.heroBanner 移植)。
 * 随机起始 + 5s 自动轮播 + 指示点 + 底部渐变融入页面背景。
 * 素材与 iOS 同一套 (public/banners/, 从 geass-mobile Assets 导出)。
 */
import Image from "next/image";
import { useEffect, useState } from "react";
import { FullBleed } from "@/components/layout/FullBleed";

interface HeroBannerProps {
  images: string[];
  /** 叠加在 banner 左下的标题 */
  title?: string;
  /** compact = 功能页矮版 (音乐/检索/收藏/历史); default = 资源页高版 */
  height?: "default" | "compact";
}

const ROTATE_INTERVAL_MS = 5000;

export function HeroBanner({ images, title, height = "default" }: HeroBannerProps) {
  const [index, setIndex] = useState(0);

  // 随机起始 (跟 iOS 一致, 每次进页面不同首图)
  useEffect(() => {
    if (images.length > 1) {
      setIndex(Math.floor(Math.random() * images.length));
    }
  }, [images.length]);

  // 自动轮播
  useEffect(() => {
    if (images.length <= 1) return;
    const timer = setInterval(() => {
      setIndex((i) => (i + 1) % images.length);
    }, ROTATE_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [images.length]);

  if (images.length === 0) return null;

  return (
    <FullBleed>
    <div
      className={`relative w-full overflow-hidden ${
        height === "compact"
          ? "h-[200px] sm:h-[30vh] lg:h-[36vh] lg:min-h-[280px]"
          : // 手机固定像素高 (iOS iPhone 285pt 同款): vh 相对高在竖屏会把横版图裁到只剩中间一半
            "h-[280px] sm:h-[52vh] lg:h-[62vh] lg:min-h-[520px]"
      }`}
    >
      {/* 双层淡入淡出: 全部图片渲染, 只显示当前 */}
      {images.map((src, i) => (
        <Image
          key={src}
          src={src}
          alt=""
          fill
          priority={i === index}
          className={`object-cover transition-opacity duration-700 ${i === index ? "opacity-100" : "opacity-0"}`}
          sizes="100vw"
        />
      ))}

      {/* 底部渐变融入页面背景 (深色) */}
      <div className="absolute inset-0 bg-gradient-to-t from-neutral-950 via-neutral-950/40 to-transparent" />

      {/* 左右边缘渐隐 (iOS 同款 30px): 宽图在窄屏被裁时软化切边 */}
      <div className="absolute inset-y-0 left-0 w-8 bg-gradient-to-r from-neutral-950/80 to-transparent lg:hidden" />
      <div className="absolute inset-y-0 right-0 w-8 bg-gradient-to-l from-neutral-950/80 to-transparent lg:hidden" />

      {/* 标题 */}
      {title && (
        <h1 className="absolute bottom-8 left-6 lg:left-52 text-3xl font-bold text-white drop-shadow-lg">
          {title}
        </h1>
      )}

      {/* 轮播指示点 */}
      {images.length > 1 && (
        <div className="absolute bottom-4 left-1/2 -translate-x-1/2 flex gap-2">
          {images.map((_, i) => (
            <button
              key={i}
              onClick={() => setIndex(i)}
              aria-label={`banner ${i + 1}`}
              className={`w-1.5 h-1.5 rounded-full transition-colors ${
                i === index ? "bg-white" : "bg-white/35"
              }`}
            />
          ))}
        </div>
      )}
    </div>
    </FullBleed>
  );
}
