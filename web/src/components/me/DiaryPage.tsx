"use client";

/**
 * 日记 (/me/diary?month=YYYY-MM) —— 我看过什么, 按月。
 *
 *   ‹ 2026 年 11 月 ›
 *   [看了几部] [多少集] [花了多久] [连续] [最忙的一天]
 *   日 一 二 三 四 五 六            11 月 23 日 周一 · 8 集
 *   ▢ ▢ ▣ ▢ ▣ …  (颜色深浅 = 当天集数)   20:28 [封面] 作品  第 5 – 6 集  47 分钟
 *
 * ⭐ 聚合 (按天分组、合计、连续天数、最忙的一天) 全在后端 history 服务; 前端只排版。
 *   日历的深浅由接口给的「每天集数」决定 (只是分档上色)。
 * ⭐ 月份按 JST 切 —— 与后端按 JST 切日同一口径。点一天看那天的记录 (默认最近有记录的那天)。
 * ⚠️ 后端只返回【有记录的天】, 日历里没记录的格子是前端补的空格 (排版, 不是数据)。
 */
import Link from "next/link";
import { Suspense, useState } from "react";
import { useRouter, usePathname, useSearchParams } from "next/navigation";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { getDiary, getDiarySummary } from "@/api/v2/generated/diary/diary";
import type { DiaryDay, DiarySummary } from "@/api/v2/generated/model";
import { ASPECT, BlockSkeleton, DeskCover, MissingNote, SectionEmpty, SectionFailure, coverAspect, useMediaTypeLabel, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { formatDuration } from "@/components/work/format";
import { useMeHero } from "./meHero";
import s from "./Diary.module.css";
import page from "./Me.module.css";

const TZ = "Asia/Tokyo";
const WEEK = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"] as const;

/** JST 下的今天 "YYYY-MM-DD" */
function today(): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: TZ, year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date());
}

