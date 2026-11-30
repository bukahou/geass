"use client";

/**
 * 私密首页 —— 每一类一条货架 (最新入库), 音声是行列表 (没有封面)。
 *
 * ⭐ 数量取自片库总览 (与顶栏同一次请求); 每条各打自己那一条端点, 各自成败。
 * ⭐ 视频的首页另有一套 (video/VideoHome): 内容在前、给访客看; 私密首页只给有权限的人, 按类型摆就够了。
 */
import { useTranslations } from "next-intl";
import { useMediaTypeLabel, useSection, ShelfRow, SectionFailure } from "@/components/desk";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { LoadedRail } from "@/components/video/CardRail";
import { RowList } from "./VoiceRows";
import type { Domain, TypeSource } from "./domain";

const RAIL = 14;

export function DomainHome({ domain }: { domain: Domain }) {
  return (
    <>
      {domain.types.map((src) => (
        <TypeRow key={src.mediaType} domain={domain} src={src} />
      ))}
    </>
  );
}

function TypeRow({ domain, src }: { domain: Domain; src: TypeSource }) {
  const t = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const counts = useLibraryCounts();
  const n = counts?.get(src.mediaType);
  return (
    <ShelfRow
      title={typeLabel(src.mediaType)}
      sub={n !== undefined ? t("worksN", { n }) : undefined}
      more={{ label: t("all"), href: domain.browseHref(src.mediaType) }}
      noArrows={src.homeAs === "rows"}
    >
      {src.homeAs === "rows" ? (
        <Rows src={src} />
      ) : (
        <LoadedRail mediaType={src.mediaType} load={async () => (await src.latest({ limit: RAIL }))?.items ?? []} />
      )}
    </ShelfRow>
  );
}

function Rows({ src }: { src: TypeSource }) {
  const { state, reload } = useSection(async () => (await src.latest({ limit: 6 }))?.items ?? []);
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  return <RowList items={state.status === "loaded" ? state.data : null} />;
}
