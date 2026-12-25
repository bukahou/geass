"use client";

/**
 * 「接着看」—— 登录后才有的一排横版卡 (带进度线), 排在主打位下面; 登录不换版面, 只多这一排。
 *
 * ⭐ 数据: /me/continue (服务端已过滤私密类型, 也只给没看完的)。访客不请求。
 * ⭐ 没有可接着看的就整排不出现 —— ⛔ 不放一排空位或"去看点什么"。
 * ⭐ 网页对每个人是同一份: 里面带着这一排的占位, 平时藏着, 本机登录过的人从首帧起就看得到 (bootMarks 的标记),
 *   脚本接手后换上真的, 下面的内容不动。上次是空的就记下来, 下次首帧不留位置。
 * ⭐ 副文案「看到第 3 集 · 昨天」; 进度线用强调色 ("正在进行"的事)。点了直接续播。
 * ⛔ 不写"还剩 N 分钟": 几张并列时格式不统一就没法比 (与 iOS 一致)。
 */
import Link from "next/link";
import { useEffect, useState, type ReactNode } from "react";
import { useLocale, useTranslations } from "next-intl";
import { listContinueWatching } from "@/api/v2/generated/me/me";
import type { PlayState } from "@/api/v2/generated/model";
import { LandscapeCard, MissingNote, SectionFailure, Shelf, ShelfRow, useSection } from "@/components/desk";
import { NOTHING_TO_CONTINUE, NOTHING_TO_CONTINUE_KEY } from "@/components/shell/bootMarks";
import { workHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { useAuthHydrated } from "@/store/useAuthHydrated";
import { LandscapeSkeleton } from "./LandscapeSkeleton";
import { relativeDay } from "./time";
import s from "./Home.module.css";

export function ContinueRow() {
  const authed = useAuthStore((st) => st.isAuthenticated);
  const hydrated = useAuthHydrated();
  if (authed) return <Row />;
  if (hydrated) return null;
  return (
    <div className={s.memberSlot}>
      <Frame loading>
        <LandscapeSkeleton count={5} />
      </Frame>
    </div>
  );
}

/** 段头 + 内容: 占位与真的共用, 高度才一样 */
function Frame({ loading, children }: { loading: boolean; children: ReactNode }) {
  const t = useTranslations("home");
  return (
    <ShelfRow title={t("continue")} more={{ label: t("history"), href: "/me/history" }} noArrows={loading}>
      {children}
    </ShelfRow>
  );
}

/** 记下这次有没有可接着看的 (只影响下次首帧留不留位置) */
function rememberContinue(empty: boolean) {
  try {
    if (empty) localStorage.setItem(NOTHING_TO_CONTINUE_KEY, "1");
    else localStorage.removeItem(NOTHING_TO_CONTINUE_KEY);
  } catch {
    // 存不了就每次都留位置
  }
}

function Row() {
  const t = useTranslations("home");
  const vt = useTranslations("video");
  const locale = useLocale();
  const { state, reload, refill } = useSection(async () => {
    const page = await listContinueWatching();
    return { items: (page?.items ?? []).filter((p): p is PlayState & { card: NonNullable<PlayState["card"]> } => !!p.card), missing: page?.missing };
  });
  // 首帧就没留位置的 (上次是空的), 取数期间也不冒出来
  const [slotHidden] = useState(() => document.documentElement.dataset.member === NOTHING_TO_CONTINUE);
  const empty = state.status === "loaded" ? state.data.items.length === 0 : undefined;
  useEffect(() => {
    if (empty !== undefined) rememberContinue(empty);
  }, [empty]);
  if (empty || (slotHidden && state.status === "loading")) return null;
  const now = new Date();
  return (
    <Frame loading={state.status !== "loaded"}>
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
    </Frame>
  );
}
