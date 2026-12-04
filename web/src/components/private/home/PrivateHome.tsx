"use client";

/**
 * 私密首页 (/private):
 *   主打位 → 一行题材胶囊 →〔有内容才出〕接着看 → AV 最新发布 → 主演 → 里番最新发布 → 里番的系列
 *   → 3D → 短剧 (最新入库) → 音声 (系列卡) → 按题材逛 → 片库一条
 * ⭐ 每块各打自己那条端点、各自成败 (加载同形占位 / 失败只重试那一块 / 空了整块不出现); 顺序与内容都由后端定。
 * ⭐ 卡长什么样取自领域配置 (privateDomain 的 card)。
 */
import { useTranslations } from "next-intl";
import { listRecentByType, listReleasedByType, listVoiceSeries } from "@/api/v2/generated/browse/browse";
import type { MediaType } from "@/api/v2/generated/model";
import { SectionFailure, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import b from "@/components/browse/Browse.module.css";
import { useCrumbs } from "@/components/shell/chrome";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { LoadedShelf, itemsOf } from "@/components/video/LoadedShelf";
import { viewHref } from "../category/views";
import { Banner } from "../heads/Banner";
import { ContinueRow } from "../sections/ContinueRow";
import { FacetRail } from "../sections/FacetRail";
import { LibraryStrip } from "../sections/LibraryStrip";
import { QuickTags, TagTiles } from "../sections/TagSections";
import { VoiceSeriesGrid } from "../sections/VoiceSeries";

const RAIL = 16;
const WIDE_RAIL = 12;
const TILES = 14;
const VOICE_SERIES = 8;

export function PrivateHome() {
  const t = useTranslations("private");
  useCrumbs([{ label: t("title") }]);
  return (
    <>
      <Banner />
      <div className={b.wide}>
        <QuickTags groups={[{ mediaType: "av", n: 6 }, { mediaType: "uraanime", n: 5 }]} />
        <ContinueRow title={t("home.continue")} more={{ label: t("home.allHistory"), href: "/private/me/history" }} />
        <ListRow mediaType="av" order="released" first />
        <FacetRail mediaType="av" field="actress" look="people" limit={TILES} head={{ title: t("home.actress"), sub: t("home.byWorks"), more: { label: t("home.allActress"), href: viewHref("av", "actress") } }} />
        <ListRow mediaType="uraanime" order="released" />
        <FacetRail mediaType="uraanime" field="series" look="series" limit={TILES} head={{ title: t("home.series"), sub: t("home.byVolumes"), more: { label: t("home.allSeries"), href: viewHref("uraanime", "series") } }} />
        <ListRow mediaType="threed" order="released" limit={WIDE_RAIL} named />
        <ListRow mediaType="clip" order="recent" limit={WIDE_RAIL} named />
        <VoiceRow />
        <TagTiles title={t("home.byTag")} sub={t("home.byTagSub")} groups={[{ mediaType: "av", n: 5 }, { mediaType: "uraanime", n: 5 }]} />
        <LibraryStrip />
      </div>
    </>
  );
}

/**
 * 某一类最新发布 / 最新入库的一排; 「全部」去这一类对应的视图。
 * named: 段头只写类型名 (3D / 短剧), 部数写在说明里; 缺省写「AV · 最新发布」, 部数写在「全部 N 部」里。
 */
function ListRow({ mediaType, order, limit = RAIL, first, named }: { mediaType: MediaType; order: "released" | "recent"; limit?: number; first?: boolean; named?: boolean }) {
  const t = useTranslations("private.home");
  const typeLabel = useMediaTypeLabel();
  const n = useLibraryCounts()?.get(mediaType);
  const src = sourceOf(privateDomain, mediaType);
  const load = order === "released" ? () => listReleasedByType(mediaType, { limit }) : () => listRecentByType(mediaType, { limit });
  return (
    <LoadedShelf
      first={first}
      head={{
        title: named ? typeLabel(mediaType) : t(`row.${order}`, { kind: typeLabel(mediaType) }),
        sub: named ? (n !== undefined ? t(`namedSub.${order}`, { n }) : undefined) : t(`rowSub.${order}`),
        more: {
          label: named ? t("allOf", { kind: typeLabel(mediaType) }) : n !== undefined ? t("allN", { n }) : t("all"),
          href: order === "released" && src?.released ? viewHref(mediaType, "released") : privateDomain.browseHref(mediaType),
        },
      }}
      mediaType={mediaType}
      shape={src?.card}
      load={load}
      cardsOf={itemsOf}
    />
  );
}

function VoiceRow() {
  const t = useTranslations("private.home");
  const n = useLibraryCounts()?.get("voice");
  const { state, reload } = useSection(async () => (await listVoiceSeries({}))?.items ?? []);
  if (state.status === "loaded" && state.data.length === 0) return null;
  const items = state.status === "loaded" ? state.data : null;
  return (
    <ShelfRow
      title={t("voice")}
      sub={items ? t("voiceSub", { n: n ?? 0, s: items.length }) : undefined}
      more={{ label: t("allVoice"), href: privateDomain.browseHref("voice") }}
      noArrows
    >
      {state.status === "failed" ? <SectionFailure onRetry={reload} /> : <VoiceSeriesGrid items={items?.slice(0, VOICE_SERIES) ?? null} />}
    </ShelfRow>
  );
}
