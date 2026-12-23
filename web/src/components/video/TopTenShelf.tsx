"use client";

/**
 * 「评分最高的十部」—— 名次片架 (描边大数字)。顺序就是后端给的顺序, 名次 = 位置; ⛔ 前端不排。
 */
import { useTranslations } from "next-intl";
import type { MediaCardPage, MediaType } from "@/api/v2/generated/model";
import { TopTen, type Seed } from "@/components/desk";
import { LoadedShelf, itemsOf } from "./LoadedShelf";
import { cardSubtitleParts } from "./cardSubtitle";

export function TopTenShelf({
  title,
  more,
  load,
  seed,
  mediaType,
  first,
}: {
  title: string;
  more?: { label: string; href: string };
  load: () => Promise<MediaCardPage>;
  seed?: Seed<MediaCardPage>;
  mediaType: MediaType;
  first?: boolean;
}) {
  const tb = useTranslations("browse");
  return (
    <LoadedShelf
      first={first}
      mediaType={mediaType}
      head={{ title, more }}
      load={load}
      seed={seed}
      cardsOf={itemsOf}
      render={(cards) => <TopTen cards={cards} label={title} subtitle={(c) => cardSubtitleParts(c, tb).map((x) => x.text).join(" · ")} />}
    />
  );
}
