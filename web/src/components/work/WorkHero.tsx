"use client";

/**
 * 作品页的头图 (还没点播放时)。
 *
 *   ┌ 横版剧照铺满 (没有就: 封面的氛围色 + 右半边放大的封面) ────────────────┐
 *   │ ┌封面┐  动画 · TV · 日本 · 2023 年夏季                                   │
 *   │ │ ▶  │  葬送的芙莉莲                                                      │
 *   │ │    │  葬送のフリーレン | Frieren: Beyond Journey's End                  │
 *   │ └────┘  「宣传语」                                                         │
 *   │         ★ 8.5 · 2023 年 9 月 29 日 · 28 集 · 已完结 · 1080p               │
 *   │         [▶ 从第 1 集播放] [+ 追番] [♡ 收藏] [加入片单]                   │
 *   │         不登录就能看。追番、收藏和记住进度要先登录。                       │
 *   └──────────────────────────────────────────────────────────────────────┘
 *
 * ⭐ 封面按这一类的原比例 (视频竖版 2:3), 点它也是播放。
 * ⭐ 头图始终是深色的 (压暗的图), 浅色外观下也一样。
 * ⭐ 别名、宣传语、资料行都是后端给的字段, 没有就不画那一行。
 */
import Link from "next/link";
import { Fragment, type ReactNode } from "react";
import { usePathname } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { Play, Star } from "lucide-react";
import type { DetailInfoRow, MediaDetail } from "@/api/v2/generated/model";
import { Button, DeskCover, SIZES, coverAspect, imageAttrs, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { CollectButton } from "@/components/collections/CollectButton";
import type { CollectTarget } from "@/components/collections/useWorkCollections";
import { loginHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import {clockText, formatDuration, formatInfoValue, formatReleaseDate } from "./format";
import { displayName } from "@/components/desk/displayName";
import type { Playback } from "./usePlayback";
import { WorkActions, type WorkToggles } from "./WorkActions";
import a from "./WorkActions.module.css";
import s from "./WorkHero.module.css";

interface WorkHeroProps {
  detail: MediaDetail;
  pb: Playback;
  toggles: WorkToggles;
  collect: CollectTarget;
  /** 这一类的浏览页 (窄屏头图里的「现在在哪」) */
  backHref: string;
}

/** 播放按钮的四种说法: 从第 1 集播放 / 接着看第 9 集 · 12:40 / 播放 / 暂时不能播放 */
export function usePlayLabel(detail: MediaDetail, pb: Playback): string {
  const t = useTranslations("work");
  if (!detail.episodes.length) return t("unavailable");
  if (pb.resumeEp !== undefined) return pb.resumeAt ? t("resumeEpAt", { ep: pb.resumeEp, time: clockText(pb.resumeAt) }) : t("resumeEp", { ep: pb.resumeEp });
  if (pb.resumeAt) return t("resumeFrom", { time: clockText(pb.resumeAt) });
  return pb.multi ? t("fromFirst") : t("play");
}

/** 超过这么多字的标题用小一号的字 */
const LONG_TITLE = 28;

/** 一行里的几段, 中间用小圆点隔开 */
function dotted(parts: ReactNode[]): ReactNode[] {
  return parts.filter(Boolean).map((p, i) => (
    <Fragment key={i}>
      {i > 0 && <i className={s.sep} aria-hidden />}
      {typeof p === "string" ? <span>{p}</span> : p}
    </Fragment>
  ));
}

const infoOf = (detail: MediaDetail, key: DetailInfoRow["key"]) => detail.info?.find((r) => r.key === key);

export function WorkHero({ detail, pb, toggles, collect, backHref }: WorkHeroProps) {
  const t = useTranslations("work");
  const locale = useLocale();
  const typeLabel = useMediaTypeLabel();
  const authed = useAuthStore((st) => st.isAuthenticated);
  const pathname = usePathname();
  const { card, myState } = detail;
  const label = usePlayLabel(detail, pb);
  const playable = detail.episodes.length > 0;
  const backdrop = card.backdropUrl ?? "";
  const aspect = coverAspect(card.mediaType);
  const fmt = (r?: DetailInfoRow) => (r ? formatInfoValue(r.kind, r.value, { t, locale }) : null);

  // 类别行: 类型 (· 形式) · 国家 · 语言 · 季度 —— 取自后端给的资料行; 没有资料行时国家取 facets (过渡)
  const format = fmt(infoOf(detail, "format"));
  const countryRow = infoOf(detail, "country");
  const countries = countryRow
    ? (countryRow.values ?? [countryRow.value]).map((c) => displayName(c, "region", locale))
    : detail.info
      ? []
      : detail.facets.filter((f) => f.field === "country").flatMap((f) => f.values ?? [f.value]).map((c) => displayName(c, "region", locale));
  const kind = [format ? `${typeLabel(card.mediaType)} · ${format}` : typeLabel(card.mediaType), ...countries, fmt(infoOf(detail, "language")), fmt(infoOf(detail, "animeSeason"))].filter(Boolean) as string[];

  // 评分 · 日期 · 集数或片长 · 单集时长 · 清晰度
  const eps = card.totalEpisodes && card.totalEpisodes > 1 ? card.totalEpisodes : detail.episodes.length;
  const length = pb.multi
    ? [t("meta.eps", { n: eps }), card.isCompleted === undefined ? null : t(card.isCompleted ? "completed" : "airing")].filter(Boolean).join(" · ")
    : formatDuration(card.durationSeconds, t);
  const runtime = fmt(infoOf(detail, "episodeRuntime"));
  const meta = [formatReleaseDate(detail.releaseDate, t) ?? (card.year ? String(card.year) : null), length, runtime && t("meta.perEp", { d: runtime })].filter(Boolean) as string[];
  const resolution = infoOf(detail, "resolution")?.value ?? detail.sourceResolution;
  const progress = pb.resumeAt && myState?.progressPercent ? Math.min(myState.progressPercent, 100) : 0;

  return (
    <section className={cn(s.hero, backdrop ? s.bd : s.po)}>
      {backdrop ? (
        <img {...imageAttrs(backdrop, SIZES.full)} alt="" className={s.bdImg} />
      ) : card.coverUrl ? (
        <>
          <img {...imageAttrs(card.coverUrl, SIZES.thumb)} alt="" aria-hidden className={s.amb} />
          <img {...imageAttrs(card.coverUrl, SIZES.half)} alt="" aria-hidden className={s.cvbg} />
        </>
      ) : (
        <i className={s.glow} aria-hidden />
      )}
      <div className={s.in}>
        <nav className={s.crumb} aria-label={t("crumb")}>
          <Link href={backHref}>{typeLabel(card.mediaType)}</Link>
          <span aria-hidden>/</span>
          <span>{card.title}</span>
        </nav>
        <div className={s.main}>
          <button type="button" className={s.poster} onClick={() => pb.play()} disabled={!playable} aria-label={label}>
            <DeskCover url={card.coverUrl} aspect={aspect} alt={card.title} sizes={SIZES.heroPoster} />
            {playable && (
              <span className={s.go} aria-hidden>
                <Play fill="currentColor" strokeWidth={0} />
              </span>
            )}
            {progress > 0 && (
              <span className={s.prog} aria-hidden>
                <i style={{ width: `${progress}%` }} />
              </span>
            )}
          </button>
          <div className={s.tx}>
            <div className={s.kind}>{dotted(kind)}</div>
            {/* 很长的标题换小一号, 免得特大字压满半屏 */}
            <h1 className={cn([...card.title].length > LONG_TITLE && s.long)}>{card.title}</h1>
            {detail.altTitles && detail.altTitles.length > 0 && (
              <div className={s.alt}>
                {detail.altTitles.map((x) => (
                  <span key={x}>{x}</span>
                ))}
              </div>
            )}
            {detail.tagline && <p className={s.tag}>{t("tagline", { text: detail.tagline })}</p>}
            <div className={s.meta}>
              {dotted([
                card.rating ? (
                  <b className={s.rt}>
                    <Star fill="currentColor" strokeWidth={0} />
                    {card.rating.toFixed(1)}
                  </b>
                ) : null,
                ...meta,
                resolution ? <em>{resolution}</em> : null,
              ])}
            </div>
            <div className={s.acts}>
              <Button variant="pri" onClick={() => pb.play()} disabled={!playable} className={a.pri}>
                {playable && <Play fill="currentColor" strokeWidth={0} />}
                {label}
              </Button>
              <WorkActions toggles={toggles} dark />
              <CollectButton collect={collect} />
            </div>
            {!authed && (
              <p className={s.hint}>
                {t.rich("guestHint", { login: (c) => <Link href={loginHref(pathname)}>{c}</Link> })}
              </p>
            )}
            {myState?.progressUnavailable && <p className={s.note}>{t("progressUnavailable")}</p>}
          </div>
        </div>
      </div>
    </section>
  );
}

/** 加载中: 与头图同形同高的深色底 + 封面与字的位置 (⛔ 不出转圈) */
export function WorkHeroSkeleton() {
  return (
    <section className={cn(s.hero, s.po)} aria-hidden>
      <div className={s.in}>
        <div className={s.main}>
          <i className={cn(s.sk, s.skPoster)} />
          <div className={s.tx}>
            <i className={s.sk} style={{ width: "22%", height: 14 }} />
            <i className={s.sk} style={{ width: "54%", height: 56, marginTop: 16 }} />
            <i className={s.sk} style={{ width: "36%", height: 16, marginTop: 20 }} />
            <i className={s.sk} style={{ width: 300, maxWidth: "100%", height: 50, marginTop: 26, borderRadius: 999 }} />
          </div>
        </div>
      </div>
    </section>
  );
}
