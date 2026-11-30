"use client";

/**
 * 搜索面板 —— 顶栏的搜索框 / 任何页面按 "/" 都打开它, 不离开当前页面。
 *
 *   [🔍 输入关键词…                       Esc]
 *   [公开片库 | 私密空间]   ← 只对有私密权限的人出现
 *   动漫 2                         全部 2 个 ›
 *   [  ][  ]
 *
 * ⭐ 公开与私密分开检索: 前端只传 domain, 哪些类型属于哪个领域由后端决定。
 *   默认按当前所在区域: 在私密区里打开 = 私密检索。
 * ⭐ 每组只放前几条, 「全部 N 个 ›」去完整的搜索页 (/search 或 /private/search, 单类无限滚动)。回车也去那里。
 * ⚠️ 输入停 300ms 才搜 (防抖); 迟到的旧响应不覆盖新结果。契约: q 长度 1–100, 超出的截断。
 * ⚠️ 关闭: Esc / 点空白处 / 跳转之后。打开时页面不滚动。
 */
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Search } from "lucide-react";
import { useTranslations } from "next-intl";
import { searchAll } from "@/api/v2/generated/search/search";
import type { ContentDomain, SearchGroup } from "@/api/v2/generated/model";
import { ASPECT, MediaCardTile, Seg, coverAspect, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { SongRows } from "@/components/music/SongRows";
import { cardStat, cardSubtitleParts } from "@/components/video/cardSubtitle";
import { useAuthStore } from "@/store/authStore";
import { PERM_ADULT, workHref } from "./routes";
import { useSearchUi } from "./searchUi";
import { usePermissions } from "./usePermissions";
import s from "./SearchPalette.module.css";

const MAX_Q = 100;
const PER_GROUP = 7;

type Result = { status: "idle" } | { status: "loading" } | { status: "loaded"; groups: SearchGroup[] } | { status: "failed" };

export function searchPageHref(domain: ContentDomain, q: string, type?: string): string {
  const p = new URLSearchParams({ q });
  if (type) p.set("type", type);
  return `${domain === "private" ? "/private/search" : "/search"}?${p}`;
}

export function SearchPalette() {
  const open = useSearchUi((st) => st.open);
  if (!open) return null;
  return <Panel />;
}

function Panel() {
  const t = useTranslations("search");
  const tb = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const setOpen = useSearchUi((st) => st.setOpen);
  const pathname = usePathname();
  const router = useRouter();
  const authed = useAuthStore((st) => st.isAuthenticated);
  const can = usePermissions();
  const allowPrivate = authed && can(PERM_ADULT);
  const [domain, setDomain] = useState<ContentDomain>(allowPrivate && pathname.startsWith("/private") ? "private" : "public");
  const [draft, setDraft] = useState("");
  const [q, setQ] = useState("");
  const [result, setResult] = useState<Result>({ status: "idle" });
  const input = useRef<HTMLInputElement>(null);
  const opened = useRef(pathname);

  const close = () => setOpen(false);

  // 跳转之后收起 (点了结果里的作品)
  useEffect(() => {
    if (pathname !== opened.current) setOpen(false);
  }, [pathname, setOpen]);

  useEffect(() => {
    input.current?.focus();
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prev;
    };
  }, [setOpen]);

  // 防抖
  useEffect(() => {
    const next = draft.trim().slice(0, MAX_Q);
    const timer = setTimeout(() => setQ(next), 300);
    return () => clearTimeout(timer);
  }, [draft]);

  useEffect(() => {
    if (!q) {
      setResult({ status: "idle" });
      return;
    }
    let stale = false;
    setResult({ status: "loading" });
    searchAll({ q, domain, limit: PER_GROUP }).then(
      (r) => !stale && setResult({ status: "loaded", groups: (r?.groups ?? []).filter((g) => g.items.length > 0) }),
      () => !stale && setResult({ status: "failed" }),
    );
    return () => {
      stale = true;
    };
  }, [q, domain]);

  const submit = () => {
    const v = draft.trim().slice(0, MAX_Q);
    if (!v) return;
    setOpen(false);
    router.push(searchPageHref(domain, v));
  };

  return (
    <div className={s.scrim} role="dialog" aria-modal="true" aria-label={t("title")} onClick={(e) => e.target === e.currentTarget && close()}>
      <div className={s.pal}>
        <form
          className={s.top}
          onSubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          <Search aria-hidden />
          <input
            ref={input}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder={domain === "private" ? t("placeholderPrivate") : t("placeholder")}
            aria-label={t("title")}
            maxLength={MAX_Q}
            autoComplete="off"
            enterKeyHint="search"
          />
          <button type="button" className={s.esc} onClick={close}>
            Esc
          </button>
        </form>
        {allowPrivate && (
          <div className={s.sub}>
            <Seg
              value={domain}
              label={t("domain")}
              items={[
                { key: "public", label: t("public"), onClick: () => setDomain("public") },
                { key: "private", label: t("private"), onClick: () => setDomain("private") },
              ]}
            />
          </div>
        )}
        <div className={s.out}>
          {result.status === "idle" && <p className={s.empty}>{domain === "private" ? t("hintPrivate") : t("hint")}</p>}
          {result.status === "loading" && <p className={s.empty}>{tb("grid.loadingMore")}</p>}
          {result.status === "failed" && <p className={s.empty}>{t("failed")}</p>}
          {result.status === "loaded" && result.groups.length === 0 && <p className={s.empty}>{t("empty", { q })}</p>}
          {result.status === "loaded" &&
            result.groups.map((g) => (
              <section key={g.mediaType} className={s.group}>
                <div className={s.gh}>
                  {typeLabel(g.mediaType)}
                  <span>{g.total}</span>
                  {g.total > g.items.length && (
                    <Link href={searchPageHref(domain, q, g.mediaType)} onClick={close}>
                      {t("allN", { n: g.total })}
                    </Link>
                  )}
                </div>
                {g.mediaType === "song" ? (
                  <SongRows songs={g.items} />
                ) : (
                  <ul className={cn(s.grid, coverAspect(g.mediaType) > ASPECT.square && s.wide)}>
                    {g.items.map((c) => (
                      <li key={`${c.mediaType}-${c.mediaId}`}>
                        <Link href={workHref(c.mediaType, c.mediaId)} onClick={close}>
                          <MediaCardTile card={c} subtitle={cardSubtitleParts(c, tb)} stat={cardStat(c, tb)} noPlay />
                        </Link>
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            ))}
        </div>
      </div>
    </div>
  );
}
