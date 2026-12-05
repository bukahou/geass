/**
 * 名次片架 —— 「评分最高的十部」: 巨大的描边名次数字, 一半压在封面后面。
 *
 * ⭐ 名次就是列表里的位置 (顺序由后端定), 前端只编号, ⛔ 不自己排序。
 * ⭐ 外面套 ShelfRow 就有左右翻页钮 (它找的是 [data-rail])。
 */
import Link from "next/link";
import { Play, Star } from "lucide-react";
import type { MediaCard } from "@/api/v2/generated/model";
import { workHref } from "@/components/shell/routes";
import { DeskCover } from "./DeskCover";
import { coverAspect } from "./mediaType";
import { cn } from "./cn";
import s from "./TopTen.module.css";

interface TopTenProps {
  cards: MediaCard[];
  /** 名字下面那一行 (评分之后): 年份 · 集数之类, 由调用方定 */
  subtitle?: (card: MediaCard) => string;
  label?: string;
}

export function TopTen({ cards, subtitle, label }: TopTenProps) {
  return (
    <div className={s.wrap}>
      <ol className={s.rail} data-rail aria-label={label}>
        {cards.slice(0, 10).map((c, i) => (
          <li key={`${c.mediaType}-${c.mediaId}`}>
            <Link href={workHref(c.mediaType, c.mediaId)} className={s.item}>
              <span className={cn(s.num, i === 9 && s.two, i === 0 && s.one)} aria-hidden>
                {i + 1}
              </span>
              <span className={s.card}>
                <span className={s.cover}>
                  <DeskCover url={c.coverUrl} aspect={coverAspect(c.mediaType)} alt={c.title} />
                  <span className={s.go} aria-hidden>
                    <Play fill="currentColor" strokeWidth={0} />
                  </span>
                </span>
                <b>{c.title}</b>
                <small>
                  {c.rating ? (
                    <>
                      <Star aria-hidden />
                      {c.rating.toFixed(1)}
                      {subtitle && " · "}
                    </>
                  ) : null}
                  {subtitle?.(c)}
                </small>
              </span>
            </Link>
          </li>
        ))}
      </ol>
    </div>
  );
}
