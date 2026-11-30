"use client";

/**
 * 「接着看」—— 登录后才有的一排小卡, 排在主打位下面 (登录不换版面, 只多这一排)。
 *
 * ⭐ 数据: /me/continue (服务端已过滤私密类型, 也只给没看完的)。访客不请求。
 * ⭐ 没有可接着看的就整排不出现 —— ⛔ 不放一排空位或"去看点什么"。
 * ⭐ 第二行: 「看到 EP 09 · 昨天」; 进度条用强调色 ("正在进行"的事)。
 */
import Link from "next/link";
import { useLocale, useTranslations } from "next-intl";
import { listContinueWatching } from "@/api/v2/generated/me/me";
import { Badge, DeskCover, coverAspect, useSection } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { relativeDay } from "./time";
import s from "./Home.module.css";

const SHOW = 4;

export function ContinueStrip() {
  const authed = useAuthStore((st) => st.isAuthenticated);
  if (!authed) return null;
  return <Strip />;
}

function Strip() {
  const t = useTranslations("home");
  const vt = useTranslations("video");
  const locale = useLocale();
  const { state } = useSection(async () => (await listContinueWatching())?.items ?? []);
  if (state.status !== "loaded" || state.data.length === 0) return null;
  const now = new Date();
  return (
    <section aria-label={t("continue")}>
      <div className={s.contH}>
        <Badge tone="soft">{t("continue")}</Badge>
        <Link href="/me/history">{t("history")}</Link>
      </div>
      <ul className={s.cont}>
        {state.data.slice(0, SHOW).map((p) => (
          <li key={`${p.mediaType}-${p.mediaId}`}>
            <Link href={workHref(p.mediaType, p.mediaId, { play: true })}>
              {p.card ? <DeskCover url={p.card.coverUrl} aspect={coverAspect(p.mediaType)} alt={p.card.title} /> : <span />}
              <div style={{ minWidth: 0 }}>
                <div className={s.t}>{p.card?.title}</div>
                <div className={s.s}>
                  {[p.episode ? t("watchedEp", { ep: String(p.episode).padStart(2, "0") }) : null, relativeDay(p.playedAt, now, locale, vt)].filter(Boolean).join(" · ")}
                </div>
                <div className={s.bar}>
                  <i style={{ width: `${Math.min(Math.max(p.progressPercent, 0), 100)}%` }} />
                </div>
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
