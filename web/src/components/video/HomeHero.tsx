"use client";

/**
 * 首页主打位: 整屏剧照, 今日一影 + 各类新到 (阵容与简介都由后端 /browse/featured 给, 前端只按顺序摆)。
 *
 *   ┌──────────────────── 横版剧照铺满 ─────────────────────┐
 *   │ ● 今日一影                                              │
 *   │ 窃听风云                                                │
 *   │ ★ 6.9 · 2009 · 100 分钟                                │
 *   │ 简介两行…                          [▭][▭][▭][▭][▭][▭]  │ ← 当前那张上浮, 底边走 6 秒
 *   │ [▶ 播放] [详情]                                         │
 *   └─────────────────────────────────────────────────────────┘
 *
 * ⭐ 没有横版图的作品 (动画): 封面放大模糊成氛围色, 竖版封面放大放在右半边 —— ⛔ 不把竖版封面硬铺成横的。
 * ⭐ 底图两层交替淡入, 换片时不闪; 只挂当前与上一张, 不一次拉下全部大图。
 * ⭐ 每 6 秒换下一部; 鼠标停在上面、页面在后台、或系统要求减少动效时不换 (缩略图底边的进度也不走)。
 *   点后面的缩略图换到那一部; 点当前那张进作品页。
 * ⭐ 网页里带着访客那一份 (seed), 打开就看得到。登录的人的「今日一影」按人挑, 不先画访客那部再换掉:
 *   从首帧起就是同样大小的占位 (脚本接手之前靠 bootMarks 写的标记), 取到自己的再画。
 * ⚠️ 始终是深色的 (压暗的图), 浅色外观下也一样; 底边渐隐到 --bbfade。
 */
import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Play, Star } from "lucide-react";
import { useTranslations } from "next-intl";
import type { FeaturedItem, MediaCard } from "@/api/v2/generated/model";
import { Button, SIZES, SectionFailure, imageAttrs, useMediaTypeLabel, useReducedMotion, useSection, type Seed } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { cardSubtitleParts } from "./cardSubtitle";
import { fetchFeatured } from "./homeBlocks";
import s from "./HomeHero.module.css";

const AUTO_MS = 6000;

export function HomeHero({ seed }: { seed?: Seed<FeaturedItem[]> }) {
  const authed = useAuthStore((st) => st.isAuthenticated);
  // 登录状态一变就整块换掉、各取各的
  return authed ? <Lineup key="member" /> : <Lineup key="visitor" seed={seed} />;
}

function Lineup({ seed }: { seed?: Seed<FeaturedItem[]> }) {
  const { state, reload } = useSection(() => fetchFeatured(), 0, seed);
  if (state.status === "loading") return <section className={cn(s.bb, s.sk)} aria-busy="true" />;
  if (state.status === "failed")
    return (
      <section className={cn(s.bb, s.failed)}>
        <div className={s.failBox}>
          <SectionFailure onRetry={reload} />
        </div>
      </section>
    );
  if (state.data.length === 0) return null;
  // 在后台换来的阵容和现在不一样时从第一张重来 (按张数轮到的位置对不上新的阵容)
  const lineup = state.data.map(({ card }) => `${card.mediaType}-${card.mediaId}`).join();
  return <Billboard key={lineup} items={state.data} visitorOnly={!!seed} />;
}

/**
 * 底图: 有横版剧照铺满; 只有竖版封面就放大放在右半边。
 * ⭐ 懒加载: 登录的人的网页里访客那一份是藏着的, 藏着的图不下载; 看得见的照样排在最前面。
 */
function Backdrop({ card, on }: { card: MediaCard; on: boolean }) {
  const backdrop = card.backdropUrl ?? "";
  if (backdrop) return <img {...imageAttrs(backdrop, SIZES.full)} alt="" loading="lazy" decoding="async" fetchPriority="high" className={cn(s.bg, on && s.on)} />;
  if (!card.coverUrl) return null;
  return (
    <div className={cn(s.bg, s.po, on && s.on)}>
      <img {...imageAttrs(card.coverUrl, SIZES.half)} alt="" loading="lazy" decoding="async" fetchPriority="high" />
    </div>
  );
}

