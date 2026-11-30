"use client";

/**
 * 观看历史 (/me/history) —— 顶上「没看完的」(公开、未筛选时), 下面全部记录按最近播放倒序、按天分组, 每行带进度与观看时刻。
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
import { ASPECT, BlockSkeleton, DeskCover, SectionEmpty, SectionFailure, coverAspect, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import s from "./Me.module.css";
import { workHref } from "@/components/shell/routes";
import { MeTypeChips, useMeTypes } from "./MeTypeChips";
import { HISTORY_TYPES } from "./meTypes";
import { MeSection } from "./CardListPage";
import { Unfinished } from "./Unfinished";

export function HistoryPage({ domain = "public" }: { domain?: ContentDomain }) {
  return (
    <Suspense>
      <HistoryContent domain={domain} />
    </Suspense>
  );
}

function HistoryContent({ domain }: { domain: ContentDomain }) {
  const allowed = useMeTypes(HISTORY_TYPES, domain);
  const raw = useSearchParams().get("type");
  const type = allowed.find((mt) => mt === raw) ?? null;
  const t = useTranslations("me");
  return (
    <>
      {domain === "public" && type === null && <Unfinished />}
      <MeSection title={t("allHistory")}>
        <div className={s.bar}>
          <MeTypeChips types={allowed} current={type} />
        </div>
        <HistoryList key={type ?? "all"} type={type} domain={domain} />
      </MeSection>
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

  if (status === "loading" && items.length === 0) return <BlockSkeleton height={320} />;
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty title={t("historyEmpty")} />;
  return (
    <>
      {groupByDay(items.filter((x) => x.card)).map((g) => (
        <section key={g.day}>
          <h2 className={s.day}>{g.label}</h2>
          <ol className={s.rows}>
            {g.items.map((x) => (
              <HistoryRow key={`${x.mediaType}-${x.mediaId}`} state={x} />
            ))}
          </ol>
        </section>
      ))}
      <div ref={sentinel} aria-hidden style={{ height: 1 }} />
      {status === "loading" && <p className={s.note}>{t("loading")}</p>}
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
    for (const x of items) {
      const day = dayKey(x.playedAt);
      let g = out.find((y) => y.day === day);
      if (!g) out.push((g = { day, label: x.playedAt ? fmt.format(new Date(x.playedAt)) : t("unknownDay"), items: [] }));
      g.items.push(x);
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
      <Link href={workHref(state.mediaType, state.mediaId, { play: !state.isCompleted })} className={s.row}>
        {/* 缩略图按封面原比例: 横版宽一档, 竖版 / 方形窄一档 —— ⛔ 不把竖版海报塞进横版框 */}
        <span className={cn(s.thumb, coverAspect(state.mediaType) > ASPECT.square && s.wideThumb)}>
          <DeskCover url={card.coverUrl} aspect={coverAspect(state.mediaType)} alt="" />
        </span>
        <span style={{ minWidth: 0 }}>
          <h4>{card.title}</h4>
          <p>{meta.join(" · ")}</p>
        </span>
        <span className={s.prog}>
          <i style={{ width: `${Math.min(Math.max(state.progressPercent, 0), 100)}%` }} />
        </span>
        <span className={s.at}>{time}</span>
      </Link>
    </li>
  );
}
