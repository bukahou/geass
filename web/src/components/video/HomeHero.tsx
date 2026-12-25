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
 *   从首帧起就是同样大小的占位 (脚本接手之前靠 bootMarks 写的标记), 接手后画自己的 ——
 *   今天取到过的本机记着 (rememberedFeatured), 直接画; 没有就等接口。
 * ⭐ 后台取回的新阵容换上去时, 正在看的那一部还在里面就不动它, 不在了才淡入新的第一部。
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
import { recallFeatured, rememberFeatured } from "./rememberedFeatured";
import s from "./HomeHero.module.css";

const AUTO_MS = 6000;

export function HomeHero({ seed }: { seed?: Seed<FeaturedItem[]> }) {
  const authed = useAuthStore((st) => st.isAuthenticated);
  const userId = useAuthStore((st) => st.user?.id);
  // 登录状态、账号一变就整块换掉、各取各的
  return authed ? <MemberLineup key={`member-${userId}`} userId={userId} /> : <Lineup key="visitor" load={() => fetchFeatured()} seed={seed} visitorOnly={!!seed} />;
}

/** 登录的人: 先画本机记着的今天那一份, 同时照样取最新的 */
function MemberLineup({ userId }: { userId?: string }) {
  const [remembered] = useState(() => (userId ? recallFeatured(userId) : null));
  const load = async () => {
    const items = await fetchFeatured();
    // 等的时候退出了登录: 不再记
    if (userId && useAuthStore.getState().user?.id === userId) rememberFeatured(userId, items);
    return items;
  };
  // takenAt 0 = 不算新鲜: 只是先画着, 总要再取
  return <Lineup load={load} seed={remembered ? { data: remembered, takenAt: 0 } : undefined} />;
}

function Lineup({ load, seed, visitorOnly = false }: { load: () => Promise<FeaturedItem[]>; seed?: Seed<FeaturedItem[]>; visitorOnly?: boolean }) {
  const { state, reload } = useSection(load, 0, seed);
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
  return <Billboard items={state.data} visitorOnly={visitorOnly} />;
}

const workKey = (card: MediaCard) => `${card.mediaType}-${card.mediaId}`;
/** 同一部的图换过地址也算换了一张 */
const sameBackdrop = (a: MediaCard | null, b: MediaCard) => !!a && workKey(a) === workKey(b) && a.backdropUrl === b.backdropUrl && a.coverUrl === b.coverUrl;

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
  // 记的是哪一部, 不是第几张: 后台换来的阵容张数、次序都可能不同
  const [picked, setPicked] = useState(() => workKey(items[0].card));
  const [hover, setHover] = useState(false);
  const [hidden, setHidden] = useState(false);
  const n = items.length;
  const current = Math.max(0, items.findIndex((x) => workKey(x.card) === picked));
  const it = items[current];
  const c = it.card;
  const shown = workKey(c);
  // 计时器到点时看的是那一刻的阵容; 后台换来一份时这一张的 6 秒接着算, 不重来
  const latestItems = useRef(items);
  useEffect(() => {
    latestItems.current = items;
  }, [items]);

  // 两层底图交替: 新的一层淡入、旧的淡出
  const [layers, setLayers] = useState<[MediaCard | null, MediaCard | null]>([c, null]);
  const [front, setFront] = useState(0);
  const frontRef = useRef(0);
  const shownRef = useRef(c);
  useEffect(() => {
    // 已经在前面那一层上 (第一张, 或换了阵容但还是这一部): 不用再淡入一遍
    if (sameBackdrop(shownRef.current, c)) return;
    shownRef.current = c;
    const next = 1 - frontRef.current;
    frontRef.current = next;
    setLayers((l) => (next === 0 ? [c, l[1]] : [l[0], c]));
    setFront(next);
  }, [c]);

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
    const id = window.setTimeout(() => {
      const list = latestItems.current;
      const at = list.findIndex((x) => workKey(x.card) === shown);
      setPicked(workKey(list[(at + 1) % list.length].card));
    }, AUTO_MS);
    return () => window.clearTimeout(id);
  }, [auto, shown]);

  const meta = cardSubtitleParts(c, tb).map((x) => x.text);

  return (
    <section className={s.bb} data-visitor={visitorOnly || undefined} aria-label={t("featured")} onMouseEnter={() => setHover(true)} onMouseLeave={() => setHover(false)}>
      {c.coverUrl && <img key={`amb-${shown}`} {...imageAttrs(c.coverUrl, SIZES.thumb)} alt="" aria-hidden loading="lazy" decoding="async" fetchPriority="low" className={s.amb} />}
      {layers.map((card, i) => card && <Backdrop key={`${i}-${workKey(card)}`} card={card} on={i === front} />)}
      <div className={s.in}>
        <div className={s.tx} key={shown}>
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
                  onClick={() => (i === current ? router.push(workHref(x.card.mediaType, x.card.mediaId)) : setPicked(workKey(x.card)))}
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
