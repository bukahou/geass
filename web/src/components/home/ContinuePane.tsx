"use client";

/**
 * 顶带左: 正在看。
 *
 * ⭐ 直接用 /me/continue, 客户端【不做任何筛选】。
 *   服务端已经筛好: 未看完 · 进度 < 90% (含刚点开、进度为 0 的) · 私密类型不进首页 · 卡片缺失的丢掉。
 * ⚠️ iOS 那边是取 /me/history 再在客户端自己筛, 注释里说 /me/continue 会漏掉进度为 0 的作品 ——
 *   ⛔ 那条注释已过时: 下界在 2026-09-10 就去掉了 (internal/gateway/v2/me/playback.go)。
 *
 * ⚠️ 取 30 条、上架 12 条: 服务端是在【取回的那一页之内】过滤的, 一页 12 条里若多数已看完,
 *   货架会莫名其妙地短。12 是货架容量 (展示决定), 超出的走历史页 —— 货架是入口, 不是清单。
 */
import Link from "next/link";
import { Play } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { listContinueWatching } from "@/api/v2/generated/me/me";
import type { PlayState } from "@/api/v2/generated/model";
import { DeskCard, DeskCover, SectionEmpty, SectionFailure, SectionSkeleton, Shelf, coverAspect } from "@/components/desk";
import { useSection } from "./useSection";
import { relativeDay } from "./time";
import { workHref } from "./workHref";

const SHELF_LIMIT = 12;

export function ContinuePane({ refreshKey }: { refreshKey: number }) {
  const t = useTranslations("home");
  const { state, reload } = useSection(async () => {
    const page = await listContinueWatching({ limit: 30 });
    return (page?.items ?? []).slice(0, SHELF_LIMIT);
  }, refreshKey);

  return (
    <DeskCard title={t("continue.title")} className="min-w-0 flex-1">
      {state.status === "loading" && <SectionSkeleton />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" &&
        (state.data.length === 0 ? (
          <SectionEmpty>{t("continue.empty")}</SectionEmpty>
        ) : (
          <Shelf
            items={state.data}
            mediaTypeOf={(s) => s.mediaType}
            itemKey={(s) => `${s.mediaType}-${s.mediaId}`}
            renderItem={(s) => <ContinueCard state={s} />}
            label={t("continue.title")}
          />
        ))}
    </DeskCard>
  );
}

/**
 * 正在看的一张卡 —— 封面 + 进度条 + ▶, 下面「EP 03 · 今天」。
 * ⚠️ 与"最新入库"的卡是两种东西: 那边是"库里有什么", 这边是"我做到哪" ⇒ 必须有进度,
 *   ⛔ 不复用 MediaCardTile 省事。
 */
function ContinueCard({ state }: { state: PlayState }) {
  const t = useTranslations("home");
  const locale = useLocale();
  // ⚠️ card 服务端已保证存在 (缺失的整条丢掉), 这里的判断只为类型收窄
  const card = state.card;
  if (!card) return null;
  const day = relativeDay(state.playedAt, new Date(), locale, t);
  const line = [state.episode ? `EP ${String(state.episode).padStart(2, "0")}` : null, day].filter(Boolean).join(" · ");

  return (
    <Link href={workHref(card.mediaType, card.mediaId, { play: true })} className="group flex flex-col gap-1.5">
      <div className="relative">
        <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} />
        <span className="absolute inset-0 flex items-center justify-center">
          <span className="flex size-8 items-center justify-center rounded-full bg-black/55 text-white transition-transform group-hover:scale-110">
            <Play className="size-3.5 fill-current" />
          </span>
        </span>
        <div className="absolute inset-x-0 bottom-0 h-[3px] overflow-hidden rounded-b-cover bg-white/30">
          <div className="h-full bg-accent" style={{ width: `${Math.min(Math.max(state.progressPercent, 0), 100)}%` }} />
        </div>
      </div>
      <div className="flex min-w-0 flex-col gap-px">
        <span className="truncate text-card-title font-medium text-ink">{card.title}</span>
        <span className="truncate font-mono text-numeric text-faint">{line || " "}</span>
      </div>
    </Link>
  );
}

