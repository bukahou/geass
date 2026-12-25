"use client";

/**
 * 卡片网格 (卡片墙) —— 单类「全部」、题材、维度、收藏 / 在追等完整列表。滚到底自动加载。
 *
 * ⭐ 列数跟着屏宽自动排 (auto-fill), ⛔ 不写死几列。
 * ⭐ 卡的样子 (shape) 由调用方按领域配置给: 竖版卡 (缺省) / 16:9 横版卡 / 私密的海报卡与横版卡; 横的排成横版卡的墙。
 * ⭐ 滚到底前 800px 就开始取下一页 —— 等真滚到底才取, 用户会看到一截空白。
 */
import Link from "next/link";
import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { ASPECT, BlockSkeleton, MissingNote, SectionEmpty, SectionFailure, countWithMissing, coverAspect, useInfiniteCards, type LoadPage } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { useCardMarks } from "@/components/me/useCardMarks";
import type { CardShape } from "@/components/browse/domain";
import { ShapedCard, ShapedSkeleton } from "@/components/browse/ShapedCard";
import { cardStat, cardSubtitleParts, type SubtitlePart } from "./cardSubtitle";
import s from "./PosterGrid.module.css";

/** 这一类该用哪种网格 */
function gridClass(mediaType: MediaType, shape: CardShape = "poster", big?: boolean): string {
  if (shape === "jacket") return cn(s.grid, s.jacket);
  if (shape !== "poster") return cn(s.grid, s.land, big && s.big);
  const a = coverAspect(mediaType);
  if (a === ASPECT.square) return cn(s.grid, s.square);
  if (a > ASPECT.square) return cn(s.grid, s.wide);
  return s.grid;
}

/**
 * @param skeletonType 加载骨架与列宽按哪一类的封面比例 —— 与真实卡片同形, 内容到来时不跳版
 * @param badgeFor 卡片左上角的中性角标 (来源 / 在追); 不给则无
 * @param highlightFor 卡片左上角的强调色角标 —— ⭐ 只给"正在进行"的事 (在追的「新 3 集」)
 * @param empty 一张都没有时整块换成它 (要说的不止一句时); 不给就是 emptyText 一句
 * @param action 卡片上的操作 (如片单的「移出」); 拿到 hide() —— 成功后把这张卡从网格里拿掉, ⛔ 不整页重载
 * @param onTotal 全部翻完时报一次总张数 (没取到的也算在内) —— 给没有 total 字段的列表 (维度页); 没翻完不报, ⛔ 不报一个不准的数
 * @param subtitleFor 换一种副文案 (如「最新发布」把日期放第一段)
 * @param dividerBefore 在某张卡前插一行通栏分隔 (如「以下发布日期未知」)
 * @param shape 卡的样子 (缺省竖版卡)
 * @param big 横版卡一行三张的大卡 (剧集)
 * @param lead 列表最前面几张换一种画法 (如按评分的前十画成名次片架): 前 count 张交给 render, 网格从第 count + 1 张排起
 * @param onFirst 第一张卡到手时报一次 (维度页的头部底图取最靠前的那部)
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
  emptyText,
  empty,
  shape = "poster",
  big,
  lead,
  onFirst,
}: {
  loadPage: LoadPage;
  skeletonType?: MediaType;
  badgeFor?: (card: MediaCard) => string | undefined;
  highlightFor?: (card: MediaCard) => string | undefined;
  action?: (card: MediaCard, hide: () => void) => ReactNode;
  onTotal?: (n: number) => void;
  subtitleFor?: (card: MediaCard) => SubtitlePart[];
  dividerBefore?: (prev: MediaCard | undefined, card: MediaCard) => string | undefined;
  emptyText?: string;
  empty?: ReactNode;
  shape?: CardShape;
  big?: boolean;
  lead?: { count: number; render: (cards: MediaCard[]) => ReactNode };
  onFirst?: (card: MediaCard) => void;
}) {
  const t = useTranslations("browse");
  const { items: loaded, status, gaps, fetchNext } = useInfiniteCards(loadPage);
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
    if (status !== "done") return;
    const n = countWithMissing(items.length, gaps.flatMap((g) => g.missing));
    if (n !== undefined) onTotal?.(n);
  }, [status, items.length, gaps, onTotal]);

  const first = items[0];
  useEffect(() => {
    if (first) onFirst?.(first);
  }, [first, onFirst]);

  // 网格形状以第一张卡的类型为准 (混合列表如收藏, 竖版居多); 还没有卡时用骨架的类型
  const shapeType = items[0]?.mediaType ?? skeletonType;
  const cls = gridClass(shapeType, shape, big);

  if (status === "loading" && items.length === 0)
    return (
      <ul className={gridClass(skeletonType, shape, big)} aria-busy="true">
        {Array.from({ length: 14 }, (_, i) => (
          <li key={i}>
            {shape === "landscape" ? (
              <div style={{ aspectRatio: 16 / 9 }}>
                <BlockSkeleton height="100%" />
              </div>
            ) : (
              <ShapedSkeleton shape={shape} mediaType={skeletonType} />
            )}
          </li>
        ))}
      </ul>
    );
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return empty ?? <SectionEmpty title={emptyText ?? t("grid.empty")} />;

  const skip = lead ? Math.min(lead.count, items.length) : 0;
  // 没取到的提示放在那一页的第一张之前 (移出片单的卡不在 items 里, 位置按留下的数)
  const notes = gaps.map((g) => {
    const at = hidden.size ? loaded.slice(0, g.at).filter((c) => !hidden.has(keyOf(c))).length : g.at;
    return { key: g.page, at: Math.max(at, skip), node: <MissingNote parts={g.missing} onRetry={g.refill} className={s.missing} /> };
  });
  const notesAt = (i: number) =>
    notes
      .filter((x) => x.at === i)
      .map((x) => (
        <li key={`missing-${x.key}`} className={s.full}>
          {x.node}
        </li>
      ));
  return (
    <>
      {lead && skip > 0 && lead.render(items.slice(0, skip))}
      <ul className={cls}>
        {items.slice(skip).map((card, j) => {
          const i = j + skip;
          const divider = dividerBefore?.(items[i - 1], card);
          return (
            <Fragment key={keyOf(card)}>
              {notesAt(i)}
              {divider && (
                <li role="separator" className={s.divider}>
                  {divider}
                </li>
              )}
              <li className={s.item}>
                <Link href={workHref(card.mediaType, card.mediaId)}>
                  <ShapedCard
                    shape={shape}
                    card={card}
                    subtitle={subtitleFor ? subtitleFor(card) : cardSubtitleParts(card, t)}
                    stat={cardStat(card, t)}
                    badge={badgeFor ? badgeFor(card) : mark(card)}
                    highlight={highlightFor?.(card)}
                    large={big}
                  />
                </Link>
                {action?.(card, () => setHidden((h) => new Set(h).add(keyOf(card))))}
              </li>
            </Fragment>
          );
        })}
        {notesAt(items.length)}
      </ul>
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "loading" && <p className={s.note}>{t("grid.loadingMore")}</p>}
      {status === "failed" && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && <p className={s.note}>{t("grid.end")}</p>}
    </>
  );
}
