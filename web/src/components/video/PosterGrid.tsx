"use client";

/**
 * 海报网格 —— 单类「全部」、题材、维度、收藏 / 在追等完整列表。滚到底自动加载。
 *
 * ⭐ 列数跟着屏宽自动排 (auto-fill), ⛔ 不写死几列; 横版封套固定一行 4 张 (见 desk/mediaType 的 gridColumns)。
 * ⭐ 滚到底前 800px 就开始取下一页 —— 等真滚到底才取, 用户会看到一截空白。
 */
import Link from "next/link";
import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { ASPECT, CardSkeleton, MediaCardTile, SectionEmpty, SectionFailure, coverAspect, useInfiniteCards, type LoadPage } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { useCardMarks } from "@/components/me/useCardMarks";
import { cardStat, cardSubtitleParts, type SubtitlePart } from "./cardSubtitle";
import s from "./PosterGrid.module.css";

/** 这一类该用哪种网格 */
function gridClass(mediaType: MediaType, columns?: 4): string {
  if (columns === 4) return cn(s.grid, s.four);
  const a = coverAspect(mediaType);
  if (a === ASPECT.square) return cn(s.grid, s.square);
  if (a > ASPECT.square) return cn(s.grid, s.wide);
  return s.grid;
}

/**
 * @param skeletonType 加载骨架与列宽按哪一类的封面比例 —— 与真实卡片同形, 内容到来时不跳版
 * @param badgeFor 卡片左上角的中性角标 (来源 / 在追); 不给则无
 * @param highlightFor 卡片左上角的强调色角标 —— ⭐ 只给"正在进行"的事 (在追的「新 3 集」)
 * @param action 卡片上的操作 (如片单的「移出」); 拿到 hide() —— 成功后把这张卡从网格里拿掉, ⛔ 不整页重载
 * @param onTotal 全部翻完时报一次总张数 —— 给没有 total 字段的列表 (维度页); 没翻完不报, ⛔ 不报一个不准的数
 * @param subtitleFor 换一种副文案 (如「最新发布」把日期放第一段)
 * @param dividerBefore 在某张卡前插一行通栏分隔 (如「以下发布日期未知」)
 * @param columns 固定列数 (目前只有 4: 横版封套)
 * @param ranked 卡片带名次 (按评分排的列表): 名次 = 在列表里的位置
 */
export function PosterGrid({
  loadPage,
  skeletonType = "anime",
  badgeFor,
  highlightFor,
  action,
  onTotal,
  subtitleFor,
  dividerBefore,
  columns,
  emptyText,
  ranked,
}: {
  loadPage: LoadPage;
  skeletonType?: MediaType;
  badgeFor?: (card: MediaCard) => string | undefined;
  highlightFor?: (card: MediaCard) => string | undefined;
  action?: (card: MediaCard, hide: () => void) => ReactNode;
  onTotal?: (n: number) => void;
  subtitleFor?: (card: MediaCard) => SubtitlePart[];
  dividerBefore?: (prev: MediaCard | undefined, card: MediaCard) => string | undefined;
  columns?: 4;
  emptyText?: string;
  ranked?: boolean;
}) {
  const t = useTranslations("browse");
  const { items: loaded, status, fetchNext } = useInfiniteCards(loadPage);
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  const keyOf = (c: MediaCard) => `${c.mediaType}-${c.mediaId}`;
  const items = hidden.size ? loaded.filter((c) => !hidden.has(keyOf(c))) : loaded;
  // 登录后的「在追 / 已收藏」(调用方给了自己的角标时不用)
  const mark = useCardMarks(badgeFor ? null : items);
  const sentinel = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((entries) => entries[0]?.isIntersecting && fetchNext(), { rootMargin: "800px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);

  useEffect(() => {
    if (status === "done") onTotal?.(items.length);
  }, [status, items.length, onTotal]);

  // 网格形状以第一张卡的类型为准 (混合列表如收藏, 竖版居多); 还没有卡时用骨架的类型
  const shapeType = items[0]?.mediaType ?? skeletonType;
  const cls = gridClass(shapeType, columns);

  if (status === "loading" && items.length === 0)
    return (
      <ul className={gridClass(skeletonType, columns)} aria-busy="true">
        {Array.from({ length: 14 }, (_, i) => (
          <li key={i}>
            <CardSkeleton mediaType={skeletonType} />
          </li>
        ))}
      </ul>
    );
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty title={emptyText ?? t("grid.empty")} />;

  return (
    <>
      <ul className={cls}>
        {items.map((card, i) => {
          const divider = dividerBefore?.(items[i - 1], card);
          return (
            <Fragment key={keyOf(card)}>
              {divider && (
                <li role="separator" className={s.divider}>
                  {divider}
                </li>
              )}
              <li className={s.item}>
                <Link href={workHref(card.mediaType, card.mediaId)}>
                  <MediaCardTile
                    card={card}
                    subtitle={subtitleFor ? subtitleFor(card) : cardSubtitleParts(card, t)}
                    stat={cardStat(card, t)}
                    badge={badgeFor ? badgeFor(card) : mark(card)}
                    highlight={highlightFor?.(card)}
                    rank={ranked ? i + 1 : undefined}
                  />
                </Link>
                {action?.(card, () => setHidden((h) => new Set(h).add(keyOf(card))))}
              </li>
            </Fragment>
          );
        })}
      </ul>
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "loading" && <p className={s.note}>{t("grid.loadingMore")}</p>}
      {status === "failed" && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && <p className={s.note}>{t("grid.end")}</p>}
    </>
  );
}
