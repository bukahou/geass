"use client";

/**
 * 继续看 —— 网格上方的一行, 【有记录才出现】。
 *
 * ⭐ 直接用 /me/continue, 客户端【不做任何筛选】: 服务端已筛好
 *   (未看完 · 进度 < 90%, 含刚点开进度为 0 的 · 私密类型不进首页 · 卡片缺失的丢掉)。
 * ⚠️ iOS 是取 /me/history 在客户端自己筛, 理由是"/me/continue 漏掉进度为 0 的作品"——
 *   ⛔ 那条理由已过时: 下界在 2026-09-10 就去掉了 (internal/gateway/v2/me/playback.go)。
 *
 * ⚠️ 取 30 条、上架 12 条: 服务端在【取回的那一页之内】过滤, 一页 12 条里若多数已看完,
 *   这一行会莫名其妙地短。12 是这一行的容量 (展示决定), 更多的走历史页。
 * ⚠️ 取数失败时【整行不出现】而不是报错: 它是网格之上的附加行, 首页的主体是网格,
 *   为一个附加行在首屏顶部挂一块错误提示, 比少这一行更打扰。
 */
import Link from "next/link";
import { Play } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { listContinueWatching } from "@/api/v2/generated/me/me";
import type { PlayState } from "@/api/v2/generated/model";
import { DeskCover, Shelf, coverAspect, useSection } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { relativeDay } from "./time";

const ROW_LIMIT = 12;

export function ContinueRow() {
  const t = useTranslations("video");
  const { state } = useSection(async () => {
    const page = await listContinueWatching({ limit: 30 });
    return (page?.items ?? []).slice(0, ROW_LIMIT);
  });
  if (state.status !== "loaded" || state.data.length === 0) return null;

  return (
    <section className="flex flex-col gap-3">
      <header className="flex items-baseline">
        <h2 className="font-serif text-section font-extrabold text-ink">{t("continue.title")}</h2>
        <span className="flex-1" />
        {/* 这一行只放 12 张 (货架是入口, 不是清单); 更多的在历史页 */}
        <Link href="/me/history" className="text-more text-accent-text hover:underline">
          {t("continue.history")}
        </Link>
      </header>
      <Shelf
        items={state.data}
        mediaTypeOf={(s) => s.mediaType}
        itemKey={(s) => `${s.mediaType}-${s.mediaId}`}
        renderItem={(s) => <ContinueCard state={s} />}
        posterWidth={128}
        label={t("continue.title")}
      />
    </section>
  );
}

/**
 * 封面 + 进度条 + ▶, 下面「EP 03 · 今天」。
 * ⚠️ 与网格里的卡是两种东西: 那边是"库里有什么", 这边是"我做到哪" ⇒ 必须有进度。
 */
function ContinueCard({ state }: { state: PlayState }) {
  const t = useTranslations("video");
  const locale = useLocale();
  const card = state.card;
  if (!card) return null;
  const day = relativeDay(state.playedAt, new Date(), locale, t);
  const line = [state.episode ? `EP ${String(state.episode).padStart(2, "0")}` : null, day].filter(Boolean).join(" · ");

  return (
    <Link href={workHref(card.mediaType, card.mediaId, { play: true })} className="group flex flex-col gap-1.5">
      <div className="relative">
        <DeskCover url={card.coverUrl} aspect={coverAspect(card.mediaType)} alt={card.title} />
        <span className="absolute inset-0 flex items-center justify-center">
          <span className="flex size-9 items-center justify-center rounded-full bg-black/55 text-white transition-transform group-hover:scale-110">
            <Play className="size-4 fill-current" />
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
