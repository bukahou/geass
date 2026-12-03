"use client";

/**
 * 页头 —— 分类页、音乐、「我的」、私密、维度结果页共用: 一张图铺底 + 小标签 + 特大标题 (后跟数量) + 一句说明 + 页签。
 *
 * ⭐ 顶到屏幕上沿与左右两边 (负边距抵消主区的留白), 顶栏透明地压在它上面。
 * ⭐ 底图来自一部作品 (feature): 有横版剧照就铺满; 只有竖版封面就「氛围色 + 右半边放大的封面」;
 *   什么都没有 (个人信息、登录设备这类页) 就是近黑 + 强调色的一点光。
 * ⭐ 用哪部作品由调用方决定 (分类页取后端给的代表作, 「我的」取这一页最靠前的那部) —— 这里只管画。
 * ⭐ 大的 (缺省) 右下角有一张「画面来自」的小卡, 点了去那部作品; 矮的 (small) 没有。
 * ⚠️ 头部始终是深色的 (压暗的图), 浅色外观下也一样; 底边渐隐到 --bbfade。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import type { MediaCard } from "@/api/v2/generated/model";
import { SIZES, imageAttrs } from "@/components/desk/image";
import { cn } from "@/components/desk/cn";
import { cardSubtitleParts } from "@/components/video/cardSubtitle";
import { workHref } from "./routes";
import s from "./PageHero.module.css";

export interface HeroTab {
  key: string;
  label: string;
  href: string;
}

interface PageHeroProps {
  title: ReactNode;
  /** 标题后面的小字, 如「104 部」 */
  count?: ReactNode;
  eyebrow?: ReactNode;
  sub?: ReactNode;
  /** 底图来自哪部作品 */
  feature?: MediaCard | null;
  tabs?: HeroTab[];
  /** 当前页签的 key */
  tab?: string;
  small?: boolean;
  /** 页签行右边再放的东西 (按钮等) */
  actions?: ReactNode;
}

export function PageHero({ title, count, eyebrow, sub, feature, tabs, tab, small, actions }: PageHeroProps) {
  const t = useTranslations("browse");
  const hero = useTranslations("hero");
  const backdrop = feature?.backdropUrl ?? "";
  const cover = feature?.coverUrl ?? "";
  const mode = backdrop ? "bd" : cover ? "po" : "none";
  return (
    <section className={cn(s.hero, small && s.small, s[mode])}>
      {mode === "bd" && <img {...imageAttrs(backdrop, SIZES.full)} alt="" className={s.bg} />}
      {mode === "po" && (
        <>
          <img {...imageAttrs(cover, SIZES.thumb)} alt="" aria-hidden className={s.amb} />
          <img {...imageAttrs(cover, SIZES.half)} alt="" className={s.bg} />
        </>
      )}
      <div className={s.inner}>
        <div className={s.text}>
          {eyebrow && (
            <div className={s.eyebrow}>
              <i aria-hidden />
              {eyebrow}
            </div>
          )}
          <h1>
            {title}
            {count !== undefined && count !== null && <small>{count}</small>}
          </h1>
          {sub && <p>{sub}</p>}
        </div>
        {feature && !small && (
          <Link href={workHref(feature.mediaType, feature.mediaId)} className={s.from}>
            <span className={s.fromImg}>
              <img {...imageAttrs(backdrop || cover, SIZES.thumb)} alt="" />
              <span className={s.go} aria-hidden>
                <Play fill="currentColor" strokeWidth={0} />
              </span>
            </span>
            <span>
              <small>{hero("imageFrom")}</small>
              <b>{feature.title}</b>
              <em>{cardSubtitleParts(feature, t).map((x) => x.text).join(" · ")}</em>
            </span>
          </Link>
        )}
      </div>
      {(tabs?.length || actions) && (
        <div className={s.tabsRow}>
          {tabs && tabs.length > 0 && (
            <nav className={s.tabs} aria-label={hero("views")}>
              {tabs.map((it) => (
                <Link key={it.key} href={it.href} scroll={false} className={cn(it.key === tab && s.on)} aria-current={it.key === tab ? "page" : undefined}>
                  {it.label}
                </Link>
              ))}
            </nav>
          )}
          {actions}
        </div>
      )}
    </section>
  );
}
