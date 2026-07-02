"use client";

/**
 * 首页全屏 Hero (腾讯视频式): 大图背景 + 左下标题/CTA + 右下缩略图切换条。
 * 每张 slide 对应一个分类 (点击缩略图切换背景, CTA 跳该分类页)。
 */
import Image from "next/image";
import Link from "next/link";
import { useEffect, useState } from "react";
import { Play } from "lucide-react";
import { FullBleed } from "@/components/layout/FullBleed";

export interface HeroSlide {
  image: string;
  title: string;
  subtitle: string;
  href: string;
  ctaLabel: string;
}

const ROTATE_MS = 6000;

export function HeroShowcase({ slides }: { slides: HeroSlide[] }) {
  const [index, setIndex] = useState(0);
  const [paused, setPaused] = useState(false);

  // 自动轮播 (点缩略图后暂停一轮再恢复)
  useEffect(() => {
    if (slides.length <= 1 || paused) return;
    const timer = setInterval(() => setIndex((i) => (i + 1) % slides.length), ROTATE_MS);
    return () => clearInterval(timer);
  }, [slides.length, paused]);

  useEffect(() => {
    if (!paused) return;
    const t = setTimeout(() => setPaused(false), ROTATE_MS * 2);
    return () => clearTimeout(t);
  }, [paused]);

  if (slides.length === 0) return null;
  const current = slides[index];

  return (
    <FullBleed>
    <div className="relative w-full h-[68vh] min-h-[440px] overflow-hidden">
      {/* 背景大图 (全部渲染, 淡入淡出) */}
      {slides.map((s, i) => (
        <Image
          key={s.image}
          src={s.image}
          alt=""
          fill
          priority={i === index}
          className={`object-cover transition-opacity duration-700 ${i === index ? "opacity-100" : "opacity-0"}`}
          sizes="100vw"
        />
      ))}

      {/* 左侧 + 底部渐变 (保证侧栏/文字可读, 融入页面) */}
      <div className="absolute inset-0 bg-gradient-to-r from-black/70 via-transparent to-transparent" />
      <div className="absolute inset-0 bg-gradient-to-t from-neutral-950 via-neutral-950/25 to-transparent" />

      {/* 左下: 标题 + CTA */}
      <div className="absolute left-6 lg:left-56 bottom-24 max-w-lg space-y-3">
        <h1 className="text-4xl lg:text-5xl font-bold text-white drop-shadow-lg">{current.title}</h1>
        <p className="text-white/70 text-sm lg:text-base">{current.subtitle}</p>
        <Link
          href={current.href}
          className="inline-flex items-center gap-2 mt-2 px-6 h-11 rounded-full bg-violet-600 hover:bg-violet-500 text-white font-medium transition-all hover:scale-105"
        >
          <Play className="w-4 h-4 fill-white" />
          {current.ctaLabel}
        </Link>
      </div>

      {/* 右下: 缩略图切换条 */}
      <div className="absolute right-4 lg:right-8 bottom-6 hidden md:flex gap-2.5">
        {slides.map((s, i) => (
          <button
            key={s.image}
            onClick={() => {
              setIndex(i);
              setPaused(true);
            }}
            className={`relative w-28 h-16 rounded-lg overflow-hidden transition-all duration-300
              ${i === index ? "ring-2 ring-white scale-105" : "opacity-60 hover:opacity-100"}`}
          >
            <Image src={s.image} alt={s.title} fill className="object-cover" sizes="112px" />
            <span className="absolute bottom-1 left-0 right-0 text-center text-[11px] text-white drop-shadow">
              {s.title}
            </span>
          </button>
        ))}
      </div>
    </div>
    </FullBleed>
  );
}