function shiftMonth(month: string, delta: number): string {
  const [y, m] = month.split("-").map(Number);
  const d = new Date(Date.UTC(y, m - 1 + delta, 1));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`;
}

function validMonth(raw: string | null): string | null {
  return raw && /^\d{4}-(0[1-9]|1[0-2])$/.test(raw) ? raw : null;
}

/** 一天看了几集 → 颜色深浅的档位 (纯展示) */
const level = (episodes: number) => (episodes <= 0 ? 0 : episodes <= 2 ? 1 : episodes <= 4 ? 2 : episodes <= 6 ? 3 : 4);

export function DiaryPage() {
  return (
    <Suspense>
      <DiaryContent />
    </Suspense>
  );
}

function DiaryContent() {
  const t = useTranslations("me");
  const router = useRouter();
  const pathname = usePathname();
  const now = today().slice(0, 7);
  const month = validMonth(useSearchParams().get("month")) ?? now;
  const go = (next: string) => router.push(next === now ? pathname : `${pathname}?month=${next}`, { scroll: false });
  const [y, m] = month.split("-").map(Number);
  return (
    <div className={page.body}>
      <div className={s.month}>
        <button type="button" className={s.arrow} onClick={() => go(shiftMonth(month, -1))} aria-label={t("diary.prevMonth")}>
          <ChevronLeft />
        </button>
        <h2>{t("diary.monthTitle", { y, m })}</h2>
        <button type="button" className={s.arrow} onClick={() => go(shiftMonth(month, 1))} disabled={month >= now} aria-label={t("diary.nextMonth")}>
          <ChevronRight />
        </button>
      </div>
      <MonthView key={month} month={month} />
    </div>
  );
}

function MonthView({ month }: { month: string }) {
  const t = useTranslations("me");
  const summary = useSection(() => getDiarySummary({ month }));
  const days = useSection(async () => {
    const r = await getDiary({ month });
    return { items: r?.days ?? [], missing: r?.missing };
  });
  const [picked, setPicked] = useState<string | null>(null);
  const loadedDays = days.state.status === "loaded" ? days.state.data.items : [];
  const latest = [...loadedDays].sort((a, b) => (a.date < b.date ? 1 : -1))[0]?.date ?? null;
  const pick = picked ?? latest;
  const day = loadedDays.find((d) => d.date === pick);
  const [y, m] = month.split("-").map(Number);
  // 头部: 这个月看了几部、几集; 底图取选中那天最近看的那部
  useMeHero({
    sub: summary.state.status === "loaded" && summary.state.data.episodes > 0 ? t("diary.heroSub", { y, m, titles: summary.state.data.titles, episodes: summary.state.data.episodes }) : undefined,
    feature: day?.entries.find((e) => e.card)?.card ?? null,
  });
  return (
    <>
      {summary.state.status === "failed" && <SectionFailure onRetry={summary.reload} />}
      {summary.state.status === "loading" && <BlockSkeleton height={110} />}
      {summary.state.status === "loaded" && <Tiles s={summary.state.data} />}
      {days.state.status === "loading" && <BlockSkeleton height={360} />}
      {days.state.status === "failed" && <SectionFailure onRetry={days.reload} />}
      {days.state.status === "loaded" && <MissingNote parts={days.state.data.missing} onRetry={days.refill} />}
      {days.state.status === "loaded" && (
          <div className={s.wrap}>
            <div>
              <Calendar month={month} days={loadedDays} pick={pick} onPick={setPicked} />
              <div className={s.legend} aria-hidden>
                <span>{t("diary.less")}</span>
                {[0, 18, 40, 68, 100].map((h) => (
                  <i key={h} style={{ "--hh": h } as React.CSSProperties} />
                ))}
                <span>{t("diary.more")}</span>
                <span>{t("diary.pickHint")}</span>
              </div>
            </div>
            {loadedDays.length === 0 ? (
              <SectionEmpty title={t("diary.empty")} />
            ) : day ? (
              <DayBlock day={day} />
            ) : (
              <p className={s.none}>{t("diary.noneThatDay")}</p>
            )}
          </div>
      )}
    </>
  );
}

function Tiles({ s: sum }: { s: DiarySummary }) {
  const t = useTranslations("me.diary");
  const tw = useTranslations("work");
  const busiest = sum.busiestDate && sum.busiestEpisodes ? sum.busiestDate.slice(5).replace("-", "/") : null;
  const tiles: [string, string, string?][] = [
    [t("titles"), String(sum.titles), t("unitTitles")],
    [t("episodes"), String(sum.episodes), t("unitEpisodes")],
    [t("time"), formatDuration(sum.seconds, tw) ?? "0"],
    [t("streak"), String(sum.streakDays), t("unitDays")],
    [t("busiestDay"), busiest ?? "—", busiest ? t("episodesN", { n: sum.busiestEpisodes ?? 0 }) : undefined],
  ];
  return (
    <dl className={s.tiles}>
      {tiles.map(([label, v, unit]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>
            {v}
            {unit && <small>{unit}</small>}
          </dd>
        </div>
      ))}
    </dl>
  );
}

function Calendar({ month, days, pick, onPick }: { month: string; days: DiaryDay[]; pick: string | null; onPick: (date: string) => void }) {
  const t = useTranslations("me.diary");
  const [y, m] = month.split("-").map(Number);
  const daysInMonth = new Date(Date.UTC(y, m, 0)).getUTCDate();
  const firstWeekday = new Date(Date.UTC(y, m - 1, 1)).getUTCDay(); // 周日 = 0
  const byDate = new Map(days.map((d) => [d.date, d]));
  const now = today();
  return (
    <div className={s.cal}>
      {WEEK.map((w) => (
        <span key={w} className={s.wd}>
          {t(`weekday.${w}`)}
        </span>
      ))}
      {Array.from({ length: firstWeekday }, (_, i) => (
        <span key={`pad-${i}`} />
      ))}
      {Array.from({ length: daysInMonth }, (_, i) => {
        const dd = i + 1;
        const date = `${month}-${String(dd).padStart(2, "0")}`;
        const d = byDate.get(date);
        const future = date > now;
        return (
          <button
            key={date}
            type="button"
            className={cn(s.d, future ? s.future : d && s[`h${level(d.episodes)}` as "h1"], date === now && s.today, date === pick && date !== now && s.pick)}
            disabled={future || !d}
            onClick={() => onPick(date)}
            title={d ? t("dayTitle", { date: `${m}/${dd}`, n: d.episodes }) : undefined}
            aria-pressed={date === pick}
          >
            {dd}
          </button>
        );
      })}
    </div>
  );
}

function DayBlock({ day }: { day: DiaryDay }) {
  const t = useTranslations("me.diary");
  const tw = useTranslations("work");
  const tm = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const locale = useLocale();
  const [y, m, d] = day.date.split("-").map(Number);
  const weekday = new Intl.DateTimeFormat(locale === "ja" ? "ja-JP" : "zh-CN", { weekday: "short", timeZone: "UTC" }).format(new Date(Date.UTC(y, m - 1, d)));
  const clock = (iso?: string) => (iso ? new Intl.DateTimeFormat("en-GB", { timeZone: TZ, hour: "2-digit", minute: "2-digit" }).format(new Date(iso)) : "");
  return (
    <div>
      <h3 className={s.dayH}>
        {t("dayHead", { m, d })}
        <span>{[weekday, t("episodesN", { n: day.episodes }), formatDuration(day.seconds, tw)].filter(Boolean).join(" · ")}</span>
      </h3>
      <ul className={s.entries}>
        {day.entries.map((e, i) => {
          const ep = e.episodeFrom === e.episodeTo ? tm("episode", { ep: e.episodeFrom }) : tm("episodeRange", { from: e.episodeFrom, to: e.episodeTo });
          return (
            <li key={`${e.mediaType}-${e.mediaId}-${i}`}>
              <Link href={workHref(e.mediaType, e.mediaId)}>
                <span className={s.at}>{clock(e.startedAt)}</span>
                <span className={cn(s.thumb, coverAspect(e.mediaType) > ASPECT.square && s.w)}>
                  <DeskCover url={e.card?.coverUrl ?? ""} aspect={coverAspect(e.mediaType)} alt="" />
                </span>
                <span style={{ minWidth: 0 }}>
                  <h4>{e.card?.title ?? "—"}</h4>
                  <p>
                    {typeLabel(e.mediaType)} · {ep}
                  </p>
                </span>
                <span className={s.len}>{formatDuration(e.seconds, tw)}</span>
              </Link>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
