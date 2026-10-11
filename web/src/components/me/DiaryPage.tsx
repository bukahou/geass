"use client";

/**
 * 日记 (/me/diary?month=YYYY-MM) —— 我看过什么, 按月。真理源: 设计稿 (整站验收, 用户 2026-10-11 裁定照设计稿)。
 *
 *     日记                          [2026 年 08 月] [2026 年 09 月] [2026 年 10 月]
 *     [ 7 部作品 ] [ 9 集 ] [ 1 小时 14 分 ] [ 2 天连续 ]
 *     日 一 二 三 四 五 六
 *     ▢ ▢ [▣▣ 2 部] ▢ …                     ← 有记录的格子: 当天作品的小封面 (最多 3 张) + 「N 部」
 *     9 月 8 日 周二 · 1 集 · 1 分钟          ← 按日期正序
 *        [封面] 棺姬嘉依卡  动漫 · EP 01–04  1 小时 32 分
 *
 * ⭐ 聚合 (按天分组、合计、连续天数) 全在后端 history 服务; 前端只排版。
 * ⭐ 月份按 JST 切 —— 与后端按 JST 切日同一口径, 人在国外时日期也不会错一天。
 * ⚠️ 后端只返回【有记录的天】, 日历里没记录的格子是前端补的空格 (那是排版, 不是数据)。
 */
import Link from "next/link";
import { Suspense } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { getDiary, getDiarySummary } from "@/api/v2/generated/diary/diary";
import type { DiaryDay, DiaryEntry, DiarySummary } from "@/api/v2/generated/model";
import { DeskCover, ScopeChip, SectionEmpty, SectionFailure, coverAspect, useMediaTypeLabel, useSection } from "@/components/desk";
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

  // 上月 / 本月 / 下月; ⛔ 不能翻到未来的月份 —— 那里必然是空的
  const pills = [shiftMonth(month, -1), month, shiftMonth(month, 1)].filter((x) => x <= now);
  return (
    <>
      <PageHeader
        title={t("links.diary")}
        actions={
          <span className="flex flex-wrap justify-end gap-1.5">
            {pills.map((x) => {
              const [py, pm] = x.split("-").map(Number);
              return (
                <ScopeChip key={x} selected={x === month} onClick={() => go(x)}>
                  {t("diary.monthPill", { y: py, m: String(pm).padStart(2, "0") })}
                </ScopeChip>
              );
            })}
          </span>
        }
      />
      <div className="mx-auto flex w-full max-w-[1100px] flex-col gap-6 px-4 py-6 min-[900px]:px-8">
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
      {summary.state.status === "loaded" && <Summary s={summary.state.data} />}
      {days.state.status === "loading" && <div className="skeleton h-80 rounded-card" aria-busy="true" />}
      {days.state.status === "loaded" && <Calendar month={month} days={days.state.data} />}

      <section className="flex flex-col gap-6">
        {days.state.status === "failed" && <SectionFailure onRetry={days.reload} />}
        {days.state.status === "loaded" &&
          (days.state.data.length === 0 ? (
            <SectionEmpty>{t("diary.empty")}</SectionEmpty>
          ) : (
            [...days.state.data]
              .sort((a, b) => (a.date < b.date ? -1 : 1)) // 按日期正序 (设计稿; 展示顺序)
              .map((d) => <DayBlock key={d.date} day={d} />)
          ))}
      </section>
    </>
  );
}

function Summary({ s }: { s: DiarySummary }) {
  const t = useTranslations("me");
  const tw = useTranslations("work");
  const stats: [string, string][] = [
    [String(s.titles), t("diary.titles")],
    [String(s.episodes), t("diary.episodes")],
    [formatDuration(s.seconds, tw) ?? "0", t("diary.time")],
    [String(s.streakDays), t("diary.streak")],
  ];
  return (
    <section className="flex flex-col gap-2">
      <dl className="grid grid-cols-2 gap-3 min-[600px]:grid-cols-4">
        {stats.map(([v, label]) => (
          <div key={label} className="lift flex flex-col gap-0.5 rounded-card border-[0.5px] border-line bg-raised px-4 py-3.5">
            <dt className="order-2 text-caption text-faint">{label}</dt>
            <dd className="order-1 font-serif text-stat font-black text-ink">{v}</dd>
          </div>
        ))}
      </dl>
      {s.busiestDate && s.busiestEpisodes ? (
        <p className="text-caption text-muted">{t("diary.busiest", { date: s.busiestDate.slice(5).replace("-", "/"), n: s.busiestEpisodes })}</p>
      ) : null}
    </section>
  );
}

/**
 * 日历: 一周从周日开始 (设计稿); 有记录的格子放当天作品的小封面 (最多 3 张) + 「N 部」。
 * ⚠️ 后端只返回有记录的天, 没记录的格子是前端补的空格 (排版, 不是数据)。手机上格子窄, 只留「N 部」。
 */
function Calendar({ month, days }: { month: string; days: DiaryDay[] }) {
  const t = useTranslations("me.diary");
  const [y, m] = month.split("-").map(Number);
  const daysInMonth = new Date(Date.UTC(y, m, 0)).getUTCDate();
  const firstWeekday = new Date(Date.UTC(y, m - 1, 1)).getUTCDay(); // 周日 = 0
  const byDate = new Map(days.map((d) => [d.date, d]));
  const cells: (number | null)[] = [...Array(firstWeekday).fill(null), ...Array.from({ length: daysInMonth }, (_, i) => i + 1)];

  return (
    <div className="grid grid-cols-7 gap-1.5">
      {(["sun", "mon", "tue", "wed", "thu", "fri", "sat"] as const).map((w) => (
        <span key={w} className="pb-0.5 text-center text-card-sub text-faint">
          {t(`weekday.${w}`)}
        </span>
      ))}
      {cells.map((day, i) => {
        if (day === null) return <span key={`pad-${i}`} />;
        const date = `${month}-${String(day).padStart(2, "0")}`;
        const d = byDate.get(date);
        return (
          <div
            key={date}
            title={d ? t("dayTitle", { date: `${m}/${day}`, n: d.episodes }) : undefined}
            className={cn(
              "flex min-h-[60px] flex-col gap-1 rounded-panel border-[0.5px] bg-raised p-1.5 text-card-sub min-[700px]:min-h-[84px]",
              d ? "border-accent" : "border-hairline",
            )}
          >
            <span className="font-mono text-numeric text-faint">{day}</span>
            {d && (
              <>
                <span className="hidden gap-[3px] min-[700px]:flex">
                  {d.entries.slice(0, 3).map((e, k) => (
                    <span key={k} className="w-[22px] overflow-hidden rounded-[3px] bg-sunken">
                      <DeskCover url={e.card?.coverUrl ?? ""} aspect={2 / 3} alt="" />
                    </span>
                  ))}
                </span>
                <span className="text-ink">{t("titlesN", { n: d.entries.length })}</span>
              </>
            )}
          </div>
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
  const typeLabel = useMediaTypeLabel();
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
          <span className="truncate text-card-sub text-faint">{typeLabel(entry.mediaType)} · {ep}</span>
        </span>
        <span className="font-mono text-numeric text-faint">{formatDuration(entry.seconds, tw)}</span>
      </Link>
    </li>
  );
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}
