"use client";

/**
 * 下方整幅: 最新入库 —— 四类各一行。真理源: iOS `RecentlyAddedRow`。
 *
 * ⭐ 上面是动作 (正在看 / 今天一张), 下面是仓库。以后往首页加东西: 是"事"进顶带, 是"库"进这里。
 *
 * ⭐ 显示哪几行、什么顺序是【设计定的】(动漫 → 剧集 → 电影 → 专辑), ⛔ 不跟随后端返回的顺序。
 * ⭐ 私密类型【不上首页】—— 首页是会被别人瞥到的一屏。与权限无关: 有权限的人也不在这里看到它们。
 *
 * ⚠️ 卡宽【固定 104】, 不按类型换宽: 四行上下对齐比每行各自按朝向排更重要 (iOS 同款)。
 *   ⛔ 也不按栏宽均分 —— 宽屏上六列均分会把海报撑得很大, 一屏只看得到一行。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { getLibraryOverview } from "@/api/v2/generated/browse/browse";
import type { LibrarySection, MediaType } from "@/api/v2/generated/model";
import { DeskCard, MediaCardTile, SectionFailure, SectionSkeleton, useMediaTypeLabel } from "@/components/desk";
import { useSection } from "./useSection";
import { cardSubtitle } from "./cardSubtitle";
import { workHref } from "./workHref";

const HOME_TYPES: MediaType[] = ["anime", "drama", "movie", "album"];
const CARD_WIDTH = 104;

export function RecentlyAddedPane({ refreshKey }: { refreshKey: number }) {
  const t = useTranslations("home.recent");
  const { state, reload } = useSection(async () => {
    const overview = await getLibraryOverview();
    const byType = new Map((overview?.sections ?? []).map((s) => [s.mediaType, s]));
    // 按设计顺序取; 后端没返回的类型 (比如没权限) 直接不出现
    return HOME_TYPES.flatMap((mt) => {
      const s = byType.get(mt);
      return s ? [s] : [];
    });
  }, refreshKey);

  return (
    <DeskCard title={t("title")} scrolls className="min-h-0 min-[600px]:flex-1" bodyClassName="flex flex-col gap-4">
      {state.status === "loading" && HOME_TYPES.map((mt) => <SectionSkeleton key={mt} mediaType="anime" count={6} />)}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && state.data.map((section) => <RecentRow key={section.mediaType} section={section} />)}
    </DeskCard>
  );
}

function RecentRow({ section }: { section: LibrarySection }) {
  const t = useTranslations("home");
  const typeLabel = useMediaTypeLabel();
  const isAudio = section.mediaType === "album";
  const cards = section.recentCards ?? [];

  return (
    <section className="flex flex-col gap-1.5">
      <header className="flex items-baseline gap-1.5">
        <h3 className="text-row-title font-semibold text-ink">{typeLabel(section.mediaType)}</h3>
        <span className="font-mono text-numeric text-faint">{section.count}</span>
        <span className="flex-1" />
        <Link
          href={isAudio ? "/music" : `/library?type=${section.mediaType}`}
          className="text-more text-accent-text hover:underline"
        >
          {isAudio ? t("recent.music") : t("recent.library")}
        </Link>
      </header>
      {/* ⚠️ 固定一行高 = 竖海报高 + 两行字: 方封面 (专辑) 比竖海报矮, 共用一个高度四行才对齐 */}
      <ul className="shelf-scroll flex gap-[9px] overflow-x-auto" style={{ minHeight: CARD_WIDTH * 1.5 + 34 }}>
        {cards.map((card) => (
          <li key={`${card.mediaType}-${card.mediaId}`} className="shrink-0" style={{ width: CARD_WIDTH }}>
            <Link href={workHref(card.mediaType, card.mediaId)}>
              <MediaCardTile card={card} subtitle={cardSubtitle(card, t)} />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
