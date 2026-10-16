"use client";

/**
 * 顶部横幅 (B 站式): 本领域真实封面拼成一面倾斜的海报墙 + 墨绿 → 琥珀的光, 导航压在上面。
 *
 * ⚠️ 海报墙与遮罩放在单独的裁剪层 (.banner-bg) —— 横幅本身【不能】overflow:hidden,
 *   否则压在横幅上的头像菜单超出横幅底边的部分会被一起裁掉 (设计稿踩过)。
 * ⚠️ 私密领域的海报墙重度模糊: 横幅是任何人一眼就看到的地方。
 * ⭐ 封面不够时循环铺满, ⛔ 不留空洞。
 */
import { GeassMark } from "@/components/brand/GeassMark";
import { forwardRef } from "react";
import { useTranslations } from "next-intl";
import { cn } from "@/components/desk/cn";
import { NavRow } from "./NavRow";
import { useBannerCovers, type BannerDomain } from "./bannerCovers";

export type BannerKind = BannerDomain | "me" | "search";

export const Banner = forwardRef<HTMLElement, { pathname: string; kind: BannerKind }>(function Banner({ pathname, kind }, ref) {
  const t = useTranslations("nav");
  const wallDomain: BannerDomain = kind === "music" || kind === "private" ? kind : "video";
  const covers = useBannerCovers(wallDomain);
  const tall = wallDomain === "video";
  const need = tall ? 48 : 72; // 倾斜后铺满横幅: 竖版 15 列 × 3 行 / 方形与横版 18 列 × 4 行
  const wall = covers.length ? Array.from({ length: need }, (_, i) => covers[i % covers.length]) : [];

  return (
    <section ref={ref} className={cn("banner", `banner-${wallDomain}`)}>
      <div className="banner-bg" aria-hidden>
        <div className={cn("banner-wall", !tall && "square", wallDomain === "private" && "hush")}>
          {wall.map((src, i) => (
            <img key={i} src={src} alt="" loading="lazy" />
          ))}
        </div>
        <div className="banner-shade" />
      </div>
      <div className="banner-nav">
        <NavRow pathname={pathname} variant="banner" />
      </div>
      <div className="banner-mark">
        <GeassMark className="big-mark" />
        <span>
          <b>Geass</b>
          <small>{t(`tagline.${kind}`)}</small>
        </span>
      </div>
    </section>
  );
});
