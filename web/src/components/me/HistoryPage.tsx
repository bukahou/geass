"use client";

/**
 * 观看历史 (/me/history) —— 按最近播放倒序, 按天分组 (设计稿: 「9月15日 周二」), 每行带进度与观看时刻。
 *
 * ⭐ 分组只是排版: 后端已按播放时间倒序给出, 前端按 JST 日期切段, ⛔ 不重排。
 *
 * ⭐ 是列表而不是海报网格: 历史要回答"我看到哪了", 进度、集号、时间是主角, 封面是配角。
 * ⭐ 进度与"是否看完"由后端 (history) 算, 前端只画。
 * ⭐ 公开与私密分开 (2026-10-11): /me/history 只有公开 (后端缺省); 私密区的 /private/me/history 带 domain=private。
 *   同一个组件, 只差 domain —— 过滤在后端数据库里做, 分页准确。
 */
import Link from "next/link";
import { Suspense, useEffect, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { listHistory } from "@/api/v2/generated/me/me";
import type { ContentDomain, PlayState } from "@/api/v2/generated/model";
import { DeskCover, SectionEmpty, SectionFailure, coverAspect, useMediaTypeLabel } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";
import { workHref } from "@/components/shell/routes";
import { MeTypeChips, useMeTypes } from "./MeTypeChips";
import { HISTORY_TYPES } from "./meTypes";

export function HistoryPage({ domain = "public" }: { domain?: ContentDomain }) {
  return (
    <Suspense>
      <HistoryContent domain={domain} />
    </Suspense>
  );
}

function HistoryContent({ domain }: { domain: ContentDomain }) {
  const t = useTranslations("me");
  const allowed = useMeTypes(HISTORY_TYPES, domain);
  const raw = useSearchParams().get("type");
  const type = allowed.find((mt) => mt === raw) ?? null;
  return (
    <>
      <PageHeader title={t("links.history")} />
      <div className="mx-auto flex w-full max-w-[1100px] flex-col gap-4 px-4 py-5 min-[900px]:px-8">
        <MeTypeChips types={allowed} current={type} />
        <HistoryList key={type ?? "all"} type={type} domain={domain} />
      </div>
    </>
  );
}

/**
 * ⚠️ 历史的一页是 PlayState 而不是 MediaCard, 所以不走 useInfiniteCards (那个只吃 MediaCardPage);
 *   翻页规则相同: 以服务端的 nextCursor 为准, 同一时刻只有一次在飞的请求。
 */
function HistoryList({ type, domain }: { type: string | null; domain: ContentDomain }) {
  const t = useTranslations("me");
  const groupByDay = useDayGroups();
  const [items, setItems] = useState<PlayState[]>([]);
  const [status, setStatus] = useState<"loading" | "idle" | "failed" | "done">("loading");
  const cursor = useRef<string | undefined>(undefined);
  const inFlight = useRef(false);
  const sentinel = useRef<HTMLDivElement>(null);

  const fetchNext = async () => {
    if (inFlight.current) return;
    inFlight.current = true;
    setStatus("loading");
    try {
      const page = await listHistory({ domain, mediaType: (type ?? undefined) as PlayState["mediaType"] | undefined, limit: 40, cursor: cursor.current });
      cursor.current = page?.nextCursor ?? undefined;
      setItems((prev) => [...prev, ...(page?.items ?? [])]);
      setStatus(cursor.current ? "idle" : "done");
    } catch {
      setStatus("failed"); // 失败不清空已有的行
    } finally {
      inFlight.current = false;
    }
  };

  useEffect(() => {
    fetchNext();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "600px 0px" });
    io.observe(el);
    return () => io.disconnect();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [status]);

  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty>{t("historyEmpty")}</SectionEmpty>;
  return (
    <>
      <div className="flex flex-col gap-6">
        {groupByDay(items.filter((s) => s.card)).map((g) => (
          <section key={g.day} className="flex flex-col gap-1">
            <h2 className="px-2 font-serif text-row-title font-extrabold text-ink">{g.label}</h2>
            <ol className="flex flex-col">
              {g.items.map((s) => (
                <HistoryRow key={`${s.mediaType}-${s.mediaId}`} state={s} />
              ))}
            </ol>
          </section>
        ))}
      </div>
      <div ref={sentinel} aria-hidden className="h-px" />
      {status === "loading" && <p className="py-6 text-center text-caption text-muted">{t("loading")}</p>}
      {status === "failed" && items.length > 0 && <SectionFailure onRetry={fetchNext} />}
    </>
  );
}

const TZ = "Asia/Tokyo";
const dayKey = (iso?: string) => (iso ? new Intl.DateTimeFormat("en-CA", { timeZone: TZ, year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date(iso)) : "");

/** 按 JST 日期切段 (输入已按播放时间倒序, 段内顺序不动); 没有播放时间的归到最后一段 */
function useDayGroups() {
  const locale = useLocale();
  const t = useTranslations("me");
  const fmt = new Intl.DateTimeFormat(locale, { timeZone: TZ, month: "long", day: "numeric", weekday: "short" });
  return (items: PlayState[]) => {
    const out: { day: string; label: string; items: PlayState[] }[] = [];
    for (const s of items) {
      const day = dayKey(s.playedAt);
      let g = out.find((x) => x.day === day);
      if (!g) out.push((g = { day, label: s.playedAt ? fmt.format(new Date(s.playedAt)) : t("unknownDay"), items: [] }));
      g.items.push(s);
    }
    return out;
  };
}

function HistoryRow({ state }: { state: PlayState }) {
  const t = useTranslations("me");
  const locale = useLocale();
  const typeLabel = useMediaTypeLabel();
  const card = state.card!;
  const time = state.playedAt ? new Intl.DateTimeFormat(locale, { timeZone: TZ, hour: "2-digit", minute: "2-digit", hour12: false }).format(new Date(state.playedAt)) : "";
  const meta = [
    typeLabel(state.mediaType),
    state.episode ? t("watchedEp", { ep: String(state.episode).padStart(2, "0") }) : null,
    state.isCompleted ? t("completed") : `${Math.round(state.progressPercent)}%`,
  ].filter(Boolean);
  return (
    <li>
      <Link
        href={workHref(state.mediaType, state.mediaId, { play: !state.isCompleted })}
        className="grid grid-cols-[auto_1fr_auto] items-center gap-4 border-b-[0.5px] border-hairline px-2 py-3 hover:bg-sunken"
      >
        {/* 缩略图按封面原比例 (B7-06): 横版 120px 宽, 竖版 / 方形 56px —— ⛔ 不把竖版海报塞进横版框 */}
        <span className={coverAspect(state.mediaType) > 1 ? "w-[120px]" : "w-14"}>
          <DeskCover url={card.coverUrl} aspect={coverAspect(state.mediaType)} alt="" />
        </span>
        <span className="flex min-w-0 flex-col gap-1">
          <span className="truncate text-row-title font-semibold text-ink">{card.title}</span>
          <span className="truncate text-card-sub text-faint">{meta.join(" · ")}</span>
          <span className="h-[3px] w-full max-w-64 overflow-hidden rounded-full bg-sunken">
            <span className="block h-full bg-accent" style={{ width: `${Math.min(Math.max(state.progressPercent, 0), 100)}%` }} />
          </span>
        </span>
        <span className="font-mono text-numeric text-faint">{time}</span>
      </Link>
    </li>
  );
}
