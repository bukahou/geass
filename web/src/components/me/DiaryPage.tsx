"use client";

/**
 * 日记 (/me/diary?month=YYYY-MM) —— 我看过什么, 按月。真理源 (要素): iOS DiaryView。
 *
 *     ‹  2026 年 9 月  ›
 *     12 部 · 48 集 · 31 小时 · 连续 5 天 · 最多的一天 9/28 (9 集)
 *     一 二 三 四 五 六 日
 *     ▢ ▢ ▦ ▦ ▢ ▩ ▢ …                         ← 热力格子: 当天看了几集 (琥珀深浅)
 *     9 月 28 日 周日 · 9 集 · 4 小时
 *        [封面] 棺姬嘉依卡  EP 01–04  1 小时 32 分
 *
 * ⭐ 聚合 (按天分组、合计、连续天数) 全在后端 history 服务; 前端只排版。
 * ⭐ 月份按 JST 切 —— 与后端按 JST 切日同一口径, 人在国外时日期也不会错一天。
 * ⚠️ 后端只返回【有记录的天】, 日历里没记录的格子是前端补的空格 (那是排版, 不是数据)。
 */
import Link from "next/link";
import { Suspense } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { getDiary, getDiarySummary } from "@/api/v2/generated/diary/diary";
import type { DiaryDay, DiaryEntry, DiarySummary } from "@/api/v2/generated/model";
import { DeskCover, SectionEmpty, SectionFailure, coverAspect, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { PageHeader } from "@/components/shell/PageHeader";
import { workHref } from "@/components/shell/routes";
import { formatDuration } from "@/components/work/format";

const TZ = "Asia/Tokyo";

/** JST 下的当月 "YYYY-MM" */
function currentMonth(): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: TZ, year: "numeric", month: "2-digit" }).format(new Date()).slice(0, 7);
}
function shiftMonth(month: string, delta: number): string {
  const [y, m] = month.split("-").map(Number);
  const d = new Date(Date.UTC(y, m - 1 + delta, 1));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`;
}
function validMonth(raw: string | null): string | null {
  return raw && /^\d{4}-(0[1-9]|1[0-2])$/.test(raw) ? raw : null;
}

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
  const now = currentMonth();
  const month = validMonth(useSearchParams().get("month")) ?? now;
  const [y, m] = month.split("-").map(Number);
  const go = (next: string) => router.push(next === now ? pathname : `${pathname}?month=${next}`, { scroll: false });

  return (
    <>
      <PageHeader title={t("links.diary")} />
      <div className="mx-auto flex w-full max-w-[900px] flex-col gap-8 px-4 py-6 min-[900px]:px-8">
        <div className="flex items-center justify-center gap-4">
          <button type="button" onClick={() => go(shiftMonth(month, -1))} aria-label={t("diary.prev")} className="rounded-full p-2 text-muted hover:bg-sunken hover:text-ink">
            <ChevronLeft className="size-5" />
          </button>
          <span className="min-w-40 text-center font-serif text-section font-extrabold text-ink">{t("diary.month", { y, m })}</span>
          {/* ⛔ 不能翻到未来的月份 —— 那里必然是空的 */}
          <button
            type="button"
            onClick={() => go(shiftMonth(month, 1))}
            disabled={month >= now}
            aria-label={t("diary.next")}
            className="rounded-full p-2 text-muted hover:bg-sunken hover:text-ink disabled:opacity-30"
          >
            <ChevronRight className="size-5" />
          </button>
        </div>
        <MonthView key={month} month={month} />
      </div>
    </>
  );
}

function MonthView({ month }: { month: string }) {
  const t = useTranslations("me");
  const summary = useSection(() => getDiarySummary({ month }));
  const days = useSection(async () => (await getDiary({ month }))?.days ?? []);

  return (
    <>
      {summary.state.status === "failed" && <SectionFailure onRetry={summary.reload} />}
      {summary.state.status === "loading" && <div className="skeleton h-48 rounded-card" aria-busy="true" />}
      {summary.state.status === "loaded" && <Summary month={month} s={summary.state.data} />}

      <section className="flex flex-col gap-6">
        {days.state.status === "failed" && <SectionFailure onRetry={days.reload} />}
        {days.state.status === "loaded" &&
          (days.state.data.length === 0 ? (
            <SectionEmpty>{t("diary.empty")}</SectionEmpty>
          ) : (
            [...days.state.data]
              .sort((a, b) => (a.date < b.date ? 1 : -1)) // 最近的一天在最上面 (展示顺序)
              .map((d) => <DayBlock key={d.date} day={d} />)
          ))}
      </section>
    </>
  );
}

function Summary({ month, s }: { month: string; s: DiarySummary }) {
  const t = useTranslations("me");
  const tw = useTranslations("work");
  const stats: [string, string][] = [
    [String(s.titles), t("diary.titles")],
    [String(s.episodes), t("diary.episodes")],
    [formatDuration(s.seconds, tw) ?? "0", t("diary.time")],
    [String(s.streakDays), t("diary.streak")],
  ];
  return (
    <section className="flex flex-col gap-5 rounded-card border-[0.5px] border-line bg-raised p-5">
      <dl className="grid grid-cols-2 gap-4 min-[600px]:grid-cols-4">
        {stats.map(([v, label]) => (
          <div key={label} className="flex flex-col gap-0.5">
            <dt className="order-2 text-caption text-muted">{label}</dt>
            <dd className="order-1 font-serif text-stat font-black text-ink">{v}</dd>
          </div>
        ))}
      </dl>
      {s.busiestDate && s.busiestEpisodes ? (
        <p className="text-caption text-muted">{t("diary.busiest", { date: s.busiestDate.slice(5).replace("-", "/"), n: s.busiestEpisodes })}</p>
      ) : null}
      <Heatmap month={month} counts={new Map(s.days.map((d) => [d.date, d.episodes]))} />
    </section>
  );
}

/** 热力日历: 一周从周一开始; 没记录的日子是空格 (前端排版) */
function Heatmap({ month, counts }: { month: string; counts: Map<string, number> }) {
  const t = useTranslations("me.diary");
  const [y, m] = month.split("-").map(Number);
  const daysInMonth = new Date(Date.UTC(y, m, 0)).getUTCDate();
  const firstWeekday = (new Date(Date.UTC(y, m - 1, 1)).getUTCDay() + 6) % 7; // 周一 = 0
  const max = Math.max(1, ...counts.values());
  const cells: (number | null)[] = [...Array(firstWeekday).fill(null), ...Array.from({ length: daysInMonth }, (_, i) => i + 1)];

  return (
    <div className="grid grid-cols-7 gap-1.5">
      {(["mon", "tue", "wed", "thu", "fri", "sat", "sun"] as const).map((w) => (
        <span key={w} className="text-center text-card-sub text-faint">
          {t(`weekday.${w}`)}
        </span>
      ))}
      {cells.map((day, i) => {
        if (day === null) return <span key={`pad-${i}`} />;
        const date = `${month}-${String(day).padStart(2, "0")}`;
        const n = counts.get(date) ?? 0;
        // 4 档深浅: 0 / 少 / 中 / 多 (相对本月最多的一天)
        const level = n === 0 ? 0 : n / max <= 0.34 ? 1 : n / max <= 0.67 ? 2 : 3;
        return (
          <span
            key={date}
            title={n ? t("dayTitle", { date: `${m}/${day}`, n }) : `${m}/${day}`}
            className={cn(
              "flex aspect-square items-center justify-center rounded-md font-mono text-numeric",
              level === 0 && "bg-sunken text-faint",
              level === 1 && "bg-accent-soft text-accent-text",
              level === 2 && "bg-accent/60 text-cta-ink",
              level === 3 && "bg-accent text-cta-ink",
            )}
          >
            {day}
          </span>
        );
      })}
    </div>
  );
}

function DayBlock({ day }: { day: DiaryDay }) {
  const t = useTranslations("me.diary");
  const tw = useTranslations("work");
  const locale = useLocale();
  const [y, m, d] = day.date.split("-").map(Number);
  const weekday = new Intl.DateTimeFormat(locale === "ja" ? "ja-JP" : "zh-CN", { weekday: "short", timeZone: "UTC" }).format(new Date(Date.UTC(y, m - 1, d)));
  const head = [t("dayHead", { m, d }) + ` ${weekday}`, t("episodesN", { n: day.episodes }), formatDuration(day.seconds, tw)].filter(Boolean);
  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-row-title font-semibold text-ink">{head.join(" · ")}</h3>
      <ul className="flex flex-col">
        {day.entries.map((e, i) => (
          <DiaryRow key={`${e.mediaType}-${e.mediaId}-${i}`} entry={e} />
        ))}
      </ul>
    </div>
  );
}

function DiaryRow({ entry }: { entry: DiaryEntry }) {
  const tw = useTranslations("work");
  const card = entry.card;
  const ep = entry.episodeFrom === entry.episodeTo ? `EP ${pad(entry.episodeFrom)}` : `EP ${pad(entry.episodeFrom)}–${pad(entry.episodeTo)}`;
  return (
    <li>
      <Link
        href={workHref(entry.mediaType, entry.mediaId)}
        className="grid grid-cols-[auto_1fr_auto] items-center gap-3 border-b-[0.5px] border-hairline px-2 py-2 hover:bg-sunken"
      >
        {/* 缩略图按封面原比例 (B7-06) */}
        <span className={coverAspect(entry.mediaType) > 1 ? "w-24" : "w-12"}>
          <DeskCover url={card?.coverUrl ?? ""} aspect={coverAspect(entry.mediaType)} alt="" />
        </span>
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-row-title text-ink">{card?.title ?? "—"}</span>
          <span className="font-mono text-numeric text-faint">{ep}</span>
        </span>
        <span className="font-mono text-numeric text-faint">{formatDuration(entry.seconds, tw)}</span>
      </Link>
    </li>
  );
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}
