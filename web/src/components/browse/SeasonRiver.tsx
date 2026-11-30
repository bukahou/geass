"use client";

/**
 * 动漫「按季度」—— 往下滚就是往回翻时间 (/browse/anime/by-season 的连续游标, 新到旧)。
 *
 *   2026          [  ][  ][  ][  ][  ]        ┌ 跳到季度 ┐
 *   ● 夏季        [  ][  ][  ]                │ 冬春夏秋 │
 *   7 – 9 月 · 10 部                           │ 2026 ●●● │
 *   ─────────────────────────────────         │ 2025 ●●●●│
 *   2026  ● 春季 …                             └─────────┘
 *
 * ⭐ 每项自带 year / season, 这里按连续的同一季分段, ⛔ 不重排。每季几部取自季度清单 (后端一条 GROUP BY),
 *   ⛔ 不拿已加载的张数充数 (一季可能跨两页)。
 * ⭐ 右侧「跳到季度」: 已经加载到的直接滚过去; 还没加载到的进那一季的单独网格 (?season=2024-autumn)。
 * ⭐ 四季色只用在这里与季度标题上。
 */
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { listAnimeAcrossSeasons, listAnimeSeasons } from "@/api/v2/generated/browse/browse";
import type { AnimeSeasonCard, Season } from "@/api/v2/generated/model";
import { SectionEmpty, SectionFailure, smoothOrInstant, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { SEASONS, SEASON_COLOR, useSeasonName } from "@/components/video/season";
import { CardGrid } from "./CardGrid";
import s from "./Season.module.css";

const PAGE = 40;
type Status = "loading" | "idle" | "failed" | "done";

export const seasonKey = (year: number, season: Season) => `${year}-${season}`;

export function SeasonRiver({ seasonHref }: { seasonHref: (year: number, season: Season) => string }) {
  const t = useTranslations("browse");
  const seasonName = useSeasonName();
  const router = useRouter();
  const [items, setItems] = useState<AnimeSeasonCard[]>([]);
  const [status, setStatus] = useState<Status>("loading");
  const cursor = useRef<string | undefined>(undefined);
  const inFlight = useRef(false);
  const sentinel = useRef<HTMLDivElement>(null);
  const { state: seasons } = useSection(async () => (await listAnimeSeasons())?.items ?? []);

  const fetchNext = async () => {
    if (inFlight.current) return;
    inFlight.current = true;
    setStatus("loading");
    try {
      const page = await listAnimeAcrossSeasons({ limit: PAGE, cursor: cursor.current });
      cursor.current = page?.nextCursor ?? undefined;
      setItems((xs) => [...xs, ...(page?.items ?? [])]);
      setStatus(cursor.current ? "idle" : "done");
    } catch {
      setStatus("failed");
    } finally {
      inFlight.current = false;
    }
  };

  useEffect(() => {
    fetchNext();
  }, []);

  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "800px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status]);

  // 连续的同一季分成一段
  const groups = useMemo(() => {
    const out: { year: number; season: Season; cards: AnimeSeasonCard["card"][] }[] = [];
    for (const x of items) {
      const g = out[out.length - 1];
      if (g && g.year === x.year && g.season === x.season) g.cards.push(x.card);
      else out.push({ year: x.year, season: x.season as Season, cards: [x.card] });
    }
    return out;
  }, [items]);

  const counts = seasons.status === "loaded" ? new Map(seasons.data.map((x) => [seasonKey(x.year, x.season as Season), x.count])) : null;
  const years = seasons.status === "loaded" ? [...new Set(seasons.data.map((x) => x.year))] : [];
  const loaded = new Set(groups.map((g) => seasonKey(g.year, g.season)));

  const jump = (year: number, season: Season) => {
    const el = document.getElementById(`season-${seasonKey(year, season)}`);
    if (el) el.scrollIntoView({ behavior: smoothOrInstant(), block: "start" });
    else router.push(seasonHref(year, season));
  };

  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty title={t("grid.empty")} />;

  return (
    <div className={s.river}>
      <div>
        {groups.map((g) => {
          const n = counts?.get(seasonKey(g.year, g.season));
          return (
            <section key={seasonKey(g.year, g.season)} id={`season-${seasonKey(g.year, g.season)}`} className={s.sea}>
              <div className={s.label}>
                <span className={s.y}>{g.year}</span>
                <span className={s.nm}>
                  <i style={{ background: SEASON_COLOR[g.season] }} aria-hidden />
                  {seasonName(g.season)}
                </span>
                <span className={s.m}>{[seasonName(g.season, "months"), n ? t("worksN", { n }) : null].filter(Boolean).join(" · ")}</span>
              </div>
              <CardGrid cards={g.cards} mediaType="anime" />
            </section>
          );
        })}
        {status === "loading" && (
          <section className={s.sea} aria-busy="true">
            <span />
            <CardGrid cards={[]} mediaType="anime" skeleton={10} />
          </section>
        )}
        {status === "failed" && <SectionFailure onRetry={fetchNext} />}
        <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      </div>
      {years.length > 0 && (
        <aside className={s.scrub} aria-label={t("jumpSeason")}>
          <h3>{t("jumpSeason")}</h3>
          <div className={s.lg} aria-hidden>
            <span />
            {SEASONS.map((x) => (
              <span key={x}>{seasonName(x, "short")}</span>
            ))}
          </div>
          {years.map((y) => (
            <div key={y} className={s.yr}>
              <span>{y}</span>
              {SEASONS.map((x) => {
                const has = counts?.has(seasonKey(y, x));
                return (
                  <button
                    key={x}
                    type="button"
                    className={cn(s.dot, has && s.has, groups[0] && groups[0].year === y && groups[0].season === x && s.cur)}
                    style={has ? { background: SEASON_COLOR[x] } : undefined}
                    disabled={!has}
                    title={`${y} ${seasonName(x)}${has ? ` · ${t("worksN", { n: counts?.get(seasonKey(y, x)) ?? 0 })}` : ""}`}
                    aria-label={`${y} ${seasonName(x)}`}
                    onClick={() => has && jump(y, x)}
                    data-loaded={loaded.has(seasonKey(y, x)) || undefined}
                  />
                );
              })}
            </div>
          ))}
        </aside>
      )}
    </div>
  );
}

