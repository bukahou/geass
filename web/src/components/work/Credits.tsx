"use client";

/**
 * 演职员 (动画只有工作室与导演 ⇒ 叫「制作」; 私密作品只有主演 ⇒ 叫「演员」)。
 *
 * ⭐ 一人多职由后端合成一条、顺序由后端定 (detail.credits), ⛔ 前端不合并、不排序。
 * ⭐ facetField 有值才可点 (by-facet 真支持的组合才给)。
 * ⭐ 头像是名字首字 + 按名字取的颜色: 库里没有人物照片。
 */
import Link from "next/link";
import type { CSSProperties } from "react";
import { useTranslations } from "next-intl";
import type { Credit, MediaType } from "@/api/v2/generated/model";
import { hueOf } from "@/components/desk";
import { facetHref } from "@/components/shell/routes";
import s from "./WorkBody.module.css";

/** 这一块叫什么: 没有演员 = 制作; 全是演员 = 演员; 都有 = 演职员 */
export function creditsTitleKey(credits: Credit[]): "production" | "cast" | "credits" {
  const actors = credits.filter((c) => c.roles.includes("actor")).length;
  return actors === 0 ? "production" : actors === credits.length ? "cast" : "credits";
}

export function Credits({ id, credits, mediaType }: { id: string; credits: Credit[]; mediaType: MediaType }) {
  const t = useTranslations("work");
  const key = creditsTitleKey(credits);
  return (
    <section id={id} className={s.blk}>
      <div className={s.blkH}>
        <h2>{t(`nav.${key}`)}</h2>
        {key !== "production" && <span>{t("people", { n: credits.length })}</span>}
      </div>
      <div className={s.people}>
        {credits.map((c) => {
          const body = (
            <>
              <span className={s.pa} style={{ "--h": hueOf(c.name) } as CSSProperties} aria-hidden>
                {[...c.name][0]}
              </span>
              <span className={s.pnm}>
                <b>{c.name}</b>
                <small>{c.roles.map((r) => t(`role.${r}`)).join(" / ")}</small>
              </span>
            </>
          );
          const label = c.facetField && (t.has(`facet.${c.facetField}`) ? t(`facet.${c.facetField}`) : undefined);
          return c.facetField ? (
            <Link key={c.name} href={facetHref(mediaType, c.facetField, c.name, label || undefined)} className={s.person}>
              {body}
            </Link>
          ) : (
            <span key={c.name} className={s.person}>
              {body}
            </span>
          );
        })}
      </div>
    </section>
  );
}
