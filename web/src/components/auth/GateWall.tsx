"use client";

/**
 * 登录、注册、找回、设定密码 / 登录回调 / 找不到页面共用的整屏版式: 十五张剧照拼成的墙, 倾斜、压暗, 字在左边。
 *
 * ⭐ 墙上的图取最新上映的电影 (/browse/movie/released, 访客可调) 的横版剧照, 没有剧照的用封面;
 *   不够十五张就从头再排一遍 (纯排版); 取不到就只有近黑的底, ⛔ 不因此报错。
 * ⭐ 始终是深色的 (浅色外观下也一样); 顶到屏幕四边 —— 外壳里用负边距抵消主区的留白,
 *   外壳之外 (回调页) 传 standalone 就不抵消。
 * ⭐ 页脚不要 (useBarePage)。
 */
import type { ReactNode } from "react";
import { listReleasedByType } from "@/api/v2/generated/browse/browse";
import { SIZES, imageAttrs, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useBarePage } from "@/components/shell/chrome";
import { sharedLoad } from "@/components/video/sharedLoad";
import s from "./Gate.module.css";

const TILES = 15;

/** 在登录、注册、找回之间来回走时只取一次 */
const loadWall = () =>
  sharedLoad("gateWall", async () => ((await listReleasedByType("movie", { limit: TILES }))?.items ?? []).map((c) => c.backdropUrl || c.coverUrl).filter(Boolean));

export function GateWall({ children, standalone, className }: { children: ReactNode; standalone?: boolean; className?: string }) {
  useBarePage();
  const { state } = useSection(loadWall);
  const urls = state.status === "loaded" ? state.data : [];
  const tiles = urls.length ? Array.from({ length: TILES }, (_, i) => urls[i % urls.length]) : [];
  return (
    <section className={cn(s.gate, standalone && s.standalone, className)}>
      <div className={s.wall} aria-hidden>
        {tiles.map((url, i) => (
          <i key={i}>
            <img {...imageAttrs(url, SIZES.landscape)} alt="" decoding="async" />
          </i>
        ))}
      </div>
      <div className={s.inner}>{children}</div>
    </section>
  );
}

export function Logo() {
  return (
    <span className={s.logo} aria-hidden>
      geass<i />
    </span>
  );
}

export { s as gateStyles };
