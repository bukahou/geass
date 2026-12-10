"use client";

/**
 * 观看历史的「全部记录」—— 按天分组的行: 横版缩略图 · 标题 · 类型与看到哪 · 进度条 · 时刻。
 *
 * ⭐ 分组只是排版: 后端已按播放时间倒序给出, 前端按 JST 日期切段, ⛔ 不重排。
 * ⭐ 进度与"是否看完"由后端 (history) 算, 前端只画。
 * ⚠️ 历史的一页是 PlayState 而不是 MediaCard, 所以不走 useInfiniteCards (那个只吃 MediaCardPage);
 *   翻页规则相同: 以服务端的 nextCursor 为准, 同一时刻只有一次在飞的请求。
 */
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { listHistory } from "@/api/v2/generated/me/me";
import type { ContentDomain, MediaCard, PlayState } from "@/api/v2/generated/model";
import { ASPECT, SectionEmpty, SectionFailure, coverAspect, imageAttrs, SIZES, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workHref } from "@/components/shell/routes";
import { VoiceArt } from "@/components/voice/VoiceArt";
import { TZ, clockLabel, jstDay, jstTime } from "./format";
import s from "./History.module.css";

/** titleOf: 行的大字换一种写法 (私密: AV 写主演名); 缺省是片名 */
export function HistoryList({ type, domain, onFirst, titleOf }: { type: string | null; domain: ContentDomain; onFirst?: (first: PlayState | null) => void; titleOf?: (card: MediaCard) => string }) {
  const t = useTranslations("me");
  const groupByDay = useDayGroups();
  const [items, setItems] = useState<PlayState[]>([]);
  const [status, setStatus] = useState<"loading" | "idle" | "failed" | "done">("loading");
  const cursor = useRef<string | undefined>(undefined);
  const inFlight = useRef(false);
  const sentinel = useRef<HTMLDivElement>(null);
  // ⚠️ 用 ref 持有最新的回调: 翻页函数是闭包, 不随渲染重建
  const first = useRef(onFirst);
  useEffect(() => {
    first.current = onFirst;
  });

  const fetchNext = async () => {
    if (inFlight.current) return;
    inFlight.current = true;
    setStatus("loading");
    try {
      const page = await listHistory({ domain, mediaType: (type ?? undefined) as PlayState["mediaType"] | undefined, limit: 40, cursor: cursor.current });
      const isFirst = cursor.current === undefined;
      cursor.current = page?.nextCursor ?? undefined;
      const got = page?.items ?? [];
      setItems((prev) => [...prev, ...got]);
      if (isFirst) first.current?.(got.find((x) => x.card) ?? null);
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

  if (status === "loading" && items.length === 0) return <RowsSkeleton />;
  if (status === "failed" && items.length === 0) return <SectionFailure onRetry={fetchNext} />;
  if (status === "done" && items.length === 0) return <SectionEmpty title={t("historyEmpty")} />;
  return (
    <>
      {groupByDay(items.filter((x) => x.card)).map((g) => (
        <section key={g.day}>
          <h3 className={s.day}>{g.label}</h3>
          <ol className={s.rows}>
            {g.items.map((x) => (
              <HistoryRow key={`${x.mediaType}-${x.mediaId}`} state={x} titleOf={titleOf} />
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

/** 与真实的行同形的占位 */
function RowsSkeleton() {
  return (
    <ol className={s.rows} aria-busy="true">
      {Array.from({ length: 5 }, (_, i) => (
        <li key={i} className={s.skRow}>
          <i className={s.sk} />
          <i className={s.sk} />
        </li>
      ))}
    </ol>
  );
}

/** 按 JST 日期切段 (输入已按播放时间倒序, 段内顺序不动); 没有播放时间的归到最后一段 */
function useDayGroups() {
  const locale = useLocale();
  const t = useTranslations("me");
  const fmt = new Intl.DateTimeFormat(locale, { timeZone: TZ, month: "long", day: "numeric", weekday: "short" });
  return (items: PlayState[]) => {
    const out: { day: string; label: string; items: PlayState[] }[] = [];
    for (const x of items) {
      const day = x.playedAt ? jstDay(x.playedAt) : "";
      let g = out.find((y) => y.day === day);
      if (!g) out.push((g = { day, label: x.playedAt ? fmt.format(new Date(x.playedAt)) : t("unknownDay"), items: [] }));
      g.items.push(x);
    }
    return out;
  };
}

function HistoryRow({ state, titleOf }: { state: PlayState; titleOf?: (card: MediaCard) => string }) {
  const t = useTranslations("me");
  const locale = useLocale();
  const typeLabel = useMediaTypeLabel();
  const card = state.card!;
  const where = state.isCompleted
    ? t("completed")
    : // 看到 0 秒时后端省略 watchedSeconds (零值不出), 与「看到 0:00」是一回事
      state.watchedSeconds !== undefined || !state.progressPercent
      ? t("watchedAt", { pos: clockLabel(state.watchedSeconds ?? 0) })
      : `${Math.round(state.progressPercent)}%`;
  // ⭐ 集号只给分集的作品 (卡片带总集数的那几类); 电影后端也记成第 1 集, 不显示
  const meta = [typeLabel(state.mediaType), card.code, state.episode && card.totalEpisodes !== undefined ? t("episode", { ep: state.episode }) : null, where].filter(Boolean);
  return (
    <li>
      <Link href={workHref(state.mediaType, state.mediaId, { play: !state.isCompleted })} className={s.row}>
        <HistoryThumb state={state} />
        <span className={s.ht}>
          <b>{titleOf ? titleOf(card) : card.title}</b>
          <small>{meta.join(" · ")}</small>
        </span>
        <span className={s.bar} aria-hidden>
          <i style={{ width: `${Math.min(Math.max(state.progressPercent, 0), 100)}%` }} />
        </span>
        <span className={s.at}>{state.playedAt ? jstTime(state.playedAt, locale) : ""}</span>
      </Link>
    </li>
  );
}

/**
 * 16:9 的小缩略图: 有横版剧照就铺满; 封面本来就是横的 (AV / 3D …) 也铺满;
 * 竖版封面 ⛔ 不硬裁: 模糊铺底 + 完整的封面立在中间。
 * 音声没有封面 (coverUrl 空串): 画音声主视觉 (按 id 配色的声纹), 与播放条 / 作品页同一张。
 */
function HistoryThumb({ state }: { state: PlayState }) {
  const card = state.card!;
  if (state.mediaType === "voice" && !card.coverUrl) {
    return (
      <span className={s.thumb}>
        <VoiceArt id={state.mediaId} bars={24} className={s.vart} />
      </span>
    );
  }
  const fill = card.backdropUrl || (coverAspect(state.mediaType) > ASPECT.square ? card.coverUrl : "");
  if (fill) {
    return (
      <span className={s.thumb}>
        <img {...imageAttrs(fill, SIZES.thumb)} alt="" loading="lazy" decoding="async" />
      </span>
    );
  }
  return (
    <span className={cn(s.thumb, s.po)}>
      {card.coverUrl && (
        <>
          <img {...imageAttrs(card.coverUrl, SIZES.thumb)} alt="" aria-hidden loading="lazy" decoding="async" className={s.back} />
          <img {...imageAttrs(card.coverUrl, SIZES.thumb)} alt="" loading="lazy" decoding="async" className={s.poster} />
        </>
      )}
    </span>
  );
}
