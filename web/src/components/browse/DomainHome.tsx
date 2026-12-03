"use client";

/**
 * 私密首页 —— 每一类一排横版封面卡 (最新入库), 音声是行列表 (没有封面)。头部在私密区外层 (PrivateHero)。
 *
 * ⭐ 数量取自片库总览 (与左边栏同一次请求); 每排各打自己那一条端点, 各自成败; 空的那类整排不出现。
 * ⭐ 视频的首页另有一套 (video/VideoHome): 内容在前、给访客看; 私密首页只给有权限的人, 按类型摆就够了。
 */
import { useTranslations } from "next-intl";
import { useMediaTypeLabel, useSection, ShelfRow, SectionFailure } from "@/components/desk";
import { useCrumbs } from "@/components/shell/chrome";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { LoadedShelf, itemsOf } from "@/components/video/LoadedShelf";
import { RowList } from "./VoiceRows";
import type { Domain, TypeSource } from "./domain";
import s from "./Browse.module.css";

const RAIL = 14;

export function DomainHome({ domain }: { domain: Domain }) {
  const tp = useTranslations("private");
  useCrumbs([{ label: tp("title") }]);
  return (
    <div className={s.wide}>
      {domain.types.map((src, i) =>
        src.homeAs === "rows" ? <RowsSection key={src.mediaType} domain={domain} src={src} /> : <TypeRow key={src.mediaType} domain={domain} src={src} first={i === 0} />,
      )}
    </div>
  );
}

function useHead(domain: Domain, src: TypeSource) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const n = useLibraryCounts()?.get(src.mediaType);
  return { title: typeLabel(src.mediaType), sub: n !== undefined ? t("worksN", { n }) : undefined, more: { label: t("all"), href: domain.browseHref(src.mediaType) } };
}

function TypeRow({ domain, src, first }: { domain: Domain; src: TypeSource; first: boolean }) {
  const head = useHead(domain, src);
  return <LoadedShelf first={first} head={head} mediaType={src.mediaType} shape={src.card} load={() => src.latest({ limit: RAIL })} cardsOf={itemsOf} />;
}

/** 音声: 行列表 (前几条), 没有封面 */
function RowsSection({ domain, src }: { domain: Domain; src: TypeSource }) {
  const head = useHead(domain, src);
  const { state, reload } = useSection(async () => (await src.latest({ limit: 6 }))?.items ?? []);
  if (state.status === "loaded" && state.data.length === 0) return null;
  return (
    <ShelfRow title={head.title} sub={head.sub} more={head.more} noArrows>
      {state.status === "failed" ? <SectionFailure onRetry={reload} /> : <RowList items={state.status === "loaded" ? state.data : null} />}
    </ShelfRow>
  );
}