/** visitorOnly = 网页里带的访客那一份: 脚本接手之前, 登录的人看到的是占位 (HomeHero.module.css) */
function Billboard({ items, visitorOnly }: { items: FeaturedItem[]; visitorOnly: boolean }) {
  const t = useTranslations("home");
  const tb = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const reduced = useReducedMotion();
  const router = useRouter();
  const [current, setCurrent] = useState(0);
  const [hover, setHover] = useState(false);
  const [hidden, setHidden] = useState(false);
  const n = items.length;

  // 两层底图交替: 新的一层淡入、旧的淡出 (layers 存的是第几部)
  const [layers, setLayers] = useState<[number, number]>([0, -1]);
  const [front, setFront] = useState(0);
  const frontRef = useRef(0);
  const shownRef = useRef(current);
  useEffect(() => {
    // 第一张一开始就在第一层上, 不用再淡入一遍
    if (shownRef.current === current) return;
    shownRef.current = current;
    const next = 1 - frontRef.current;
    frontRef.current = next;
    setLayers((l) => (next === 0 ? [current, l[1]] : [l[0], current]));
    setFront(next);
  }, [current]);

  // 后台时不换: 回到前台从头计时
  useEffect(() => {
    const onVis = () => setHidden(document.hidden);
    document.addEventListener("visibilitychange", onVis);
    return () => document.removeEventListener("visibilitychange", onVis);
  }, []);

  // ⭐ 计时跟着「这一张」走: 换片、移开鼠标、回到前台都从头计 6 秒, 与缩略图底边的进度同步
  const auto = !reduced && !hover && !hidden && n > 1;
  useEffect(() => {
    if (!auto) return;
    const id = window.setTimeout(() => setCurrent((c) => (c + 1) % n), AUTO_MS);
    return () => window.clearTimeout(id);
  }, [auto, current, n]);

  const it = items[current];
  const c = it.card;
  const meta = cardSubtitleParts(c, tb).map((x) => x.text);

  return (
    <section className={s.bb} data-visitor={visitorOnly || undefined} aria-label={t("featured")} onMouseEnter={() => setHover(true)} onMouseLeave={() => setHover(false)}>
      {c.coverUrl && <img key={`amb-${current}`} {...imageAttrs(c.coverUrl, SIZES.thumb)} alt="" aria-hidden loading="lazy" decoding="async" fetchPriority="low" className={s.amb} />}
      {layers.map((idx, i) => (idx >= 0 ? <Backdrop key={`${i}-${idx}`} card={items[idx].card} on={i === front} /> : null))}
      <div className={s.in}>
        <div className={s.tx} key={current}>
          <div className={s.eyebrow}>
            <i aria-hidden />
            {it.kind === "today" ? t("today") : t("newest", { type: typeLabel(c.mediaType) })}
          </div>
          <h1>{c.title}</h1>
          <div className={s.meta}>
            {c.rating ? (
              <b>
                <Star fill="currentColor" strokeWidth={0} />
                {c.rating.toFixed(1)}
              </b>
            ) : null}
            {meta.map((m, i) => (
              <span key={`${i}-${m}`} className={s.bit}>
                {(i > 0 || c.rating) && <i className={s.sep} aria-hidden />}
                {m}
              </span>
            ))}
          </div>
          {c.description && <p className={s.desc}>{c.description}</p>}
          <div className={s.acts}>
            <Button variant="pri" href={workHref(c.mediaType, c.mediaId, { play: true })} className={s.btn}>
              <Play fill="currentColor" strokeWidth={0} />
              {t("play")}
            </Button>
            <Button href={workHref(c.mediaType, c.mediaId)} className={cn(s.btn, s.glass)}>
              {t("detail")}
            </Button>
          </div>
        </div>
        {n > 1 && (
          <div className={s.pg} role="group" aria-label={t("switch")}>
            {items.map((x, i) => {
              const thumb = x.card.backdropUrl || x.card.coverUrl;
              return (
                <button
                  key={`${x.card.mediaType}-${x.card.mediaId}`}
                  type="button"
                  className={cn(i === current && s.cur, i === current && auto && s.run)}
                  aria-label={x.card.title}
                  title={x.card.title}
                  aria-current={i === current}
                  onClick={() => (i === current ? router.push(workHref(x.card.mediaType, x.card.mediaId)) : setCurrent(i))}
                >
                  {thumb && <img {...imageAttrs(thumb, SIZES.thumb)} alt="" loading="lazy" decoding="async" fetchPriority="low" />}
                </button>
              );
            })}
          </div>
        )}
      </div>
    </section>
  );
}
