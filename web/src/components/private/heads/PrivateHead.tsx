"use client";

/**
 * 私密区分类页 / 维度页 / 「我的私密」/ 搜索 / 音声的头部 —— 始终深色, 顶到屏幕上沿与左右两边。
 *
 *   左下: 小标签 + 特大标题 + 数量 + 一句说明 + 视图页签
 *   右边: images  横版图按头部高度贴右、向左渐隐 (分类页: 代表作的一张; 横版类的维度页: 最靠前的几部)
 *         posters 一排封面正面、向左渐隐 (维度页: 结果里最靠前的几部)
 *         wave    一片声纹 (音声: 没有图)
 *   底: 一张图模糊成的氛围色 (图不够大, ⛔ 不硬撑满屏; 封套 800×538 铺到 1920 宽会糊)
 * ⭐ 大的 (缺省) 右下角有「画面来自」, 点了去那部作品; 矮的 (small) 没有。用哪张图由调用方决定, 这里只管画。
 */
import Link from "next/link";
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard } from "@/api/v2/generated/model";
import { SIZES, imageAttrs } from "@/components/desk/image";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { headlineOf } from "../cards/cardText";
import { JacketImage } from "../cards/JacketImage";
import s from "./Heads.module.css";

export interface HeadTab {
  key: string;
  label: string;
  href: string;
}

interface PrivateHeadProps {
  eyebrow: ReactNode;
  title: ReactNode;
  count?: ReactNode;
  sub?: ReactNode;
  /** 氛围色取自哪张图 (缺省 = 第一张 images 或 posters) */
  ambient?: string;
  images?: string[];
  posters?: string[];
  /** 声纹的种子 (音声) */
  wave?: number;
  feature?: MediaCard | null;
  tabs?: HeadTab[];
  tab?: string;
  small?: boolean;
}

export function PrivateHead({ eyebrow, title, count, sub, ambient, images, posters, wave, feature, tabs, tab, small }: PrivateHeadProps) {
  const t = useTranslations("private.card");
  const hero = useTranslations("hero");
  const amb = ambient ?? images?.[0] ?? posters?.[0];
  return (
    <section className={cn(s.head, small && s.small, wave !== undefined && s.vo)}>
      {amb && <img {...imageAttrs(amb, SIZES.thumb)} alt="" aria-hidden className={s.amb} />}
      {images && images.length > 0 && (
        <div className={s.strip}>
          {images.map((u) => (
            <img key={u} {...imageAttrs(u, SIZES.half)} alt="" />
          ))}
        </div>
      )}
      {posters && posters.length > 0 && (
        <div className={cn(s.strip, s.po)}>
          {posters.map((u) => (
            <span key={u}>
              <JacketImage url={u} sizes={SIZES.poster} eager />
            </span>
          ))}
        </div>
      )}
      {wave !== undefined && <Wave seed={wave} className={s.wave} />}
      <div className={s.inner}>
        <div className={s.tx}>
          <div className={s.eyebrow}>
            <i aria-hidden />
            {eyebrow}
          </div>
          <h1>
            {title}
            {count !== undefined && count !== null && <small>{count}</small>}
          </h1>
          {sub && <p>{sub}</p>}
        </div>
        {feature && !small && (
          <Link href={workHref(feature.mediaType, feature.mediaId)} className={s.from}>
            <small>{hero("imageFrom")}</small>
            <b>{headlineOf(feature, t)}</b>
            <em>{[feature.code, feature.year].filter(Boolean).join(" · ")}</em>
          </Link>
        )}
      </div>
      {tabs && tabs.length > 0 && (
        <nav className={s.tabs} aria-label={hero("views")}>
          {tabs.map((it) => (
            <Link key={it.key} href={it.href} scroll={false} className={cn(it.key === tab && s.on)} aria-current={it.key === tab ? "page" : undefined}>
              {it.label}
            </Link>
          ))}
        </nav>
      )}
    </section>
  );
}

/** 一片声纹 (音声没有图): 高度由种子决定 (确定性, 服务端与浏览器渲染一致), ⛔ 不用随机数 */
export function Wave({ seed, bars = 120, className }: { seed: number; bars?: number; className?: string }) {
  return (
    <div className={className} aria-hidden>
      {Array.from({ length: bars }, (_, k) => (
        <i key={k} style={{ height: `${16 + ((seed * 31 + k * 37 + ((k * k) % 11)) % 70)}%` }} />
      ))}
    </div>
  );
}
