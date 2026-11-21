"use client";

/**
 * 视频首页首屏 (B 站式): 左 轮播 · 右 继续观看 4 张竖版海报。
 *
 * 轮播 = 今天一部 (/browse/today, 访客也有) + 各类最新加入 (/browse/library 的 recentCards[0]); 简介按需取 /detail。
 *   6 秒自动切换, 悬停暂停; 圆点左下、方形箭头右下; 背景 = 当前作品封面的模糊放大。
 * 右侧 = /me/continue (服务端已过滤私密类型) → 不足用 /me/updates (在追有新集) → 再不足用各类最新。
 *   每张标来源 (继续 / 在追 / 新入库); 公开资源都是竖版海报, ⛔ 不裁成横图 (用户 2026-10-10 指出过)。
 * 访客 (免登录浏览): 不打 /me/*, 轮播 = 今天一部 (按日期挑) + 各类最新, 右侧标题换成「新入库」且不放历史链接。
 */
import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { ChevronLeft, ChevronRight, Play } from "lucide-react";
import { getLibraryOverview, getToday } from "@/api/v2/generated/browse/browse";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import { listContinueWatching, listUpdates } from "@/api/v2/generated/me/me";
import type { MediaCard } from "@/api/v2/generated/model";
import { DeskCover, SectionFailure, coverAspect, useMediaTypeLabel, useReducedMotion, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { videoDomain } from "@/components/browse/domains";
import { relativeDay } from "./time";
import { useAuthStore } from "@/store/authStore";

type Slide = { eyebrow: string; card: MediaCard };
type Pick = { card: MediaCard; source: "continue" | "follow" | "recent"; progress?: number; line?: string; badge?: string };

export function HomeHero() {
  const t = useTranslations("home");
  const vt = useTranslations("video");
  const locale = useLocale();
  const typeLabel = useMediaTypeLabel();
  const authed = useAuthStore((s) => s.isAuthenticated);
  const { state, reload } = useSection(async () => {
    // ⭐ 访客没有"我": 个人的两处不打 (打了也是 401); 今天一部访客也能取
    const mine = <T,>(f: () => Promise<T>) => (authed ? f().catch(() => null) : Promise.resolve(null));
    const [today, overview, cont, upd] = await Promise.all([
      getToday().catch(() => null),
      getLibraryOverview().catch(() => null),
      mine(() => listContinueWatching({ limit: 12 })),
      mine(() => listUpdates({ limit: 8 })),
    ]);
    // ⚠️ 轮播只来自这两处: 两处都取不到 ⇒ 当作失败给重试 (G-03), ⛔ 不让骨架一直转下去
    if (!today && !overview) throw new Error("首屏数据取不到");
    const recent = (m: string) => overview?.sections?.find((s) => s.mediaType === m)?.recentCards ?? [];
    const slides: Slide[] = [];
    if (today?.video) slides.push({ eyebrow: today.reason || t("today"), card: today.video });
    for (const s of videoDomain.types) {
      const c = recent(s.mediaType)[0];
      if (c && !slides.some((x) => x.card.mediaType === c.mediaType && x.card.mediaId === c.mediaId))
        slides.push({ eyebrow: t("newest", { type: typeLabel(s.mediaType) }), card: c });
    }
    const picks: Pick[] = [];
    const seen = new Set<string>();
    const add = (p: Pick) => {
      const k = `${p.card.mediaType}-${p.card.mediaId}`;
      if (seen.has(k) || picks.length >= 4) return;
      seen.add(k);
      picks.push(p);
    };
    for (const s of cont?.items ?? [])
      if (s.card)
        add({ card: s.card, source: "continue", progress: s.progressPercent, line: [s.episode ? t("watchedEp", { ep: String(s.episode).padStart(2, "0") }) : "", relativeDay(s.playedAt, new Date(), locale, vt)].filter(Boolean).join(" · ") });
    // ⚠️ watchedUnknown: 这次取不到看到第几集, newEpisodes / watchedEpisode 不可信 —— 只说更新到第几集
    for (const u of upd?.items ?? [])
      add(
        u.watchedUnknown
          ? { card: u.card, source: "follow", badge: t("updatedToOnly", { latest: u.latestEpisode }) }
          : { card: u.card, source: "follow", badge: t("newEps", { n: u.newEpisodes }), line: t("updatedTo", { latest: u.latestEpisode, watched: u.watchedEpisode }) },
      );
    for (const s of videoDomain.types) for (const c of recent(s.mediaType).slice(1, 4)) add({ card: c, source: "recent" });
    return { slides, picks };
  }, authed ? 1 : 0);
  const data = state.status === "loaded" ? state.data : null;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;

  return (
    <section className="home-first" aria-label={t("first")}>
      <Carousel slides={data?.slides ?? []} loading={state.status === "loading"} />
      <div className="first-side">
        <header className="flex items-baseline">
          <h2 className="font-serif text-section font-extrabold text-ink">{authed ? vt("continue.title") : t("latestSide")}</h2>
          <span className="flex-1" />
          {authed && (
            <Link href="/me/history" className="text-more text-accent-text hover:underline">
              {vt("continue.history")}
            </Link>
          )}
        </header>
        <div className="first-cards">
          {(data?.picks ?? []).map((p) => (
            <Link key={`${p.card.mediaType}-${p.card.mediaId}`} href={workHref(p.card.mediaType, p.card.mediaId, { play: p.source === "continue" })} className="group flex min-w-0 flex-col gap-1.5">
              <div className="relative">
                <DeskCover url={p.card.coverUrl} aspect={coverAspect(p.card.mediaType)} alt={p.card.title} />
                <span className="absolute right-1.5 top-1.5 rounded bg-black/55 px-1.5 py-0.5 text-card-sub text-white">{t(`source.${p.source}`)}</span>
                {p.badge && <span className="absolute left-1.5 top-1.5 rounded bg-accent px-1.5 py-0.5 text-card-sub font-semibold text-white">{p.badge}</span>}
                {p.progress != null && (
                  <div className="absolute inset-x-0 bottom-0 h-[3px] overflow-hidden rounded-b-cover bg-white/30">
                    <div className="h-full bg-accent" style={{ width: `${Math.min(Math.max(p.progress, 0), 100)}%` }} />
                  </div>
                )}
              </div>
              <span className="truncate text-card-title font-medium text-ink group-hover:text-accent-text">{p.card.title}</span>
              <span className="truncate text-card-sub text-accent-text">{p.line || " "}</span>
            </Link>
          ))}
        </div>
      </div>
    </section>
  );
}

function Carousel({ slides, loading }: { slides: Slide[]; loading: boolean }) {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const [i, setI] = useState(0);
  const [paused, setPaused] = useState(false);
  const descs = useRef(new Map<string, string>());
  const [, bump] = useState(0);
  const n = slides.length;
  const go = useCallback((k: number) => n && setI(((k % n) + n) % n), [n]);

  // ⚠️ 减少动态效果时不自动翻页 (G-06): 用户手动点圆点 / 箭头照常切
  const reducedMotion = useReducedMotion();
  useEffect(() => {
    if (!n || paused || reducedMotion) return;
    const id = setInterval(() => setI((x) => (x + 1) % n), 6000);
    return () => clearInterval(id);
  }, [n, paused, reducedMotion]);

  const cur = slides[i]?.card;
  // 简介按需取, 取过的记住 (切回来不重取)
  useEffect(() => {
    if (!cur) return;
    const k = `${cur.mediaType}/${cur.mediaId}`;
    if (descs.current.has(k)) return;
    descs.current.set(k, "");
    getMediaDetail(cur.mediaType, cur.mediaId)
      .then((d) => (descs.current.set(k, d?.description ?? ""), bump((x) => x + 1)))
      .catch(() => {});
  }, [cur]);

  if (!cur) return loading ? <div className="hero-carousel skeleton" /> : null;
  const tall = coverAspect(cur.mediaType) < 1;
  const meta = [typeLabel(cur.mediaType), cur.year, cur.totalEpisodes && cur.totalEpisodes > 1 ? t("eps", { n: cur.totalEpisodes }) : null, cur.isCompleted == null ? null : cur.isCompleted ? t("completed") : t("airing"), cur.rating ? `★ ${cur.rating.toFixed(1)}` : null].filter(Boolean).join(" · ");
  const href = workHref(cur.mediaType, cur.mediaId);
  return (
    <div className="hero-carousel lift" onMouseEnter={() => setPaused(true)} onMouseLeave={() => setPaused(false)}>
      <div className="hero-bg" style={{ backgroundImage: cur.coverUrl ? `url("${cur.coverUrl}")` : undefined }} />
      <div className="hero-shade" />
      <div className="hero-body">
        <Link href={href} className={cn("hero-poster", !tall && "wide")}>
          <DeskCover url={cur.coverUrl} aspect={coverAspect(cur.mediaType)} alt={cur.title} />
        </Link>
        <div className="min-w-0">
          <div className="hero-eyebrow">{slides[i].eyebrow}</div>
          <h2 className="hero-title">{cur.title}</h2>
          <div className="hero-meta">{meta}</div>
          <p className="hero-desc">{descs.current.get(`${cur.mediaType}/${cur.mediaId}`)}</p>
          <div className="hero-acts">
            <Link href={workHref(cur.mediaType, cur.mediaId, { play: true })} className="hero-play">
              <Play className="size-4 fill-current" />
              {t("play")}
            </Link>
            <Link href={href} className="hero-more">
              {t("detail")}
            </Link>
          </div>
        </div>
      </div>
      <div className="hero-dots">
        {slides.map((_, k) => (
          <button key={k} type="button" aria-label={t("slide", { n: k + 1 })} className={cn(k === i && "on")} onClick={() => go(k)} />
        ))}
      </div>
      <div className="hero-pagers">
        <button type="button" aria-label={t("prev")} onClick={() => go(i - 1)}>
          <ChevronLeft className="size-4" />
        </button>
        <button type="button" aria-label={t("next")} onClick={() => go(i + 1)}>
          <ChevronRight className="size-4" />
        </button>
      </div>
    </div>
  );
}
