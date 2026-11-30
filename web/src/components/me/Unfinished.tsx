"use client";

/**
 * 历史页顶上的「没看完的」—— 带进度条的一排卡片, 点了接着放。
 *
 * ⭐ 「哪些算没看完」是后端 (history 的续看列表 /me/continue) 的规则, 前端只画。
 * ⭐ 续看列表只有公开内容, 所以只在「我的」(公开) 的历史页出现; 私密区的历史不放这一段。
 * ⭐ 数量不显示: 这里只取前一页, 数已加载的条数会是一个不准的数。
 */
import Link from "next/link";
import { useTranslations } from "next-intl";
import { listContinueWatching } from "@/api/v2/generated/me/me";
import type { PlayState } from "@/api/v2/generated/model";
import { MediaCardTile, SectionFailure, Shelf, useMediaTypeLabel, useSection } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { MeSection } from "./CardListPage";

export function Unfinished() {
  const t = useTranslations("me");
  const typeLabel = useMediaTypeLabel();
  const { state, reload } = useSection(async () => ((await listContinueWatching({ limit: 20 }))?.items ?? []).filter((x): x is PlayState & { card: NonNullable<PlayState["card"]> } => !!x.card));
  if (state.status === "loading" || (state.status === "loaded" && state.data.length === 0)) return null;
  return (
    <MeSection title={t("unfinished")}>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : (
        <Shelf
          items={state.data}
          mediaType={state.data[0]?.mediaType}
          itemKey={(x) => `${x.mediaType}-${x.mediaId}`}
          renderItem={(x) => (
            <Link href={workHref(x.mediaType, x.mediaId, { play: true })}>
              <MediaCardTile
                card={x.card}
                subtitle={[typeLabel(x.mediaType), x.episode ? t("watchedEp", { ep: String(x.episode).padStart(2, "0") }) : `${Math.round(x.progressPercent)}%`].join(" · ")}
                progress={x.progressPercent / 100}
                noPlay
              />
            </Link>
          )}
        />
      )}
    </MeSection>
  );
}
