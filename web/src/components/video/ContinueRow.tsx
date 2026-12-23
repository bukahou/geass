"use client";

/**
 * 「接着看」—— 登录后才有的一排横版卡 (带进度线), 排在主打位下面; 登录不换版面, 只多这一排。
 *
 * ⭐ 数据: /me/continue (服务端已过滤私密类型, 也只给没看完的)。访客不请求。
 * ⭐ 没有可接着看的就整排不出现 —— ⛔ 不放一排空位或"去看点什么"。
 * ⭐ 副文案「看到第 3 集 · 昨天」; 进度线用强调色 ("正在进行"的事)。点了直接续播。
 * ⛔ 不写"还剩 N 分钟": 几张并列时格式不统一就没法比 (与 iOS 一致)。
 */
import Link from "next/link";
import { useLocale, useTranslations } from "next-intl";
import { listContinueWatching } from "@/api/v2/generated/me/me";
import type { PlayState } from "@/api/v2/generated/model";
import { LandscapeCard, MissingNote, SectionFailure, Shelf, ShelfRow, useSection } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { LandscapeSkeleton } from "./LandscapeSkeleton";
import { relativeDay } from "./time";

export function ContinueRow() {
  const authed = useAuthStore((st) => st.isAuthenticated);
  if (!authed) return null;
  return <Row />;
}

function Row() {
  const t = useTranslations("home");
  const vt = useTranslations("video");
  const locale = useLocale();
  const { state, reload, refill } = useSection(async () => {
    const page = await listContinueWatching();
    return { items: (page?.items ?? []).filter((p): p is PlayState & { card: NonNullable<PlayState["card"]> } => !!p.card), missing: page?.missing };
  });
  if (state.status === "loaded" && state.data.items.length === 0) return null;
  const now = new Date();
  return (
    <ShelfRow title={t("continue")} more={{ label: t("history"), href: "/me/history" }} noArrows={state.status !== "loaded"}>
      {state.status === "loading" && <LandscapeSkeleton count={5} />}
      {state.status === "failed" && <SectionFailure onRetry={reload} />}
      {state.status === "loaded" && <MissingNote parts={state.data.missing} onRetry={refill} />}
      {state.status === "loaded" && (
        <Shelf
          items={state.data.items}
          landscape
          label={t("continue")}
          itemKey={(p) => `${p.mediaType}-${p.mediaId}`}
          renderItem={(p) => (
            <Link href={workHref(p.mediaType, p.mediaId, { play: true })}>
              <LandscapeCard
                card={p.card}
                subtitle={[p.episode ? t("watchedEp", { ep: p.episode }) : null, relativeDay(p.playedAt, now, locale, vt)].filter(Boolean).join(" · ")}
                progress={Math.min(Math.max(p.progressPercent, 0), 100) / 100}
              />
            </Link>
          )}
        />
      )}
    </ShelfRow>
  );
}
