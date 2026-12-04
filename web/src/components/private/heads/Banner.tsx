"use client";

/**
 * 私密首页的主打位 —— 阵容由后端定 (/browse/featured?domain=private)。
 *
 *   左: 小标签「最新发布 · AV」、大字 (主演名或片名)、一句、番号 · 日期 · 片长 · 厂牌、播放 / 详情
 *   右: 拼图 —— 竖版类型 = 一张海报 + 三张剧照; 横版类型 = 一张横版封面 + 两张剧照; 没有剧照就只有封面
 *   右下: 一排小图换片, ⛔ 不自动轮播 (私密内容不该自己动)。底是这部作品的图模糊成的氛围色。
 * ⭐ 拼成哪一种看领域配置的卡片样子 (jacket / wide), ⛔ 不写 if (type === …)。
 * ⭐ 取不到 / 一部都没有时退成一个没有图的矮头部 (失败的话带重试), ⛔ 不让首页没有头。
 */
import Link from "next/link";
import { useState } from "react";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { getFeatured } from "@/api/v2/generated/browse/browse";
import type { FeaturedItem } from "@/api/v2/generated/model";
import { Button, SectionFailure, useMediaTypeLabel, useSection } from "@/components/desk";
import { SIZES, imageAttrs } from "@/components/desk/image";
import { cn } from "@/components/desk/cn";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { workHref } from "@/components/shell/routes";
import { formatDuration, formatReleaseDate } from "@/components/work/format";
import { castHeadline, headlineOf, workTitleOf } from "../cards/cardText";
import { JacketImage } from "../cards/JacketImage";
import { PrivateHead } from "./PrivateHead";
import a from "@/components/work/WorkActions.module.css";
import s from "./Banner.module.css";

/** 大字超过这么多字换小一档 */
const LONG = 14;

export function Banner() {
  const t = useTranslations("private");
  const { state, reload } = useSection(async () => (await getFeatured({ domain: "private" }))?.items ?? []);
  const [pick, setPick] = useState(0);
  if (state.status === "loading") return <section className={cn(s.banner, s.sk)} aria-busy="true" />;
  const items = state.status === "loaded" ? state.data : [];
  if (!items.length)
    return (
      <>
        <PrivateHead small eyebrow={t("onlyYou")} title={t("title")} sub={t("homeSub")} />
        {state.status === "failed" && <SectionFailure onRetry={reload} />}
      </>
    );
  const item = items[pick % items.length];
  return (
    <section className={cn(s.banner, wideOf(item) && s.wd)} aria-label={t("banner.label")}>
      <img {...imageAttrs(item.stillUrls?.[0] ?? item.card.coverUrl, SIZES.thumb)} alt="" aria-hidden className={s.amb} />
      <Slide key={`${item.card.mediaType}-${item.card.mediaId}`} item={item} />
      <div className={s.pick} role="group" aria-label={t("banner.pick")}>
        {items.map((x, i) => (
          <PickButton key={`${x.card.mediaType}-${x.card.mediaId}`} item={x} on={i === pick % items.length} onPick={() => setPick(i)} />
        ))}
      </div>
    </section>
  );
}

const wideOf = (item: FeaturedItem) => sourceOf(privateDomain, item.card.mediaType)?.card === "wide";

function Slide({ item }: { item: FeaturedItem }) {
  const t = useTranslations("private");
  const tc = useTranslations("private.card");
  const w = useTranslations("work");
  const typeLabel = useMediaTypeLabel();
  const { card } = item;
  const title = headlineOf(card, tc);
  const sub = castHeadline(card) ? workTitleOf(card) : card.description;
  const meta = [
    card.code ? <code key="c">{card.code}</code> : null,
    formatReleaseDate(card.releaseDate, w),
    formatDuration(card.durationSeconds, w) ?? (card.totalEpisodes && card.totalEpisodes > 1 ? tc("epsN", { n: card.totalEpisodes }) : null),
    card.maker,
  ].filter(Boolean);
  const stills = item.stillUrls ?? [];
  const wide = wideOf(item);
  return (
    <div className={s.in}>
      <div className={s.tx}>
        <div className={s.eyebrow}>
          <i aria-hidden />
          {t(`banner.kind.${item.kind}`)} · {typeLabel(card.mediaType)}
        </div>
        <h1 className={cn([...title].length > LONG && s.long)}>{title}</h1>
        {sub && <p>{sub}</p>}
        <div className={s.meta}>
          {meta.map((m, i) => (
            <span key={i}>
              {i > 0 && <i className={s.sep} aria-hidden />}
              {m}
            </span>
          ))}
        </div>
        <div className={s.acts}>
          <Button variant="pri" href={workHref(card.mediaType, card.mediaId, { play: true })} className={a.pri}>
            <Play fill="currentColor" strokeWidth={0} />
            {w("play")}
          </Button>
          <Button href={workHref(card.mediaType, card.mediaId)} className={a.dark}>
            {t("banner.detail")}
          </Button>
        </div>
      </div>
      <Link href={workHref(card.mediaType, card.mediaId)} className={s.art} aria-label={card.title}>
        {wide ? (
          <span className={s.aw}>
            <img {...imageAttrs(card.coverUrl, SIZES.half)} alt="" />
          </span>
        ) : (
          <span className={s.ap}>
            <JacketImage url={card.coverUrl} sizes={SIZES.heroPoster} eager />
          </span>
        )}
        {stills.slice(0, wide ? 2 : 3).map((u, k) => (
          <span key={u} className={s[`s${k + 1}`]}>
            <img {...imageAttrs(u, SIZES.landscape)} alt="" />
          </span>
        ))}
      </Link>
    </div>
  );
}

function PickButton({ item, on, onPick }: { item: FeaturedItem; on: boolean; onPick: () => void }) {
  const typeLabel = useMediaTypeLabel();
  return (
    <button type="button" className={cn(on && s.on)} onClick={onPick} title={item.card.title} aria-pressed={on}>
      <span>{wideOf(item) ? <img {...imageAttrs(item.card.coverUrl, SIZES.thumb)} alt="" /> : <JacketImage url={item.card.coverUrl} sizes={SIZES.thumb} />}</span>
      <small>{typeLabel(item.card.mediaType)}</small>
    </button>
  );
}
