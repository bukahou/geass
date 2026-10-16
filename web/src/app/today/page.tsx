"use client";

/**
 * 今天一部 (/today) —— /browse/today 的视频与专辑两格。
 * ⭐ 确定性挑选 (登录 = 用户 + JST 当天; 访客 = 只按当天): 同一天刷新多少次都是这一部, 换一天才换 —— 页面上直说, 免得以为是随机推荐。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { getToday } from "@/api/v2/generated/browse/browse";
import type { MediaCard } from "@/api/v2/generated/model";
import { MediaCardTile, SectionFailure, useSection } from "@/components/desk";
import { workHref } from "@/components/shell/routes";

export default function TodayPage() {
  const t = useTranslations("home");
  const { state, reload } = useSection(() => getToday());
  const pick = state.status === "loaded" ? state.data : null;
  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-6 px-4 py-6 min-[900px]:px-8">
      <header className="flex flex-wrap items-baseline gap-3">
        <h1 className="font-serif text-page font-black text-ink">{t("todayTitle")}</h1>
        <span className="text-caption text-muted">
          {pick?.date} · {t("todayHint")}
        </span>
      </header>
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loading" && <div className="skeleton h-72 max-w-[560px] rounded-card" aria-busy />}
      <div className="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-4">
        {pick?.video && <PickCell label={pick.reason || t("todayVideo")} card={pick.video} />}
        {pick?.album && <PickCell label={t("todayAlbum")} card={pick.album} />}
      </div>
    </div>
  );
}

function PickCell({ label, card }: { label: string; card: MediaCard }) {
  return (
    <section className="lift rounded-card border-[0.5px] border-line bg-raised p-4">
      <div className="eyebrow">{label}</div>
      <Link href={card.mediaType === "album" ? `/music/album/${card.mediaId}` : workHref(card.mediaType, card.mediaId)} className="group mt-3 block max-w-[220px]">
        <MediaCardTile card={card} subtitle={[card.artist, card.year].filter(Boolean).join(" · ")} />
      </Link>
    </section>
  );
}
