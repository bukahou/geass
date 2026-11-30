"use client";

/**
 * 首页主打位: 今日一影 + 各类新入库 (阵容与简介都由后端 /browse/featured 给, 前端只按顺序摆)。
 *
 *   ● 今日一影                         ┌──┐┐┐┐┐┐
 *   窃听风云                            │封││││││  ← 一叠海报, 点后面的换到前面
 *   ★ 6.9 · 2009 · 100 分钟             │面││││││    点最前面那张进作品页
 *   简介三行…                           └──┘┘┘┘┘┘
 *   [▶ 播放] [详情]   ━ • • • • • •
 *
 * ⭐ 背景是当前这部的封面放大模糊 (两层交替淡入, 换片时不闪)。
 * ⭐ 每 6 秒换下一部; 鼠标停在上面、页面在后台、或系统要求减少动效时不换。
 * ⭐ 访客与登录用户都有 (今日一影登录用户按人挑, 访客按日期挑 —— 后端的事)。
 */
import { useEffect, useRef, useState, type CSSProperties } from "react";
import { useRouter } from "next/navigation";
import { Play, Star } from "lucide-react";
import { useTranslations } from "next-intl";
import { getFeatured } from "@/api/v2/generated/browse/browse";
import type { FeaturedItem } from "@/api/v2/generated/model";
import { Badge, Button, SectionFailure, useMediaTypeLabel, useReducedMotion, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { formatDuration } from "@/components/work/format";
import s from "./Home.module.css";

const AUTO_MS = 6000;

export function HomeHero() {
  const authed = useAuthStore((st) => st.isAuthenticated);
  // 登录状态一变就重取: 登录用户的「今日一影」按人挑
  const { state, reload } = useSection(async () => (await getFeatured())?.items ?? [], authed ? 1 : 0);
  if (state.status === "loading") return <div className={cn(s.hero, s.heroSk)} aria-busy="true" />;
  if (state.status === "failed")
    return (
      <div className={s.hero}>
        <SectionFailure onRetry={reload} />
      </div>
    );
  if (state.data.length === 0) return null;
  return <Deck items={state.data} />;
}

function Deck({ items }: { items: FeaturedItem[] }) {
  const t = useTranslations("home");
  const tw = useTranslations("work");
  const typeLabel = useMediaTypeLabel();
  const reduced = useReducedMotion();
  const router = useRouter();
  const [current, setCurrent] = useState(0);
  const hovering = useRef(false);
  const n = items.length;

  // 两层氛围光交替: 新的一层淡入、旧的淡出
  const [layers, setLayers] = useState<[string, string]>([items[0].card.coverUrl, ""]);
  const [front, setFront] = useState(0);
  const frontRef = useRef(0);
  useEffect(() => {
    const url = items[current].card.coverUrl;
    const next = 1 - frontRef.current;
    frontRef.current = next;
    setLayers((l) => (next === 0 ? [url, l[1]] : [l[0], url]));
    setFront(next);
  }, [current, items]);

  useEffect(() => {
    if (reduced || n < 2) return;
    const id = window.setInterval(() => {
      if (!document.hidden && !hovering.current) setCurrent((c) => (c + 1) % n);
    }, AUTO_MS);
    return () => window.clearInterval(id);
  }, [reduced, n]);

  const it = items[current];
  const c = it.card;
  const length = c.mediaType === "movie" ? formatDuration(c.durationSeconds, tw) : c.totalEpisodes ? t("eps", { n: c.totalEpisodes }) : null;
  const meta = [c.year ? String(c.year) : null, length, typeLabel(c.mediaType)].filter(Boolean) as string[];

  return (
    <section className={s.hero} aria-label={t("featured")} onMouseEnter={() => (hovering.current = true)} onMouseLeave={() => (hovering.current = false)}>
      {layers.map((url, i) => (
        <div key={i} className={cn(s.amb, i === front && url && s.ambOn)} style={url ? { backgroundImage: `url("${url}")` } : undefined} aria-hidden />
      ))}
      <div className={s.heroIn}>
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
              <span key={m} style={{ display: "contents" }}>
                {(i > 0 || c.rating) && <i className={s.sep} aria-hidden />}
                <span>{m}</span>
              </span>
            ))}
          </div>
          {c.description && <p className={s.desc}>{c.description}</p>}
          <div className={s.acts}>
            <Button variant="pri" href={workHref(c.mediaType, c.mediaId, { play: true })}>
              <Play fill="currentColor" strokeWidth={0} />
              {t("play")}
            </Button>
            <Button href={workHref(c.mediaType, c.mediaId)}>{t("detail")}</Button>
          </div>
          {n > 1 && (
            <div className={s.dots}>
              {items.map((x, i) => (
                <button key={`${x.card.mediaType}-${x.card.mediaId}`} type="button" aria-label={t("slide", { n: i + 1 })} aria-current={i === current} onClick={() => setCurrent(i)} />
              ))}
            </div>
          )}
        </div>
        <div className={s.deck}>
          {items.map((x, i) => {
            const k = (i - current + n) % n;
            return (
              <button
                key={`${x.card.mediaType}-${x.card.mediaId}`}
                type="button"
                className={cn(s.dk, k > 4 && s.far)}
                style={{ "--k": k } as CSSProperties}
                aria-label={x.card.title}
                onClick={() => (k === 0 ? router.push(workHref(x.card.mediaType, x.card.mediaId)) : setCurrent(i))}
              >
                {x.card.coverUrl && <img src={x.card.coverUrl} alt="" />}
                {x.kind === "today" && (
                  <span className={s.dkBadge}>
                    <Badge tone="ac">{t("todayShort")}</Badge>
                  </span>
                )}
              </button>
            );
          })}
        </div>
      </div>
    </section>
  );
}
